"""Local Google Drive double. It follows the documented upload, list and sign-in rules."""

import contextlib
from datetime import datetime, timezone
import hashlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
import re
import shutil
import sys
import threading
from unittest.mock import patch
from urllib.parse import parse_qs, urlsplit

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "vps"))
import backup_drive as drive

# Windows has no zstd program. Python 3.14 supplies the same format.
ZSTD_SHIM = """
import shutil, sys
from compression import zstd
if "--decompress" in sys.argv:
    with zstd.open(sys.stdin.buffer) as source:
        shutil.copyfileobj(source, sys.stdout.buffer)
else:
    with zstd.open(sys.stdout.buffer, "wb", level=3) as target:
        shutil.copyfileobj(sys.stdin.buffer, target)
"""
ZSTD = ["zstd"] if shutil.which("zstd") else [sys.executable, "-c", ZSTD_SHIM]


class GoogleDrive:
    """`faults` holds (method, path, action) entries. Each one changes a single matching request."""

    def __init__(self):
        self.files, self.sessions, self.faults, self.requests = {}, {}, [], []
        self.pending, self.scope, self.page, self.revoked = [], drive.SCOPE, 3, False
        self.unchecked = 0  # Google supplies the digest later for this number of replies.
        self.lock = threading.Lock()

    def content(self, folder=None):
        return {entry["name"]: entry["content"] for entry in self.files.values() if not entry["trashed"]
                and "content" in entry and (folder is None or folder in entry["parents"])}

    def add(self, name, parents=(), **fields):
        identity = f"id{len(self.files) + 1}"
        self.files[identity] = {"id": identity, "name": name, "parents": list(parents), "trashed": False,
                                "createdTime": f"{datetime.now(timezone.utc):%Y-%m-%dT%H:%M:%S.000Z}", **fields}
        return self.files[identity]

    @contextlib.contextmanager
    def serve(self):
        google = self

        class Handler(BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def log_message(self, *_):
                pass

            def reply(self, status, body=b"", **headers):
                data = body if isinstance(body, bytes) else json.dumps(body).encode()
                self.send_response(status)
                for name, value in headers.items():
                    self.send_header(name, value)
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

            def refuse(self, status, reason):
                self.reply(status, {"error": {"code": status, "errors": [{"reason": reason}]}})

            def handle_request(self):
                address = urlsplit(self.path)
                query = {key: value[0] for key, value in parse_qs(address.query).items()}
                body = self.rfile.read(int(self.headers.get("Content-Length") or 0))
                with google.lock:
                    google.requests.append((self.command, address.path, dict(self.headers)))
                    fault = next((entry for entry in google.faults
                                  if entry[0] == self.command and address.path.startswith(entry[1])), None)
                    if fault:
                        google.faults.remove(fault)
                    action = fault[2] if fault else None
                    if isinstance(action, tuple):
                        return self.refuse(*action)
                    self.respond(address.path, query, body, action)

            do_GET = do_POST = do_PUT = do_PATCH = do_DELETE = handle_request

            def respond(self, path, query, body, action):
                if action == "drop":
                    self.close_connection = True
                    return
                if path == "/device/code":
                    return self.reply(200, {"device_code": "device", "user_code": "ABCD-EFGH", "interval": 0,
                                            "verification_url": "https://www.google.com/device", "expires_in": 60})
                if path == "/token":
                    return self.token({key: value[0] for key, value in parse_qs(body.decode()).items()})
                if path.startswith("/session/"):
                    return self.receive(path, body, action)
                if self.headers.get("Authorization") != "Bearer access":
                    return self.refuse(401, "authError")
                identity = path.removeprefix("/files").strip("/")
                if path == "/upload":
                    metadata = json.loads(body)
                    session = f"/session/{len(google.sessions) + 1}"
                    google.sessions[session] = dict(metadata, data=b"", size=int(self.headers["X-Upload-Content-Length"]))
                    return self.reply(200, Location=f"http://127.0.0.1:{self.server.server_port}{session}")
                if identity:
                    return self.one(google.files[identity], query, body, action)
                if self.command == "POST":
                    metadata = json.loads(body)
                    return self.reply(200, {"id": google.add(metadata["name"], metadata.get("parents", ()),
                                                             mimeType=metadata["mimeType"])["id"]})
                self.list(query)

            def token(self, fields):
                if fields["client_secret"] != "secret":
                    return self.reply(401, {"error": "invalid_client"})
                if fields["grant_type"] == "refresh_token":
                    if google.revoked or fields["refresh_token"] != "refresh":
                        return self.reply(400, {"error": "invalid_grant"})
                    return self.reply(200, {"access_token": "access", "expires_in": 3600})
                if google.pending:
                    status, error = google.pending.pop(0)
                    return self.reply(status, {"error": error})
                self.reply(200, {"access_token": "access", "refresh_token": "refresh", "expires_in": 3600, "scope": google.scope})

            def list(self, query):
                name = re.search(r"name = '([^']+)'", query["q"])
                parent = re.search(r"'([^']+)' in parents", query["q"])
                folders = "mimeType" in query["q"]
                found = [self.describe(entry) for entry in google.files.values()
                         if not ("trashed = false" in query["q"] and self.in_trash(entry))
                         and (name is None or entry["name"] == name[1])
                         and (parent is None or parent[1] in entry["parents"]) and folders == ("mimeType" in entry)]
                start = int(query.get("pageToken", 0))
                reply = {"files": found[start:start + google.page]}
                if start + google.page < len(found):
                    reply["nextPageToken"] = str(start + google.page)
                self.reply(200, reply)

            def in_trash(self, entry):
                return entry["trashed"] or any(self.in_trash(google.files[parent]) for parent in entry["parents"])

            def describe(self, entry):
                known = {"id": entry["id"], "name": entry["name"], "trashed": self.in_trash(entry),
                         "createdTime": entry["createdTime"]}
                if "content" in entry:
                    known["size"] = str(len(entry["content"]))
                    if google.unchecked:
                        google.unchecked -= 1
                    else:
                        known["sha256Checksum"] = hashlib.sha256(entry["content"]).hexdigest()
                return known

            def one(self, entry, query, body, action):
                if self.command == "DELETE":
                    del google.files[entry["id"]]
                    return self.reply(204)
                if self.command == "PATCH":
                    entry.update(json.loads(body))
                if query.get("alt") != "media":
                    return self.reply(200, self.describe(entry))
                start = int(re.fullmatch(r"bytes=(\d+)-", self.headers["Range"])[1])
                data = entry["content"][start:]
                if action == "cut":
                    self.send_response(206)
                    self.send_header("Content-Length", str(len(data)))
                    self.end_headers()
                    self.wfile.write(data[:len(data) // 2])
                    self.close_connection = True
                    return
                self.reply(206, data)

            def receive(self, path, body, action):
                session = google.sessions[path]
                span, _, size = self.headers["Content-Range"].removeprefix("bytes ").partition("/")
                assert int(size) == session["size"]
                if span != "*":
                    first, last = map(int, span.split("-"))
                    assert first == len(session["data"]) and last - first + 1 == len(body)
                    assert last + 1 == int(size) or len(body) % (256 * 1024) == 0
                    if action == "half":
                        session["data"] += body[:len(body) // 2 // 262144 * 262144]
                    elif action == "damage":
                        session["data"] += bytes(len(body))
                    elif action != "stall":
                        session["data"] += body
                if action in ("half", "lost"):  # Google received data, but the reply does not arrive.
                    self.close_connection = True
                    return
                if len(session["data"]) == session["size"]:
                    if "stored" not in session:
                        session["stored"] = google.add(session["name"], session["parents"], content=session["data"])
                    return self.reply(200, self.describe(session["stored"]))
                received = {"Range": f"bytes=0-{len(session['data']) - 1}"} if session["data"] else {}
                self.reply(308, **received)

        server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        server.daemon_threads = True
        threading.Thread(target=server.serve_forever, daemon=True).start()
        address = f"http://127.0.0.1:{server.server_port}"
        try:
            with patch.multiple(drive, DEVICE_URL=f"{address}/device/code", TOKEN_URL=f"{address}/token",
                                FILES_URL=f"{address}/files", UPLOAD_URL=f"{address}/upload",
                                WAITS=(0, 0, 0), ZSTD=ZSTD):
                yield self
        finally:
            server.shutdown()
            server.server_close()

    def client(self):
        """Return a connected client with both backup folders."""
        client = drive.Drive({"client_id": "client", "client_secret": "secret", "refresh_token": "refresh"})
        root = self.add(drive.ROOT, mimeType=drive.FOLDER_TYPE)["id"]
        client.settings["folders"] = {name: self.add(name, [root], mimeType=drive.FOLDER_TYPE)["id"]
                                      for name in drive.FOLDERS}
        return client

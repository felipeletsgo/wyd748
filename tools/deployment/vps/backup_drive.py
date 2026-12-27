"""Keep encrypted database backups in the Google Drive of the owner.

The stored credential gives access only to the files that this program created.
"""

import argparse
import contextlib
from datetime import timedelta
import getpass
import http.client
import json
import os
from pathlib import Path
import random
import re
import shutil
import signal
import subprocess
import sys
import tarfile
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request

from backup_recovery import file_digest, stop_capture, utc_now, write_json


CREDENTIAL = Path("/etc/wyd-go/drive-backup.json")
RECIPIENTS = Path("/etc/wyd-go/backup-recipients.txt")
BACKUPS = Path("/var/backups/wyd-go")
STATUS = Path("/var/lib/wyd-go-backup")
SCOPE = "https://www.googleapis.com/auth/drive.file"
DEVICE_URL = "https://oauth2.googleapis.com/device/code"
TOKEN_URL = "https://oauth2.googleapis.com/token"
FILES_URL = "https://www.googleapis.com/drive/v3/files"
UPLOAD_URL = "https://www.googleapis.com/upload/drive/v3/files"
FOLDER_TYPE = "application/vnd.google-apps.folder"
ROOT = "wyd-backup"
FOLDERS = ("dumps", "wal")
FIELDS = "id,name,size,sha256Checksum,trashed,createdTime"
BLOCK = 1024 * 1024
CHUNK = 32 * BLOCK  # Google requires a multiple of 256 KiB.
TIMEOUT = 120
WAITS = (1, 2, 4, 8, 16, 32)
ZSTD = ["zstd"]
ARCHIVE = r"wydgo-[0-9]{8}T[0-9]{6}Z\.dump"
# The name holds the digest of the encrypted file. A copy is verifiable without a receipt.
DUMP = rf"({ARCHIVE})\.([0-9a-f]{{64}})\.tar\.zst\.age"
KEEP_REMOTE, KEEP_LOCAL = 7, 2  # The newest dumps always stay.


class DriveError(ValueError):
    def __init__(self, status, reason):
        super().__init__(f"Google Drive refused the request: {status} {reason}")
        self.status, self.reason = status, reason
        self.temporary = status in (408, 429, 500, 502, 503, 504) or reason in (
            "rateLimitExceeded", "userRateLimitExceeded")


class NoRedirect(urllib.request.HTTPRedirectHandler):
    """A redirect must not carry the access token to another address."""

    def redirect_request(self, *_):
        return None


OPENER = urllib.request.build_opener(NoRedirect)


def send(method, url, data=None, headers=None):
    try:
        return OPENER.open(urllib.request.Request(url, data, headers or {}, method=method), timeout=TIMEOUT)
    except urllib.error.HTTPError as error:
        if error.code == 308:  # Google expects more parts of an upload.
            return error
        with error:
            body = error.read()
        reason = "unknown"
        with contextlib.suppress(ValueError, KeyError, TypeError, IndexError):
            detail = json.loads(body)["error"]
            reason = detail if isinstance(detail, str) else detail["errors"][0]["reason"]
        raise DriveError(error.code, reason) from None


def repeat(action):
    """Try again after a temporary failure."""
    for wait in (*WAITS, None):
        try:
            return action()
        except (DriveError, OSError, http.client.HTTPException) as error:
            if isinstance(error, DriveError) and not error.temporary:
                raise
            if wait is None:
                raise ValueError(f"Google Drive did not complete the request: {error}") from error
            time.sleep(wait + random.random())


def form(url, **fields):
    with send("POST", url, urllib.parse.urlencode(fields).encode("ascii")) as reply:
        return json.loads(reply.read())


def intact(entry, digest):
    # Google supplies the digest "if available". A different one is damage.
    return entry.get("sha256Checksum", digest) == digest


class Drive:
    def __init__(self, settings):
        self.settings, self.access, self.expires = settings, None, 0
        self.ready = set()  # Folders that this process found outside the trash.

    @classmethod
    def load(cls, credential=CREDENTIAL):
        if not credential.is_file():
            raise ValueError(f"Google Drive is not connected. Run: backup_drive.py --credential {credential} connect")
        return cls(json.loads(credential.read_bytes()))

    def authorization(self):
        if time.monotonic() >= self.expires:
            client = {key: self.settings[key] for key in ("client_id", "client_secret", "refresh_token")}
            try:
                reply = repeat(lambda: form(TOKEN_URL, grant_type="refresh_token", **client))
            except DriveError as error:
                if error.reason == "invalid_grant":
                    raise ValueError("Google cancelled the permission of the backup. Run connect again") from error
                raise
            self.access, self.expires = reply["access_token"], time.monotonic() + reply["expires_in"] - 300
        return {"Authorization": f"Bearer {self.access}"}

    def request(self, method, url, data=None, **headers):
        try:
            return send(method, url, data, headers | self.authorization())
        except DriveError as error:
            if error.status != 401:
                raise
            self.expires = 0  # Google can cancel a token before its time.
            return send(method, url, data, headers | self.authorization())

    def call(self, method, url, query, body=None, **headers):
        data = None
        if body is not None:
            data, headers["Content-Type"] = json.dumps(body).encode("utf-8"), "application/json; charset=UTF-8"

        def attempt():
            with self.request(method, f"{url}?{urllib.parse.urlencode(query)}", data, **headers) as reply:
                return reply.headers, reply.read()

        return repeat(attempt)

    def files(self, folder):
        found, page = [], {}
        while True:
            _, body = self.call("GET", FILES_URL, {
                "q": f"'{self.settings['folders'][folder]}' in parents and trashed = false",
                "pageSize": 1000, "fields": f"nextPageToken,files({FIELDS})", **page})
            reply = json.loads(body)
            found += reply["files"]
            if "nextPageToken" not in reply:
                return found
            page = {"pageToken": reply["nextPageToken"]}

    def upload(self, source, name, digest, folder):
        """Return only after Google reports the same content."""
        # A folder in the trash looks empty. Without this check, each run sends every file again.
        if folder not in self.ready:
            _, body = self.call("GET", f"{FILES_URL}/{self.settings['folders'][folder]}", {"fields": "trashed"})
            if json.loads(body).get("trashed"):
                raise ValueError(f"The folder {ROOT} is in the trash of Google Drive. Restore it")
            self.ready.add(folder)
        try:
            stored = self.transfer(source, name, folder)
        except DriveError as error:
            if error.status not in (404, 410):
                raise
            stored = self.transfer(source, name, folder)  # The upload address expired.
        for wait in (*WAITS, None):
            if stored.get("sha256Checksum") or wait is None:
                break
            time.sleep(wait)
            stored = json.loads(self.call("GET", f"{FILES_URL}/{stored['id']}", {"fields": FIELDS})[1])
        if stored.get("trashed"):
            self.delete(stored)
            raise ValueError(f"The folder {ROOT} is in the trash of Google Drive. Restore it")
        if stored.get("sha256Checksum") != digest or int(stored["size"]) != source.stat().st_size:
            self.delete(stored)
            raise ValueError(f"Google Drive did not confirm the content of {name}")

    def transfer(self, source, name, folder):
        size = source.stat().st_size
        headers, _ = self.call("POST", UPLOAD_URL, {"uploadType": "resumable", "fields": FIELDS},
                               {"name": name, "parents": [self.settings["folders"][folder]]},
                               **{"X-Upload-Content-Length": str(size)})
        address, offset, interrupted, stalled = headers["Location"], 0, False, 0
        with source.open("rb") as content:

            def advance():
                """Send the next part. After an interruption, first ask how much Google received."""
                nonlocal interrupted
                content.seek(offset)
                part = b"" if interrupted else content.read(CHUNK)
                span = "*" if interrupted else f"{offset}-{offset + len(part) - 1}"
                interrupted = True
                with send("PUT", address, part, {"Content-Type": "application/octet-stream",
                                                 "Content-Range": f"bytes {span}/{size}"}) as reply:
                    body = reply.read()
                    interrupted = False
                    if reply.status != 308:
                        return size, json.loads(body)
                    received = reply.headers.get("Range")
                    return int(received.rpartition("-")[2]) + 1 if received else 0, None

            while True:
                received, stored = repeat(advance)
                if stored is not None:
                    return stored
                stalled = 0 if received > offset else stalled + 1
                if stalled > len(WAITS):
                    raise ValueError(f"Google Drive does not accept the content of {name}")
                if stalled:
                    time.sleep(WAITS[stalled - 1] + random.random())
                offset = received

    def download(self, entry, target, digest):
        """Keep a complete file. Replace a damaged one."""
        if target.exists() and file_digest(target) == digest:
            return
        size = int(entry["size"])
        partial = target.with_name(f"{target.name}.part")

        def attempt():
            """Return true at the end. An interruption counts as a failure only without new data."""
            with partial.open("ab") as content:
                offset = content.tell()
                if offset < size:
                    with self.request("GET", f"{FILES_URL}/{entry['id']}?alt=media", Range=f"bytes={offset}-") as reply:
                        if offset and reply.status != 206:
                            raise ValueError("Google Drive did not continue the download")
                        try:
                            shutil.copyfileobj(reply, content, BLOCK)
                        except (OSError, http.client.HTTPException):
                            if content.tell() == offset:
                                raise
                    if content.tell() == offset:
                        raise ConnectionError("The download is not complete")
                return content.tell() >= size

        while not repeat(attempt):
            pass
        if file_digest(partial) != digest:
            partial.unlink()
            raise ValueError(f"Downloaded file differs from its name: {target.name}")
        partial.replace(target)

    def trash(self, entry):
        # Google removes the file from the trash after 30 days.
        self.call("PATCH", f"{FILES_URL}/{entry['id']}", {"fields": "id"}, {"trashed": True})

    def delete(self, entry):
        # A rejected upload has no value. In the trash it would use the quota for 30 days.
        self.call("DELETE", f"{FILES_URL}/{entry['id']}", {})

    def folder(self, name, parent=None):
        query = f"name = '{name}' and mimeType = '{FOLDER_TYPE}'"
        if parent:
            query += f" and '{parent}' in parents"
        _, body = self.call("GET", FILES_URL, {"q": query, "orderBy": "createdTime", "fields": "files(id,trashed)"})
        found = json.loads(body)["files"]
        for entry in found:
            if not entry["trashed"]:
                return entry["id"]
        if found:  # A second folder would divide the backups.
            raise ValueError(f"The folder {name} is in the trash of Google Drive. Restore it or delete it there")
        metadata = {"name": name, "mimeType": FOLDER_TYPE} | ({"parents": [parent]} if parent else {})
        return json.loads(self.call("POST", FILES_URL, {"fields": "id"}, metadata)[1])["id"]


def connect(args):
    """The owner approves the access in a browser. The browser can be on another computer."""
    client = {"client_id": input("Client ID: ").strip(), "client_secret": getpass.getpass("Client secret: ").strip()}
    if not all(value.isascii() and value.isprintable() and value for value in client.values()):
        raise ValueError("The client ID or the secret was not pasted correctly. Run connect again")
    grant = form(DEVICE_URL, client_id=client["client_id"], scope=SCOPE)
    print(f"Open {grant['verification_url']} and enter the code {grant['user_code']}", flush=True)
    deadline, wait = time.monotonic() + grant["expires_in"], grant.get("interval", 5)
    while True:
        time.sleep(wait)
        if time.monotonic() > deadline:
            raise ValueError("The code expired. Run connect again")
        try:
            reply = form(TOKEN_URL, device_code=grant["device_code"],
                         grant_type="urn:ietf:params:oauth:grant-type:device_code", **client)
            break
        except DriveError as error:
            if error.reason == "slow_down":
                wait += 5
            elif error.reason != "authorization_pending" and not error.temporary:
                raise
        except (OSError, http.client.HTTPException):
            pass  # The owner still has time. Ask again.
    if SCOPE not in reply.get("scope", "").split():
        raise ValueError("The access to the Drive files was not selected. Run connect again and select it")
    drive = Drive(client | {"refresh_token": reply["refresh_token"]})
    root = drive.folder(ROOT)
    drive.settings["folders"] = {name: drive.folder(name, root) for name in FOLDERS}
    args.credential.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    write_json(args.credential, drive.settings, 0o600)
    print(f"Connected. The backups use the folder {ROOT} in Google Drive")


@contextlib.contextmanager
def encryption(destination, recipients):
    """Compress and encrypt the data that the caller writes."""
    with (destination.open("xb") as encrypted,
          subprocess.Popen([*ZSTD, "--quiet", "--stdout", "-3"], stdin=subprocess.PIPE,
                           stdout=subprocess.PIPE) as compressor,
          subprocess.Popen(["age", "--encrypt", "--recipients-file", str(recipients)],
                           stdin=compressor.stdout, stdout=encrypted) as process):
        compressor.stdout.close()
        try:
            yield compressor.stdin
            compressor.stdin.close()
            if compressor.wait() or process.wait():
                raise ValueError("Backup encryption failed")
            os.fsync(encrypted.fileno())
        finally:
            for program in (compressor, process):
                if program.poll() is None:
                    program.kill()
            # Keep the first error. A stopped program cannot read buffered data.
            with contextlib.suppress(OSError):
                compressor.stdin.close()


@contextlib.contextmanager
def decryption(source, identity, digest):
    if file_digest(source) != digest:
        raise ValueError(f"Encrypted file differs from its name: {source.name}")
    with (subprocess.Popen(["age", "--decrypt", "--identity", str(identity), str(source)],
                           stdout=subprocess.PIPE) as process,
          subprocess.Popen([*ZSTD, "--quiet", "--decompress", "--stdout"], stdin=process.stdout,
                           stdout=subprocess.PIPE) as payload):
        process.stdout.close()
        try:
            yield payload.stdout
            while payload.stdout.read(BLOCK):
                pass
            if payload.wait() or process.wait():
                raise ValueError(f"Decryption failed: {source.name}")
        finally:
            for program in (payload, process):
                if program.poll() is None:
                    program.kill()


def verify_files(archive, manifest):
    contents = json.loads(manifest.read_bytes())
    digest = file_digest(archive)
    if contents["version"] != 1 or contents["archive"] != archive.name or contents["archiveSha256"] != digest:
        raise ValueError("Archive fails independent manifest verification")
    return digest, file_digest(manifest)


def replicate(drive, archive, recipients):
    manifest = archive.with_suffix(".manifest.json")
    if not archive.is_file() or not manifest.is_file() or archive.is_symlink() or manifest.is_symlink():
        raise ValueError("The upload requires a regular archive and manifest")
    digests = verify_files(archive, manifest)
    with tempfile.TemporaryDirectory(prefix=".drive-", dir=archive.parent) as work:
        encrypted = Path(work) / "payload"
        with encryption(encrypted, recipients) as payload, tarfile.open(fileobj=payload, mode="w|") as bundle:
            for file in (manifest, archive):
                bundle.add(file, arcname=file.name, recursive=False)
        if verify_files(archive, manifest) != digests:
            raise ValueError("Source backup changed during encryption")
        digest = file_digest(encrypted)
        name = f"{archive.name}.{digest}.tar.zst.age"
        drive.upload(encrypted, name, digest, "dumps")
    receipt = {"at": utc_now().strftime("%Y-%m-%dT%H:%M:%SZ"), "archive": archive.name, "sha256": digests[0],
               "manifestSha256": digests[1], "file": name, "replicaSha256": digest}
    write_json(archive.with_suffix(".drive.json"), receipt, 0o600)
    print(f"Stored in Google Drive: {archive.name}")


def outdated(archives, days, keep):
    limit = f"wydgo-{utc_now() - timedelta(days=days):%Y%m%dT%H%M%SZ}.dump"
    return {archive for archive in sorted(archives, reverse=True)[keep:] if archive < limit}


def stored_dumps(drive):
    return [(match[1], entry) for entry in drive.files("dumps")
            if (match := re.fullmatch(DUMP, entry["name"])) and intact(entry, match[2])]


def window(name, default):
    days = int(os.environ.get(name) or default)
    if days < 1:
        raise ValueError(f"{name} must be positive")
    return days


def scheduled(args):
    """Upload each dump that has no copy. Then remove the old ones from both places."""
    remote_days, local_days = window("WYD_BACKUP_DAYS", 9), window("WYD_BACKUP_LOCAL_DAYS", 2)
    drive = Drive.load(args.credential)
    capture = json.loads((STATUS / "status.json").read_bytes())
    archives = {path.name: path for path in BACKUPS.glob("*.dump") if re.fullmatch(ARCHIVE, path.name)}
    if capture["archive"] not in archives:
        raise ValueError("The backup of the latest receipt does not exist")
    dumps = stored_dumps(drive)
    remote = {entry["name"] for _, entry in dumps}
    expired = outdated(archives.keys() | {archive for archive, _ in dumps}, remote_days, KEEP_REMOTE)
    for name in sorted(archives.keys() - expired):
        receipt = archives[name].with_suffix(".drive.json")
        if not receipt.exists() or json.loads(receipt.read_bytes())["file"] not in remote:
            replicate(drive, archives[name], RECIPIENTS)
    receipt = json.loads(archives[capture["archive"]].with_suffix(".drive.json").read_bytes())
    if any(receipt[key] != capture[key] for key in ("sha256", "manifestSha256")):
        raise ValueError("The copy in Google Drive differs from the newest backup")
    write_json(STATUS / "drive.json", receipt, 0o644)
    for archive, entry in dumps:
        if archive in expired:
            drive.trash(entry)
    for name in outdated(archives, local_days, KEEP_LOCAL):
        archive = archives[name]
        if not archive.with_suffix(".keep").exists():
            for path in (archive, archive.with_suffix(".manifest.json"), archive.with_suffix(".drive.json")):
                path.unlink(missing_ok=True)


def pull(args):
    """Copy the newest dump to this computer. Run it on a computer that the server cannot reach."""
    drive = Drive.load(args.credential)
    dumps = [found for found in stored_dumps(drive) if args.archive in (None, found[0])]
    if not dumps:
        raise ValueError("Google Drive has no matching backup")
    archive, entry = max(dumps, key=lambda found: (found[0], found[1]["name"]))
    args.directory.mkdir(mode=0o700, parents=True, exist_ok=True)
    target = args.directory / entry["name"]
    drive.download(entry, target, re.fullmatch(DUMP, entry["name"])[2])
    print(f"Saved: {target}")
    if args.archive is None:
        copies = sorted((path for path in args.directory.iterdir() if re.fullmatch(DUMP, path.name)), reverse=True)
        for path in copies[args.keep:]:
            path.unlink()
        if archive in outdated([archive], 2, 0):
            raise ValueError(f"The newest backup is old: {archive}. Check the server")


def unpack(args):
    """Decrypt one dump. The result is ready for the restore rehearsal."""
    match = re.fullmatch(DUMP, args.file.name)
    if not match:
        raise ValueError("Invalid name of the encrypted backup")
    archive = args.output / match[1]
    expected = [archive.with_suffix(".manifest.json"), archive]
    args.output.mkdir(mode=0o700, exist_ok=False)
    try:
        with (decryption(args.file, args.identity, match[2]) as payload,
              tarfile.open(fileobj=payload, mode="r|") as bundle):
            for member in bundle:
                if not expected or not member.isfile() or member.name != expected[0].name:
                    raise ValueError("The backup has an unexpected member")
                with bundle.extractfile(member) as source, expected.pop(0).open("xb") as target:
                    shutil.copyfileobj(source, target, BLOCK)
        if expected:
            raise ValueError("The backup is not complete")
        digest, manifest = verify_files(archive, archive.with_suffix(".manifest.json"))
        write_json(archive.with_suffix(".recovered.json"), {
            "archive": archive.name, "sha256": digest, "manifestSha256": manifest, "replicaSha256": match[2]}, 0o600)
    except BaseException:
        shutil.rmtree(args.output)
        raise
    print(f"Recovered verified backup: {archive}")


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--credential", type=Path, default=CREDENTIAL)
    actions = parser.add_subparsers(dest="action", required=True)
    actions.add_parser("connect", help="Approve the access to Google Drive")
    actions.add_parser("scheduled", help="Upload the dumps of this server")
    copy = actions.add_parser("pull", help="Copy the newest dump to this computer")
    copy.add_argument("directory", type=Path)
    copy.add_argument("--archive", help="Select one dump in place of the newest one")
    copy.add_argument("--keep", type=int, default=8)
    restore = actions.add_parser("unpack", help="Decrypt one dump")
    restore.add_argument("file", type=Path)
    restore.add_argument("identity", type=Path)
    restore.add_argument("output", type=Path)
    args = parser.parse_args()
    if args.action == "pull" and args.keep < 1:
        parser.error("Keep one copy or more")
    if args.action == "scheduled":
        signal.signal(signal.SIGTERM, stop_capture)
    try:
        {"connect": connect, "scheduled": scheduled, "pull": pull, "unpack": unpack}[args.action](args)
    except (OSError, ValueError, KeyError, subprocess.CalledProcessError, tarfile.TarError) as error:
        sys.exit(str(error))


if __name__ == "__main__":
    main()

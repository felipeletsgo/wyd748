"""Check the client address that Caddy forwards to the staff panel and player API."""
import contextlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import os
from pathlib import Path
import re
import shutil
import socket
import subprocess
import tempfile
import threading
import time
import unittest
import urllib.error
import urllib.request

SITE = (Path(__file__).resolve().parent / "vps/wyd-site.caddy").read_text(encoding="utf-8")
CADDY = os.environ.get("WYD_TEST_CADDY") or shutil.which("caddy")
ROUTES = ("/api/v1/channel-status", "/admin/", "/api/player/v1/session", "/patch/guildmark/1.bmp",
          "/api/payment/v1/packages")


class Echo(BaseHTTPRequestHandler):
    def do_GET(self):
        body = "|".join(self.headers.get_all("X-Forwarded-For") or []).encode()
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        self.rfile.read(int(self.headers["Content-Length"]))
        self.do_GET()

    def log_message(self, *args):
        pass


def free_port():
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        return probe.getsockname()[1]


class ClientAddress(unittest.TestCase):
    def test_every_upstream_uses_the_checked_address(self):
        self.assertEqual(SITE.count("reverse_proxy "), 4)
        self.assertEqual(SITE.count("header_up X-Forwarded-For {vars.wyd_client}"), 4)
        ranges = re.search(r"remote_ip ([^\n]+)", SITE)[1].split()
        self.assertEqual(len(ranges), 22)
        self.assertFalse([r for r in ranges if r.endswith("/0") or r.startswith(("127.", "10.", "::"))])

    @contextlib.contextmanager
    def site(self, trusted=False, payments=True):
        """Serve the site on loopback. Loopback acts as Cloudflare when trusted."""
        upstream = ThreadingHTTPServer(("127.0.0.1", 0), Echo)
        threading.Thread(target=upstream.serve_forever, daemon=True).start()
        port = free_port()
        site = SITE.replace("\nwyd.forjago.com {\n", f"\nhttp://127.0.0.1:{port} {{\n")
        site = re.sub(r"(?ms)^http://wyd\.forjago\.com \{.*?^\}\n", "", site)
        if not payments:
            site = site.replace("127.0.0.1:8084", f"127.0.0.1:{free_port()}")
        site = re.sub(r"127\.0\.0\.1:808[234]", f"127.0.0.1:{upstream.server_port}", site)
        if trusted:
            site = site.replace("remote_ip ", "remote_ip 127.0.0.1/32 ")
        with tempfile.TemporaryDirectory() as temp:
            config = Path(temp) / "Caddyfile"
            config.write_text("{\n\tadmin off\n\tauto_https off\n}\n" + site, encoding="utf-8")
            env = dict(os.environ, XDG_DATA_HOME=temp, XDG_CONFIG_HOME=temp, APPDATA=temp)
            with (Path(temp) / "log").open("w+") as log:
                process = subprocess.Popen([CADDY, "run", "--config", str(config), "--adapter", "caddyfile"],
                                           env=env, stdout=log, stderr=log)
                try:
                    deadline = time.monotonic() + 15
                    while True:
                        try:
                            socket.create_connection(("127.0.0.1", port), 1).close()
                            break
                        except OSError:
                            if process.poll() is not None or time.monotonic() > deadline:
                                log.seek(0)
                                self.fail(log.read())
                            time.sleep(0.1)
                    yield f"http://127.0.0.1:{port}"
                finally:
                    process.terminate()
                    process.wait(10)
                    upstream.shutdown()
                    upstream.server_close()

    def forwarded(self, headers, trusted):
        """Return the forwarded address per route."""
        result = {}
        with self.site(trusted) as base:
            for route in ROUTES:
                with urllib.request.urlopen(urllib.request.Request(base + route, headers=headers), timeout=5) as response:
                    result[route] = response.read().decode()
        return result

    def status(self, base, method, path, body=None):
        request = urllib.request.Request(base + path, method=method, data=body)
        try:
            with urllib.request.urlopen(request, timeout=10) as response:
                return response.status
        except urllib.error.HTTPError as error:
            with error:
                return error.code
        except (ConnectionError, urllib.error.URLError):
            # Caddy can close an oversized upload before the client reads the answer.
            return "reset"

    @unittest.skipUnless(CADDY, "Caddy is not installed")
    def test_only_two_payment_routes_are_public(self):
        webhook, packages = "/api/payment/v1/stripe", "/api/payment/v1/packages"
        with self.site() as base:
            for method, path, body, expected in (
                    ("GET", packages, None, 200), ("POST", webhook, b"x" * 1000000, 200),
                    ("POST", packages, b"x", 404), ("GET", webhook, None, 404),
                    ("GET", "/api/payment/v1/packages/", None, 404), ("GET", "/api/payment", None, 404),
                    ("GET", "/api/payment/readyz", None, 404), ("GET", "/api/payment/v1/orders", None, 404)):
                with self.subTest(method=method, path=path, size=len(body or b"")):
                    self.assertEqual(self.status(base, method, path, body), expected)
            self.assertIn(self.status(base, "POST", webhook, b"x" * 1000001), (413, "reset"))
        with self.site(payments=False) as base:
            self.assertEqual(self.status(base, "GET", packages), 502)
            self.assertEqual(self.status(base, "GET", "/readyz"), 200)

    @unittest.skipUnless(CADDY, "Caddy is not installed")
    def test_cloudflare_supplies_the_visitor_address(self):
        for visitor in ("203.0.113.7", "2001:db8::7"):
            headers = {"CF-Connecting-IP": visitor, "X-Forwarded-For": "198.51.100.66"}
            self.assertEqual(self.forwarded(headers, True), dict.fromkeys(ROUTES, visitor))

    @unittest.skipUnless(CADDY, "Caddy is not installed")
    def test_a_direct_client_cannot_choose_its_address(self):
        headers = {"CF-Connecting-IP": "203.0.113.7", "X-Forwarded-For": "198.51.100.66"}
        self.assertEqual(self.forwarded(headers, False), dict.fromkeys(ROUTES, "127.0.0.1"))

    @unittest.skipUnless(CADDY, "Caddy is not installed")
    def test_a_missing_header_keeps_the_peer_address(self):
        self.assertEqual(self.forwarded({}, True), dict.fromkeys(ROUTES, "127.0.0.1"))


if __name__ == "__main__":
    unittest.main()

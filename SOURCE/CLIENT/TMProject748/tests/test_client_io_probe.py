from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory
from threading import Thread


RESPONSES = {
    "/status": b"0 17",
    "/api/v1/channel-status": b"-101 17 100 100" + b" -1 0 0" * 8,
    "/invalid": b"-101 0 ?",
    "/limit": b"5" * 1023,
    "/oversized": b"5" * 1024,
    "/embedded-null": b"0\x0017",
}


class StatusHandler(BaseHTTPRequestHandler):
    def do_GET(self):
        body = RESPONSES.get(self.path)
        if body is None:
            self.send_error(404)
            return
        self.send_response(200)
        self.send_header("Content-Type", "text/plain")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, format, *args):
        pass


def main():
    probe = Path(sys.argv[1]).resolve(strict=True)
    with ThreadingHTTPServer(("127.0.0.1", 0), StatusHandler) as server:
        worker = Thread(target=server.serve_forever)
        worker.start()
        base = f"http://127.0.0.1:{server.server_port}"
        try:
            cases = (
                ("--http", "/status", "0 17"),
                ("--http", "/limit", RESPONSES["/limit"].decode("ascii")),
                ("--http", "/oversized", "-"),
                ("--http", "/embedded-null", "-"),
                ("--async-check", "/SrvCont.htm", RESPONSES["/api/v1/channel-status"].decode("ascii")),
                ("--async-check", "/status", "-"),
                ("--async-check", "/invalid", "-"),
            )
            for mode, path, expected in cases:
                subprocess.run([probe, mode, base + path, expected], check=True, timeout=20)
        finally:
            server.shutdown()
            worker.join()
    with TemporaryDirectory(prefix="io-probe-", dir=probe.parent) as scratch:
        subprocess.run([probe, "--missing-cache", Path(scratch) / "asset.bin"], check=True, timeout=20)
    print(f"Client I/O probe passed {len(cases) + 1} cases.")


if __name__ == "__main__":
    main()

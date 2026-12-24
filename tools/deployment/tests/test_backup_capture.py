"""Exercise publication without starting PostgreSQL or a backup service."""

from datetime import datetime, timezone
import io
import json
import os
from pathlib import Path
import signal
import subprocess
import sys
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import MagicMock, patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "vps"))
import backup_recovery as backup


class CaptureTests(unittest.TestCase):
    def test_publication(self):
        for case in ("existing", "producer", "late_archive", "late_manifest", "success"):
            with self.subTest(case=case), tempfile.TemporaryDirectory() as base:
                root = Path(base)
                args = SimpleNamespace(directory=root, database="fixture", status_directory=root)
                archive = root / "wydgo-20260102T030405Z.dump"
                manifest = archive.with_suffix(".manifest.json")
                receipt = root / "status.json"
                receipt.write_bytes(b"prior receipt")
                if case == "existing":
                    archive.write_bytes(b"prior archive")
                exporter = MagicMock()
                exporter.__enter__.return_value = exporter
                exporter.stdin = io.BytesIO()
                exporter.stdout = io.BytesIO(b"1-2-3\n")
                exporter.wait.return_value = 0

                def produce(cmd, **kwargs):
                    if "--list" in cmd:
                        if case == "late_archive":
                            archive.write_bytes(b"prior archive")
                        if case == "late_manifest":
                            manifest.write_bytes(b"prior manifest")
                        return
                    kwargs["stdout"].write(b"dump")
                    if case == "producer":
                        raise subprocess.CalledProcessError(1, cmd)

                with (patch.object(backup, "utc_now", return_value=datetime(2026, 1, 2, 3, 4, 5, tzinfo=timezone.utc)),
                      patch.object(backup, "psql", return_value=[]),
                      patch.object(backup, "pg_command", return_value=[]),
                      patch.object(backup, "database_manifest", return_value={"fixture": 1}),
                      patch.object(subprocess, "Popen", return_value=exporter),
                      patch.object(subprocess, "run", side_effect=produce)):
                    if case == "success":
                        backup.capture(args)
                        self.assertEqual(archive.read_bytes(), b"dump")
                        info = json.loads(receipt.read_text())
                        self.assertEqual(info["sha256"], backup.file_digest(archive))
                        self.assertEqual(info["manifestSha256"], backup.file_digest(manifest))
                    else:
                        with self.assertRaises((ValueError, FileExistsError, subprocess.CalledProcessError)):
                            backup.capture(args)
                        self.assertEqual(receipt.read_bytes(), b"prior receipt")
                        if case in ("existing", "late_archive"):
                            self.assertEqual(archive.read_bytes(), b"prior archive")
                        else:
                            self.assertFalse(archive.exists())
                        if case == "late_manifest":
                            self.assertEqual(manifest.read_bytes(), b"prior manifest")
                        else:
                            self.assertFalse(manifest.exists())
                    self.assertFalse(list(root.glob(".wydgo-*")))

    def test_capture_keeps_the_disk_reserve(self):
        with tempfile.TemporaryDirectory() as base:
            root = Path(base)
            args = SimpleNamespace(directory=root, database="fixture", status_directory=root)
            (root / "wydgo-20260101T030405Z.dump").write_bytes(b"0" * 1024)
            started = AssertionError("the capture started")
            for free, expected in ((3072 << 20, ValueError), ((3072 << 20) + 2048, AssertionError)):
                with (patch.dict("os.environ", {"WYD_WAL_RESERVE_MB": ""}),
                      patch.object(backup.shutil, "disk_usage", return_value=SimpleNamespace(free=free)),
                      patch.object(backup, "psql", side_effect=started), self.assertRaises(expected)):
                    backup.capture(args)

    def test_terminated_capture_cleans_unpublished_files(self):
        previous = signal.signal(signal.SIGTERM, signal.SIG_IGN)
        self.addCleanup(signal.signal, signal.SIGTERM, previous)
        link = os.link
        for phase in ("dump", "manifest", "archive"):
            with self.subTest(phase=phase), tempfile.TemporaryDirectory() as base:
                root = Path(base)
                archive = root / "wydgo-20260102T030405Z.dump"
                manifest = archive.with_suffix(".manifest.json")
                receipt = root / "status.json"
                receipt.write_bytes(b"prior receipt")
                exporter = MagicMock()
                exporter.__enter__.return_value = exporter
                exporter.stdin = io.BytesIO()
                exporter.stdout = io.BytesIO(b"1-2-3\n")
                exporter.wait.return_value = 0

                def produce(cmd, **kwargs):
                    if "--snapshot" in cmd:
                        kwargs["stdout"].write(b"dump")
                        if phase == "dump":
                            signal.raise_signal(signal.SIGTERM)

                def publish(source, destination):
                    link(source, destination)
                    if (phase == "manifest" and destination == manifest
                            or phase == "archive" and destination == archive):
                        signal.raise_signal(signal.SIGTERM)

                argv = ["backup_recovery.py", "capture", "fixture", base, base]
                with (patch.object(sys, "argv", argv), patch.object(os, "umask"),
                      patch.object(backup, "utc_now", return_value=datetime(2026, 1, 2, 3, 4, 5, tzinfo=timezone.utc)),
                      patch.object(backup, "database_manifest", return_value={"fixture": 1}),
                      patch.object(os, "link", side_effect=publish),
                      patch.object(subprocess, "Popen", return_value=exporter),
                      patch.object(subprocess, "run", side_effect=produce),
                      self.assertRaises(SystemExit) as stopped):
                    backup.main()
                self.assertEqual(stopped.exception.code, 128 + signal.SIGTERM)
                self.assertEqual(receipt.read_bytes(), b"prior receipt")
                self.assertFalse(list(root.glob(".wydgo-*")))
                if phase == "archive":
                    self.assertEqual(archive.read_bytes(), b"dump")
                    self.assertEqual(json.loads(manifest.read_bytes())["archiveSha256"], backup.file_digest(archive))
                else:
                    self.assertFalse(archive.exists())
                    self.assertFalse(manifest.exists())


if __name__ == "__main__":
    unittest.main()

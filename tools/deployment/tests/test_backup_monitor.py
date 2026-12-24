"""Check the backup monitor with local receipt fixtures."""

from contextlib import redirect_stdout
from datetime import datetime, timedelta, timezone
import io
import json
from pathlib import Path
import sys
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "vps"))
import check_backup as monitor


class BackupMonitorTests(unittest.TestCase):
    def test_latest_capture_requires_matching_independent_receipt(self):
        now = datetime.now(timezone.utc)
        point = now - timedelta(minutes=30)
        capture = dict(at=point.isoformat(), archive=point.strftime("wydgo-%Y%m%dT%H%M%SZ.dump"),
                       bytes=100, sha256="a" * 64, manifestSha256="b" * 64)
        restore = dict(capture, at=now.isoformat(), verifiedTables=7, restoredAccounts=2,
                       seconds=3, replicaSha256="c" * 64)
        independent = dict(capture, at=now.isoformat(), replicaSha256=restore["replicaSha256"])
        remote = {
            "cat /var/lib/wyd-go-backup/status.json": capture,
            "cat /var/lib/wyd-go-backup/drive.json": None,
        }

        def read_host(host, identity, command):
            if command.endswith("wyd-base-backup.service"):
                return base_service
            if command.startswith("systemctl "):
                return "active\nsuccess"
            receipt = remote[command]
            if receipt is None:
                raise FileNotFoundError("missing receipt of Google Drive")
            return json.dumps(receipt)

        with tempfile.TemporaryDirectory() as folder, patch.object(monitor, "read_host", side_effect=read_host):
            path = Path(folder) / "restore.json"
            path.write_text(json.dumps(restore), encoding="utf-8")
            args = SimpleNamespace(host="fixture", identity="fixture", restore=path, backup_hours=3, restore_hours=24,
                                   wal_minutes=None, base_hours=None)
            with self.assertRaisesRegex(FileNotFoundError, "missing receipt"):
                monitor.check(args)
            argv = ["check_backup.py", "--host", args.host, "--identity", args.identity, "--restore", str(path),
                    "--backup-hours", str(args.backup_hours), "--restore-hours", str(args.restore_hours)]
            with patch.object(sys, "argv", argv), redirect_stdout(io.StringIO()) as output:
                self.assertEqual(monitor.main(), 2)
                self.assertIn("CRITICAL", output.getvalue())
            remote["cat /var/lib/wyd-go-backup/drive.json"] = dict(independent, sha256="d" * 64)
            with self.assertRaisesRegex(ValueError, "latest backup"):
                monitor.check(args)
            remote["cat /var/lib/wyd-go-backup/drive.json"] = dict(independent, replicaSha256="d" * 64)
            with self.assertRaisesRegex(ValueError, "different copy"):
                monitor.check(args)
            remote["cat /var/lib/wyd-go-backup/drive.json"] = independent
            with patch.object(sys, "argv", argv), redirect_stdout(io.StringIO()) as output:
                self.assertEqual(monitor.main(), 0)
                self.assertIn(capture["archive"], output.getvalue())
            state = dict(at=now.isoformat(), through="000000010000000000000009",
                         base=dict(at=point.isoformat()))
            stale = (now - timedelta(minutes=20)).isoformat()
            for change, message in ((dict(at=stale), "WAL archive outside"), ("failed", "base backup service failed"),
                                    (dict(base=dict(state["base"], at=(now - timedelta(hours=31)).isoformat())), "base backup outside"),
                                    ({}, None)):
                base_service = "failed" if change == "failed" else "success"
                remote["cat /var/lib/wyd-go-backup/pitr-status.json"] = dict(state, **({} if change == "failed" else change))
                with (patch.object(sys, "argv", [*argv, "--wal-minutes", "15", "--base-hours", "30"]),
                      redirect_stdout(io.StringIO()) as output):
                    self.assertEqual(monitor.main(), 2 if message else 0)
                self.assertIn(message or "WAL through 000000010000000000000009", output.getvalue())
            older_point = point - timedelta(hours=4)
            older = dict(restore, archive=older_point.strftime("wydgo-%Y%m%dT%H%M%SZ.dump"), replicaSha256="e" * 64)
            path.write_text(json.dumps(older), encoding="utf-8")
            self.assertIn(older["archive"], monitor.check(args))

    def test_small_clock_difference_is_not_a_failure(self):
        now = datetime.now(timezone.utc)
        receipt = dict(sha256="a" * 64, manifestSha256="b" * 64)
        for ahead, accepted in ((1, True), (100, True), (300, False)):
            at = (now + timedelta(seconds=ahead)).replace(microsecond=0)
            receipt.update(at=at.isoformat(), archive=at.strftime("wydgo-%Y%m%dT%H%M%SZ.dump"))
            if accepted:
                monitor.validate_receipt(receipt, 3, now)
            else:
                with self.assertRaisesRegex(ValueError, "allowed age"):
                    monitor.validate_receipt(receipt, 3, now)


if __name__ == "__main__":
    unittest.main()

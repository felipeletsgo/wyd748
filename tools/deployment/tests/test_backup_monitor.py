"""Check independent backup monitoring with local receipt fixtures."""

from contextlib import redirect_stdout
from datetime import datetime, timedelta, timezone
import io
import json
import os
from pathlib import Path
import sys
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "vps"))
import check_backup as monitor
import backup_offsite as offsite


class BackupMonitorTests(unittest.TestCase):
    def test_latest_capture_requires_matching_independent_receipt(self):
        now = datetime.now(timezone.utc)
        point = now - timedelta(minutes=30)
        capture = dict(at=point.isoformat(), archive=point.strftime("wydgo-%Y%m%dT%H%M%SZ.dump"),
                       bytes=100, sha256="a" * 64, manifestSha256="b" * 64)
        restore = dict(capture, at=now.isoformat(), verifiedTables=7, restoredAccounts=2,
                       seconds=3, replicaSha256="c" * 64)
        independent = dict(capture, at=now.isoformat(), replicaSha256=restore["replicaSha256"],
                           retainUntil=(now + timedelta(days=2)).isoformat())
        remote = {
            "cat /var/lib/wyd-go-backup/status.json": capture,
            "cat /var/lib/wyd-go-backup/offsite-status.json": None,
        }

        def read_host(host, identity, command):
            if command.startswith("systemctl "):
                return "active\nsuccess"
            receipt = remote[command]
            if receipt is None:
                raise FileNotFoundError("missing independent replication receipt")
            return json.dumps(receipt)

        with tempfile.TemporaryDirectory() as folder, patch.object(monitor, "read_host", side_effect=read_host):
            path = Path(folder) / "restore.json"
            path.write_text(json.dumps(restore), encoding="utf-8")
            args = SimpleNamespace(host="fixture", identity="fixture", restore=path, backup_hours=3, restore_hours=24,
                                   wal_minutes=None, base_hours=None)
            with self.assertRaisesRegex(FileNotFoundError, "missing independent"):
                monitor.check(args)
            argv = ["check_backup.py", "--host", args.host, "--identity", args.identity, "--restore", str(path),
                    "--backup-hours", str(args.backup_hours), "--restore-hours", str(args.restore_hours)]
            with patch.object(sys, "argv", argv), redirect_stdout(io.StringIO()) as output:
                self.assertEqual(monitor.main(), 2)
                self.assertIn("CRITICAL", output.getvalue())
            remote["cat /var/lib/wyd-go-backup/offsite-status.json"] = dict(independent, sha256="d" * 64)
            with self.assertRaisesRegex(ValueError, "latest backup"):
                monitor.check(args)
            remote["cat /var/lib/wyd-go-backup/offsite-status.json"] = dict(
                independent, retainUntil=(now - timedelta(minutes=1)).isoformat())
            with self.assertRaisesRegex(ValueError, "retention"):
                monitor.check(args)
            remote["cat /var/lib/wyd-go-backup/offsite-status.json"] = dict(independent, replicaSha256="d" * 64)
            with self.assertRaisesRegex(ValueError, "independent version"):
                monitor.check(args)
            remote["cat /var/lib/wyd-go-backup/offsite-status.json"] = independent
            with patch.object(sys, "argv", argv), redirect_stdout(io.StringIO()) as output:
                self.assertEqual(monitor.main(), 0)
                self.assertIn(capture["archive"], output.getvalue())
            state = dict(at=now.isoformat(), through="000000010000000000000009",
                         base=dict(at=point.isoformat(), retainUntil=independent["retainUntil"]))
            stale = (now - timedelta(minutes=20)).isoformat()
            for change, message in ((dict(at=stale), "WAL archive outside"),
                                    (dict(base=dict(state["base"], at=(now - timedelta(hours=31)).isoformat())), "base backup outside"),
                                    (dict(base=dict(state["base"], retainUntil=stale)), "retention"), ({}, None)):
                remote["cat /var/lib/wyd-go-backup/pitr-status.json"] = dict(state, **change)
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

    def test_scheduled_replication_publishes_only_monitor_fields(self):
        name = "wydgo-20260102T030405Z.dump"
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            status, backups = root / "status", root / "backups"
            status.mkdir()
            backups.mkdir()
            archive = backups / name
            archive.write_bytes(b"synthetic archive")
            manifest = archive.with_suffix(".manifest.json")
            manifest.write_text(json.dumps(dict(version=1, archive=name, archiveSha256=offsite.file_digest(archive))),
                                encoding="utf-8")
            capture = dict(archive=name, sha256=offsite.file_digest(archive), manifestSha256=offsite.file_digest(manifest))
            (status / "status.json").write_text(json.dumps(capture), encoding="utf-8")
            receipt = dict(capture, at="2026-01-02T03:05:00Z", retainUntil="2026-01-04T03:05:00Z",
                           bucket="private-bucket", key="private-key", versionId="private-version", encryptedSha256="a" * 64)
            paths = {"/var/lib/wyd-go-backup": status, "/var/backups/wyd-go": backups, "fixture.age": root / "fixture.age"}
            env = dict(WYD_BACKUP_BUCKET=receipt["bucket"], WYD_BACKUP_BUCKET_OWNER="123456789012",
                       WYD_BACKUP_AGE_RECIPIENTS="fixture.age", WYD_BACKUP_RETENTION_DAYS="2")
            with (patch.dict(os.environ, env), patch.object(offsite, "Path", side_effect=paths.__getitem__),
                  patch.object(offsite, "replicate", return_value=receipt) as replicate):
                offsite.scheduled()
            replicate.assert_called_once()
            self.assertEqual(replicate.call_args.args[0].receipt, status / "offsite.json")
            expected = dict(capture, at=receipt["at"], retainUntil=receipt["retainUntil"],
                            replicaSha256=offsite.replica_identity(receipt))
            self.assertEqual(json.loads((status / "offsite-status.json").read_bytes()), expected)


if __name__ == "__main__":
    unittest.main()

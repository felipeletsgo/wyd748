"""Check the approved backup identity before running PostgreSQL tools."""

import json
from pathlib import Path
import sys
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "vps"))
import backup_recovery as backup


class RestoreApprovalTests(unittest.TestCase):
    def test_restore_requires_the_approved_pair(self):
        cases = {
            "native": None,
            "replica": None,
            "other name": "Backup name or manifest differs",
            "other archive": "Backup archive digest differs",
            "other pair": "Backup name or manifest differs",
            "other receipt": "Incomplete independent backup identity",
        }
        for case, rejection in cases.items():
            with self.subTest(case=case), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                archive = root / "wydgo-20260102T030405Z.dump"
                manifest = archive.with_suffix(".manifest.json")
                args = SimpleNamespace(database="wyd_restore_validation", archive=archive,
                                       approved_receipt=root / "backup-receipt.json", evidence=root / "restore.json")
                archive.write_bytes(b"approved archive")
                tables = {"public.accounts": {"rows": 0}}
                source = {"version": 1, "archive": archive.name, "archiveSha256": backup.file_digest(archive),
                          "tables": tables}
                manifest.write_text(json.dumps(source), encoding="utf-8")
                receipt = {"archive": archive.name, "sha256": source["archiveSha256"],
                           "manifestSha256": backup.file_digest(manifest)}
                if case == "replica":
                    receipt.update(bucket="fixture", key="fixture-key", versionId="fixture-version")
                elif case == "other name":
                    receipt["archive"] = "wydgo-20260102T040506Z.dump"
                elif case == "other receipt":
                    receipt.update(bucket="fixture")
                args.approved_receipt.write_text(json.dumps(receipt), encoding="utf-8")
                if case in ("other archive", "other pair"):
                    archive.write_bytes(b"another archive")
                if case == "other pair":
                    source["archiveSha256"] = backup.file_digest(archive)
                    manifest.write_text(json.dumps(source), encoding="utf-8")
                with (patch.object(backup, "pg_command", return_value=["pg_restore"]),
                      patch.object(backup.subprocess, "run") as restore,
                      patch.object(backup, "database_manifest", return_value=tables) as inspect):
                    if rejection is None:
                        backup.restore(args)
                        evidence = json.loads(args.evidence.read_bytes())
                        for field in ("archive", "sha256", "manifestSha256"):
                            self.assertEqual(evidence[field], receipt[field])
                        self.assertEqual(evidence["verifiedTables"], 1)
                        expected_replica = backup.replica_identity(receipt) if case == "replica" else None
                        self.assertEqual(evidence.get("replicaSha256"), expected_replica)
                        restore.assert_called_once()
                        inspect.assert_called_once_with(args, args.database)
                    else:
                        with self.assertRaisesRegex(ValueError, rejection):
                            backup.restore(args)
                        restore.assert_not_called()
                        inspect.assert_not_called()
                        self.assertFalse(args.evidence.exists())


if __name__ == "__main__":
    unittest.main()

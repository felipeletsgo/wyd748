"""Verify that an interrupted local rotation can finish without touching other backups."""

from pathlib import Path
import sys
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "vps"))
import backup_rotation as rotation


class BackupRotationRetryTests(unittest.TestCase):
    def test_interrupted_removal_retains_a_retry_marker(self):
        for suffix in (".manifest.json", ".offsite.json"):
            with self.subTest(suffix=suffix), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                archive = root / "wydgo-20260101T010101Z.dump"
                manifest = archive.with_suffix(".manifest.json")
                offsite = archive.with_suffix(".offsite.json")
                retained = root / "wydgo-20260102T010101Z.dump"
                unrelated = root / "other.dump.pruning"
                for path in (archive, manifest, offsite, retained, unrelated):
                    path.write_bytes(b"fixture")
                pending = archive.with_suffix(".dump.pruning")
                stopped = archive.with_suffix(suffix)
                unlink = Path.unlink

                def interrupt(path, *args, **kwargs):
                    if path == stopped:
                        raise PermissionError("interrupted cleanup")
                    return unlink(path, *args, **kwargs)

                with patch.object(Path, "unlink", interrupt), self.assertRaisesRegex(PermissionError, "interrupted"):
                    rotation.remove_point(archive)
                self.assertEqual(pending.read_bytes(), b"fixture")
                self.assertFalse(archive.exists())
                self.assertEqual(retained.read_bytes(), b"fixture")

                args = SimpleNamespace(directory=root, apply=False)
                with patch.object(rotation, "rotation_plan", return_value=[]):
                    rotation.rotate(args)
                    self.assertTrue(pending.exists())
                    args.apply = True
                    rotation.rotate(args)
                self.assertTrue(all(not path.exists() for path in (pending, manifest, offsite)))
                self.assertEqual(retained.read_bytes(), b"fixture")
                self.assertEqual(unrelated.read_bytes(), b"fixture")

    def test_resume_preserves_pending_files_when_preflight_or_protection_blocks_removal(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            archive = root / "wydgo-20260101T010101Z.dump"
            pending = archive.with_suffix(".dump.pruning")
            pending.write_bytes(b"prior dump")
            args = SimpleNamespace(directory=root, apply=True)
            with (patch.object(rotation, "rotation_plan", side_effect=ValueError("rehearsal failed")),
                  self.assertRaisesRegex(ValueError, "rehearsal failed")):
                rotation.rotate(args)
            self.assertEqual(pending.read_bytes(), b"prior dump")

            marker = archive.with_suffix(".keep")
            marker.touch()
            with patch.object(rotation, "rotation_plan", return_value=[]):
                rotation.rotate(args)
                self.assertEqual(pending.read_bytes(), b"prior dump")
                marker.unlink()
                archive.write_bytes(b"current dump")
                with self.assertRaisesRegex(ValueError, "Cannot resume"):
                    rotation.rotate(args)
            self.assertEqual(pending.read_bytes(), b"prior dump")
            self.assertEqual(archive.read_bytes(), b"current dump")


if __name__ == "__main__":
    unittest.main()

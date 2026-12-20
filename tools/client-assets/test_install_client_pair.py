"""Fault injection against disposable pairs only."""
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest import mock

import install_client_pair as pair


class PairTests(unittest.TestCase):
    def setUp(self):
        directory = Path(__file__).resolve().parents[2] / "build/temporary/client-build"
        directory.mkdir(parents=True, exist_ok=True)
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory(dir=directory)))
        self.inst = pair.Installation(self.root)
        self.runtime = self.inst.runtime
        self.runtime.mkdir(parents=True)
        self.inst.receipt.parent.mkdir(parents=True)
        self.enterContext(mock.patch.object(pair.subprocess, "check_output", return_value="a" * 40))
        for name in ("config.txt", "lang.txt", "clientsettings.txt", *sum(pair.PAIRS.values(), ())):
            (self.runtime / name).write_bytes(name.encode())
        self.inst.receipt.write_bytes(b"old receipt")
        self.before = self.snapshot()

    def snapshot(self):
        return {p.name: p.read_bytes() for p in [*self.runtime.iterdir(), self.inst.receipt] if p.is_file()}

    def build(self, kind):
        self.kind = kind
        self.sources = {name: self.root / name for name in pair.PAIRS[kind]}
        for name, source in self.sources.items():
            source.write_bytes(b"verified " + name.encode())
        self.expected = {name: pair.digest(path) for name, path in self.sources.items()}

    def install(self):
        self.inst.install(self.kind, self.sources, self.expected)

    def test_each_switch_and_verification_failure(self):
        replace = os.replace
        for kind in pair.PAIRS:
            self.build(kind)
            for name in [*self.sources] + ([pair.RECEIPT] if kind == "launcher" else []):
                for corrupt in (True, False):
                    with self.subTest(kind=kind, name=name, corrupt=corrupt):
                        seen = []
                        def fault(src, dst):
                            if dst != self.inst.target(name) or seen:
                                return replace(src, dst)
                            seen.append(dst)
                            if not corrupt:
                                raise OSError("locked")
                            replace(src, dst)
                            dst.write_bytes(b"damaged")
                        with mock.patch.object(pair.os, "replace", side_effect=fault):
                            with self.assertRaises((ValueError, OSError)):
                                self.install()
                        self.assertTrue(seen)
                        self.assertEqual(self.before, self.snapshot())
                        self.assertFalse(self.inst.journal.exists())

    def test_interrupted_switch_then_other_pair(self):
        self.build("launcher")
        dll, exe = self.sources
        (self.runtime / dll).unlink()
        replace = os.replace
        def interrupt(src, dst):
            if dst == self.runtime / exe:
                raise OSError("interrupted")
            replace(src, dst)
        with mock.patch.object(pair.os, "replace", side_effect=interrupt):
            with mock.patch.object(self.inst, "recover", side_effect=[None, SystemExit()]):
                with self.assertRaises(SystemExit):
                    self.install()
        self.assertTrue(self.inst.journal.exists())
        self.assertTrue((self.runtime / dll).exists())
        self.build("game")
        self.install()
        self.assertFalse((self.runtime / dll).exists())
        self.assertEqual((self.runtime / exe).read_bytes(), self.before[exe])
        self.assertEqual(self.inst.receipt.read_bytes(), self.before[pair.RECEIPT])
        for name, value in self.expected.items():
            self.assertEqual(pair.digest(self.runtime / name), value)

    def test_directory_and_stale_candidates(self):
        for kind in pair.PAIRS:
            for name in pair.PAIRS[kind]:
                self.build(kind)
                path = self.runtime / name
                path.unlink()
                path.mkdir()
                with self.assertRaises(ValueError):
                    self.install()
                self.assertEqual(list(path.iterdir()), [])
                path.rmdir()
                path.write_bytes(self.before[name])
                self.sources[name].write_bytes(b"changed after validation")
                with self.assertRaises(ValueError):
                    self.install()
                self.assertEqual(self.before, self.snapshot())

    def test_receipt_and_noop(self):
        self.build("launcher")
        self.install()
        record = json.loads(self.inst.receipt.read_bytes())
        for entry in record["files"]:
            path = Path(entry["path"])
            self.assertEqual(pair.digest(path), self.expected[path.name])
            self.assertEqual(entry["sha256"], self.expected[path.name])
            self.assertEqual((Path(record["rollback_directory"]) / path.name).read_bytes(), self.before[path.name])
        after = self.snapshot()
        with mock.patch.object(pair.os, "replace", side_effect=AssertionError("unexpected write")):
            self.install()
        self.assertEqual(self.snapshot(), after)
        for name in ("config.txt", "lang.txt", "clientsettings.txt", "WYD.exe"):
            self.assertEqual(after[name], self.before[name])
        self.inst.receipt.unlink()
        self.install()
        record = json.loads(self.inst.receipt.read_bytes())
        self.assertIsNone(record["rollback_directory"])
        self.assertIn("verified_at", record)
        self.assertNotIn("installed_at", record)

    def test_windows_open_handle_blocks_late_replace(self):
        for kind, name in (("game", "WYD.exe"), ("launcher", pair.RECEIPT)):
            self.build(kind)
            with self.inst.target(name).open("rb"), self.assertRaises(PermissionError):
                self.install()
            self.assertEqual(self.snapshot(), self.before)
            self.assertFalse(self.inst.journal.exists())

    def test_failure_during_staging(self):
        self.build("game")
        write = pair.write
        def lose_source(path, data):
            if path.name.endswith(".partial") and data == self.sources["WYD.exe"]:
                data.unlink()
            write(path, data)
        with mock.patch.object(pair, "write", side_effect=lose_source), self.assertRaises(FileNotFoundError):
            self.install()
        self.assertEqual(self.snapshot(), self.before)
        self.assertFalse(self.inst.journal.exists())

    def test_recovery_error_retains_backups(self):
        self.build("launcher")
        replace = os.replace
        def cannot_restore(src, dst):
            if dst == self.inst.receipt or (dst == self.runtime / "WYDLauncher.exe" and
                                             Path(src).read_bytes() == self.before[dst.name]):
                raise OSError("late failure")
            replace(src, dst)
        with mock.patch.object(pair.os, "replace", side_effect=cannot_restore):
            with self.assertRaisesRegex(OSError, "Recovery incomplete"):
                self.install()
        self.assertTrue(self.inst.journal.is_file())
        with pair.exclusive(self.inst.state / "install.lock"):
            self.inst.recover()
        self.assertEqual(self.snapshot(), self.before)
        self.assertFalse(self.inst.journal.exists())

    def test_base_only_and_lock(self):
        self.build("launcher")
        (self.runtime / "WYDLauncherLanguage.dll").unlink()
        with pair.exclusive(self.inst.state / "install.lock"):
            with self.assertRaises(OSError):
                self.install()
        self.install()
        self.assertIsNone(json.loads(self.inst.receipt.read_bytes())["rollback_directory"])


if __name__ == "__main__":
    unittest.main()

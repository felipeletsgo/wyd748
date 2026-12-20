"""Exercise native staging and both feed consumers without live publication."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest
import zipfile

VPS = Path(__file__).resolve().parent / "vps"


def sha(data):
    return hashlib.sha256(data).hexdigest()


class ReleaseInventory(unittest.TestCase):
    def setUp(self):
        self.stage = Path(self.enterContext(tempfile.TemporaryDirectory()))
        self.config = self.stage / "config"
        self.config.mkdir()
        self.verifier = self.config / "verify-release.py"
        shutil.copyfile(VPS / self.verifier.name, self.verifier)
        self.server = self.config / "server.txt"
        self.server.write_bytes(b"approved")
        self.archive = self.stage / "release.tar.gz"
        self.archive.write_bytes(b"payload")
        self.manifest = self.stage / "release-manifest.json"
        (self.stage / "release.sha256").write_bytes((sha(b"payload") + "  release.tar.gz\n").encode())

    def build(self, mode):
        def entry(path):
            data = path.read_bytes()
            return dict(path=path.relative_to(self.stage).as_posix(), size=len(data), sha256=sha(data))
        test_binary = self.stage / "playerportal.test"
        if mode == "full":
            test_binary.write_bytes(b"db tests")
        else:
            test_binary.unlink(missing_ok=True)
        record = dict(version=3, mode="committed-source", gameOnly=mode == "game-only",
                      databaseTest=entry(test_binary) if mode == "full" else None,
                      configuration=[entry(self.verifier), entry(self.server)], archive=entry(self.archive))
        self.manifest.write_bytes(json.dumps(record).encode())
        self.approval = sha(self.manifest.read_bytes())

    def check(self, mode, failure=None):
        result = subprocess.run([sys.executable, "-I", "-B", self.verifier, self.stage, mode],
                                env=dict(os.environ, WYD_RELEASE_MANIFEST_SHA256=self.approval),
                                text=True, capture_output=True, timeout=10)
        self.assertEqual(result.returncode, int(failure is not None), result.stderr)
        if failure:
            self.assertIn(failure, result.stderr)

    def test_native_profiles(self):
        for mode in ("full", "game-only"):
            self.build(mode)
            self.check(mode)
            self.check("full" if mode == "game-only" else "game-only", "mode")
            self.server.write_bytes(b"obsolete")
            self.check(mode, "server.txt")
            self.server.unlink()
            self.check(mode, "Missing configuration")
            self.server.write_bytes(b"approved")
            extra = self.config / "extra"
            extra.touch()
            self.check(mode, "Unexpected configuration")
            extra.unlink()
            self.manifest.write_bytes(self.manifest.read_bytes() + b" ")
            self.check(mode, "approved")

    def test_archive_and_entrypoints(self):
        self.build("full")
        self.archive.write_bytes(b"changed")
        self.check("full", "release.tar.gz")
        for name, boundary in (("first-install.sh", "apt-get update"), ("update-release.sh", "exec 8>>")):
            script = (VPS / name).read_text()
            self.assertLess(script.index('python3 -I -B "$stage/config/verify-release.py"'), script.index(boundary))

    def test_full_release_verifies_database_test_executable(self):
        self.build("full")
        self.check("full")
        test_binary = self.stage / "playerportal.test"
        test_binary.write_bytes(b"replaced")
        self.check("full", "playerportal.test")
        test_binary.unlink()
        self.check("full", "playerportal.test")
        record = json.loads(self.manifest.read_bytes())
        del record["databaseTest"]
        self.manifest.write_bytes(json.dumps(record).encode())
        self.approval = sha(self.manifest.read_bytes())
        self.check("full", "playerportal.test")

    def test_database_rehearsal_requires_full_manifest(self):
        script = (VPS / "test-database.sh").read_text()
        verify = script.index('python3 -I -B "$stage/config/verify-release.py" "$stage" full')
        for operation in ('chmod 700', 'install -d', 'source /etc/', 'createdb'):
            self.assertLess(verify, script.index(operation))
        self.build("game-only")
        self.check("game-only")
        (self.stage / "playerportal.test").write_bytes(b"db tests")
        self.check("game-only", "playerportal.test")


class FeedInventory(unittest.TestCase):
    def test_both_consumers(self):
        self.assertIn('publish-patch.py" --verify-feed', (VPS / "compose/prepare-state.sh").read_text())
        base = "[WYD]\n48200 notice.txt\n"
        row = "48201 patch-48201.zip\n"
        cases = [
            ("header", "[WYD]\n", False),
            ("duplicate", base + row + row, False),
            ("name", base + "48202 patch-48201.zip\n", False),
            ("notice", base + "NOTIC wrong metadata\n", False),
            ("order", base + "48202 patch-48202.zip\n" + row, False),
            ("missing", base + row, False),
            ("broken", base + row, False),
            ("extra", base, False),
            ("reset", base, True),
            ("valid", base + "NOTIC 640 480 https://example.invalid/notice\n" + row, True),
        ]
        for case, content, valid in cases:
            with self.subTest(case=case), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                feed = root / "update.htm"
                feed.write_bytes(content.encode())
                upload = root / "incoming" / "patch-48203.zip"
                upload.parent.mkdir()
                with zipfile.ZipFile(upload, "w") as archive:
                    archive.writestr("data/info.txt", b"test")
                for name in ("patch-48201.zip", "patch-48202.zip"):
                    if name in content and case != "missing":
                        shutil.copyfile(upload, root / name)
                if case == "broken":
                    (root / "patch-48201.zip").write_bytes(b"invalid")
                if case == "extra":
                    shutil.copyfile(upload, root / "patch-48204.zip")
                for args in (["--verify-feed", root], [root, upload, sha(upload.read_bytes())]):
                    result = subprocess.run([sys.executable, "-B", VPS / "publish-patch.py", *args],
                                            capture_output=True, text=True, timeout=10)
                    self.assertEqual(result.returncode, 0 if valid else 1, result.stderr)
                    self.assertNotIn("Traceback", result.stderr)
                self.assertEqual((root / upload.name).exists(), valid)
                if not valid:
                    self.assertEqual(feed.read_bytes(), content.encode())

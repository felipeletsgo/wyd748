import concurrent.futures
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest
import zipfile


PWSH = shutil.which("pwsh")
GIT = shutil.which("git")
SCRIPT = Path(__file__).resolve().parent / "Build-ClientPatch.ps1"


@unittest.skipUnless(PWSH and GIT, "PowerShell 7 and Git are required")
class BuildClientPatchTest(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory())) / "fixture with spaces"
        self.root.mkdir()
        scripts = self.root / "tools" / "deployment"
        scripts.mkdir(parents=True)
        self.script = scripts / SCRIPT.name
        shutil.copyfile(SCRIPT, self.script)
        self.client = self.root / "SOURCE/CLIENT" / "client748"
        self.client.mkdir(parents=True)
        self.git("init", "--quiet")
        self.git("config", "user.name", "Patch test")
        self.git("config", "user.email", "patch-test@example.invalid")
        self.git("config", "core.autocrlf", "false")
        (self.root / ".gitattributes").write_text("*.txt text eol=crlf\n", encoding="ascii")
        (self.client / "ItemListWide.csv").write_bytes(b"base\n")
        self.git("add", ".")
        self.git("commit", "--quiet", "-m", "Test base")
        self.base = self.git("rev-parse", "HEAD").strip()
        (self.client / "A note.txt").write_bytes(b"line 1\nline 2\n")
        (self.client / "Z.bin").write_bytes(bytes(range(256)))
        self.git("add", "SOURCE/CLIENT")
        self.git("commit", "--quiet", "-m", "Test patch")
        self.output = self.root / "build" / "patch"
        self.final = self.output / "patch-48114.zip"

    def git(self, *args):
        return subprocess.run([GIT, "-C", str(self.root), *args], text=True, check=True,
                              stdout=subprocess.PIPE, stderr=subprocess.PIPE).stdout

    def build(self):
        return subprocess.run([PWSH, "-NoProfile", "-File", str(self.script), "-From", self.base,
                               "-To", "HEAD", "-Version", "48114"], text=True, timeout=30,
                              capture_output=True, check=False)

    def verify_archive(self):
        self.assertEqual(list(self.output.glob("*.partial")), [])
        with zipfile.ZipFile(self.final) as archive:
            self.assertIsNone(archive.testzip())
            self.assertEqual(archive.namelist(), ["A note.txt", "Z.bin"])
            self.assertEqual(archive.read("A note.txt"), b"line 1\r\nline 2\r\n")
            self.assertEqual(archive.read("Z.bin"), bytes(range(256)))

    def test_build_refuses_to_replace_a_valid_patch(self):
        result = self.build()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.verify_archive()
        original = self.final.read_bytes()
        self.assertNotEqual(self.build().returncode, 0)
        self.assertEqual(self.final.read_bytes(), original)
        self.verify_archive()

    def test_filter_failure_discards_partial_and_allows_retry(self):
        with (self.root / ".gitattributes").open("a", encoding="ascii") as config:
            config.write("Z.bin filter=fail\n")
        self.git("add", ".gitattributes")
        self.git("commit", "--quiet", "-m", "Fail the second input")
        self.git("config", "filter.fail.required", "true")
        self.git("config", "filter.fail.smudge", "exit 1")
        failed = self.build()
        self.assertNotEqual(failed.returncode, 0)
        self.assertIn("cat-file", failed.stderr)
        self.assertFalse(self.final.exists())
        self.assertEqual(list(self.output.glob("*.partial")), [])
        self.git("config", "filter.fail.smudge", "cat")
        result = self.build()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.verify_archive()

    def test_concurrent_builders_install_one_archive(self):
        with concurrent.futures.ThreadPoolExecutor(max_workers=2) as workers:
            results = list(workers.map(lambda _: self.build(), range(2)))
        self.assertEqual(sum(result.returncode == 0 for result in results), 1, [r.stderr for r in results])
        self.verify_archive()


if __name__ == "__main__":
    unittest.main()

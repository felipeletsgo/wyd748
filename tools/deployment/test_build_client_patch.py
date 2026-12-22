import concurrent.futures
import hashlib
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest
import zipfile


PWSH = shutil.which("pwsh")
GIT = shutil.which("git")
SCRIPT = Path(__file__).resolve().parent / "Build-ClientPatch.ps1"


class VerifyClientPatchTest(unittest.TestCase):
    def test_launch_catalog_gate(self):
        import qa_partition as policy

        runtime = SCRIPT.parents[2] / "SOURCE/CLIENT/client748"
        filtered = {name: policy.client_bytes(name, (runtime / name).read_bytes()) for name in policy.CLIENT}
        archive = Path(self.enterContext(tempfile.TemporaryDirectory())) / "patch.zip"
        reserved_id = min(policy.RESERVED)
        reserved = filtered["ItemListWide.csv"] + f"\n{reserved_id},7,100000\n".encode("ascii")
        cases = {
            "valid": (filtered, None),
            "incomplete": ({name: data for name, data in filtered.items() if name != "PT/itemhelp.dat"},
                           "Missing launch catalogs: PT/itemhelp.dat"),
            "reserved": ({**filtered, "ItemListWide.csv": reserved}, "Reserved item in ItemListWide.csv"),
            "duplicate": ({**filtered, "en/ITEMLIST.BIN": filtered["EN/ItemList.bin"]}, "duplicate Windows paths"),
        }
        for case, (entries, error) in cases.items():
            with self.subTest(case=case):
                with zipfile.ZipFile(archive, "w") as bundle:
                    for name, data in entries.items():
                        bundle.writestr(name, data)
                if error:
                    with self.assertRaisesRegex(ValueError, error):
                        policy.verify_client_archive(archive)
                else:
                    self.assertEqual(policy.verify_client_archive(archive),
                                     hashlib.sha256(archive.read_bytes()).hexdigest())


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
                               "-To", "HEAD", "-Version", "48114", "-BetaQA"], text=True, timeout=30,
                              capture_output=True, check=False)

    def verify_archive(self):
        self.assertEqual(list(self.output.glob("*.partial")), [])
        with zipfile.ZipFile(self.final) as archive:
            self.assertIsNone(archive.testzip())
            self.assertEqual(archive.namelist(), ["A note.txt", "Z.bin"])
            self.assertEqual(archive.read("A note.txt"), b"line 1\r\nline 2\r\n")
            self.assertEqual(archive.read("Z.bin"), bytes(range(256)))

    def test_launch_replaces_unchanged_beta_catalogs(self):
        root = SCRIPT.parents[2]
        for name in ("tools/deployment/qa_partition.py", "tools/deployment/qa-content.json",
                     "tools/client-assets/build_client_locales.py"):
            (self.root / name).parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(root / name, self.root / name)
        import qa_partition as policy
        for name in policy.CLIENT:
            (self.client / name).parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(root / "SOURCE/CLIENT/client748" / name, self.client / name)
        with (self.client / "ItemListWide.csv").open("ab") as wide:
            wide.write(f"\n{min(policy.RESERVED)},7,100000\n".encode("ascii"))
        self.git("add", ".")
        self.git("commit", "--quiet", "-m", "Fixture with beta catalogs")
        beta = self.git("rev-parse", "HEAD").strip()
        (self.client / "Z.bin").write_bytes(b"changed")
        self.git("commit", "--quiet", "-am", "Unrelated fixture change")
        result = subprocess.run([PWSH, "-NoProfile", "-File", str(self.script), "-From", beta,
                                 "-To", "HEAD", "-Version", "48114"], text=True, timeout=60, capture_output=True)
        self.assertEqual(result.returncode, 0, result.stderr)
        with zipfile.ZipFile(self.final) as bundle:
            self.assertEqual(set(bundle.namelist()), set(policy.CLIENT) | {"Z.bin"})
            policy.check_client(bundle)
            filtered = {name: bundle.read(name) for name in policy.CLIENT}
            for name in policy.CLIENT:
                before = subprocess.check_output([
                    GIT, "-C", str(self.root), "-c", "core.autocrlf=true", "cat-file",
                    "--filters", f"{beta}:SOURCE/CLIENT/client748/{name}",
                ])
                expected = policy.client_bytes(name, before)
                self.assertEqual(hashlib.sha256(filtered[name]).digest(), hashlib.sha256(expected).digest(), name)
                if name == "ItemListWide.csv":
                    self.assertNotEqual(filtered[name], before)
                if name.endswith("ItemList.bin"):
                    for index in range(6500):
                        offset = index * 140
                        expected = bytes([90]) * 140 if index in policy.RESERVED else before[offset:offset+140]
                        self.assertEqual(filtered[name][offset:offset+140], expected)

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

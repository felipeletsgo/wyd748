import hashlib
import importlib.util
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import unittest
from unittest import mock
import zipfile

import qa_partition as policy


TOOLS = Path(__file__).resolve().parent
SPEC = importlib.util.spec_from_file_location("publish_patch", TOOLS / "vps" / "publish-patch.py")
publisher = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(publisher)
PWSH = shutil.which("pwsh")


class PatchPublicationTest(unittest.TestCase):
    def setUp(self):
        directory = Path(self.enterContext(tempfile.TemporaryDirectory()))
        self.root, self.stage = directory / "feed", directory / "stage"
        self.root.mkdir()
        self.stage.mkdir()
        self.feed = self.root / "update.htm"
        self.initial = b"[WYD]\r\n48100 notice.txt\r\nNOTIC 640 480 https://example.invalid/notice\r\n"
        self.feed.write_bytes(self.initial)
        self.source = self.stage / "patch-48114.zip"
        self.target = self.root / self.source.name
        with zipfile.ZipFile(self.source, "w") as patch:
            patch.writestr("assets/A note.txt", b"content")
        self.digest = publisher.sha256(self.source)

    def publish(self):
        return publisher.publish(self.root, self.source, self.digest)

    def test_publishes_once_and_preserves_every_original_feed_byte(self):
        self.assertIn("Published", self.publish())
        self.assertEqual(self.target.read_bytes(), self.source.read_bytes())
        expected = self.initial + b"48114 patch-48114.zip\r\n"
        self.assertEqual(self.feed.read_bytes(), expected)
        self.assertEqual((self.root / ".update.htm.previous").read_bytes(), self.initial)
        self.assertIn("already published", self.publish())
        self.assertEqual(self.feed.read_bytes(), expected)
        self.assertEqual((self.root / ".update.htm.previous").read_bytes(), self.initial)

    def test_truncated_upload_or_invalid_archive_leaves_feed_untouched(self):
        self.source.write_bytes(self.source.read_bytes()[:-8])
        with self.assertRaisesRegex(ValueError, "digest"):
            self.publish()
        self.digest = publisher.sha256(self.source)
        with self.assertRaises(zipfile.BadZipFile):
            self.publish()
        self.assertFalse(self.target.exists())
        self.assertEqual(self.feed.read_bytes(), self.initial)
        self.assertEqual(list(self.root.glob(".publish-*")), [])

    def test_publication_failure_rolls_back_and_retry_succeeds(self):
        replace = os.replace

        def fail_feed(source, destination):
            if destination == self.feed:
                raise OSError("injected feed switch failure")
            replace(source, destination)

        with mock.patch.object(publisher.os, "replace", side_effect=fail_feed):
            with self.assertRaisesRegex(OSError, "feed switch failure"):
                self.publish()
        self.assertFalse(self.target.exists())
        self.assertEqual(self.feed.read_bytes(), self.initial)
        self.assertIn("Published", self.publish())

    def test_identical_unlisted_archive_is_reused_after_interruption(self):
        shutil.copyfile(self.source, self.target)
        self.assertIn("Published", self.publish())
        self.assertIn("already published", self.publish())

    def test_mismatched_existing_patch_and_stale_version_fail_closed(self):
        self.target.write_bytes(b"previous bytes")
        with self.assertRaisesRegex(ValueError, "different bytes"):
            self.publish()
        self.assertEqual(self.target.read_bytes(), b"previous bytes")
        self.feed.write_bytes(self.initial + b"48115 patch-48115.zip\r\n")
        with self.assertRaisesRegex(ValueError, "version must increase"):
            self.publish()


MOCK_SSH = r"""
$ErrorActionPreference = 'Stop'
$attempt = 0
function ssh {
    $command = $args[-1]
    Add-Content -LiteralPath $env:PATCH_CALLS -Value $command
    $global:LASTEXITCODE = 0
    if ($command.StartsWith('sudo -n') -and $global:PatchTestAttempt -eq 2) { $global:LASTEXITCODE = 255 }
}
function scp {
    Add-Content -LiteralPath $env:PATCH_CALLS -Value ($args -join ' ')
    $global:LASTEXITCODE = 0
    if ($global:PatchTestAttempt -eq 1) { $global:LASTEXITCODE = 2 }
}
foreach ($attempt in @(1, 2, 3)) {
    $global:PatchTestAttempt = $attempt
    try {
        & $env:PATCH_SCRIPT -Version 48114 -SshTarget 'fixture@example.invalid'
        if ($attempt -lt 3) { throw "Expected failure at attempt $attempt" }
    } catch {
        if (($attempt -eq 1 -and $_.Exception.Message -eq 'Upload failed.') -or
            ($attempt -eq 2 -and $_.Exception.Message -like 'Publication was not confirmed*')) { continue }
        throw
    }
}
"""


@unittest.skipUnless(PWSH, "PowerShell 7 is required")
class ClientPatchTransferTest(unittest.TestCase):
    def test_retries_use_distinct_stages_and_clean_up_ambiguous_attempts(self):
        root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        scripts = root / "tools" / "deployment"
        scripts.mkdir(parents=True)
        script = scripts / "Publish-ClientPatch.ps1"
        shutil.copyfile(TOOLS / script.name, script)
        for name in ("deployment/qa_partition.py", "deployment/qa-content.json",
                     "client-assets/build_client_locales.py"):
            target = root / "tools" / name
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(TOOLS.parent / name, target)
        output = root / "build" / "patch"
        output.mkdir(parents=True)
        archive = output / "patch-48114.zip"
        runtime = TOOLS.parents[1] / "SOURCE/CLIENT/client748"
        with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as bundle:
            for name in policy.CLIENT:
                bundle.writestr(name, policy.client_bytes(name, (runtime / name).read_bytes()))
        log = root / "mock-ssh.log"
        driver = root / "test.ps1"
        driver.write_text(MOCK_SSH, encoding="utf-8")
        result = subprocess.run([PWSH, "-NoProfile", "-File", str(driver)],
                                env=dict(os.environ, PATCH_CALLS=str(log), PATCH_SCRIPT=str(script)),
                                text=True, capture_output=True, check=False, timeout=15)
        self.assertEqual(result.returncode, 0, result.stderr)
        lines = log.read_text(encoding="utf-8").splitlines()
        stages = re.findall(r"^mkdir -m 700 -- '(/tmp/wyd-patch-48114-[0-9a-f]{32})'$", "\n".join(lines), re.M)
        self.assertEqual(len(stages), 3)
        self.assertEqual(len(set(stages)), 3)
        for stage in stages:
            self.assertTrue(any(line.startswith("if [ -d") and f"rmdir -- '{stage}'" in line for line in lines))
        digest = hashlib.sha256(archive.read_bytes()).hexdigest()
        self.assertEqual(sum(line.startswith("sudo -n") and digest in line for line in lines), 2)


if __name__ == "__main__":
    unittest.main()

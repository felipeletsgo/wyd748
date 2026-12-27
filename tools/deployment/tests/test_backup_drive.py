"""Check the Google Drive client, the daily upload and the copy on another computer."""

import contextlib
from datetime import timedelta
import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

from drive_fixture import GoogleDrive, drive

PART = 256 * 1024


class DriveTests(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.google = GoogleDrive()
        for context in (self.google.serve(), patch.object(drive.random, "random", return_value=0),
                        contextlib.redirect_stdout(io.StringIO())):
            context.__enter__()
            self.addCleanup(context.__exit__, None, None, None)

    def file(self, size=3 * PART + 7):
        path = self.root / "source"
        path.write_bytes(os.urandom(size))
        return path, drive.file_digest(path)


class ClientTests(DriveTests):
    def upload(self, *faults, size=3 * PART + 7):
        client = self.google.client()
        path, digest = self.file(size)
        self.google.faults = [*faults]
        with patch.object(drive, "CHUNK", 2 * PART):
            client.upload(path, "copy", digest, "wal")
        self.assertFalse(self.google.faults)
        self.assertEqual(self.google.content(client.settings["folders"]["wal"]), {"copy": path.read_bytes()})

    def test_upload_continues_after_each_interruption(self):
        session = "/session/"
        cases = {
            "normal": (),
            "small file": (),
            "service error": [("PUT", session, (503, "backendError"))],
            "limit": [("PUT", session, (403, "userRateLimitExceeded")), ("POST", "/upload", (429, "rateLimitExceeded"))],
            "half of a part": [("PUT", session, "half")],
            "lost reply": [("PUT", session, "lost")],
            "lost last reply": [("PUT", "/session/1", None), ("PUT", session, "lost")],
            "expired address": [("PUT", session, (404, "notFound"))],
            "token service": [("POST", "/token", (500, "backendError"))],
            "cancelled token": [("POST", "/upload", (401, "authError"))],
            "late digest": [],
        }
        for name, faults in cases.items():
            with self.subTest(name):
                self.google.__init__()
                self.google.unchecked = 3 if name == "late digest" else 0
                self.upload(*faults, size=5 if name == "small file" else 3 * PART + 7)

    def test_upload_waits_longer_after_each_refusal(self):
        # Google answers the question about the received data, but refuses the data.
        refused = [("PUT", "/session/", (503, "backendError")), ("PUT", "/session/", None)]
        with patch.object(drive, "WAITS", (1, 2, 4)), patch.object(drive.time, "sleep") as sleep:
            self.upload(*refused * 3)
        self.assertEqual([call.args[0] for call in sleep.call_args_list], [1, 1, 1, 2, 1, 4])

    def test_upload_rejects_a_copy_that_google_does_not_confirm(self):
        client = self.google.client()
        path, digest = self.file()
        self.google.faults = [("PUT", "/session/", "damage")]
        with self.assertRaisesRegex(ValueError, "did not confirm the content"):
            client.upload(path, "copy", digest, "wal")
        self.assertNotIn("copy", [entry["name"] for entry in self.google.files.values()])
        self.google.faults = [("PUT", "/session/", "stall")] * 20
        with self.assertRaisesRegex(ValueError, "does not accept"):
            client.upload(path, "copy", digest, "wal")
        self.google.faults = [("POST", "/upload", (403, "storageQuotaExceeded"))]
        with self.assertRaisesRegex(ValueError, "403 storageQuotaExceeded"):
            client.upload(path, "copy", digest, "wal")
        self.assertFalse(self.google.faults)
        next(entry for entry in self.google.files.values() if entry["name"] == drive.ROOT)["trashed"] = True
        sent = len(self.google.sessions)
        with self.assertRaisesRegex(ValueError, "in the trash"):
            drive.Drive(client.settings).upload(path, "copy", digest, "wal")
        self.assertEqual(len(self.google.sessions), sent, "the data must not leave this host again")
        # The owner moved the folder to the trash after the first check of this process.
        with self.assertRaisesRegex(ValueError, "in the trash"):
            client.upload(path, "copy", digest, "wal")
        self.assertNotIn("copy", [entry["name"] for entry in self.google.files.values()])

    def test_temporary_failures_have_a_limit(self):
        client = self.google.client()
        self.google.faults = [("GET", "/files", (503, "backendError"))] * 4
        with self.assertRaisesRegex(ValueError, "did not complete the request"):
            client.files("wal")
        self.assertFalse(self.google.faults)

    def test_a_cancelled_permission_has_a_clear_message(self):
        client = self.google.client()
        self.google.revoked = True
        with self.assertRaisesRegex(ValueError, "Run connect again"):
            client.files("wal")

    def test_a_redirect_does_not_receive_the_token(self):
        client = self.google.client()
        with patch.object(drive, "FILES_URL", drive.FILES_URL.replace("/files", "/redirect")):
            self.google.faults = [("GET", "/redirect", (302, "redirect"))]
            with self.assertRaisesRegex(ValueError, "302"):
                client.files("wal")

    def test_download_continues_and_rejects_another_content(self):
        client = self.google.client()
        path, digest = self.file()
        folder = client.settings["folders"]["wal"]
        for index in range(7):  # The list has more than one page.
            self.google.add(f"other-{index}", [folder], content=b"other")
        self.google.add("copy", [folder], content=path.read_bytes())
        files = client.files("wal")
        self.assertEqual(len(files), 8)
        entry = next(entry for entry in files if entry["name"] == "copy")
        # A long download can have more interruptions than the limit, because each one adds data.
        self.google.faults = [("GET", "/files/", (401, "authError")), *[("GET", "/files/", "cut")] * 9,
                              ("GET", "/files/", (500, "backendError"))]
        target = self.root / "target"
        client.download(entry, target, digest)
        self.assertEqual(target.read_bytes(), path.read_bytes())
        self.assertFalse(self.google.faults)
        requests = len(self.google.requests)
        client.download(entry, target, digest)
        self.assertEqual(len(self.google.requests), requests)
        target.write_bytes(b"The disk damaged this file")
        client.download(entry, target, digest)
        self.assertEqual(target.read_bytes(), path.read_bytes())
        with self.assertRaisesRegex(ValueError, "differs from its name"):
            client.download(entry, self.root / "wrong", "0" * 64)
        self.google.faults = [("GET", "/files/", "drop")] * 4
        with self.assertRaisesRegex(ValueError, "did not complete the request"):
            client.download(entry, self.root / "wrong", digest)
        self.assertFalse(self.google.faults)
        (self.root / "wrong.part").unlink()
        self.assertEqual({item.name for item in self.root.iterdir()}, {"source", "target"})

    def test_a_download_with_many_resets_ends(self):
        client = self.google.client()
        path, digest = self.file(9000)
        entry = self.google.add("copy", [client.settings["folders"]["wal"]], content=path.read_bytes())

        def reset(source, target, _):
            target.write(source.read(1000))
            raise ConnectionResetError("reset")

        with patch.object(drive.shutil, "copyfileobj", reset):
            client.download(client.files("wal")[0], self.root / "target", digest)
        self.assertEqual((self.root / "target").read_bytes(), entry["content"])

    def test_connect_waits_for_the_owner_and_uses_the_same_folders(self):
        args = SimpleNamespace(credential=self.root / "private/drive.json")
        self.google.pending = [(428, "authorization_pending"), (403, "slow_down"), (428, "authorization_pending")]
        self.google.faults = [("POST", "/token", "drop")]
        with (patch("builtins.input", return_value=" client "), patch.object(drive.getpass, "getpass", return_value="secret"),
              patch.object(drive.time, "sleep") as sleep):
            drive.connect(args)
            self.assertEqual([call.args[0] for call in sleep.call_args_list], [0, 0, 0, 5, 5])
            first = json.loads(args.credential.read_bytes())
            self.assertEqual(first["refresh_token"], "refresh")
            drive.connect(args)
            self.assertEqual(json.loads(args.credential.read_bytes()), first)
            self.assertEqual(len(self.google.files), 3)
            root = next(entry for entry in self.google.files.values() if entry["name"] == drive.ROOT)
            root["trashed"] = True
            with self.assertRaisesRegex(ValueError, "in the trash"):
                drive.connect(args)
            root["trashed"] = False
            self.google.scope = "openid"
            with self.assertRaisesRegex(ValueError, "was not selected"):
                drive.connect(args)
            self.google.pending = [(403, "access_denied")]
            with self.assertRaisesRegex(ValueError, "access_denied"):
                drive.connect(args)
            for wrong in ("", "\x16", "sec\x16ret"):
                with (self.subTest(wrong=wrong), patch.object(drive.getpass, "getpass", return_value=wrong),
                      self.assertRaisesRegex(ValueError, "not pasted correctly")):
                    drive.connect(args)
        self.assertEqual(json.loads(args.credential.read_bytes()), first)
        self.assertEqual(drive.Drive.load(args.credential).files("dumps"), [])
        with self.assertRaisesRegex(ValueError, "is not connected"):
            drive.Drive.load(self.root / "absent.json")


@contextlib.contextmanager
def plain(destination, _recipients):
    with destination.open("xb") as payload:
        yield payload


class DumpTests(DriveTests):
    def setUp(self):
        super().setUp()
        self.now = drive.utc_now()
        self.backups, self.status = self.root / "backups", self.root / "status"
        self.backups.mkdir()
        self.status.mkdir()
        self.client = self.google.client()
        for name, value in (("BACKUPS", self.backups), ("STATUS", self.status), ("encryption", plain)):
            patcher = patch.object(drive, name, value)
            patcher.start()
            self.addCleanup(patcher.stop)
        loaded = patch.object(drive.Drive, "load", return_value=self.client)
        loaded.start()
        self.addCleanup(loaded.stop)

    def capture(self, days):
        archive = self.backups / f"wydgo-{self.now - timedelta(days=days, hours=1):%Y%m%dT%H%M%SZ}.dump"
        archive.write_bytes(f"dump of {days} days ago".encode())
        manifest = archive.with_suffix(".manifest.json")
        manifest.write_text(json.dumps(dict(version=1, archive=archive.name, archiveSha256=drive.file_digest(archive))),
                            encoding="utf-8")
        receipt = dict(archive=archive.name, sha256=drive.file_digest(archive), manifestSha256=drive.file_digest(manifest))
        (self.status / "status.json").write_text(json.dumps(receipt), encoding="utf-8")
        return archive

    def remote(self):
        return sorted(drive.re.fullmatch(drive.DUMP, name)[1] for name in self.google.content())

    def local(self):
        return sorted(path.name for path in self.backups.glob("*.dump"))

    def test_each_run_repairs_and_removes_copies(self):
        args = SimpleNamespace(credential=None)
        names = [self.capture(days).name for days in range(12, 0, -1)]
        self.google.faults = [("POST", "/upload", (403, "storageQuotaExceeded"))]
        with self.assertRaisesRegex(ValueError, "storageQuotaExceeded"):
            drive.scheduled(args)
        # A failed upload removes nothing.
        self.assertEqual(self.local(), names)
        self.assertFalse((self.status / "drive.json").exists())
        kept = self.backups / names[3]
        kept.with_suffix(".keep").touch()
        drive.scheduled(args)
        self.assertEqual(self.remote(), names[4:])
        self.assertEqual(self.local(), [names[3], *names[-2:]])
        receipt = json.loads((self.status / "drive.json").read_bytes())
        self.assertEqual(receipt["archive"], names[-1])
        self.assertIn(receipt["file"], self.google.content())
        self.assertFalse(list(self.backups.glob(".drive-*")))

        uploads = len(self.google.sessions)
        drive.scheduled(args)
        self.assertEqual(len(self.google.sessions), uploads)
        # The owner deleted the newest copy by mistake.
        next(entry for entry in self.google.files.values() if entry["name"] == receipt["file"])["trashed"] = True
        drive.scheduled(args)
        self.assertEqual(self.remote(), names[4:])

    def test_old_dumps_stay_when_no_new_dump_exists(self):
        with patch.dict(os.environ, WYD_BACKUP_DAYS="1", WYD_BACKUP_LOCAL_DAYS="1"):
            for days in range(40, 30, -1):
                self.capture(days)
            drive.scheduled(SimpleNamespace(credential=None))
        self.assertEqual((len(self.remote()), len(self.local())), (drive.KEEP_REMOTE, drive.KEEP_LOCAL))

    def test_a_changed_dump_is_not_uploaded(self):
        archive = self.capture(0)
        archive.write_bytes(b"changed")
        with self.assertRaisesRegex(ValueError, "manifest verification"):
            drive.scheduled(SimpleNamespace(credential=None))
        self.assertFalse(self.google.content())
        (self.status / "status.json").write_text('{"archive": "wydgo-20260101T010101Z.dump"}', encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "latest receipt does not exist"):
            drive.scheduled(SimpleNamespace(credential=None))

    def test_a_corrected_clock_does_not_stop_the_copies(self):
        future, present = self.capture(-3).name, self.capture(0).name
        drive.scheduled(SimpleNamespace(credential=None))
        self.assertEqual(sorted(self.remote()), [present, future])

    def test_the_other_computer_keeps_its_last_copies(self):
        folder = self.root / "computer"
        args = SimpleNamespace(credential=None, directory=folder, archive=None, keep=2)
        with self.assertRaisesRegex(ValueError, "no matching backup"):
            drive.pull(args)
        for days in (5, 4, 3):
            self.capture(days)
            drive.scheduled(SimpleNamespace(credential=None))
            with self.assertRaisesRegex(ValueError, "newest backup is old"):
                drive.pull(args)
        (folder / "notes.txt").touch()
        newest = self.capture(0).name
        drive.scheduled(SimpleNamespace(credential=None))
        # A copy with another content in Google Drive is not used.
        entry = next(entry for entry in self.google.files.values() if entry["name"].startswith(self.remote()[0]))
        entry["content"] = b"damaged"
        drive.pull(args)
        drive.pull(args)
        copies = sorted(path.name[:len(newest)] for path in folder.iterdir())
        self.assertEqual(copies, sorted(["notes.txt", self.remote()[-2], newest]))
        args.archive = self.remote()[0]
        with self.assertRaisesRegex(ValueError, "no matching backup"):
            drive.pull(args)

    def test_failed_encryption_leaves_no_copy(self):
        archive = self.capture(0)

        @contextlib.contextmanager
        def refused(destination, _recipients):
            destination.touch()
            yield io.BytesIO()
            raise ValueError("Backup encryption failed")

        with patch.object(drive, "encryption", refused), self.assertRaisesRegex(ValueError, "encryption failed"):
            drive.replicate(self.client, archive, None)
        self.assertFalse(self.google.content() or self.google.sessions)
        self.assertEqual({path.suffix for path in self.backups.iterdir()}, {".dump", ".json"})


@unittest.skipUnless(shutil.which("age"), "Install age")
class EncryptionTests(DriveTests):
    def test_the_private_key_restores_the_dump(self):
        identity, recipients = self.root / "identity.txt", self.root / "recipients.txt"
        subprocess.run(["age-keygen", "-o", str(identity)], check=True, stderr=subprocess.DEVNULL)
        recipients.write_text(subprocess.run(["age-keygen", "-y", str(identity)], check=True, text=True,
                                             stdout=subprocess.PIPE).stdout, encoding="ascii")
        client = self.google.client()
        archive = self.root / "wydgo-20260102T030405Z.dump"
        archive.write_bytes(os.urandom(5 * drive.BLOCK))
        archive.with_suffix(".manifest.json").write_text(
            json.dumps(dict(version=1, archive=archive.name, archiveSha256=drive.file_digest(archive))), encoding="utf-8")
        drive.replicate(client, archive, recipients)
        ((name, content),) = self.google.content().items()
        self.assertNotIn(archive.read_bytes()[:64], content)
        copy = self.root / name
        copy.write_bytes(content)
        args = SimpleNamespace(file=copy, identity=identity, output=self.root / "restored")
        drive.unpack(args)
        self.assertEqual((args.output / archive.name).read_bytes(), archive.read_bytes())
        recovered = json.loads((args.output / archive.name).with_suffix(".recovered.json").read_bytes())
        self.assertEqual(recovered["replicaSha256"], drive.file_digest(copy))

        other = self.root / "other.txt"
        subprocess.run(["age-keygen", "-o", str(other)], check=True, stderr=subprocess.DEVNULL)
        for change, message in ((dict(identity=other), None), (dict(file=self.root / "x"), "Invalid name")):
            failed = SimpleNamespace(**(vars(args) | dict(output=self.root / "failed") | change))
            with self.assertRaisesRegex((ValueError, OSError, drive.tarfile.TarError), message or ""):
                drive.unpack(failed)
            self.assertFalse(failed.output.exists())
        copy.write_bytes(content[:-1])
        args.output = self.root / "damaged"
        with self.assertRaisesRegex(ValueError, "differs from its name"):
            drive.unpack(args)
        self.assertFalse(args.output.exists())
        with self.assertRaises((ValueError, OSError)), drive.encryption(self.root / "bad", self.root / "absent") as payload:
            payload.write(bytes(5 * drive.BLOCK))


if __name__ == "__main__":
    unittest.main()

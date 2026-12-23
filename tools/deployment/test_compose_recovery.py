"""Exercise recovery against temporary files and inert Compose and HTTP adapters."""
import json
import os
from pathlib import Path
import shutil
import struct
import tempfile
import unittest
from unittest.mock import patch
import zipfile

from vps.compose import recover as r


def save(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(value if isinstance(value, bytes) else json.dumps(value).encode())


def swap(a, b):
    tmp = a.with_name("saved")
    a.rename(tmp)
    b.rename(a)
    tmp.rename(b)


class RecoveryTest(unittest.TestCase):
    def setUp(self):
        root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        self.old = root / "releases/failed"
        release = root / "releases/recovery"
        self.data = release / "game/data/catalog"
        self.site = release / "web"
        for file in ["wyd-server", "wyd-player-api"]:
            save(release / "game" / file, file.encode())
        save(self.data / "itemlist.csv", b"1,Name,0,0,0,35,0,0,0\n")
        save(self.data / "Itemname.csv", b"1,Name\n")
        self.catalog = {"sources": [{"file": "catalog/" + p.name, "sha256": r.digest(p)} for p in self.data.iterdir()],
                        "items": [{"id": 1, "baseValue": 35}]}
        self.receipt = {"feedVersion": 48206, "clientVersion": "7.48.206",
                        "updateFeed": "/patch/update.htm", "patch": {"url": "/patch/patch-48206.zip"}}
        save(self.site / "database/catalog.json", self.catalog)
        save(self.site / "client-manifest.json", self.receipt)
        for file in ("index.html", "register/index.html", "download/index.html", "SrvCont.htm"):
            save(self.site / file, file.encode())
        save(self.old / "web/index.html", b"failed")
        shutil.copytree(self.old / "web", root / "compose/web")
        self.settings = b"WYD_STATE_ROOT=" + os.fsencode(root / "compose") + b"\nOTHER=value\n"
        save(root / "compose/release.env", b"WYD_IMAGE=failed\n" + self.settings)
        self.feed = root / "patch/update.htm"
        save(self.feed, b"[WYD]\n48200 notice.txt\n48206 patch-48206.zip\n")
        self.archive = root / "patch/patch-48206.zip"
        self.make_patch(35)
        self.id = "sha256:" + "c" * 64
        self.ops = []
        self.fault = ""
        self.sockets = []
        self.recovery = r.Recovery(root, release, root / "manifest.json", "", "wyd:compatible",
                                   self.id, r.digest(self.archive))
        self.approve()
        self.enterContext(patch.object(r, "fetch", self.fetch))
        self.enterContext(patch.object(r, "command", self.command))
        if os.name == "nt":
            # Only the host link and renameat2 primitives are simulated on Windows.
            self.link = self.old
            actual = Path.resolve
            current = self.recovery.current
            def resolve(path, *args, **kwargs):
                if path == current:
                    return self.link
                return actual(path, *args, **kwargs)
            self.enterContext(patch.object(Path, "resolve", resolve))
            original = Path.is_symlink
            self.enterContext(patch.object(Path, "is_symlink", lambda p: p == current or original(p)))
            self.enterContext(patch.object(r, "exchange", swap))
            def switch(path, target, work):
                self.link = target
                self.recovery.current = target
            self.enterContext(patch.object(r, "switch_link", switch))
        else:
            self.recovery.current.symlink_to(self.old, target_is_directory=True)

    def make_patch(self, pt):
        with zipfile.ZipFile(self.archive, "w", zipfile.ZIP_DEFLATED) as bundle:
            for prefix in ("", "EN/", "PT/"):
                payload = bytearray(6500 * 140 + 4)
                struct.pack_into("<I", payload, 268, pt if prefix == "PT/" else 35)
                bundle.writestr(prefix + "ItemList.bin", payload.translate(bytes(i ^ 90 for i in range(256))))

    def approve(self, revision=6, **metadata):
        rec = self.recovery
        save(rec.manifest, {"version": 2, "gameOnly": False,
                            "client": {"prefix": "0x07480000", "revision": revision},
                            "payload": [{"path": k, "sha256": v} for k, v in r.tree(rec.release).items()],
                            **metadata})
        rec.approved = r.digest(rec.manifest)

    def command(self, *args, **kwargs):
        self.ops.append(args)
        if args[1] == "image":
            return self.id.encode()
        if args[1] == "inspect":
            return (("wrong" if self.fault == "image" else self.id) + " true").encode()
        if "--images" in args:
            enabled = b"COMPOSE_PROFILES=payments" in Path(args[args.index("--env-file") + 1]).read_bytes()
            return b"wyd:compatible\n" * (4 if self.fault == "override" else 7 if enabled else 5)
        if "ps" in args:
            return b"abcdef012345"
        if "sha256sum" in args:
            if self.fault == "binary":
                return b"unexpected"
            return "".join(f"{r.digest(self.recovery.release / 'game' / key)}  {key}\n"
                           for key in args[args.index("sha256sum")+1:]).encode()
        if "psql" in args:
            return b"ch1|1\n" if self.fault == "heartbeat" else b"ch1|1\nch2|1\n"
        if "up" in args and args[-1] == self.fault:
            raise OSError("start failed")
        if "up" in args or "stop" in args:
            return b""
        raise AssertionError(args)

    def fetch(self, path, socket=None):
        if socket:
            self.sockets.append(socket.name)
        if path.startswith("patch/"):
            if path == self.fault:
                return b"wrong"
            return (self.recovery.root / path).read_bytes()
        if path == "readyz":
            if self.fault == "ready":
                raise OSError("down")
            return b"ready"
        if path == self.fault and path:
            return b"stale"
        return (self.recovery.state / "web" / (path + "index.html" if not path or path.endswith("/") else path)).read_bytes()

    def test_reconcile(self):
        before = r.digest(self.feed)
        self.recovery.preflight()
        self.recovery.apply()
        self.assertEqual(r.digest(self.feed), before)
        self.assertEqual(self.recovery.env.read_bytes(), b"WYD_IMAGE=wyd:compatible\n" + self.settings)
        self.assertEqual(self.recovery.current.resolve(), self.recovery.release)
        self.assertEqual(r.tree(self.recovery.state / "web"), r.tree(self.site))
        self.assertEqual(sum("up" in op for op in self.ops), 3)

    def enable_payments(self, executable=True):
        env = self.recovery.env
        env.write_bytes(b"COMPOSE_PROFILES=payments\n" + env.read_bytes())
        if executable:
            save(self.recovery.release / "game/wyd-payment-api", b"payment")
        self.approve()

    def calls(self, verb):
        return [op[op.index(verb):] for op in self.ops if verb in op]

    def named(self, verb):
        return {name for call in self.calls(verb) for name in call} & set(r.PAYMENTS)

    def test_recover_with_payments(self):
        self.enable_payments()
        self.recovery.preflight()
        self.recovery.apply()
        self.assertIn(b"COMPOSE_PROFILES=payments\n", self.recovery.env.read_bytes())
        self.assertEqual(self.calls("stop")[0][-2:], ("payment-socket", "payment"))
        self.assertEqual([call[-1] for call in self.calls("up")][-2:], ["payment", "payment-socket"])
        self.assertIn("payment.sock", self.sockets)
        self.assertTrue(any("exec" in op and "payment" in op and "wyd-payment-api" in op for op in self.ops))

    def test_recover_an_old_release_without_the_payment_executable(self):
        self.enable_payments(executable=False)
        self.recovery.preflight()
        self.recovery.apply()
        self.assertEqual(self.recovery.env.read_bytes(), b"WYD_IMAGE=wyd:compatible\n" + self.settings)
        self.assertEqual(self.named("stop"), set(r.PAYMENTS))
        self.assertFalse(self.named("up"))
        self.assertNotIn("payment.sock", self.sockets)

    def test_payments_stay_off_when_only_the_release_has_them(self):
        save(self.recovery.release / "game/wyd-payment-api", b"payment")
        self.approve()
        self.recovery.preflight()
        self.recovery.apply()
        self.assertFalse(self.named("up") | self.named("stop") | self.named("ps"))
        self.assertNotIn("payment.sock", self.sockets)

    def test_a_payment_failure_does_not_stop_the_game_recovery(self):
        self.enable_payments()
        self.recovery.preflight()
        self.fault = "payment"
        with self.assertRaisesRegex(r.Incomplete, "payment service"):
            self.recovery.apply()
        self.assertEqual(self.recovery.current.resolve(), self.recovery.release)
        self.assertEqual(r.tree(self.recovery.state / "web"), r.tree(self.site))

    def test_refuse_an_unknown_profile(self):
        for line in (b"COMPOSE_PROFILES=payments,other", b"COMPOSE_PROFILES=payments\nCOMPOSE_PROFILES=payments"):
            with self.subTest(line=line), self.assertRaisesRegex(r.Incomplete, "unsupported COMPOSE_PROFILES"):
                r.payment_profile(b"A=1\n" + line + b"\n", True)

    def test_wrong_compose_settings(self):
        self.recovery.preflight()
        self.fault = "override"
        with self.assertRaisesRegex(r.Incomplete, "image override"):
            self.recovery.apply()
        self.fault = ""
        self.recovery.next_env = b"WYD_STATE_ROOT=/wrong\n"
        with self.assertRaisesRegex(r.Incomplete, "state root"):
            self.recovery.apply()
        self.assertFalse(any("stop" in op for op in self.ops))

    def test_preflight_accepts_legacy_and_committed_full_manifests(self):
        manifests = ({}, {"version": 3, "mode": "committed-source", "releaseId": "wyd-deploy-fixture"})
        for metadata in manifests:
            with self.subTest(metadata=metadata):
                self.approve(**metadata)
                self.recovery.preflight()
                self.assertEqual(self.recovery.web, r.tree(self.site))

    def test_preflight_rejects_ineligible_recovery_manifests(self):
        manifests = (
            {"gameOnly": True},
            {"version": 3, "mode": "committed-source", "gameOnly": True},
            {"version": 3, "mode": "working-tree"},
            {"version": 3},
            {"version": 4, "mode": "committed-source"},
        )
        for metadata in manifests:
            with self.subTest(metadata=metadata):
                self.approve(**metadata)
                with self.assertRaisesRegex(r.Incomplete, "full release required"):
                    self.recovery.preflight()
        self.assertFalse(self.ops)

    def test_committed_manifest_requires_approved_manifest_and_payload(self):
        self.approve(version=3, mode="committed-source")
        manifest = self.recovery.manifest
        approved = manifest.read_bytes()
        manifest.write_bytes(approved + b"\n")
        with self.assertRaisesRegex(r.Incomplete, "manifest digest differs"):
            self.recovery.preflight()
        manifest.write_bytes(approved)
        save(self.recovery.release / "game/wyd-server", b"changed application")
        with self.assertRaisesRegex(r.Incomplete, "approved game content differs"):
            self.recovery.preflight()
        self.assertFalse(self.ops)

    def test_late_feed_change(self):
        self.recovery.preflight()
        self.feed.write_bytes(self.feed.read_bytes() + b"48207 patch-48207.zip\n")
        with self.assertRaisesRegex(r.Incomplete, "feed changed"):
            self.recovery.apply()

    def test_switch_failures(self):
        self.recovery.preflight()
        for name, reason in (("exchange", "Compose web switch"), ("switch_link", "current web switch")):
            with self.subTest(name=name), patch.object(r, name, side_effect=OSError("switch failed")):
                with self.assertRaisesRegex(r.Incomplete, reason):
                    self.recovery.apply()

    def test_refuse_old_revision(self):
        self.approve(5)
        with self.assertRaisesRegex(r.Incomplete, "incompatible application"):
            self.recovery.preflight()
        self.assertFalse(self.ops)

    def test_stale_receipt(self):
        self.receipt["feedVersion"] = 48205
        save(self.site / "client-manifest.json", self.receipt)
        self.approve()
        with self.assertRaisesRegex(r.Incomplete, "portal revision"):
            self.recovery.preflight()

    def test_prices(self):
        self.make_patch(34)
        self.recovery.patch_hash = r.digest(self.archive)
        with self.assertRaisesRegex(r.Incomplete, "PT/ItemList.bin price"):
            self.recovery.preflight()
        self.catalog["items"][0]["baseValue"] = 34
        save(self.site / "database/catalog.json", self.catalog)
        self.approve()
        with self.assertRaisesRegex(r.Incomplete, "portal item"):
            self.recovery.preflight()

    def sparse_patch(self, root_price=None):
        earlier = self.archive.with_name("patch-48205.zip")
        self.archive.rename(earlier)
        save(self.feed, b"[WYD]\n48200 notice.txt\n48205 patch-48205.zip\n48206 patch-48206.zip\n")
        with zipfile.ZipFile(self.archive, "w", zipfile.ZIP_DEFLATED) as bundle:
            bundle.writestr("WYD.exe", b"changed client")
            if root_price is not None:
                payload = bytearray(6500 * 140 + 4)
                struct.pack_into("<I", payload, 268, root_price)
                bundle.writestr("ItemList.bin", payload.translate(bytes(i ^ 90 for i in range(256))))
        self.recovery.patch_hash = r.digest(self.archive)
        return earlier

    def test_sparse_patch_reuses_catalogs_from_the_verified_feed(self):
        earlier = self.sparse_patch()
        self.recovery.preflight()
        self.recovery.apply()
        earlier.write_bytes(b"changed inherited patch")
        with self.assertRaisesRegex(r.Incomplete, "patch-48205.zip changed"):
            self.recovery.verify()

    def test_sparse_patch_keeps_the_latest_catalog_entry(self):
        self.sparse_patch(root_price=34)
        with self.assertRaisesRegex(r.Incomplete, "ItemList.bin price differs"):
            self.recovery.preflight()
        self.assertFalse(self.ops)

    def test_sparse_patch_rejects_an_unverified_inherited_catalog(self):
        self.sparse_patch()
        self.fault = "patch/patch-48205.zip"
        with self.assertRaisesRegex(r.Incomplete, "patch-48205.zip differs"):
            self.recovery.preflight()
        self.assertFalse(self.ops)

    def test_sparse_patch_rejects_missing_catalog_evidence(self):
        earlier = self.sparse_patch()
        with zipfile.ZipFile(earlier, "w") as bundle:
            bundle.writestr("WYD.exe", b"earlier client")
        with self.assertRaisesRegex(r.Incomplete, "published feed lacks catalog evidence"):
            self.recovery.preflight()
        self.assertFalse(self.ops)

    def test_public_patch(self):
        for path, message in (("patch/update.htm", "HTTPS launcher feed"),
                              ("patch/" + self.archive.name, "HTTPS .* differs")):
            with self.subTest(path=path), self.assertRaisesRegex(r.Incomplete, message):
                self.fault = path
                self.recovery.preflight()

    def test_incomplete(self):
        self.recovery.preflight()
        for self.fault, reason in (("image", "active image"), ("binary", "active binaries"),
                                   ("ready", "readiness"), ("heartbeat", "heartbeat")):
            with self.subTest(reason=reason), self.assertRaisesRegex(r.Incomplete, reason):
                self.recovery.apply()
        self.fault = "database/catalog.json"
        with self.assertRaisesRegex(r.Incomplete, "public portal"):
            self.recovery.apply()
        self.fault = ""
        save(self.recovery.state / "web/index.html", b"stale")
        with self.assertRaisesRegex(r.Incomplete, "Compose portal"):
            self.recovery.verify()


if __name__ == "__main__":
    unittest.main()

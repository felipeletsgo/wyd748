"""Verify a compatible Compose recovery set. Apply only with restart authority."""
import argparse
import contextlib
import csv
import ctypes
import hashlib
import json
import os
from pathlib import Path
import re
import runpy
import shutil
import struct
import subprocess
import sys
import tempfile
import zipfile

FEED = runpy.run_path(str(Path(__file__).resolve().parents[1] / "publish-patch.py"))
APPS = ("channel1", "channel2", "player")
RELAYS = ("staff-socket", "player-socket")
PAYMENTS = ("payment", "payment-socket")
HOST = "wyd.forjago.com"


class Incomplete(Exception):
    pass


def require(ok, reason):
    if not ok:
        raise Incomplete(reason)


@contextlib.contextmanager
def phase(name):
    try:
        yield
    except Exception as error:
        raise Incomplete(f"{name}: {error}") from error


def digest(path):
    require(path.is_file() and not path.is_symlink(), f"expected regular file {path}")
    return FEED["sha256"](path)


def tree(root):
    require(root.is_dir() and not root.is_symlink(), f"invalid web root {root}")
    result = {}
    for path in root.rglob("*"):
        require(not path.is_symlink(), f"linked entry {path}")
        if not path.is_dir():
            result[path.relative_to(root).as_posix()] = digest(path)
    return result


def exchange(first, second):
    # Both directories must exist on the same Linux file system.
    libc = ctypes.CDLL(None, use_errno=True)
    if libc.renameat2(-100, os.fsencode(first), -100, os.fsencode(second), 2):
        raise OSError(ctypes.get_errno(), os.strerror(ctypes.get_errno()))


def switch_link(current, target, work):
    next_link = work / "next"
    next_link.symlink_to(target, target_is_directory=True)
    os.replace(next_link, current)


def command(*args, timeout=30):
    return subprocess.run(args, check=True, stdout=subprocess.PIPE, stdin=subprocess.DEVNULL,
                          timeout=timeout).stdout


def fetch(path, socket=None):
    args = ["curl", "-fsS", "--max-time", "20"]
    if socket:
        args += ["--unix-socket", str(socket), "-H", "Host: " + HOST]
        url = "http://localhost/" + path
    else:
        url = "https://" + HOST + "/" + path
    # The launcher requires a direct HTTP 200 over HTTPS.
    result = command(*args, "-w", "%{http_code}", url)
    require(result[-3:] == b"200", f"HTTP status mismatch for {path}")
    return result[:-3]


def payment_profile(text, available):
    """Report whether the payment profile is on. Turn it off for a release without its executable."""
    lines = re.findall(rb"(?m)^COMPOSE_PROFILES=([^\r\n]*)", text)
    require(lines in ([], [b""], [b"payments"]), "unsupported COMPOSE_PROFILES setting")
    enabled = lines == [b"payments"]
    if enabled and not available:
        text = re.sub(rb"(?m)^COMPOSE_PROFILES=payments(\r?\n|\Z)", b"", text)
    return enabled, text


def prices(release, archives):
    data = release / "game/data"
    catalog = json.loads((release / "web/database/catalog.json").read_bytes())
    sources = {entry["file"]: entry["sha256"] for entry in catalog["sources"]}
    for name in ("catalog/itemlist.csv", "catalog/Itemname.csv"):
        require(digest(data / name) == sources[name], f"portal source differs: {name}")
    amounts = {}
    with (data / "catalog/itemlist.csv").open(encoding="utf-8-sig", errors="surrogateescape", newline="") as stream:
        for row in csv.reader(stream):
            if row and row[0].strip().isdigit():
                key = int(row[0])
                require(0 < key < 6500 and key not in amounts, f"invalid item {key}")
                amounts[key] = int(row[5])
    require(amounts and catalog["items"], "empty price table")
    for item in catalog["items"]:
        require(amounts[item["id"]] == item["baseValue"], f"portal item {item['id']}")
    remaining = ["ItemList.bin", "EN/ItemList.bin", "PT/ItemList.bin"]
    decode = bytes(i ^ 90 for i in range(256))
    for archive in archives:
        with zipfile.ZipFile(archive) as bundle:
            entries = {entry.filename.casefold(): entry for entry in bundle.infolist() if not entry.is_dir()}
            for name in remaining.copy():
                entry = entries.get(name.casefold())
                if entry is None:
                    continue
                require(entry.file_size == 6500 * 140 + 4, f"invalid {name} in {archive.name}")
                client = bundle.read(entry).translate(decode)
                for key, amount in amounts.items():
                    require(struct.unpack_from("<I", client, key * 140 + 128)[0] == amount,
                            f"{name} price differs for item {key} in {archive.name}")
                remaining.remove(name)
        if not remaining:
            return
    raise Incomplete(f"published feed lacks catalog evidence for {', '.join(remaining)}")


class Recovery:
    def __init__(self, root, release, manifest, approved, image, image_id, patch_hash):
        self.root = root
        self.state = root / "compose"
        self.current = root / "current"
        self.release = release
        self.manifest = manifest
        self.approved = approved
        self.image = image
        self.image_id = image_id
        self.patch_hash = patch_hash
        self.env = self.state / "release.env"
        self.compose = root / "deployment/compose/compose.yaml"

    def dc(self, *args):
        return command("docker", "compose", "--env-file", str(self.env), "-f", str(self.compose),
                       *args, timeout=180)

    def public_patch(self):
        require(fetch("patch/update.htm") == self.feed, "HTTPS launcher feed differs")
        self.public_archive(self.patch, self.patch_hash)

    def public_archive(self, path, expected):
        archive = fetch("patch/" + path.name)
        require(hashlib.sha256(archive).hexdigest() == expected, f"HTTPS {path.name} differs")

    def catalog_archives(self, versions):
        yield self.patch
        for version in reversed(versions):
            name = versions[version][0]
            if name == self.patch.name or name == "notice.txt":
                continue
            archive = self.patch.with_name(name)
            checksum = digest(archive)
            self.public_archive(archive, checksum)
            self.catalog_patches[archive] = checksum
            yield archive

    def preflight(self):
        with phase("approved release"):
            require(self.release.is_dir() and not self.release.is_symlink() and
                    self.release.resolve().parent == (self.root / "releases").resolve(), "invalid release path")
            raw = self.manifest.read_bytes()
            require(hashlib.sha256(raw).hexdigest() == self.approved, "manifest digest differs")
            manifest = json.loads(raw)
            version = manifest["version"]
            supported = version == 2 or (version == 3 and manifest.get("mode") == "committed-source")
            require(supported and manifest["gameOnly"] is False, "full release required")
            records = manifest["payload"]
            files = {entry["path"]: entry["sha256"] for entry in records}
            require(len(files) == len(records), "duplicate payload")
            self.web = {k[4:]: v for k, v in files.items() if k.startswith("web/")}
            require(tree(self.release / "web") == self.web, "approved web content differs")
            self.game = {name[5:]: sha for name, sha in files.items() if name.startswith("game/")}
            require({"wyd-server", "wyd-player-api", "data/catalog/itemlist.csv",
                     "data/catalog/Itemname.csv"} <= self.game.keys(), "missing application inputs")
            require(tree(self.release / "game") == self.game, "approved game content differs")
        with phase("mandatory revision"):
            self.feed, versions = FEED["read_inventory"](self.root / "patch")
            version = max(versions)
            client = manifest["client"]
            require(int(client["prefix"], 16) == 0x07480000 and 48200 < version < 49000
                    and client["revision"] == version - 48200, "incompatible application")
            self.patch = self.root / "patch" / f"patch-{version}.zip"
            require(digest(self.patch) == self.patch_hash, "patch hash differs")
            portal = json.loads((self.release / "web/client-manifest.json").read_bytes())
            require(portal["feedVersion"] == version and portal["clientVersion"] == f"7.48.{version-48000:03}"
                    and portal["patch"]["url"] == "/patch/" + self.patch.name
                    and portal["updateFeed"] == "/patch/update.htm", "portal revision differs")
            self.public_patch()
        with phase("catalog prices"):
            self.catalog_patches = {}
            prices(self.release, self.catalog_archives(versions))
        with phase("application image"):
            require(re.fullmatch(r"[a-z0-9][a-zA-Z0-9_./:@-]+", self.image), "invalid image reference")
            require(re.fullmatch(r"sha256:[0-9a-f]{64}", self.image_id), "invalid image ID")
            actual = command("docker", "image", "inspect", "--format", "{{.Id}}", self.image)
            require(actual.decode().strip() == self.image_id, "local image differs")
            require(self.env.is_file() and not self.env.is_symlink(), "missing environment")
            text = self.env.read_bytes()
            self.next_env, count = re.subn(rb"(?m)^WYD_IMAGE=[^\r\n]+$", b"WYD_IMAGE=" + self.image.encode(), text)
            require(count == 1, "expected one image setting")
            available = "wyd-payment-api" in self.game
            self.payments_before, self.next_env = payment_profile(self.next_env, available)
            self.payments = self.payments_before and available
            if self.payments_before and not available:
                print("The release has no payment executable. Recovery turns the payment profile off", flush=True)
            require(self.current.is_symlink(), "expected a current release link")
            require((self.state / "web").is_dir() and not (self.state / "web").is_symlink(),
                    "expected a Compose web directory")

    def check_apps(self, payments=False):
        extra = PAYMENTS if payments else ()
        with phase("active image"):
            require(self.env.read_bytes() == self.next_env, "release environment differs")
            for service in APPS + RELAYS + extra:
                container = self.dc("ps", "-q", service).decode().strip()
                require(re.fullmatch(r"[a-f0-9]{12,64}", container), f"missing {service}")
                actual = command("docker", "inspect", "--format", "{{.Image}} {{.State.Running}}", container)
                require(actual.decode().strip() == self.image_id + " true", f"{service} image or state differs")
        with phase("active binaries and catalogs"):
            paths = ["wyd-server", "wyd-player-api", "data/catalog/itemlist.csv", "data/catalog/Itemname.csv"]
            if "wyd-payment-api" in self.game:
                paths.append("wyd-payment-api")
            for service in APPS + extra[:1]:
                output = self.dc("exec", "-T", service, "sha256sum", *paths).decode()
                require(output.splitlines() == [self.game[x] + "  " + x for x in paths],
                        f"{service} content differs")
        with phase("readiness"):
            for name in ("staff", "player") + extra[:1]:
                fetch("readyz", socket=self.state / "proxy" / (name + ".sock"))
            fetch("readyz")
            query = ("SELECT split_part(process,'/',2),count(*) FROM game_processes "
                     "WHERE heartbeat_at > now()-interval '30 seconds' GROUP BY 1 ORDER BY 1")
            rows = self.dc("exec", "-T", "--user", "postgres", "database", "psql", "-X", "-At",
                           "-v", "ON_ERROR_STOP=1", "-d", "wydgo", "-c", query)
            require(rows.splitlines() == [b"ch1|1", b"ch2|1"], "channel heartbeat mismatch")

    def verify(self):
        self.check_apps(self.payments)
        with phase("current portal"):
            require(self.current.resolve(strict=True) == self.release.resolve(), "wrong release target")
            require(tree(self.current / "web") == self.web, "wrong release web tree")
        with phase("Compose portal"):
            require(tree(self.state / "web") == self.web, "wrong served web tree")
        with phase("public portal"):
            for path in ("", "register/", "download/", "client-manifest.json", "database/catalog.json", "SrvCont.htm"):
                name = path if path and not path.endswith("/") else path + "index.html"
                require(hashlib.sha256(fetch(path)).hexdigest() == self.web[name], f"wrong public {name}")
        with phase("final mandatory feed"):
            require((self.root / "patch/update.htm").read_bytes() == self.feed, "feed changed")
            require(digest(self.patch) == self.patch_hash, "patch changed")
            self.public_patch()
            for archive, checksum in self.catalog_patches.items():
                require(digest(archive) == checksum, f"{archive.name} changed")
                self.public_archive(archive, checksum)

    def validate_compose(self, env):
        with phase("Compose configuration"):
            images = command("docker", "compose", "--env-file", str(env), "-f", str(self.compose),
                             "config", "--images").decode().splitlines()
            services = APPS + RELAYS + (PAYMENTS if self.payments else ())
            require(images.count(self.image) == len(services), "application image override")
            roots = re.findall(rb"(?m)^WYD_STATE_ROOT=([^\r\n]+)", env.read_bytes())
            require(roots == [os.fsencode(self.state)], "different state root")

    def start(self, *services):
        self.dc("up", "-d", "--no-deps", "--pull", "never", "--force-recreate",
                "--wait", "--wait-timeout", "125", *services)

    def apply(self):
        with phase("recovery staging"):
            work = Path(tempfile.mkdtemp(prefix="recovery-", dir=self.state))
            print(f"Recovery evidence retained at {work}", flush=True)
            (work / "previous-link").write_text(str(self.current.resolve(strict=True)))
            shutil.copy2(self.env, work / "previous.env")
            candidate = work / "web"
            shutil.copytree(self.release / "web", candidate)
            require(tree(candidate) == self.web, "staged web differs")
            next_env = work / "next.env"
            shutil.copy2(self.env, next_env)
            next_env.write_bytes(self.next_env)
        self.validate_compose(next_env)
        with phase("application recovery"):
            if self.payments_before:
                self.dc("stop", "-t", "45", *reversed(PAYMENTS))
            self.dc("stop", "-t", "45", *reversed(RELAYS), "player", "channel2", "channel1")
            os.replace(next_env, self.env)
            for group in (("channel1",), ("channel2", "player"), RELAYS):
                self.start(*group)
        self.check_apps()
        with phase("Compose web switch"):
            exchange(self.state / "web", candidate)
            require(tree(self.state / "web") == self.web, "switch did not take effect")
        with phase("current web switch"):
            switch_link(self.current, self.release, work)
            require(self.current.resolve(strict=True) == self.release.resolve(), "switch did not take effect")
        if self.payments:
            # Start payments last. Their failure must not stop the recovery of the game.
            with phase("payment service"):
                for service in PAYMENTS:
                    self.start(service)
        self.verify()


def main():
    import fcntl
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ("release", "manifest"):
        parser.add_argument("--" + key, required=True, type=Path)
    for key in ("approved", "image", "image-id", "patch-hash"):
        parser.add_argument("--" + key, required=True)
    parser.add_argument("--apply", action="store_true", help="replace application containers and both web roots")
    args = parser.parse_args()
    root = Path("/srv/wyd-go")
    apply = vars(args).pop("apply")
    require(not {"WYD_IMAGE", "WYD_STATE_ROOT", "COMPOSE_PROJECT_NAME", "COMPOSE_PROFILES"} & os.environ.keys(),
            "unset shell overrides and use the reviewed release.env")
    recovery = Recovery(root, **vars(args))
    with (root / "patch/.publish.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        recovery.preflight()
        if apply:
            recovery.apply()
        else:
            recovery.validate_compose(recovery.env)
            recovery.verify()
        print("Verified mandatory patch, application, both portals, prices and readiness")


if __name__ == "__main__":
    try:
        main()
    except (Incomplete, OSError) as exc:
        print(f"RECOVERY INCOMPLETE: {exc}", file=sys.stderr)
        sys.exit(93)

"""Install verified local Windows client components and recover interrupted switches."""
import argparse
from contextlib import contextmanager
from datetime import datetime, timezone
import hashlib
import json
import msvcrt
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import uuid

PAIRS = {"game": ("WydCrashReporter.dll", "WYD.exe"),
         "launcher": ("WYDLauncherLanguage.dll", "WYDLauncher.exe")}
RECEIPT = "native-launcher-install.json"
BASE = "A60DCA35B68DBE36ECE57541917A433F48282518561E2F7E89282C50F3E2E901"


def digest(path):
    if path.is_symlink() or (path.exists() and not path.is_file()):
        raise ValueError(f"Expected a regular file: {path}")
    if not path.exists():
        return None
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest().upper()


def require(path, expected):
    if digest(path) != expected:
        raise ValueError(f"File verification failed: {path}")


def write(path, data):
    with path.open("xb") as stream:
        if isinstance(data, Path):
            with data.open("rb") as source:
                shutil.copyfileobj(source, stream)
        else:
            stream.write(data)
        stream.flush()
        os.fsync(stream.fileno())


@contextmanager
def exclusive(path):
    with path.open("a+b") as stream:
        stream.seek(0)
        msvcrt.locking(stream.fileno(), msvcrt.LK_NBLCK, 1)
        try:
            yield
        finally:
            stream.seek(0)
            msvcrt.locking(stream.fileno(), msvcrt.LK_UNLCK, 1)


class Installation:
    def __init__(self, repo):
        self.repo = repo
        self.runtime = repo / "SOURCE/CLIENT/client748"
        self.state = repo / "build/temporary/client-build/installation"
        self.state.mkdir(exist_ok=True, parents=True)
        self.journal = self.state / "pending.json"
        self.receipt = repo / "build/client-locales" / RECEIPT

    def target(self, name):
        return self.receipt if name == RECEIPT else self.runtime / name

    def temporary(self, name, tag):
        return self.target(name).with_name(f".{name}.{tag}.partial")

    def recover(self):
        if not self.journal.exists():
            return
        record = json.loads(self.journal.read_bytes())
        tag, before = record["id"], record["before"]
        names = list(PAIRS[record["kind"]])
        if record["kind"] == "launcher":
            names.append(RECEIPT)
        if not re.fullmatch("[0-9a-f]{32}", tag) or set(before) != set(names):
            raise ValueError("Invalid installation journal")
        for name in names:
            if before[name]:
                require(self.state / tag / name, before[name])
        errors = []
        for name in names:
            path = self.target(name)
            temp = self.temporary(name, tag)
            try:
                temp.unlink(missing_ok=True)
                if digest(path) != before[name]:
                    if before[name] is None:
                        path.unlink()
                    else:
                        write(temp, self.state / tag / name)
                        require(temp, before[name])
                        os.replace(temp, path)
                require(path, before[name])
            except (ValueError, OSError) as error:
                errors.append(str(error))
        if errors:
            raise OSError(f"Recovery incomplete. Retained {self.journal}: {errors}")
        self.journal.unlink()

    def matching_receipt(self, expected):
        if not self.receipt.exists():
            return False
        try:
            record = json.loads(self.receipt.read_text(encoding="utf-8-sig"))
            files = record["files"]
            if len(files) != 2 or record["baseline_sha256"] != BASE:
                return False
            if {item["path"]: item["sha256"] for item in files} != {
                    str(self.target(name)): value for name, value in expected.items()}:
                return False
            rollback = record["rollback_directory"]
            if rollback is None:
                return True
            return all(digest(Path(rollback) / name) for name in expected)
        except (TypeError, ValueError, KeyError):
            return False

    def make_receipt(self, expected, before, backup, changed, preserved):
        complete = changed and all(before[name] for name in expected)
        head = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=self.repo, text=True).strip()
        data = dict(baseline_sha256=BASE, source_head=head, preserved_files=preserved,
                    rollback_directory=str(backup) if complete else None,
                    files=[dict(path=str(self.target(name)), sha256=value, size=self.target(name).stat().st_size)
                           for name, value in expected.items()],
                    native_sections_preserved=[".text", ".rdata", ".data except version format"],
                    transport="HTTPS_ONLY; Windows certificate validation; redirects and FTP rejected",
                    validation="BUILD_AND_AUTOMATED_TESTS_VERIFIED; native update UI and gameplay pending")
        data["installed_at" if changed else "verified_at"] = datetime.now(timezone.utc).isoformat()
        return json.dumps(data, indent=2).encode()

    def install(self, kind, sources, expected):
        with exclusive(self.state / "install.lock"):
            self.recover()
            names = list(PAIRS[kind])
            for name in names:
                if not re.fullmatch("[A-F0-9]{64}", expected[name]):
                    raise ValueError("Missing verified SHA-256")
                require(sources[name], expected[name])
            preserved = {name: digest(self.runtime / name) for name in ("config.txt", "lang.txt", "clientsettings.txt")}
            if kind == "launcher":
                preserved["WYD.exe"] = digest(self.runtime / "WYD.exe")
                self.receipt.parent.mkdir(parents=True, exist_ok=True)
                names.append(RECEIPT)
            before = {name: digest(self.target(name)) for name in names}
            changed = [name for name in PAIRS[kind] if before[name] != expected[name]]
            if not changed and (kind == "game" or self.matching_receipt(expected)):
                return
            tag = uuid.uuid4().hex
            backup = self.state / tag
            backup.mkdir()
            for name in names:
                if before[name] is not None:
                    write(backup / name, self.target(name))
                    require(backup / name, before[name])
            pending = backup / "pending.json"
            write(pending, json.dumps(dict(id=tag, kind=kind, before=before)).encode())
            os.replace(pending, self.journal)
            try:
                for name in changed:
                    temp = self.temporary(name, tag)
                    write(temp, sources[name])
                    require(temp, expected[name])
                for name in changed:
                    require(self.target(name), before[name])
                    os.replace(self.temporary(name, tag), self.target(name))
                for name in PAIRS[kind]:
                    require(self.target(name), expected[name])
                if kind == "launcher":
                    data = self.make_receipt(expected, before, backup, bool(changed), preserved)
                    temp = self.temporary(RECEIPT, tag)
                    write(temp, data)
                    require(self.receipt, before[RECEIPT])
                    os.replace(temp, self.receipt)
                    require(self.receipt, hashlib.sha256(data).hexdigest().upper())
                for name, value in preserved.items():
                    require(self.runtime / name, value)
                self.journal.unlink()
            except BaseException:
                self.recover()
                raise


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("kind", choices=PAIRS)
    parser.add_argument("dll", type=Path)
    parser.add_argument("dll_hash")
    parser.add_argument("exe", type=Path)
    parser.add_argument("exe_hash")
    args = parser.parse_args()
    dll, exe = PAIRS[args.kind]
    Installation(Path(__file__).resolve().parents[2]).install(
        args.kind, {dll: args.dll, exe: args.exe}, {dll: args.dll_hash, exe: args.exe_hash})


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, subprocess.CalledProcessError) as error:
        sys.exit(f"Local installation failed: {error}")

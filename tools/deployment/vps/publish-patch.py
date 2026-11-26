"""Validate and publish a launcher patch while the caller holds the feed lock."""

import hashlib
import os
from pathlib import Path
import re
import shutil
import sys
import tempfile
import zipfile


def read_versions(feed):
    lines = feed.decode("ascii").splitlines()
    if not lines or lines[0] != "[WYD]":
        raise ValueError("Invalid launcher feed header")
    versions = {}
    for line in lines[1:]:
        words = line.split()
        if not words:
            continue
        if words[0] == "NOTIC" and len(words) == 4 and all(w.isdecimal() for w in words[1:3]):
            continue
        if len(words) < 2 or not words[0].isdecimal():
            raise ValueError("Invalid launcher feed entry")
        version = int(words[0])
        if version in versions:
            raise ValueError("Repeated launcher feed version")
        versions[version] = words[1:]
    return versions


def sha256(path):
    with path.open("rb") as content:
        return hashlib.file_digest(content, "sha256").hexdigest()


def sync_directory(path):
    if hasattr(os, "O_DIRECTORY"):
        fd = os.open(path, os.O_RDONLY | os.O_DIRECTORY)
        try:
            os.fsync(fd)
        finally:
            os.close(fd)


def prepare_public_file(path, content):
    with path.open("xb") as target:
        target.write(content)
        os.chmod(path, 0o644)
        target.flush()
        os.fsync(target.fileno())


def verify_archive(path):
    protected = {"config.txt", "clientsettings.txt", "lang.txt", "wydlauncher.exe", "wydlauncherlanguage.dll", "update.dat"}
    with zipfile.ZipFile(path) as archive:
        entries = set()
        for entry in archive.infolist():
            name = entry.filename.removesuffix("/")
            if (not re.fullmatch(r"[A-Za-z0-9._ -]+(?:/[A-Za-z0-9._ -]+)*", name)
                    or any(part in (".", "..") for part in name.split("/"))
                    or name.casefold() in protected
                    or name.casefold() in entries):
                raise ValueError(f"Invalid or repeated archive path: {entry.filename!r}")
            entries.add(name.casefold())
        if not entries or archive.testzip() is not None:
            raise ValueError("Empty or damaged ZIP archive")


def publish(root, source, digest):
    name = source.name
    patch = re.fullmatch(r"patch-(\d{5})\.zip", name, re.ASCII)
    if not patch or not re.fullmatch(r"[0-9a-f]{64}", digest) or not source.is_file() or source.is_symlink():
        raise ValueError("Invalid patch upload")
    version = int(patch[1])
    if not 48002 <= version <= 49999:
        raise ValueError("Patch version is outside the current release line")

    feed = root / "update.htm"
    existing = root / name
    original = feed.read_bytes()
    versions = read_versions(original)
    listed = version in versions
    if listed and versions[version] != [name]:
        raise ValueError("The feed already uses this version for a different payload")
    if not listed and version <= max(versions, default=0):
        raise ValueError("The patch version must increase")

    with tempfile.TemporaryDirectory(dir=root, prefix=".publish-") as directory:
        temporary = Path(directory)
        archive = temporary / "archive.partial"
        with source.open("rb") as upload, archive.open("xb") as copy:
            shutil.copyfileobj(upload, copy)
            os.chmod(archive, 0o644)
            copy.flush()
            os.fsync(copy.fileno())
        if sha256(archive) != digest:
            raise ValueError("Uploaded ZIP digest does not match the local archive")
        verify_archive(archive)

        existing_matches = existing.is_file() and not existing.is_symlink() and sha256(existing) == digest
        if listed:
            if not existing_matches:
                raise ValueError("The published ZIP is missing or has different bytes")
            return f"{name} already published with the expected digest"
        if os.path.lexists(existing) and not existing_matches:
            raise ValueError("An archive with different bytes already uses this version")

        newline = b"\r\n" if b"\r\n" in original else b"\n"
        separator = b"" if original.endswith(b"\n") else newline
        candidate = original + separator + f"{version} {name}".encode("ascii") + newline
        if len(candidate) >= 8000:
            raise ValueError("The feed would exceed the launcher read limit")
        next_feed, backup = temporary / "feed", temporary / "previous"
        prepare_public_file(next_feed, candidate)
        prepare_public_file(backup, original)
        os.replace(backup, root / ".update.htm.previous")
        installed = False
        try:
            if not existing_matches:
                os.link(archive, existing)
                installed = True
            sync_directory(root)
            os.replace(next_feed, feed)
        except OSError:
            if installed and feed.read_bytes() == original:
                existing.unlink()
            raise
        sync_directory(root)
    return f"Published {name} (SHA-256 {digest})"


if __name__ == "__main__":
    try:
        print(publish(Path(sys.argv[1]), Path(sys.argv[2]), sys.argv[3]))
    except (OSError, ValueError, zipfile.BadZipFile, RuntimeError) as error:
        sys.exit(str(error))

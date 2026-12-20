"""Check an expanded native release against the independently approved manifest digest."""
import hashlib
import json
import os
from pathlib import Path
import sys


def digest(path):
    h = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            h.update(block)
    return h.hexdigest()


def check_file(path, entry):
    if (path.is_symlink() or not path.is_file() or path.stat().st_size != entry["size"]
            or digest(path) != entry["sha256"]):
        raise ValueError(f"Release file mismatch: {path}")


def check(stage, mode, approved):
    path = stage / "release-manifest.json"
    if path.is_symlink() or not path.is_file():
        raise ValueError("Missing release manifest")
    raw = path.read_bytes()
    if hashlib.sha256(raw).hexdigest() != approved:
        raise ValueError("Expected the approved release manifest SHA-256")
    manifest = json.loads(raw)
    if (manifest["version"] != 3 or manifest["mode"] != "committed-source"
            or mode not in ("full", "game-only") or manifest["gameOnly"] is not (mode == "game-only")):
        raise ValueError("Release mode or manifest version mismatch")
    archive = manifest["archive"]
    if archive["path"] != "release.tar.gz":
        raise ValueError("Unexpected archive name")
    check_file(stage / "release.tar.gz", archive)
    checksum = stage / "release.sha256"
    if (checksum.is_symlink() or not checksum.is_file()
            or checksum.read_bytes() != f'{archive["sha256"]}  release.tar.gz\n'.encode("ascii")):
        raise ValueError("Archive checksum record mismatch")
    database_test = stage / "playerportal.test"
    test_entry = manifest.get("databaseTest")
    if mode == "full":
        if not isinstance(test_entry, dict) or test_entry.get("path") != database_test.name:
            raise ValueError("Missing or invalid playerportal.test manifest entry")
        check_file(database_test, test_entry)
    elif test_entry is not None or database_test.exists() or database_test.is_symlink():
        raise ValueError("Unexpected playerportal.test in game-only release")
    entries = manifest["configuration"]
    expected = {entry["path"]: entry for entry in entries}
    config = stage / "config"
    if not expected or len(expected) != len(entries) or config.is_symlink() or not config.is_dir():
        raise ValueError("Invalid configuration inventory")
    pending = [config]
    while pending:
        for item in pending.pop().iterdir():
            name = item.relative_to(stage).as_posix()
            if item.is_symlink():
                raise ValueError(f"Unexpected link: {name}")
            if item.is_dir():
                pending.append(item)
            elif name in expected:
                check_file(item, expected.pop(name))
            else:
                raise ValueError(f"Unexpected configuration file: {name}")
    if expected:
        raise ValueError(f"Missing configuration file: {min(expected)}")


if __name__ == "__main__":
    try:
        check(Path(sys.argv[1]), sys.argv[2], os.environ.get("WYD_RELEASE_MANIFEST_SHA256", ""))
    except (ValueError, OSError, KeyError, IndexError, TypeError) as error:
        sys.exit(f"Release verification failed: {error}")

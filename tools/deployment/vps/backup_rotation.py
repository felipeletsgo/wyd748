"""Rotate local backups only after a matching independent restore rehearsal."""

import argparse
from datetime import datetime, timedelta, timezone
import json
import os
from pathlib import Path
import re
import subprocess
import sys

from backup_offsite import ARCHIVE, OBJECT, require_retention, verify_files
from backup_recovery import replica_identity, utc_now


def read_receipt(path):
    if path.is_symlink() or not path.is_file():
        raise ValueError(f"Missing regular receipt: {path.name}")
    return json.loads(path.read_bytes())


def identity(receipt):
    return receipt["archive"], receipt["sha256"], receipt["manifestSha256"]


def verified_point(args, archive):
    replica = read_receipt(archive.with_suffix(".offsite.json"))
    manifest = archive.with_suffix(".manifest.json")
    if archive.is_symlink() or manifest.is_symlink() or not manifest.is_file():
        raise ValueError("Invalid backup files")
    expected = (archive.name, *verify_files(archive, manifest))
    key = re.fullmatch(OBJECT, replica["key"])
    if (identity(replica) != expected or replica["bucket"] != args.bucket or not key
            or key.groups() != (archive.name, replica["encryptedSha256"])):
        raise ValueError("Independent receipt differs from the local recovery point")
    return replica


def rotation_plan(args):
    if args.minimum < 1 or args.days < 1:
        raise ValueError("Retention requires positive age and recovery point limits")
    latest = read_receipt(args.status / "status.json")
    replication = read_receipt(args.status / "offsite.json")
    if args.restore.with_suffix(".pending").exists():
        raise ValueError("Recovery rehearsal is pending or failed")
    restore = read_receipt(args.restore)
    if identity(latest) != identity(replication) or identity(latest) != identity(restore):
        raise ValueError("Latest backup, replication and restore do not agree")
    if restore["replicaSha256"] != replica_identity(replication):
        raise ValueError("Recovery rehearsal used a different independent version")
    if restore["verifiedTables"] < 1 or restore["restoredAccounts"] < 0 or restore["seconds"] < 0:
        raise ValueError("Restore receipt is incomplete")
    archives = sorted((p for p in args.directory.glob("*.dump") if re.fullmatch(ARCHIVE, p.name)), reverse=True)
    if not archives or archives[0].name != latest["archive"]:
        raise ValueError("Latest backup lacks matching receipts")
    cutoff = utc_now() - timedelta(days=args.days)
    retained = 0
    remove = []
    for archive in archives:
        if not archive.with_suffix(".offsite.json").exists():
            if archive == archives[0]:
                raise ValueError("Latest backup lacks an independent version")
            continue
        replica = verified_point(args, archive)
        if archive == archives[0] and replica != replication:
            raise ValueError("Latest independent version differs from receipt")
        if retained < args.minimum:
            require_retention(args, replica["key"], replica["versionId"])
            retained += 1
            continue
        created = datetime.strptime(archive.name, "wydgo-%Y%m%dT%H%M%SZ.dump").replace(tzinfo=timezone.utc)
        if created < cutoff and not archive.with_suffix(".keep").exists():
            remove.append(archive)
    if retained < args.minimum:
        raise ValueError("Insufficient verified independent recovery points")
    return remove


def main():
    import fcntl

    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--restore", type=Path, required=True)
    parser.add_argument("--minimum", type=int, required=True)
    parser.add_argument("--days", type=int, required=True)
    parser.add_argument("--apply", action="store_true")
    args = parser.parse_args()
    args.directory = Path("/var/backups/wyd-go")
    args.status = Path("/var/lib/wyd-go-backup")
    args.bucket = os.environ["WYD_BACKUP_BUCKET"]
    args.owner = os.environ["WYD_BACKUP_BUCKET_OWNER"]
    with (args.directory / ".backup.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        result = subprocess.run(["systemctl", "show", "--property=Result", "--value", "wyd-backup.service"],
                                check=True, capture_output=True, text=True)
        if result.stdout.strip() != "success":
            raise ValueError("The last backup service execution failed")
        rotate(args)


def rotate(args):
    archives = rotation_plan(args)
    for pending in sorted(args.directory.glob("*.dump.pruning")):
        if not re.fullmatch(ARCHIVE, pending.with_suffix("").name):
            continue
        print(f"Interrupted backup removal: {pending.name}")
        if args.apply:
            finish_removal(pending)
    for archive in archives:
        print(f"Expired local backup: {archive.name}")
        if args.apply:
            remove_point(archive)


def protected_point(archive):
    marker = archive.with_suffix(".keep")
    return marker.is_symlink() or marker.exists()


def remove_point(archive):
    if protected_point(archive):
        return
    pending = archive.with_suffix(".dump.pruning")
    if archive.is_symlink() or not archive.is_file() or pending.is_symlink() or pending.exists():
        raise ValueError(f"Cannot stage backup removal: {archive.name}")
    archive.rename(pending)
    finish_removal(pending)


def finish_removal(pending):
    archive = pending.with_suffix("")
    if protected_point(archive):
        return
    if pending.is_symlink() or not pending.is_file() or archive.is_symlink() or archive.exists():
        raise ValueError(f"Cannot resume backup removal: {pending.name}")
    archive.with_suffix(".manifest.json").unlink(missing_ok=True)
    archive.with_suffix(".offsite.json").unlink(missing_ok=True)
    pending.unlink()


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError, subprocess.CalledProcessError) as error:
        sys.exit(str(error))

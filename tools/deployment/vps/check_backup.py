"""Run from an independent monitor. Exit 2 on failed backup or recovery."""

import argparse
from datetime import datetime, timedelta, timezone
import json
from pathlib import Path
import re
import subprocess
import sys


def read_host(alias, identity, command):
    result = subprocess.run([
        "ssh", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes",
        "-o", "IdentitiesOnly=yes", "-o", "ConnectTimeout=10", "-i", str(identity),
        "--", alias, command,
    ], capture_output=True, timeout=25, check=True)
    return result.stdout.decode("utf-8").strip()


CLOCK_SKEW = timedelta(minutes=2)  # between this monitor and the server


def validate_receipt(receipt, hours, now):
    age = now - datetime.fromisoformat(receipt["at"].replace("Z", "+00:00"))
    if age < -CLOCK_SKEW or age > timedelta(hours=hours):
        raise ValueError("receipt outside the allowed age")
    for field in ("sha256", "manifestSha256"):
        if not re.fullmatch("[0-9a-f]{64}", receipt[field]):
            raise ValueError("invalid archive or manifest digest")
    if not re.fullmatch(r"wydgo-[0-9]{8}T[0-9]{6}Z\.dump", receipt["archive"]):
        raise ValueError("invalid archive name")
    point = datetime.strptime(receipt["archive"], "wydgo-%Y%m%dT%H%M%SZ.dump").replace(tzinfo=timezone.utc)
    if not -CLOCK_SKEW <= now - point <= timedelta(hours=hours):
        raise ValueError("recovery point outside the allowed age")


def check(args):
    state = read_host(args.host, args.identity,
                      "systemctl is-active wyd-backup.timer && "
                      "systemctl show --property=Result --value wyd-backup.service")
    if state.splitlines() != ["active", "success"]:
        raise ValueError("backup timer or service failed")
    now = datetime.now(timezone.utc)
    latest = json.loads(read_host(args.host, args.identity, "cat /var/lib/wyd-go-backup/status.json"))
    validate_receipt(latest, args.backup_hours, now)
    if latest["bytes"] < 1:
        raise ValueError("empty database backup")
    replica = json.loads(read_host(args.host, args.identity, "cat /var/lib/wyd-go-backup/offsite-status.json"))
    validate_receipt(replica, args.backup_hours, now)
    if any(replica[key] != latest[key] for key in ("archive", "sha256", "manifestSha256")):
        raise ValueError("independent replica does not match the latest backup")
    if not re.fullmatch("[0-9a-f]{64}", replica["replicaSha256"]):
        raise ValueError("invalid independent version identity")
    if datetime.fromisoformat(replica["retainUntil"].replace("Z", "+00:00")) <= now:
        raise ValueError("independent replica retention has expired")
    if args.restore.with_suffix(".pending").exists():
        raise ValueError("latest recovery rehearsal has not completed successfully")
    restore = json.loads(args.restore.read_bytes())
    validate_receipt(restore, args.restore_hours, now)
    if (restore["verifiedTables"] < 1 or restore["restoredAccounts"] < 0 or restore["seconds"] < 0
            or not re.fullmatch("[0-9a-f]{64}", restore.get("replicaSha256", ""))):
        raise ValueError("missing independent restore evidence")
    if restore["archive"] > latest["archive"]:
        raise ValueError("backup host receipt predates the recovery point")
    if restore["archive"] == latest["archive"]:
        if any(restore[key] != latest[key] for key in ("sha256", "manifestSha256")):
            raise ValueError("restored archive or manifest differs from backup")
        if restore["replicaSha256"] != replica["replicaSha256"]:
            raise ValueError("restore used a different independent version")
    result = f"backup {latest['archive']}, independent restore {restore['archive']}"
    if args.wal_minutes:
        result += check_wal(args, now)
    return result


def check_wal(args, now):
    """The host updates this receipt only when each WAL file since the base is in independent storage."""
    state = json.loads(read_host(args.host, args.identity, "cat /var/lib/wyd-go-backup/pitr-status.json"))
    base = state["base"]
    for name, receipt, limit in (("WAL archive", state, timedelta(minutes=args.wal_minutes)),
                                 ("base backup", base, timedelta(hours=args.base_hours))):
        if not -CLOCK_SKEW <= now - datetime.fromisoformat(receipt["at"].replace("Z", "+00:00")) <= limit:
            raise ValueError(f"{name} outside the allowed age. Read the journal of its service")
    if datetime.fromisoformat(base["retainUntil"].replace("Z", "+00:00")) <= now:
        raise ValueError("base backup retention has expired")
    return f", WAL through {state['through']}"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--host", required=True)
    parser.add_argument("--identity", type=Path, required=True)
    parser.add_argument("--restore", type=Path, required=True)
    parser.add_argument("--backup-hours", type=int, required=True)
    parser.add_argument("--restore-hours", type=int, required=True)
    parser.add_argument("--wal-minutes", type=int, help="Also check point-in-time recovery")
    parser.add_argument("--base-hours", type=int)
    args = parser.parse_args()
    if bool(args.wal_minutes) != bool(args.base_hours):
        parser.error("Use --wal-minutes and --base-hours together")
    try:
        result = check(args)
    except (OSError, ValueError, KeyError, TypeError, AttributeError, subprocess.SubprocessError) as error:
        print(f"CRITICAL - WYD backup: {error}")
        return 2
    print(f"OK - WYD {result}")
    return 0


if __name__ == "__main__":
    sys.exit(main())

"""Bind each PostgreSQL dump to the rows in its source snapshot."""

import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import signal
import subprocess
import sys
import tempfile


MANIFEST_SQL = r"""
SET client_encoding TO 'UTF8';
SET search_path TO pg_catalog;
SET TimeZone TO 'UTC';
SET DateStyle TO 'ISO, YMD';
SET IntervalStyle TO 'postgres';
SET extra_float_digits TO 3;
SET bytea_output TO 'hex';
SELECT format(
    $query$
    SELECT 'T' || %L;
    COPY (
        SELECT encode(sha256(convert_to(to_jsonb(r)::text, 'UTF8')), 'hex')
               COLLATE "C" AS digest
        FROM ONLY %I.%I AS r
        ORDER BY digest
    ) TO STDOUT
    $query$,
    encode(convert_to(jsonb_build_array(n.nspname, c.relname)::text, 'UTF8'), 'hex'),
    n.nspname, c.relname
)
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('r', 'm') AND c.relpersistence <> 't'
  AND n.nspname NOT IN ('pg_catalog', 'information_schema')
  AND left(n.nspname, 3) <> 'pg_'
ORDER BY n.nspname COLLATE "C", c.relname COLLATE "C"
\gexec
COMMIT;
"""


def pg_command(args, tool, database):
    binary = f"{args.bin_dir}/{tool}" if args.bin_dir else tool
    command = [*args.command_prefix, binary]
    if args.port:
        command += ["--port", args.port]
    if args.user:
        command += ["--username", args.user]
    command.append("--no-password")
    if database:
        command += ["--dbname", database]
    return command


def psql(args, database):
    return [*pg_command(args, "psql", database), "-XqAt", "-v", "ON_ERROR_STOP=1"]


def database_manifest(args, database, snapshot=None):
    sql = "BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;\n"
    if snapshot:
        if not re.fullmatch(r"[0-9A-Fa-f]+-[0-9A-Fa-f]+-[0-9]+", snapshot):
            raise ValueError("Invalid exported snapshot ID")
        sql += f"SET TRANSACTION SNAPSHOT '{snapshot}';\n"
    tables = {}
    table = None
    with tempfile.TemporaryFile() as input_sql:
        input_sql.write((sql + MANIFEST_SQL).encode("ascii"))
        input_sql.seek(0)
        with subprocess.Popen(psql(args, database), stdin=input_sql, stdout=subprocess.PIPE) as process:
            try:
                for line in process.stdout:
                    value = line.rstrip(b"\r\n")
                    if re.fullmatch(rb"T[0-9a-f]+", value):
                        if table is not None:
                            tables[table] = {"count": count, "sha256": digest.hexdigest()}
                        schema, name = json.loads(bytes.fromhex(value[1:].decode("ascii")))
                        table = json.dumps([schema, name], ensure_ascii=False, separators=(",", ":"))
                        if table in tables:
                            raise ValueError("Duplicate table in database manifest")
                        count, digest = 0, hashlib.sha256()
                    elif table is not None and re.fullmatch(rb"[0-9a-f]{64}", value):
                        count += 1
                        digest.update(value)
                    else:
                        raise ValueError("Invalid database manifest output")
                if process.wait():
                    raise ValueError("PostgreSQL did not complete the database manifest")
            finally:
                if process.poll() is None:
                    process.kill()
    if table is None:
        raise ValueError("Database manifest contains no tables")
    tables[table] = {"count": count, "sha256": digest.hexdigest()}
    return tables


def utc_now():
    return datetime.now(timezone.utc)


def file_digest(path):
    with path.open("rb") as content:
        return hashlib.file_digest(content, "sha256").hexdigest()


def write_json(path, data, mode):
    file = tempfile.NamedTemporaryFile(mode="w", encoding="utf-8", dir=path.parent, delete=False)
    staging = Path(file.name)
    try:
        with file:
            json.dump(data, file, ensure_ascii=False, sort_keys=True, separators=(",", ":"))
            file.write("\n")
            file.flush()
            os.fsync(file.fileno())
        staging.chmod(mode)
        staging.replace(path)
    finally:
        staging.unlink(missing_ok=True)


def capture(args):
    at = utc_now()
    name = f"wydgo-{at:%Y%m%dT%H%M%SZ}.dump"
    backup = args.directory / name
    metadata = backup.with_suffix(".manifest.json")
    if backup.exists() or metadata.exists():
        raise ValueError("Backup name already exists")
    with tempfile.TemporaryDirectory(prefix=".wydgo-", dir=args.directory) as work:
        dump = Path(work) / name
        with subprocess.Popen(psql(args, args.database), stdin=subprocess.PIPE, stdout=subprocess.PIPE) as exporter:
            try:
                exporter.stdin.write(b"BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;\nSELECT pg_export_snapshot();\n")
                exporter.stdin.flush()
                snapshot = exporter.stdout.readline().strip().decode("ascii")
                if not re.fullmatch(r"[0-9A-Fa-f]+-[0-9A-Fa-f]+-[0-9]+", snapshot):
                    raise ValueError("PostgreSQL did not export a usable snapshot")
                with dump.open("xb") as payload:
                    subprocess.run([*pg_command(args, "pg_dump", args.database), "--format=custom", "--snapshot", snapshot],
                                   stdout=payload, check=True)
                    payload.flush()
                    os.fsync(payload.fileno())
                tables = database_manifest(args, args.database, snapshot)
                exporter.stdin.close()
                if exporter.wait():
                    raise ValueError("PostgreSQL did not complete the source snapshot")
            finally:
                if exporter.poll() is None:
                    exporter.kill()
        with dump.open("rb") as payload:
            restore = pg_command(args, "pg_restore", None)
            subprocess.run([*restore, "--list"], stdin=payload, stdout=subprocess.DEVNULL, check=True)
        checksum = file_digest(dump)
        manifest = dump.with_suffix(".manifest.json")
        write_json(manifest, {"version": 1, "archive": name, "archiveSha256": checksum, "tables": tables}, 0o600)
        # Both staging files share the destination filesystem. A link claims
        # a complete file atomically and fails if another job owns the name.
        published = False
        try:
            os.link(manifest, metadata)
            os.link(dump, backup)
            published = True
        finally:
            if (not published and metadata.exists() and metadata.samefile(manifest)
                    and not (backup.exists() and backup.samefile(dump))):
                metadata.unlink()
        args.status_directory.mkdir(mode=0o755, parents=True, exist_ok=True)
        write_json(args.status_directory / "status.json", {
            "at": at.strftime("%Y-%m-%dT%H:%M:%SZ"), "archive": name,
            "bytes": backup.stat().st_size, "sha256": checksum, "manifestSha256": file_digest(metadata),
        }, 0o644)
    print(f"Verified PostgreSQL backup saved: {name}")


def replica_identity(receipt):
    fields = [receipt.get(key) for key in ("bucket", "key", "versionId")]
    if not all(isinstance(value, str) and value for value in fields):
        raise ValueError("Incomplete independent backup identity")
    return hashlib.sha256(json.dumps(fields, separators=(",", ":")).encode("utf-8")).hexdigest()


def restore(args):
    if args.database != "wyd_restore_validation":
        raise ValueError("Restore requires the disposable wyd_restore_validation database")
    approved = json.loads(args.approved_receipt.read_bytes())
    metadata = args.archive.with_suffix(".manifest.json").read_bytes()
    manifest_digest = hashlib.sha256(metadata).hexdigest()
    if approved["archive"] != args.archive.name or approved["manifestSha256"] != manifest_digest:
        raise ValueError("Backup name or manifest differs from the approved receipt")
    manifest = json.loads(metadata)
    if manifest["version"] != 1 or manifest["archive"] != args.archive.name:
        raise ValueError("Backup manifest does not bind this archive name")
    replica_digest = None
    if approved.keys() & {"bucket", "key", "versionId"}:
        replica_digest = replica_identity(approved)
    with args.archive.open("rb") as payload:
        digest = hashlib.file_digest(payload, "sha256").hexdigest()
        if digest != approved["sha256"]:
            raise ValueError("Backup archive digest differs from the approved receipt")
        if digest != manifest["archiveSha256"]:
            raise ValueError("Backup archive digest differs from source manifest")
        payload.seek(0)
        subprocess.run([*pg_command(args, "pg_restore", args.database),
                        "--role=wyd_game", "--no-owner", "--exit-on-error"], stdin=payload, check=True)
        payload.seek(0)
        if hashlib.file_digest(payload, "sha256").hexdigest() != digest:
            raise ValueError("Backup archive changed during restore")
    restored = database_manifest(args, args.database)
    expected = manifest["tables"]
    different = sorted(key for key in restored.keys() | expected.keys() if restored.get(key) != expected.get(key))
    if different:
        raise ValueError(f"Restored table counts or content differ: {', '.join(different)}")
    evidence = {
        "archive": args.archive.name, "sha256": digest,
        "manifestSha256": manifest_digest, "verifiedTables": len(restored),
    }
    if replica_digest is not None:
        evidence["replicaSha256"] = replica_digest
    write_json(args.evidence, evidence, 0o600)


def record(args):
    evidence = json.loads(args.evidence.read_bytes())
    evidence.update(at=utc_now().strftime("%Y-%m-%dT%H:%M:%SZ"),
                    restoredAccounts=args.accounts, seconds=args.seconds)
    args.status_directory.mkdir(mode=0o755, parents=True, exist_ok=True)
    write_json(args.status_directory / "restore.json", evidence, 0o644)


def stop_capture(signum, _frame):
    sys.exit(128 + signum)


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bin-dir")
    parser.add_argument("--port")
    parser.add_argument("--user")
    parser.add_argument("--command-prefix", action="append", default=[])
    subcommands = parser.add_subparsers(dest="operation", required=True)
    backup = subcommands.add_parser("capture")
    backup.add_argument("database")
    backup.add_argument("directory", type=Path)
    backup.add_argument("status_directory", type=Path)
    validation = subcommands.add_parser("restore")
    validation.add_argument("database", choices=["wyd_restore_validation"])
    validation.add_argument("archive", type=Path)
    validation.add_argument("evidence", type=Path)
    validation.add_argument("--approved-receipt", required=True, type=Path)
    receipt = subcommands.add_parser("record")
    receipt.add_argument("evidence", type=Path)
    receipt.add_argument("status_directory", type=Path)
    receipt.add_argument("accounts", type=int)
    receipt.add_argument("seconds", type=int)
    args = parser.parse_args()
    if args.operation == "capture":
        signal.signal(signal.SIGTERM, stop_capture)
    try:
        {"capture": capture, "restore": restore, "record": record}[args.operation](args)
    except (OSError, ValueError, KeyError, subprocess.CalledProcessError) as error:
        sys.exit(str(error))


if __name__ == "__main__":
    main()

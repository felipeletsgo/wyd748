"""Encrypt verified backups and retain exact versions in an independent bucket."""

import argparse
import base64
from datetime import datetime, timedelta
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile

from backup_recovery import file_digest, replica_identity, utc_now, write_json


ARCHIVE = r"wydgo-[0-9]{8}T[0-9]{6}Z\.dump"
OBJECT = rf"wydgo/({ARCHIVE})\.([0-9a-f]{{64}})\.tar\.age"
S3_PUT_LIMIT = 5_000_000_000


def s3(args, operation, *arguments):
    result = subprocess.run([
        "aws", "--no-cli-pager", "--no-cli-auto-prompt", "--output", "json",
        "s3api", operation, "--bucket", args.bucket, "--expected-bucket-owner", args.owner,
        *arguments,
    ], stdout=subprocess.PIPE, check=True)
    return json.loads(result.stdout)


def require_retention(args, key, version):
    if not version or version == "null":
        raise ValueError("Off-site backup requires an object version")
    response = s3(args, "get-object-retention", "--key", key, "--version-id", version)["Retention"]
    until = datetime.fromisoformat(response["RetainUntilDate"].replace("Z", "+00:00"))
    if response["Mode"] != "COMPLIANCE" or until <= utc_now():
        raise ValueError("The off-site object version lacks active compliance retention")
    return until


def verify_files(archive, manifest):
    contents = json.loads(manifest.read_bytes())
    digest = file_digest(archive)
    if contents["version"] != 1 or contents["archive"] != archive.name or contents["archiveSha256"] != digest:
        raise ValueError("Archive fails independent manifest verification")
    return digest, file_digest(manifest)


def encrypt(archive, manifest, destination, recipients):
    with destination.open("xb") as encrypted:
        with subprocess.Popen(["age", "--encrypt", "--recipients-file", str(recipients)],
                              stdin=subprocess.PIPE, stdout=encrypted) as process:
            try:
                with tarfile.open(fileobj=process.stdin, mode="w|") as bundle:
                    bundle.add(archive, arcname=archive.name, recursive=False)
                    bundle.add(manifest, arcname=manifest.name, recursive=False)
                process.stdin.close()
                if process.wait():
                    raise ValueError("Backup encryption failed")
            finally:
                if process.poll() is None:
                    process.kill()


def store_object(args, encrypted, encrypted_sha, key):
    if encrypted.stat().st_size > S3_PUT_LIMIT:
        raise ValueError("Encrypted archive exceeds the single-object upload limit")
    checksum = base64.b64encode(bytes.fromhex(encrypted_sha)).decode("ascii")
    until = (utc_now() + timedelta(days=args.retention_days)).replace(microsecond=0)
    response = s3(args, "put-object", "--key", key, "--body", str(encrypted), "--if-none-match", "*",
                  "--checksum-algorithm", "SHA256", "--checksum-sha256", checksum,
                  "--object-lock-mode", "COMPLIANCE", "--object-lock-retain-until-date", until.isoformat())
    version = response.get("VersionId")
    if response.get("ChecksumSHA256") != checksum or require_retention(args, key, version) < until:
        raise ValueError("Off-site service did not verify the encrypted payload and retention")
    return version, until


def replicate(args):
    if not re.fullmatch(ARCHIVE, args.archive.name):
        raise ValueError("Invalid backup archive name")
    manifest = args.archive.with_suffix(".manifest.json")
    if not args.archive.is_file() or not manifest.is_file() or args.archive.is_symlink() or manifest.is_symlink():
        raise ValueError("Off-site upload requires a regular archive and manifest")
    archive_sha, manifest_sha = verify_files(args.archive, manifest)
    with tempfile.TemporaryDirectory(prefix=".offsite-", dir=args.archive.parent) as temporary:
        encrypted = Path(temporary) / "backup.tar.age"
        encrypt(args.archive, manifest, encrypted, args.recipients)
        if verify_files(args.archive, manifest) != (archive_sha, manifest_sha):
            raise ValueError("Source backup changed during encryption")
        encrypted_sha = file_digest(encrypted)
        key = f"wydgo/{args.archive.name}.{encrypted_sha}.tar.age"
        version, until = store_object(args, encrypted, encrypted_sha, key)
    receipt = {
        "at": utc_now().isoformat(), "archive": args.archive.name, "sha256": archive_sha,
        "manifestSha256": manifest_sha, "encryptedSha256": encrypted_sha,
        "bucket": args.bucket, "key": key, "versionId": version, "retainUntil": until.isoformat(),
    }
    write_json(args.archive.with_suffix(".offsite.json"), receipt, 0o600)
    write_json(args.receipt, receipt, 0o600)
    print(f"Independent backup verified: {args.archive.name}")
    return receipt


def recover(args):
    match = re.fullmatch(OBJECT, args.key)
    if not match:
        raise ValueError("Invalid off-site backup object name")
    name, encrypted_sha = match.groups()
    require_retention(args, args.key, args.version_id)
    args.output.mkdir(mode=0o700, exist_ok=False)
    try:
        with tempfile.TemporaryDirectory(prefix=".offsite-", dir=args.output) as temporary:
            work = Path(temporary)
            encrypted = work / "backup.tar.age"
            result = s3(args, "get-object", "--key", args.key, "--version-id", args.version_id,
                        "--checksum-mode", "ENABLED", str(encrypted))
            if result.get("VersionId") != args.version_id or file_digest(encrypted) != encrypted_sha:
                raise ValueError("Downloaded backup does not match the requested version")
            bundle = work / "backup.tar"
            with bundle.open("xb") as payload:
                subprocess.run(["age", "--decrypt", "--identity", str(args.identity), str(encrypted)],
                               stdout=payload, check=True)
            archive = args.output / name
            manifest = archive.with_suffix(".manifest.json")
            with tarfile.open(bundle, mode="r:") as files:
                for expected in (archive, manifest):
                    member = files.next()
                    if member is None or not member.isfile() or member.name != expected.name:
                        raise ValueError("Recovered bundle has an unexpected member")
                    with files.extractfile(member) as source, expected.open("xb") as target:
                        shutil.copyfileobj(source, target)
                if files.next() is not None:
                    raise ValueError("Recovered bundle has extra members")
            archive_sha, manifest_sha = verify_files(archive, manifest)
            write_json(archive.with_suffix(".recovered.json"), {
                "archive": archive.name, "sha256": archive_sha, "manifestSha256": manifest_sha,
                "key": args.key, "versionId": args.version_id, "bucket": args.bucket,
            }, 0o600)
    except BaseException:
        for filename in (name, Path(name).with_suffix(".manifest.json").name):
            (args.output / filename).unlink(missing_ok=True)
        args.output.rmdir()
        raise
    print(f"Recovered verified backup: {archive.name}")


def settings():
    variables = ("WYD_BACKUP_BUCKET", "WYD_BACKUP_BUCKET_OWNER",
                 "WYD_BACKUP_AGE_RECIPIENTS", "WYD_BACKUP_RETENTION_DAYS")
    bucket, owner, recipients, retention = (os.environ.get(key) for key in variables)
    if not any((bucket, owner, recipients, retention)):
        return None
    if not all((bucket, owner, recipients, retention)):
        raise ValueError("Off-site backup configuration is incomplete")
    if not re.fullmatch(r"[0-9]{12}", owner) or int(retention) < 1:
        raise ValueError("Invalid off-site backup owner or retention")
    return argparse.Namespace(bucket=bucket, owner=owner, recipients=Path(recipients), retention_days=int(retention))


def scheduled():
    args = settings()
    if args is None:
        return
    status = Path("/var/lib/wyd-go-backup")
    capture = json.loads((status / "status.json").read_bytes())
    name = capture["archive"]
    if not re.fullmatch(ARCHIVE, name):
        raise ValueError("Invalid archive name in the local backup receipt")
    archive = Path("/var/backups/wyd-go") / name
    if verify_files(archive, archive.with_suffix(".manifest.json")) != (capture["sha256"], capture["manifestSha256"]):
        raise ValueError("Off-site backup differs from the local backup receipt")
    args.archive, args.receipt = archive, status / "offsite.json"
    receipt = replicate(args)
    monitor = {field: receipt[field] for field in ("at", "archive", "sha256", "manifestSha256", "retainUntil")}
    monitor["replicaSha256"] = replica_identity(receipt)
    write_json(status / "offsite-status.json", monitor, 0o644)


def main():
    os.umask(0o077)
    if sys.argv[1:] == ["scheduled"]:
        try:
            scheduled()
        except (OSError, ValueError, KeyError, subprocess.CalledProcessError, tarfile.TarError) as error:
            sys.exit(str(error))
        return
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bucket", required=True)
    parser.add_argument("--owner", required=True, help="Independent AWS account ID")
    actions = parser.add_subparsers(dest="action", required=True)
    upload = actions.add_parser("replicate")
    upload.add_argument("archive", type=Path)
    upload.add_argument("recipients", type=Path)
    upload.add_argument("receipt", type=Path)
    upload.add_argument("--retention-days", type=int, required=True)
    download = actions.add_parser("recover")
    download.add_argument("key")
    download.add_argument("version_id")
    download.add_argument("identity", type=Path)
    download.add_argument("output", type=Path)
    args = parser.parse_args()
    if not re.fullmatch(r"[0-9]{12}", args.owner):
        parser.error("The independent bucket owner must be a 12-digit account ID")
    try:
        if args.action == "replicate":
            if args.retention_days < 1:
                raise ValueError("Backup retention must be positive")
            replicate(args)
        else:
            recover(args)
    except (OSError, ValueError, KeyError, subprocess.CalledProcessError, tarfile.TarError) as error:
        sys.exit(str(error))


if __name__ == "__main__":
    main()

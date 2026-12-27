"""Keep encrypted base backups and WAL in Google Drive for recovery to a selected time.

PostgreSQL copies each WAL segment to a private spool through archive-wal.sh.
This program encrypts, uploads and stores the spool, and removes the plaintext.
"""

import argparse
from concurrent.futures import ThreadPoolExecutor
import contextlib
from datetime import datetime, timedelta, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import signal
import struct
import subprocess
import sys
import tarfile
import tempfile
import time

from backup_drive import CREDENTIAL, Drive, RECIPIENTS, decryption, encryption, intact, window
from backup_recovery import file_digest, pg_command, psql, stop_capture, utc_now, write_json


SEGMENT_BYTES = 16 * 1024 * 1024
BLOCK = 1024 * 1024
BASE_LIMIT = timedelta(hours=2)  # TimeoutStartSec of wyd-base-backup.service
FAILURES = OSError, EOFError, ValueError, KeyError, subprocess.CalledProcessError, tarfile.TarError
SEGMENT = r"[0-9A-F]{24}"
HISTORY = r"[0-9A-F]{8}\.history"
BASE = rf"base-([0-9]{{8}}T[0-9]{{6}}Z)-({SEGMENT})-({SEGMENT})"
# The name holds the digest of the encrypted file. A copy is verifiable without a receipt.
OBJECT = rf"({BASE}|{SEGMENT}|{HISTORY})\.([0-9a-f]{{64}})\.zst\.age"
CLUSTER_SQL = """
SELECT json_build_object(
    'system', (SELECT system_identifier::text FROM pg_control_system()),
    'timeline', (SELECT timeline_id FROM pg_control_checkpoint()),
    'mode', current_setting('archive_mode'),
    'timeout', (SELECT setting::int FROM pg_settings WHERE name = 'archive_timeout'),
    'archived', (SELECT last_archived_wal FROM pg_stat_archiver),
    'late', (SELECT count(*) FROM pg_ls_archive_statusdir()
             WHERE name LIKE '%.ready' AND modification < now() - interval '5 minutes'))
"""


def number(segment):
    return int(segment[8:16], 16) * 256 + int(segment[16:], 16)


def position(segment):
    """Order segments by timeline first. A recovery starts a new timeline that repeats numbers."""
    return int(segment[:8], 16), number(segment)


def segment_name(timeline, index):
    return f"{timeline:08X}{index // 256:08X}{index % 256:08X}"


def stored(names):
    """Map each valid stored file to its base, segment or history name."""
    return {name: match[1] for name in names if (match := re.fullmatch(OBJECT, name))}


def finished(base):
    return datetime.strptime(re.fullmatch(BASE, base)[1], "%Y%m%dT%H%M%SZ").replace(tzinfo=timezone.utc)


def cluster(args):
    result = subprocess.run([*psql(args, "postgres"), "-c", CLUSTER_SQL], stdout=subprocess.PIPE, check=True)
    live = json.loads(result.stdout)
    if live["mode"] != "on" or not 0 < live["timeout"] <= 3600:
        raise ValueError("WAL archiving is off or has no archive_timeout")
    return live


def require_space(args):
    free = shutil.disk_usage(args.directory).free // BLOCK
    if free < args.reserve:
        raise ValueError(f"Free disk space is {free} MB. The reserve is {args.reserve} MB")


def digest_of(file):
    return re.fullmatch(OBJECT, file)[5]


def publish(args, system, name, encrypted):
    """Upload first. A file in the local store always has a copy in Google Drive."""
    digest = file_digest(encrypted)
    target = f"{name}.{digest}.zst.age"
    # Google Drive has one folder for all clusters. The prefix is the PostgreSQL system identifier.
    args.drive.upload(encrypted, f"{system}.{target}", digest, "wal")
    store = args.directory / system
    store.mkdir(mode=0o700, exist_ok=True)
    os.replace(encrypted, store / target)
    return target


def segment_system(path):
    """Check that a segment is complete and matches its name. Return its cluster."""
    with path.open("rb") as content:
        header = content.read(40)
    if path.stat().st_size != SEGMENT_BYTES or len(header) != 40:
        raise ValueError(f"Incomplete WAL segment: {path.name}")
    _, _, timeline, address, _, system, size, _ = struct.unpack("<HHIQI4xQII", header)
    # The first segment of a new timeline can start with a page of the previous one.
    if (size != SEGMENT_BYTES or address != number(path.name) * SEGMENT_BYTES
            or not 0 < timeline <= int(path.name[:8], 16)):
        raise ValueError(f"WAL segment content differs from its name: {path.name}")
    return str(system)


def move_from_spool(args, path, system):
    with tempfile.TemporaryDirectory(prefix=".pitr-", dir=args.directory) as work:
        encrypted = Path(work) / "payload"
        with path.open("rb") as content, encryption(encrypted, args.recipients) as payload:
            shutil.copyfileobj(content, payload, BLOCK)
        publish(args, system, path.name, encrypted)
    path.unlink()


def verify_chain(names, base):
    """Return the last segment that can follow this base without a gap."""
    _, start, end = re.fullmatch(BASE, base).groups()
    timeline = int(start[:8], 16)
    present = {number(name) for name in stored(names).values()
               if re.fullmatch(SEGMENT, name) and int(name[:8], 16) == timeline}
    last = max([number(end), *present])
    for index in range(number(start), last + 1):
        if index not in present:
            raise ValueError(f"WAL segment {segment_name(timeline, index)} is missing. Take a new base backup, or select an earlier recovery time")
    return segment_name(timeline, last)


def ship(args):
    """Store the spool. Publish the status only when recovery is possible."""
    shipped = 0
    # Read the receipt before the spool. A base that ends during this shipment then waits for the next one.
    receipt = args.status / "pitr-base.json"
    base = json.loads(receipt.read_bytes()) if receipt.is_file() else None
    waiting = sorted(args.spool.iterdir())
    for path in waiting:
        if re.fullmatch(SEGMENT, path.name):
            move_from_spool(args, path, segment_system(path))
            shipped += 1
        elif re.fullmatch(rf"{SEGMENT}\.([0-9A-F]{{8}}\.backup|partial)", path.name):
            path.unlink()  # Recovery does not read these files.
    live = cluster(args)
    for path in waiting:
        if re.fullmatch(HISTORY, path.name):
            move_from_spool(args, path, live["system"])
            shipped += 1
    require_space(args)
    if live["late"]:
        raise ValueError(f"PostgreSQL cannot archive {live['late']} WAL files. Read the database log")
    if base is None:
        raise ValueError("No base backup exists. Take a base backup")
    name = re.fullmatch(OBJECT, base["archive"])[1]
    if base["systemId"] != live["system"] or int(re.fullmatch(BASE, name)[2][:8], 16) != live["timeline"]:
        raise ValueError("The database cluster or timeline changed. Take a new base backup")
    through = verify_chain(os.listdir(args.directory / live["system"]), name)
    # archive-wal.sh drops a segment when the disk is almost full. No later segment shows this gap yet.
    archived = live["archived"] or ""
    if (re.fullmatch(SEGMENT, archived) and int(archived[:8], 16) == live["timeline"]
            and number(archived) > number(through) and not (args.spool / archived).exists()):
        raise ValueError(f"WAL segment {archived} is missing. Take a new base backup")
    write_json(args.status / "pitr-status.json", {
        "at": utc_now().strftime("%Y-%m-%dT%H:%M:%SZ"), "base": base, "through": through}, 0o644)
    if shipped:
        print(f"Stored {shipped} WAL files. Recovery is possible through {through}")


def open_tar(stream):
    # pg_basebackup writes the manifest after the end marker of the server archive.
    return tarfile.open(fileobj=stream, mode="r|", bufsize=BLOCK, ignore_zeros=True)


class Copy:
    """Copy a stream to a second writer while a reader verifies it."""

    def __init__(self, source, sink, guard):
        self.source, self.sink, self.guard = source, sink, guard

    def read(self, size=-1):
        self.guard()
        data = self.source.read(size)
        self.sink.write(data)
        return data


def verify_base(stream):
    """Compare each file with the PostgreSQL manifest. Return the necessary WAL range."""
    files, manifest = {}, None
    with open_tar(stream) as archive:
        for member in archive:
            if member.name == "backup_manifest":
                manifest = json.loads(archive.extractfile(member).read())
            elif member.isfile():
                with archive.extractfile(member) as content:
                    files[member.name] = member.size, hashlib.file_digest(content, "sha256").hexdigest()
            elif not member.isdir():
                raise ValueError(f"Base backup has an unsupported entry: {member.name}")
    while stream.read(BLOCK):
        pass
    if manifest is None:
        raise ValueError("Base backup has no manifest")
    expected = {entry["Path"]: (entry["Size"], entry["Checksum"]) for entry in manifest["Files"]}
    if files != expected:
        different = sorted(key for key in files.keys() | expected.keys() if files.get(key) != expected.get(key))
        raise ValueError(f"Base backup differs from its manifest: {', '.join(different[:5])}")
    (wal,) = manifest["WAL-Ranges"]
    start, end = (int(high, 16) << 32 | int(low, 16)
                  for high, low in (wal[key].split("/") for key in ("Start-LSN", "End-LSN")))
    return (segment_name(wal["Timeline"], start // SEGMENT_BYTES),
            segment_name(wal["Timeline"], (end - 1) // SEGMENT_BYTES))


def base(args):
    live = cluster(args)
    require_space(args)
    # Recovery to a time stops only at a later commit. Without players, this one supplies it.
    subprocess.run([*psql(args, "postgres"), "-c", "SELECT pg_current_xact_id()"], stdout=subprocess.DEVNULL, check=True)
    command = [*pg_command(args, "pg_basebackup", None), "--pgdata=-", "--format=tar", "--wal-method=none",
               "--checkpoint=fast", "--manifest-checksums=SHA256"]
    with tempfile.TemporaryDirectory(prefix=".pitr-", dir=args.directory) as work:
        encrypted = Path(work) / "payload"
        with subprocess.Popen(command, stdout=subprocess.PIPE) as source:
            try:
                with encryption(encrypted, args.recipients) as sink:
                    start, end = verify_base(Copy(source.stdout, sink, lambda: require_space(args)))
                    if source.wait():
                        raise ValueError("PostgreSQL did not complete the base backup")
            finally:
                if source.poll() is None:
                    source.kill()
        # Round up. A target before this time must not select this base.
        at = utc_now() + timedelta(seconds=1)
        size = encrypted.stat().st_size
        archive = publish(args, live["system"], f"base-{at:%Y%m%dT%H%M%SZ}-{start}-{end}", encrypted)
    write_json(args.status / "pitr-base.json", {
        "at": at.strftime("%Y-%m-%dT%H:%M:%SZ"), "archive": archive, "bytes": size,
        "systemId": live["system"]}, 0o644)
    print(f"Verified base backup saved: {archive}")


def outside(files, days, newest=None):
    """Select the files that no recovery time inside the window can use.

    `newest` is the time of the last file. Supply it only for a cluster that no longer exists.
    """
    files = stored(files)
    limit = utc_now() - timedelta(days=days)
    if newest and newest <= limit:
        return list(files)
    bases = sorted(name for name in files.values() if re.fullmatch(BASE, name))
    before = [name for name in bases if finished(name) <= limit]
    if not before:
        return []
    first = min(position(re.fullmatch(BASE, name)[2]) for name in bases if name >= before[-1])
    return [file for file, name in files.items()
            if name in bases and name < before[-1] or re.fullmatch(SEGMENT, name) and position(name) < first]


def clusters(drive):
    """Return the stored files of each PostgreSQL cluster in Google Drive."""
    found = {}
    for entry in drive.files("wal"):
        system, _, file = entry["name"].partition(".")
        if re.fullmatch("[0-9]+", system) and re.fullmatch(OBJECT, file) and intact(entry, digest_of(file)):
            found.setdefault(system, []).append((file, entry))
    return found


def expire(args):
    """Upload lost copies again. Then remove old files from this host and from Google Drive."""
    active = json.loads((args.status / "pitr-base.json").read_bytes())["systemId"]
    store = args.directory / active
    remote = clusters(args.drive)
    listed = {file for file, _ in remote.get(active, [])}
    # After a long stop, this host can hold files that no recovery inside the remote window can use.
    unused = set(outside(os.listdir(store), args.days))
    # Google Drive can show a new file late. Ignore the last hour.
    lost = [file for file in stored(os.listdir(store))
            if file not in listed and file not in unused and (store / file).stat().st_mtime < time.time() - 3600]
    for file in sorted(lost):
        args.drive.upload(store / file, f"{active}.{file}", digest_of(file), "wal")
    if lost:
        print(f"Uploaded {len(lost)} files again. Google Drive did not have them")
    # Remove local files first. Otherwise an interruption would upload an old file again.
    for folder in args.directory.iterdir():
        if folder.is_dir() and re.fullmatch("[0-9]+", folder.name):
            files = os.listdir(folder)
            last = max((folder / file).stat().st_mtime for file in files) if files else 0
            newest = None if folder.name == active else datetime.fromtimestamp(last, timezone.utc)
            for file in outside(files, args.local_days, newest):
                (folder / file).unlink()
    for system, entries in remote.items():
        last = datetime.fromisoformat(max(entry["createdTime"] for _, entry in entries).replace("Z", "+00:00"))
        old = set(outside([file for file, _ in entries], args.days, None if system == active else last))
        for file, entry in entries:
            if file in old:
                args.drive.trash(entry)


def daily(args):
    """Release disk space, take a base backup and store the WAL that it needs."""
    problem = None
    with exclusive(args.directory, ".base.lock", wait=False):
        if (args.status / "pitr-base.json").exists():
            try:
                # Do not hold the lock of the shipment here. Google Drive can be slow, and each new
                # segment must leave this host. A shipment never uses the files that this step removes.
                expire(args)
            except FAILURES as error:
                problem = error  # A new base is more important. Report this failure at the end.
        # Another shipment of WAL can continue during the base backup.
        base(args)
    with exclusive(args.directory):
        ship(args)
    if problem:
        raise problem


def select(names, target):
    """Choose the last base before the target and the WAL up to the next base. No target means the latest state.

    The recovery stays on the timeline of that base. A later timeline comes from another recovery.
    PostgreSQL reads every history file, so the new timeline gets an unused number.
    """
    files = stored(names)
    bases = sorted((name, file) for file, name in files.items() if re.fullmatch(BASE, name))
    # The clock of this host can be behind the clock of the server. Do not use it for the latest state.
    before = [entry for entry in bases if target is None or finished(entry[0]) <= target]
    if not before:
        raise ValueError("No base backup is older than the selected time")
    name, file = before[-1]
    if target is None:
        verify_chain(files, name)  # Without a target, PostgreSQL stops at a gap and reports no error.
    timeline, first = position(re.fullmatch(BASE, name)[2])
    # PostgreSQL needs a commit after the target to stop. A base that started later supplies the limit.
    ends = [position(re.fullmatch(BASE, entry[0])[3]) for entry in bases
            if target is not None and finished(entry[0]) > target + BASE_LIMIT]
    last = next((index for line, index in ends if line == timeline), None)
    wal = sorted(file for file, name in files.items()
                 if re.fullmatch(HISTORY, name)
                 or re.fullmatch(SEGMENT, name) and int(name[:8], 16) == timeline
                 and first <= number(name) and (last is None or number(name) <= last))
    return file, wal


def fetch(args):
    found = clusters(args.drive)
    system = args.system or (next(iter(found)) if len(found) == 1 else None)
    if system not in found:
        raise ValueError(f"Select one database cluster with --system: {', '.join(sorted(found)) or 'none found'}")
    entries = dict(found[system])
    selected, wal = select(entries, args.target)
    args.store.mkdir(mode=0o700, exist_ok=True)
    if not stored(os.listdir(args.store)).keys() <= entries.keys():
        raise ValueError(f"{args.store} has files of another cluster or an old download. Use an empty directory")

    def download(file):
        args.drive.download(entries[file], args.store / file, digest_of(file))

    with ThreadPoolExecutor(4) as workers:
        list(workers.map(download, [selected, *wal]))
    print(f"Downloaded {selected} and {len(wal)} WAL files")


def prepare(args):
    """Build a data directory that recovers to the target when PostgreSQL starts."""
    selected, wal = select(os.listdir(args.store), args.target)
    args.output.mkdir(mode=0o700, exist_ok=False)
    try:
        incoming = args.output / "incoming"
        incoming.mkdir(mode=0o700)
        with decryption(args.store / selected, args.identity, digest_of(selected)) as payload:
            with open_tar(payload) as archive:
                archive.extractall(incoming, filter="data")
        # The official image expects <major>/docker below its volume.
        major = args.output / (incoming / "PG_VERSION").read_text(encoding="ascii").strip()
        segments = major / "restore-wal"
        segments.mkdir(mode=0o700, parents=True)
        for file in wal:
            name = re.fullmatch(OBJECT, file)[1]
            with tempfile.NamedTemporaryFile(dir=segments, delete=False) as plain:
                with decryption(args.store / file, args.identity, digest_of(file)) as payload:
                    shutil.copyfileobj(payload, plain, BLOCK)
            # A repeated upload can store one segment twice. The content must agree.
            if (segments / name).exists() and file_digest(segments / name) != file_digest(Path(plain.name)):
                raise ValueError(f"Two different copies exist for {name}")
            os.replace(plain.name, segments / name)
        with (incoming / "postgresql.auto.conf").open("a", encoding="utf-8", newline="\n") as config:
            # The base can contain the settings of an earlier recovery. Replace each one.
            until = args.target.astimezone(timezone.utc).isoformat(sep=" ") if args.target else ""
            config.write("restore_command = 'cp ../restore-wal/%f \"%p\"'\n"
                         "recovery_target_timeline = 'current'\n"
                         f"recovery_target_time = '{until}'\nrecovery_target_action = 'promote'\n")
        (incoming / "recovery.signal").touch(mode=0o600)
        incoming.rename(major / "docker")
        print(f"Prepared {major / 'docker'} from {selected} and {len(wal)} WAL files")
    except BaseException:
        shutil.rmtree(args.output)  # It contains decrypted player data.
        raise


@contextlib.contextmanager
def exclusive(directory, name=".pitr.lock", wait=True):
    import fcntl

    with (directory / name).open("a") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | (0 if wait else fcntl.LOCK_NB))
        except BlockingIOError:
            raise ValueError("Another base backup is active") from None
        yield


def selected_time(value):
    if value == "latest":
        return None
    target = datetime.fromisoformat(value.replace("Z", "+00:00"))
    if target.tzinfo is None:
        raise argparse.ArgumentTypeError("Use latest or add the UTC offset, for example 2026-01-31T18:30:00Z")
    return target


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bin-dir")
    parser.add_argument("--port")
    parser.add_argument("--user")
    parser.add_argument("--command-prefix", action="append", default=[])
    parser.add_argument("--credential", type=Path, default=CREDENTIAL)
    actions = parser.add_subparsers(dest="action", required=True)
    for name in ("base", "ship"):
        action = actions.add_parser(name)
        for path in ("spool", "directory", "status"):
            action.add_argument(path, type=Path)
    download = actions.add_parser("fetch")
    download.add_argument("--system", help="PostgreSQL system identifier")
    download.add_argument("--target", type=selected_time, required=True)
    download.add_argument("store", type=Path)
    restore = actions.add_parser("prepare")
    restore.add_argument("--target", type=selected_time, required=True)
    restore.add_argument("store", type=Path)
    restore.add_argument("identity", type=Path)
    restore.add_argument("output", type=Path)
    args = parser.parse_args()
    try:
        if args.action == "prepare":
            prepare(args)
            return
        args.drive, args.recipients = Drive.load(args.credential), RECIPIENTS
        if args.action == "fetch":
            fetch(args)
            return
        signal.signal(signal.SIGTERM, stop_capture)
        args.reserve = window("WYD_WAL_RESERVE_MB", 3072)
        args.days = window("WYD_BACKUP_DAYS", 9)
        # A longer local window would upload the removed copies again.
        args.local_days = min(args.days, window("WYD_BACKUP_LOCAL_DAYS", 2))
        args.directory.mkdir(mode=0o700, exist_ok=True)
        if args.action == "base":
            daily(args)
        else:
            with exclusive(args.directory):
                ship(args)
    except FAILURES as error:
        sys.exit(str(error))


if __name__ == "__main__":
    main()

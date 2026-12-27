"""Check WAL shipment, retention, the disk guard and a real recovery to a selected time.

The recovery test needs `age` in PATH and WYD_TEST_PG_BIN, the PostgreSQL program directory.
It creates a disposable cluster on 127.0.0.1 and WYD_TEST_PG_PORT, 55611 by default.
"""

import contextlib
from datetime import datetime, timedelta, timezone
import hashlib
import io
import json
import os
from pathlib import Path
import shutil
import struct
import subprocess
import sys
import tempfile
import time
from types import SimpleNamespace
import unittest
from unittest.mock import patch

VPS = Path(__file__).resolve().parents[1] / "vps"
sys.path[:0] = [str(VPS), str(Path(__file__).resolve().parent)]
import backup_pitr as pitr
from drive_fixture import GoogleDrive

SH = str(Path(os.environ.get("ProgramFiles", "C:/Program Files")) / "Git/bin/sh.exe") if os.name == "nt" else "sh"
PG_BIN = os.environ.get("WYD_TEST_PG_BIN")
PG_PORT = os.environ.get("WYD_TEST_PG_PORT", "55611")
# Windows pg_basebackup writes the tar in text mode. This wrapper removes the added CR bytes.
BINARY = """
import subprocess, sys
command = sys.argv[1:]
if not command[0].endswith("pg_basebackup"):
    sys.exit(subprocess.run(command).returncode)
result = subprocess.run(command, stdout=subprocess.PIPE)
sys.stdout.buffer.write(result.stdout.replace(b"\\r\\n", b"\\n"))
sys.exit(result.returncode)
"""
START, END = "000000010000000000000003", "000000010000000000000004"


@contextlib.contextmanager
def plain(destination, _recipients):
    with destination.open("xb") as payload:
        yield payload


def stored_name(name):
    return f"{name}.{hashlib.sha256(name.encode()).hexdigest()}.zst.age"


def base_name(at, start=START, end=END):
    return f"base-{at:%Y%m%dT%H%M%SZ}-{start}-{end}"


class ShipmentTests(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.google = GoogleDrive()
        serve = self.google.serve()
        serve.__enter__()
        self.addCleanup(serve.__exit__, None, None, None)
        self.live = dict(system="77", timeline=1, mode="on", timeout=300, late=0, archived=None)
        self.args = SimpleNamespace(
            spool=self.root / "spool", directory=self.root / "pitr", status=self.root / "status", reserve=1, days=7,
            local_days=2, drive=self.google.client(), recipients=None)
        for path in (self.args.spool, self.args.directory, self.args.status):
            path.mkdir()
        for target, name, value in ((pitr, "SEGMENT_BYTES", 8192), (pitr, "encryption", plain),
                                    (pitr, "cluster", lambda args: self.live)):
            patcher = patch.object(target, name, value)
            patcher.start()
            self.addCleanup(patcher.stop)

    def segment(self, name, system=77):
        header = struct.pack("<HHIQI4xQII", 1, 2, 1, pitr.number(name) * 8192, 0, system, 8192, 8192)
        (self.args.spool / name).write_bytes(header.ljust(8192, b"\0"))

    def base(self, **changes):
        receipt = dict(at="2026-01-02T03:04:05Z", systemId="77",
                       archive=stored_name(base_name(datetime(2026, 1, 2, 3, 4, 5))), **changes)
        (self.args.status / "pitr-base.json").write_text(json.dumps(receipt), encoding="utf-8")

    def remote(self):
        return set(pitr.stored(name.partition(".")[2] for name in self.google.content()).values())

    def test_status_advances_only_for_a_complete_independent_chain(self):
        status = self.args.status / "pitr-status.json"
        self.base()
        self.segment(START)
        self.google.faults = [("POST", "/upload", (403, "storageQuotaExceeded"))]
        with self.assertRaisesRegex(ValueError, "storageQuotaExceeded"):
            pitr.ship(self.args)
        self.assertTrue((self.args.spool / START).exists())
        self.assertFalse(list(self.args.directory.rglob("*.age")))
        with self.assertRaisesRegex(ValueError, f"{END} is missing"):
            pitr.ship(self.args)
        self.assertFalse(status.exists())
        self.segment(END)
        (self.args.spool / f"{START}.00000028.backup").touch()
        (self.args.spool / "00000001000000000000000A.tmp").touch()
        with contextlib.redirect_stdout(None):
            pitr.ship(self.args)
        self.assertEqual(json.loads(status.read_bytes())["through"], END)
        self.assertEqual([path.name for path in self.args.spool.iterdir()], ["00000001000000000000000A.tmp"])
        self.assertEqual([name[:27] for name in sorted(self.google.content())], [f"77.{START}", f"77.{END}"])

        prior = status.read_bytes()
        self.segment("000000010000000000000006")
        with self.assertRaisesRegex(ValueError, "0000000005 is missing"):
            pitr.ship(self.args)
        for change, message in ((dict(late=2), "cannot archive 2"), (dict(timeline=2), "timeline changed"),
                                (dict(system="78"), "cluster or timeline changed")):
            with patch.dict(self.live, change), self.assertRaisesRegex(ValueError, message):
                pitr.ship(self.args)
        # The archive command dropped the newest segment. A segment in the spool only waits.
        dropped = "000000010000000000000007"
        with patch.dict(self.live, archived=dropped):
            (self.args.directory / "77" / next(iter(
                file for file, name in pitr.stored(os.listdir(self.args.directory / "77")).items() if name.endswith("6")))).unlink()
            with self.assertRaisesRegex(ValueError, f"{dropped} is missing"):
                pitr.ship(self.args)
            self.assertEqual(status.read_bytes(), prior)

            def archive(args):
                self.segment(dropped)
                return self.live

            with patch.object(pitr, "cluster", archive):
                pitr.ship(self.args)
            (self.args.spool / dropped).unlink()
        prior = status.read_bytes()
        self.args.reserve = 1 << 40
        with self.assertRaisesRegex(ValueError, "Free disk space"):
            pitr.ship(self.args)
        self.assertEqual(status.read_bytes(), prior)

    def test_segment_identity(self):
        self.segment(START, system=99)
        path = self.args.spool / START
        self.assertEqual(pitr.segment_system(path), "99")
        renamed = path.rename(self.args.spool / END)
        with self.assertRaisesRegex(ValueError, "differs from its name"):
            pitr.segment_system(renamed)
        renamed.write_bytes(renamed.read_bytes()[:-1])
        with self.assertRaisesRegex(ValueError, "Incomplete"):
            pitr.segment_system(renamed)

    def test_retention_keeps_each_time_inside_the_window(self):
        now = datetime.now(timezone.utc)
        store = self.args.directory / "77"
        store.mkdir()
        bases = [base_name(now - timedelta(days=age), pitr.segment_name(1, index), pitr.segment_name(1, index))
                 for age, index in ((9, 10), (8, 20), (6, 30), (0, 40))]
        names = [*bases, *(pitr.segment_name(1, index) for index in (9, 10, 19, 20, 30, 41)), "00000002.history"]
        for name in names:
            (store / stored_name(name)).write_bytes(name.encode())
        self.base()
        recent = store / stored_name(pitr.segment_name(1, 42))
        recent.write_bytes(b"The upload is minutes old")
        for path in store.iterdir():
            os.utime(path, (time.time() - (10 if path == recent else 7200),) * 2)
        # Google Drive can hold two files with one name. Both must go.
        twice = stored_name(pitr.segment_name(1, 9))
        for _ in range(2):
            self.args.drive.upload(store / twice, f"77.{twice}", pitr.digest_of(twice), "wal")
        # The first run uploads each other file that a recovery can use, because Google Drive has none.
        with contextlib.redirect_stdout(io.StringIO()) as output:
            pitr.expire(self.args)
            pitr.expire(self.args)
        self.assertEqual(output.getvalue().count("files again"), 1)
        self.assertIn(f"Uploaded {len(names) - 4} files again", output.getvalue())
        self.assertEqual(set(names) - self.remote(), {bases[0], *(pitr.segment_name(1, index) for index in (9, 10, 19))})
        file, _ = pitr.select([entry[0] for entry in pitr.clusters(self.args.drive)["77"]], now - timedelta(days=7))
        self.assertTrue(file.startswith(bases[1]))
        # This host keeps a shorter window.
        kept = set(pitr.stored(os.listdir(store)).values())
        self.assertEqual(kept, {*bases[2:], *(pitr.segment_name(1, index) for index in (30, 41, 42)), "00000002.history"})

    def test_retention_keeps_the_timeline_of_a_recovery(self):
        now = datetime.now(timezone.utc)
        store = self.args.directory / "77"
        store.mkdir()
        # A recovery returned to segment 55 and started timeline 2.
        bases = [base_name(now - timedelta(days=8), pitr.segment_name(1, 100), pitr.segment_name(1, 100)),
                 base_name(now - timedelta(days=1), pitr.segment_name(2, 60), pitr.segment_name(2, 61))]
        names = [*bases, *(pitr.segment_name(1, index) for index in (99, 100)), *(pitr.segment_name(2, index) for index in (60, 61, 62))]
        for name in names:
            (store / stored_name(name)).write_bytes(name.encode())
        self.base()
        for path in store.iterdir():
            os.utime(path, (time.time() - 7200,) * 2)
        with contextlib.redirect_stdout(None):
            pitr.expire(self.args)
            pitr.expire(self.args)
        self.assertEqual(set(names) - self.remote(), {pitr.segment_name(1, 99)})
        self.assertEqual(pitr.verify_chain(os.listdir(store), bases[1]), pitr.segment_name(2, 62))

    def test_retention_of_a_replaced_cluster(self):
        now = datetime.now(timezone.utc)
        folder = self.args.drive.settings["folders"]["wal"]
        # Cluster 55 stopped long ago. Cluster 66 still wrote WAL inside the window, after its last base.
        for system, age in (("55", 8), ("66", 6)):
            for name in (base_name(now - timedelta(days=9.5)), base_name(now - timedelta(days=8.5)), START, END, "00000002.history"):
                self.google.add(f"{system}.{stored_name(name)}", [folder], content=name.encode(),
                                createdTime=f"{now - timedelta(days=age):%Y-%m-%dT%H:%M:%S.123Z}")
        for system, age in (("88", 3), ("99", 1)):  # The same rule applies to this host.
            (self.args.directory / system).mkdir()
            path = self.args.directory / system / stored_name(base_name(now - timedelta(days=4)))
            path.write_bytes(base_name(now - timedelta(days=4)).encode())
            os.utime(path, (time.time() - age * 86400,) * 2)
        self.google.add("notes.txt", [folder], content=b"owner")
        store = self.args.directory / "77"
        store.mkdir()
        (store / stored_name(base_name(now))).write_bytes(base_name(now).encode())
        os.utime(store / stored_name(base_name(now)), (time.time() - 7200,) * 2)
        self.base()
        with contextlib.redirect_stdout(None):
            pitr.expire(self.args)
        remaining = [name.partition(".")[0] for name in self.google.content()]
        self.assertEqual(sorted(remaining), ["66"] * 4 + ["77", "notes"])
        self.assertEqual([len(list((self.args.directory / system).iterdir())) for system in ("88", "99")], [0, 1])

    def test_an_interrupted_cleaning_does_not_upload_old_files(self):
        now = datetime.now(timezone.utc)
        store = self.args.directory / "77"
        store.mkdir()
        self.args.local_days = self.args.days
        for name in (base_name(now - timedelta(days=9)), base_name(now - timedelta(days=8)), base_name(now)):
            (store / stored_name(name)).write_bytes(name.encode())
            os.utime(store / stored_name(name), (time.time() - 7200,) * 2)
            self.args.drive.upload(store / stored_name(name), f"77.{stored_name(name)}", pitr.digest_of(stored_name(name)), "wal")
        self.base()
        with patch.object(self.args.drive, "trash", side_effect=ValueError("interrupted")), self.assertRaises(ValueError):
            pitr.expire(self.args)
        with contextlib.redirect_stdout(io.StringIO()) as output:
            pitr.expire(self.args)
        self.assertEqual(output.getvalue(), "")
        self.assertEqual(len(self.remote()), 2)

    def test_the_daily_run_cleans_first_and_always_takes_a_base(self):
        steps = []
        run = {name: (lambda name: lambda *args: steps.append(name))(name) for name in ("expire", "base", "ship")}
        with patch.multiple(pitr, exclusive=lambda *args, **options: contextlib.nullcontext(), **run):
            pitr.daily(self.args)
            self.assertEqual(steps, ["base", "ship"])  # The first run has nothing to clean.
            self.base()
            pitr.daily(self.args)
            self.assertEqual(steps[2:], ["expire", "base", "ship"])
            with patch.object(pitr, "expire", side_effect=ValueError("no reply")), self.assertRaisesRegex(ValueError, "no reply"):
                pitr.daily(self.args)
            self.assertEqual(steps[5:], ["base", "ship"])

    def test_selection_stays_on_the_timeline_of_the_base(self):
        day = datetime(2026, 1, 2, 3, tzinfo=timezone.utc)
        bases = [base_name(day, pitr.segment_name(1, 100), pitr.segment_name(1, 100)),
                 base_name(day + timedelta(days=1), pitr.segment_name(2, 60), pitr.segment_name(2, 61))]
        names = [stored_name(name) for name in (
            *bases, *(pitr.segment_name(1, index) for index in range(99, 104)),
            *(pitr.segment_name(2, index) for index in range(55, 105)), "00000002.history", "00000003.history")]
        for target, base, expected in ((day + timedelta(hours=3), 0, [pitr.segment_name(1, index) for index in range(100, 104)]),
                                       (None, 1, [pitr.segment_name(2, index) for index in range(60, 105)])):
            file, wal = pitr.select(names, target)
            self.assertEqual(pitr.stored([file])[file], bases[base])
            self.assertEqual(sorted(pitr.stored(wal).values()), sorted([*expected, "00000002.history", "00000003.history"]))

    def test_a_base_that_ends_during_a_shipment_waits(self):
        self.base()
        for name in (START, END):
            self.segment(name)
        later = "000000010000000000000005"
        move = pitr.move_from_spool

        def concurrent(*arguments):
            # The segment of the new base arrives after the spool was listed.
            receipt = json.loads((self.args.status / "pitr-base.json").read_bytes())
            receipt["archive"] = stored_name(base_name(datetime(2026, 1, 3, 3, 4, 5), later, later))
            (self.args.status / "pitr-base.json").write_text(json.dumps(receipt), encoding="utf-8")
            move(*arguments)

        with patch.object(pitr, "move_from_spool", concurrent), contextlib.redirect_stdout(None):
            pitr.ship(self.args)
        self.assertEqual(json.loads((self.args.status / "pitr-status.json").read_bytes())["through"], END)

    def test_selection_uses_the_last_earlier_base(self):
        day = datetime(2026, 1, 2, 3, tzinfo=timezone.utc)
        bases = [base_name(day + timedelta(days=age), pitr.segment_name(1, index), pitr.segment_name(1, index + 1))
                 for age, index in enumerate((10, 20, 30))]
        names = [stored_name(name) for name in (*bases, *(pitr.segment_name(1, index) for index in range(9, 40)))]

        def chosen(target):
            file, wal = pitr.select([*names, "other.txt"], target)
            segments = [pitr.number(name) for name in pitr.stored(wal).values()]
            return pitr.stored([file])[file], min(segments), max(segments)

        with self.assertRaisesRegex(ValueError, "No base backup"):
            pitr.select(names, day - timedelta(seconds=1))
        self.assertEqual(chosen(day + timedelta(hours=3)), (bases[0], 10, 21))
        # The next base can start before a target that is near its completion.
        self.assertEqual(chosen(day + timedelta(hours=23)), (bases[0], 10, 31))
        self.assertEqual(chosen(None), (bases[2], 30, 39))
        # The clock of the other host is behind. The latest state still uses the newest base.
        with patch.object(pitr, "utc_now", return_value=day):
            self.assertEqual(chosen(None), (bases[2], 30, 39))

    def test_latest_state_refuses_a_gap(self):
        start = datetime(2026, 1, 2, 3, tzinfo=timezone.utc)
        base = base_name(start, pitr.segment_name(1, 10), pitr.segment_name(1, 11))
        names = [stored_name(name) for name in (base, *(pitr.segment_name(1, index) for index in (10, 11, 12, 14)))]
        with self.assertRaisesRegex(ValueError, f"{pitr.segment_name(1, 13)} is missing.*earlier recovery time"):
            pitr.select(names, None)
        # PostgreSQL reports a gap before a selected time by itself.
        self.assertEqual(len(pitr.select(names, start + timedelta(hours=1))[1]), 4)

    def test_download_refuses_files_of_another_cluster(self):
        for name in (base_name(datetime(2026, 1, 2, 3)), START, END):
            payload = self.root / "payload"
            payload.write_text(name)
            pitr.publish(self.args, "77", name, payload)
        store = self.root / "download"
        args = SimpleNamespace(drive=self.args.drive, system=None, target=None, store=store)
        with contextlib.redirect_stdout(None):
            pitr.fetch(args)
            pitr.fetch(args)  # A repeated download keeps the verified files.
        (store / stored_name(pitr.segment_name(1, 99))).touch()
        with self.assertRaisesRegex(ValueError, "empty directory"):
            pitr.fetch(args)

    @unittest.skipIf(os.name == "nt", "fcntl is not available")
    def test_only_one_base_backup_runs(self):
        with pitr.exclusive(self.root, ".base.lock", wait=False):
            with self.assertRaisesRegex(ValueError, "Another base backup"), pitr.exclusive(self.root, ".base.lock", wait=False):
                self.fail("two base backups are active")
            with pitr.exclusive(self.root):
                pass

    def test_recovery_time_requires_an_offset(self):
        self.assertIsNone(pitr.selected_time("latest"))
        self.assertEqual(pitr.selected_time("2026-01-02T00:00:00-03:00"), datetime(2026, 1, 2, 3, tzinfo=timezone.utc))
        with self.assertRaises(Exception):
            pitr.selected_time("2026-01-02T00:00:00")


class ArchiveCommandTests(unittest.TestCase):
    def archive(self, root, reserve="1"):
        return subprocess.run([SH, (VPS / "compose/archive-wal.sh").as_posix(), "wal", START], cwd=root, text=True,
                              capture_output=True, timeout=30,
                              env=dict(os.environ, WYD_WAL_SPOOL="spool", WYD_WAL_RESERVE_MB=reserve))

    def test_copy_repeat_conflict_and_disk_guard(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            (root / "wal").write_bytes(b"first")
            # Without a spool PostgreSQL must keep the segment.
            self.assertNotEqual(self.archive(root).returncode, 0)
            (root / "spool").mkdir()
            for _ in range(2):
                result = self.archive(root)
                self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual([path.name for path in (root / "spool").iterdir()], [START])
            (root / "wal").write_bytes(b"other")
            self.assertNotEqual(self.archive(root).returncode, 0)
            self.assertEqual((root / "spool" / START).read_bytes(), b"first")
            (root / "spool" / START).unlink()
            result = self.archive(root, reserve="999999999")
            self.assertEqual(result.returncode, 0)
            self.assertIn("WAL ARCHIVE GAP", result.stderr)
            self.assertFalse(list((root / "spool").iterdir()))

    def test_archiving_is_off_by_default(self):
        text = (VPS / "compose/compose.yaml").read_text(encoding="utf-8")
        self.assertIn("-carchive_mode=${WYD_WAL_ARCHIVE:-off}", text)
        self.assertIn("-carchive_timeout=${WYD_WAL_ARCHIVE_TIMEOUT:-0}", text)


@unittest.skipUnless(PG_BIN and shutil.which("age"), "Set WYD_TEST_PG_BIN and install age")
class RecoveryTests(unittest.TestCase):
    def tool(self, name, *arguments, **options):
        return subprocess.run([f"{PG_BIN}/{name}", *arguments], check=True, timeout=120, stdin=subprocess.DEVNULL,
                              **{"stdout": subprocess.DEVNULL, **options})

    def sql(self, statement):
        return self.tool("psql", "-XqAt", "-v", "ON_ERROR_STOP=1", "-U", "postgres", "-p", PG_PORT, "-c", statement,
                         "postgres", stdout=subprocess.PIPE, text=True).stdout.strip()

    @contextlib.contextmanager
    def server(self, data, *settings):
        options = " ".join(f"-c {setting}" for setting in settings)
        self.tool("pg_ctl", "start", "-w", "-t", "60", "-D", str(data), "-l", str(data.parent / "server.log"), "-o", options)
        try:
            yield
        finally:
            self.tool("pg_ctl", "stop", "-w", "-m", "fast", "-D", str(data))

    def wait(self, statement):
        deadline = time.monotonic() + 60
        while self.sql(statement) != "t":
            self.assertLess(time.monotonic(), deadline, statement)
            time.sleep(0.2)

    def test_recovery_to_a_selected_time(self):
        temporary = tempfile.TemporaryDirectory(ignore_cleanup_errors=True)
        self.addCleanup(temporary.cleanup)
        root = Path(temporary.name)
        environment = patch.dict(os.environ, PGHOST="127.0.0.1", WYD_WAL_SPOOL=(root / "spool").as_posix(),
                                 WYD_WAL_RESERVE_MB="1")
        environment.start()
        self.addCleanup(environment.stop)
        google = GoogleDrive()
        serve = google.serve()
        serve.__enter__()
        self.addCleanup(serve.__exit__, None, None, None)
        identity = root / "test-identity.txt"
        subprocess.run(["age-keygen", "-o", str(identity)], check=True, stderr=subprocess.DEVNULL)
        recipients = root / "test-recipients.txt"
        recipients.write_text(subprocess.run(["age-keygen", "-y", str(identity)], check=True, text=True,
                                             stdout=subprocess.PIPE).stdout, encoding="ascii")
        args = SimpleNamespace(
            bin_dir=PG_BIN, port=PG_PORT, user="postgres", command_prefix=[sys.executable, "-c", BINARY] if os.name == "nt" else [], reserve=1, days=7, local_days=2,
            spool=root / "spool", directory=root / "pitr", status=root / "status",
            drive=google.client(), recipients=recipients)
        for path in (args.spool, args.directory, args.status):
            path.mkdir()

        source = root / "source/data"
        source.parent.mkdir()
        self.tool("initdb", "-D", str(source), "-U", "postgres", "-A", "trust", "-E", "UTF8", "--locale=C")
        script = (VPS / "compose/archive-wal.sh").as_posix()
        with (source / "postgresql.conf").open("a", encoding="utf-8") as config:
            config.write(f"port = {PG_PORT}\nlisten_addresses = '127.0.0.1'\nunix_socket_directories = ''\n"
                         "shared_buffers = 16MB\nmax_connections = 10\nmin_wal_size = 32MB\nmax_wal_size = 64MB\n"
                         "lc_messages = 'C'\narchive_mode = on\narchive_timeout = 60\n"
                         f"archive_command = 'sh \"{script}\" \"%p\" \"%f\"'\n")
        with self.server(source):
            version = self.sql("SHOW server_version")
            self.sql("CREATE TABLE ledger(id int PRIMARY KEY, gold bigint); INSERT INTO ledger SELECT n, n FROM generate_series(1, 5000) n")
            pitr.base(args)
            time.sleep(2)
            self.sql("INSERT INTO ledger VALUES (5001, 777)")
            time.sleep(1)
            target = pitr.selected_time(self.sql("SELECT to_char(clock_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS.US\"Z\"')"))
            time.sleep(1)
            self.sql("DELETE FROM ledger WHERE id <= 4000; INSERT INTO ledger VALUES (9999, 0)")
            last = self.sql("SELECT pg_walfile_name(pg_switch_wal())")
            self.wait(f"SELECT coalesce(last_archived_wal >= '{last}', false) FROM pg_stat_archiver")
            # Nobody plays after this time. Only the next base backup writes a commit.
            idle = pitr.selected_time(self.sql("SELECT to_char(clock_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS.US\"Z\"')"))
            time.sleep(1)
            pitr.base(args)
            pitr.ship(args)
            pitr.expire(args)
            self.assertGreaterEqual(json.loads((args.status / "pitr-status.json").read_bytes())["through"], last)
        # The other host has only Google Drive and the private identity.
        shutil.rmtree(args.directory)
        shutil.rmtree(source)
        store = root / "store"

        def prepared(name, when):
            restore = SimpleNamespace(store=store, identity=identity, output=root / name, target=when,
                                      system=None, drive=args.drive)
            pitr.fetch(restore)
            pitr.prepare(restore)
            (data,) = restore.output.glob("*/docker")
            self.tool("pg_verifybackup", "--no-parse-wal", str(data))
            return data

        started = time.monotonic()
        with self.server(prepared("selected", target), "archive_mode=off"):
            self.wait("SELECT NOT pg_is_in_recovery()")
            self.assertEqual(self.sql("SELECT count(*), sum(gold), max(id) FROM ledger"), f"5001|{5000 * 5001 // 2 + 777}|5001")
            self.sql("INSERT INTO ledger VALUES (6000, 1)")
            self.assertEqual(self.sql("SHOW recovery_target_timeline"), "current")
        elapsed = time.monotonic() - started
        with self.server(prepared("latest", None), "archive_mode=off"):
            self.wait("SELECT NOT pg_is_in_recovery()")
            self.assertEqual(self.sql("SELECT count(*), min(id), max(id) FROM ledger"), "1002|4001|9999")
        with self.server(prepared("idle", idle), "archive_mode=off"):
            self.wait("SELECT NOT pg_is_in_recovery()")
            self.assertEqual(self.sql("SELECT count(*), min(id), max(id) FROM ledger"), "1002|4001|9999")
        data = prepared("gap", target)
        (data.parent / "restore-wal" / last).unlink()
        # pg_ctl can report a readable standby just before the recovery stops.
        with contextlib.suppress(subprocess.CalledProcessError), self.server(data, "archive_mode=off"):
            deadline = time.monotonic() + 60
            while (data / "postmaster.pid").exists() and time.monotonic() < deadline:
                time.sleep(0.2)
        log = (data.parent / "server.log").read_text(encoding="utf-8", errors="replace")
        self.assertIn("recovery ended before configured recovery target was reached", log)
        self.assertNotIn("archive recovery complete", log)
        print(f"RECOVERED_TO_TIME PostgreSQL {version} in {elapsed:.1f}s")


if __name__ == "__main__":
    unittest.main()

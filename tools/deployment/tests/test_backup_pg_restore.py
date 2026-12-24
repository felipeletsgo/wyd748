"""Restore a captured backup through the Compose rehearsal script.

The test needs WYD_TEST_PG_BIN, the PostgreSQL program directory. It creates a disposable
cluster on 127.0.0.1 and WYD_TEST_PG_PORT, 55611 by default. A stub replaces Docker.
"""

import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import unittest

VPS = Path(__file__).resolve().parents[1] / "vps"
GIT = Path(os.environ.get("ProgramFiles", "C:/Program Files")) / "Git"
BASH = str(GIT / "bin/bash.exe") if os.name == "nt" else "bash"
PG_BIN = os.environ.get("WYD_TEST_PG_BIN")
PG_PORT = os.environ.get("WYD_TEST_PG_PORT", "55611")
NAME = "wyd-restore-check"
STUBS = r"""
flock() { :; }
docker() {
    case "$*" in
        "container inspect "*) [[ -n "$EXISTS" ]] ;;
        "run "*|"rm "*) echo "$*" >> docker-calls ;;
        "exec --interactive --user postgres wyd-restore-check "*) shift 5; local tool=$1; shift; "$WYD_TEST_PG_BIN/$tool" "$@" ;;
        *) echo "Unexpected docker $*" >&2; return 1 ;;
    esac
}
python3() {
    local arguments=(-B "$2" --bin-dir "$WYD_TEST_PG_BIN" --port "$PGPORT") argument
    shift 2
    for argument in "$@"; do [[ "$argument" == --command-prefix=* ]] || arguments+=("$argument"); done
    "$PYTHON" "${arguments[@]}"
}
export -f flock docker python3
bash "$SCRIPT" postgres:fixture "$1" "$2"
"""


@unittest.skipUnless(PG_BIN, "Set WYD_TEST_PG_BIN")
class RestoreRehearsalTests(unittest.TestCase):
    def tool(self, name, *arguments, **options):
        return subprocess.run([f"{PG_BIN}/{name}", *arguments], check=True, timeout=120, env=self.env,
                              **{"stdin": subprocess.DEVNULL, "stdout": subprocess.DEVNULL, **options})

    def sql(self, statement, database="wydgo", user="postgres"):
        return self.tool("psql", "-XqAt", "-v", "ON_ERROR_STOP=1", "-U", user, "-c", statement, database,
                         stdout=subprocess.PIPE, text=True).stdout.strip()

    def setUp(self):
        temporary = tempfile.TemporaryDirectory(ignore_cleanup_errors=True)
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.env = dict(os.environ, PGHOST="127.0.0.1", PGPORT=PG_PORT, PGUSER="postgres", POSTGRES_USER="postgres",
                        PATH=PG_BIN + os.pathsep + os.environ["PATH"], PYTHON=sys.executable, EXISTS="",
                        WYD_GAME_PASSWORD="fixture", WYD_PLAYER_PASSWORD="fixture", WYD_PAYMENT_PASSWORD="fixture",
                        SCRIPT=(VPS / "compose/test-backup.sh").as_posix(), WYD_BACKUP_PROGRAMS=VPS.as_posix(),
                        WYD_BACKUP_STATUS=(self.root / "rehearsal").as_posix())
        data = self.root / "data"
        self.tool("initdb", "-D", str(data), "-U", "postgres", "-A", "trust", "-E", "UTF8", "--locale=C")
        self.tool("pg_ctl", "start", "-w", "-D", str(data), "-l", str(self.root / "server.log"),
                  "-o", f"-p {PG_PORT} -c listen_addresses=127.0.0.1 -c unix_socket_directories= -c fsync=off")
        self.addCleanup(self.tool, "pg_ctl", "stop", "-w", "-m", "fast", "-D", str(data))
        subprocess.run([BASH, (VPS / "compose/database-init.sh").as_posix()], env=self.env, check=True,
                       stdout=subprocess.DEVNULL, timeout=60)
        self.sql("CREATE TABLE accounts(name_key text PRIMARY KEY, payload jsonb NOT NULL);"
                 "INSERT INTO accounts SELECT 'player' || n, jsonb_build_object('cargoGold', n) FROM generate_series(1, 25) n;"
                 "GRANT SELECT ON accounts TO wyd_payment, wyd_player", user="wyd_game")
        self.backups, status = self.root / "backups", self.root / "status"
        self.backups.mkdir()
        subprocess.run([sys.executable, "-B", str(VPS / "backup_recovery.py"), "--bin-dir", PG_BIN, "--port", PG_PORT,
                        "--user", "postgres", "capture", "wydgo", str(self.backups), str(status)],
                       env=self.env, check=True, stdout=subprocess.DEVNULL, timeout=120)
        self.receipt = status / "status.json"
        self.archive = self.backups / json.loads(self.receipt.read_bytes())["archive"]

    def rehearse(self, **env):
        self.sql("DROP DATABASE IF EXISTS wyd_restore_validation", "postgres")
        (self.root / "docker-calls").unlink(missing_ok=True)
        return subprocess.run([BASH, "-c", STUBS, "rehearsal", self.archive.as_posix(), self.receipt.as_posix()],
                              cwd=self.root, env=self.env | env, capture_output=True, text=True, timeout=180)

    def test_restore_and_its_failures(self):
        evidence, pending = self.root / "rehearsal/restore.json", self.root / "rehearsal/restore.pending"
        result = self.rehearse()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertRegex(result.stdout, r": 25 accounts in \d+ seconds")
        receipt = json.loads(evidence.read_bytes())
        self.assertEqual((receipt["archive"], receipt["restoredAccounts"], receipt["verifiedTables"]), (self.archive.name, 25, 1))
        self.assertFalse(pending.exists())
        run, removal = (self.root / "docker-calls").read_text(encoding="utf-8").splitlines()
        self.assertIn(f"--name {NAME} --network none", run)
        self.assertIsNone(re.search("[0-9a-f]{64}", run))
        self.assertEqual(removal, f"rm --force --volumes {NAME}")

        # A failure keeps the last success, stays pending and removes the container.
        saved = self.archive.read_bytes()
        self.archive.write_bytes(saved[:-1] + bytes([saved[-1] ^ 1]))
        result = self.rehearse()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("digest differs", result.stderr)
        self.assertTrue(pending.exists())
        self.assertEqual(json.loads(evidence.read_bytes()), receipt)
        self.assertEqual((self.root / "docker-calls").read_text(encoding="utf-8").splitlines()[-1], removal)
        self.archive.write_bytes(saved)

        result = self.rehearse(EXISTS="yes")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("already exists", result.stderr)
        self.assertFalse((self.root / "docker-calls").exists())

        (self.root / "rehearsal/restore.pending").unlink()
        result = self.rehearse(WYD_BACKUP_PROGRAMS=self.root.as_posix())
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("Set WYD_BACKUP_PROGRAMS", result.stderr)
        self.assertFalse(pending.exists())


if __name__ == "__main__":
    unittest.main()

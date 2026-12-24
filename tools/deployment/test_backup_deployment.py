"""Check that the backup setup script changes the database only after a first copy exists."""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

VPS = Path(__file__).resolve().parent / "vps"
BASH = str(Path(os.environ.get("ProgramFiles", "C:/Program Files")) / "Git/bin/bash.exe") if os.name == "nt" else shutil.which("bash")
KEY = "age1" + "q" * 58
BEFORE = "WYD_IMAGE=wyd:fixture\nWYD_STATE_ROOT=state\nWYD_WAL_ARCHIVE=off"
ARCHIVE = "\nWYD_WAL_ARCHIVE=on\nWYD_WAL_ARCHIVE_TIMEOUT=300\nWYD_WAL_RESERVE_MB=3072\n"
STUBS = r"""
id() { echo "${FAKE_UID:-0}"; }
chown() { :; }
age() { :; }
zstd() { :; }
install() {
    local values=()
    while (($#)); do case $1 in -m|-o|-g) shift 2 ;; *) values+=("$1"); shift ;; esac; done
    command install "${values[@]}"
}
systemctl() { echo "systemctl $*" >> calls; [[ "$*" != "$FAIL" ]]; }
python3() { echo "connect" >> calls; [[ "$FAIL" != connect ]] && echo '{}' > "$4"; }
docker() {
    echo "docker ${*:6}" >> calls
    case "$*" in
        *' ps '*) echo "$RUNNING" ;;
        *' up '*) if [[ "$FAIL" == database && ! -e failed ]]; then touch failed; return 1; fi ;;
    esac
}
export -f id chown age zstd install systemctl python3 docker
bash deployment/compose/enable-backup.sh compose.yaml release.env "$@"
"""


class Setup(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory(ignore_cleanup_errors=True)))
        shutil.copytree(VPS, self.root / "deployment", ignore=shutil.ignore_patterns("__pycache__"))
        for folder in ("state/private", "host/etc/systemd/system", "host/usr/local/sbin"):
            (self.root / folder).mkdir(parents=True)
        for unit in (self.root / "deployment/compose").glob("*.service"):
            text = unit.read_text(encoding="utf-8").replace("/srv/wyd-go/deployment/compose/compose.yaml", "compose.yaml")
            unit.write_text(text.replace("/srv/wyd-go/compose/release.env", "release.env"), encoding="utf-8")
        (self.root / "compose.yaml").touch()
        self.environment = self.root / "release.env"
        self.environment.write_bytes(BEFORE.encode())

    def run_setup(self, *args, key=KEY, **env):
        (self.root / "calls").unlink(missing_ok=True)
        clean = {k: v for k, v in os.environ.items() if not k.startswith(("WYD_", "COMPOSE_"))}
        result = subprocess.run([BASH, "-c", STUBS, "setup", *args], cwd=self.root, input=f"{key}\n".encode(),
                                env=clean | dict(WYD_BACKUP_ROOT="host", RUNNING="database\nplayer", FAIL="") | env,
                                capture_output=True, timeout=60)
        self.output = (result.stdout + result.stderr).decode(errors="replace")
        calls = self.root / "calls"
        self.calls = calls.read_text().splitlines() if calls.exists() else []
        self.assertEqual(list(self.root.glob("release.env.*")), [])
        return result.returncode

    def test_setup_order_and_repetition(self):
        self.assertEqual(self.run_setup(), 0, self.output)
        self.assertEqual(self.environment.read_text(), BEFORE.replace("\nWYD_WAL_ARCHIVE=off", "") + ARCHIVE)
        self.assertEqual((self.root / "host/etc/wyd-go/backup-recipients.txt").read_text(), KEY + "\n")
        steps = ["docker ps --status running --services", "systemctl daemon-reload", "connect", "systemctl start wyd-backup.service",
                 "docker up -d --no-deps --pull never --wait database",
                 "systemctl enable --now wyd-wal.timer wyd-backup.timer wyd-base-backup.timer",
                 "systemctl start wyd-base-backup.service"]
        self.assertEqual(self.calls, steps)
        installed = {path.name for path in (self.root / "host").rglob("*") if path.is_file()}
        for unit in (self.root / "host/etc/systemd/system").glob("*.service"):
            for word in unit.read_text(encoding="utf-8").split():
                if "/wyd-go/backup_" in word or "/sbin/" in word:
                    self.assertIn(word.rpartition("/")[2], installed, unit.name)
        # The second run keeps the database, the key and the permission. The channels can run.
        self.assertEqual(self.run_setup(key="", RUNNING="channel1"), 0, self.output)
        self.assertEqual(self.calls, [steps[1], steps[3], *steps[5:]])

    def test_the_units_must_use_the_same_deployment(self):
        shutil.copy(VPS / "compose/wyd-wal.service", self.root / "deployment/compose")
        self.assertNotEqual(self.run_setup(), 0)
        self.assertIn("paths in wyd-wal.service", self.output)
        self.assertEqual(self.calls, [])

    def test_a_refusal_changes_no_setting(self):
        for args, options, message in (
                (("extra",), {}, "Use:"), ((), {"FAKE_UID": "1000"}, "root"), ((), {"WYD_WAL_ARCHIVE": "on"}, "shell override"),
                ((), {"RUNNING": "database\nchannel2"}, "stop both channels"),
                ((), {"key": "AGE-SECRET-KEY-1FIXTURE"}, "Never enter the private key"),
                ((), {"FAIL": "connect"}, "not connected"),
                ((), {"FAIL": "start wyd-backup.service"}, "first backup failed"),
                ((), {"FAIL": "database"}, "previous settings are active again")):
            with self.subTest(message=message):
                self.assertNotEqual(self.run_setup(*args, **options), 0)
                self.assertIn(message, self.output)
                self.assertNotIn("AGE-SECRET-KEY", self.output)
                self.assertEqual(self.environment.read_text(), BEFORE)
                self.assertFalse(any("enable" in call for call in self.calls))

    def test_a_failed_base_backup_keeps_the_shipment_active(self):
        self.assertNotEqual(self.run_setup(FAIL="start wyd-base-backup.service"), 0)
        self.assertIn("systemctl enable --now wyd-wal.timer wyd-backup.timer wyd-base-backup.timer", self.calls)
        self.assertIn("the base backup failed", self.output)


if __name__ == "__main__":
    unittest.main()

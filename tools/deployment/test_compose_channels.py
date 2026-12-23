"""Check channel shutdown, restart and boot behavior of the Compose project."""
import os
from pathlib import Path
import re
import shutil
import socket
import subprocess
import tempfile
import unittest

COMPOSE = Path(__file__).resolve().parent / "vps/compose"
BASH = str(Path(os.environ.get("ProgramFiles", "C:/Program Files")) / "Git/bin/bash.exe") if os.name == "nt" else shutil.which("bash")
DOCKER = r"""
docker() {
    echo "docker $*" >> calls
    case "$*" in
        *' ps -aq channel'*) [[ -z "$MISSING" ]] && echo "id-${*: -1}" ;;
        'inspect '*) echo '2026-12-21T10:00:00Z' ;;
        *' psql '*) [[ -z "$QUERY_FAILS" ]] || return 1
            if [[ "$*" == *"$HELD=ANY(completed)"* ]]; then echo 1; else echo 0; fi ;;
    esac
    return 0
}
export -f docker
bash ./start-channels.sh /stack.yaml /release.env $MODE
"""


class ComposeChannels(unittest.TestCase):
    def start(self, mode="", held="none", missing="", query_fails=""):
        with tempfile.TemporaryDirectory() as temp:
            shutil.copy(COMPOSE / "start-channels.sh", temp)
            env = dict(os.environ, MODE=mode, HELD=held, MISSING=missing, QUERY_FAILS=query_fails)
            result = subprocess.run([BASH, "-c", DOCKER], cwd=temp, env=env, text=True,
                                    capture_output=True, timeout=30)
            calls = (Path(temp) / "calls").read_text().splitlines()
        self.assertTrue(all(" -f /stack.yaml " in c or c.startswith("docker inspect ") for c in calls), calls)
        return result, any(c.endswith(" channel1 channel2 staff-socket") for c in calls), calls

    def test_operator_start_ignores_a_completed_shutdown(self):
        result, started, calls = self.start(held="1")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertTrue(started)
        self.assertEqual(len(calls), 1)

    def test_boot_starts_channels_without_a_completed_shutdown(self):
        for missing in ("", "yes"):
            result, started, _ = self.start("--boot", missing=missing)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertTrue(started)

    def test_boot_holds_both_channels_after_a_staff_shutdown(self):
        for channel in ("1", "2"):
            result, started, _ = self.start("--boot", held=channel)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertFalse(started)
            self.assertIn("stay stopped", result.stdout)

    def test_boot_reports_an_unreadable_plan(self):
        result, started, _ = self.start("--boot", query_fails="yes")
        self.assertNotEqual(result.returncode, 0)
        self.assertFalse(started)

    def test_only_the_channels_stop_on_a_successful_exit(self):
        text = (COMPOSE / "compose.yaml").read_text(encoding="utf-8")
        services = dict(re.findall(r"(?ms)^  ([a-z0-9-]+):\n(.*?)(?=^  [a-z0-9-]+:\n|^\S|\Z)", text.split("\nservices:\n")[1]))
        for name in ("channel1", "channel2"):
            policy = re.search(r"(?m)^    restart: (?:&channel-restart )?(\S+)$", services[name])[1]
            self.assertIn(policy, ("on-failure", "*channel-restart"), name)
        for name in ("staff-socket", "player-socket", "payment-socket"):
            self.assertIn("<<: *runtime", services[name])
            self.assertIn("/relay.sh", services[name])
            self.assertNotIn("restart: 'no'", services[name])
        self.assertIn("  restart: unless-stopped", text.split("\nservices:\n")[0])

    def relay(self, port, socat):
        script = "socat() { " + socat + "; }; export -f socat; bash ./relay.sh staff.sock " + str(port)
        return subprocess.run([BASH, "-c", script], cwd=COMPOSE, env=dict(os.environ, RELAY_INTERVAL="0.1"),
                              text=True, capture_output=True, timeout=30)

    def test_relay_exits_when_the_target_stays_unreachable(self):
        with socket.socket() as probe:
            probe.bind(("127.0.0.1", 0))
            result = self.relay(probe.getsockname()[1], "exec sleep 25 >/dev/null 2>&1")
        self.assertEqual(result.returncode, 1)
        self.assertIn("unreachable", result.stderr)

    def test_relay_exits_when_its_process_stops(self):
        with socket.socket() as listener:
            listener.bind(("127.0.0.1", 0))
            listener.listen(50)
            result = self.relay(listener.getsockname()[1], "exec sleep 0.5")
        self.assertEqual(result.returncode, 1)
        self.assertIn("relay process stopped", result.stderr)


if __name__ == "__main__":
    unittest.main()

import os
from pathlib import Path
import subprocess
import tempfile
import unittest

from test_wait_player_schema import BASH


HELPER = Path(__file__).resolve().parent / "vps" / "game-release-activation.sh"

DRIVER = r"""
set -euo pipefail
source "$TEST_HELPER"
if [ "$TEST_SIMULATE_LINKS" = true ]; then
    # Windows without symlink privileges can still test the activation order.
    ln() { printf '%s' "${@: -2:1}" > "${@: -1}"; }
    current_target() { cat "$TEST_ROOT/current"; }
else
    current_target() { readlink "$TEST_ROOT/current"; }
fi
game_units() { echo 'wyd-game@1 wyd-game@2'; }
timeout() { shift 3; "$@"; }
systemctl() {
    if [[ $1 == is-active ]]; then return 0; fi
    printf '%s %s\n' "$(current_target)" "$*" >> "$TEST_ROOT/restarts"
    [ "$TEST_MODE" != restart_fails ] || [ "$(current_target)" = "$TEST_ROOT/old" ]
}
ss() {
    if [[ "$*" == *8282* && "$TEST_MODE" == missing_socket && "$(current_target)" == "$TEST_ROOT/new" ]]; then
        return 0
    fi
    printf 'LISTEN\n'
}
curl() {
    local address="${@: -1}" current
    current=$(current_target)
    printf '%s %s\n' "$current" "$address" >> "$TEST_ROOT/probes"
    if [[ "$current" == "$TEST_ROOT/new" && "$address" == *8082* ]]; then
        case "$TEST_MODE" in
            peer_not_ready) return 22 ;;
            html_only) printf '<h1>ready</h1>'; return 0 ;;
            delayed)
                if [ ! -f "$TEST_ROOT/first-probe" ]; then
                    touch "$TEST_ROOT/first-probe"
                    return 22
                fi ;;
        esac
    fi
    if [[ "$address" == *8083* ]]; then
        printf '{"status":"ready","version":1}\n'
    else
        printf '{"status":"ready"}\n'
    fi
}
ln -s -- "$TEST_ROOT/old" "$TEST_ROOT/current"
result=0
activate_game_release "$TEST_ROOT/current" "$TEST_ROOT/new" "$TEST_ROOT/old" "$TEST_SECOND" "$TEST_WAIT" || result=$?
current_target
exit "$result"
"""


@unittest.skipUnless(BASH, "Bash is required")
class GameReleaseActivationTest(unittest.TestCase):
    def activate(self, mode, second=True, wait=4):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "old").mkdir()
            (root / "new").mkdir()
            env = dict(os.environ, TEST_ROOT=root.as_posix(), TEST_HELPER=HELPER.as_posix(), TEST_MODE=mode,
                       TEST_SECOND=str(second).lower(), TEST_WAIT=str(wait),
                       TEST_SIMULATE_LINKS=str(os.name == "nt").lower())
            result = subprocess.run([BASH, "-c", DRIVER], env=env, text=True, capture_output=True,
                                    timeout=15, check=False)
            return (result, (root / "restarts").read_text(encoding="utf-8"),
                    (root / "probes").read_text(encoding="utf-8"))

    def test_success_checks_both_http_endpoints(self):
        result, restarts, probes = self.activate("ok")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertTrue(result.stdout.rstrip().endswith("/new"))
        self.assertIn("restart wyd-game@1 wyd-game@2", restarts)
        self.assertIn(":8082/readyz", probes)
        self.assertIn(":8083/readyz", probes)

    def test_http_readiness_can_recover_on_retry(self):
        result, restarts, probes = self.activate("delayed", wait=5)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(restarts.count("restart"), 1)
        self.assertGreaterEqual(probes.count(":8082/readyz"), 2)

    def test_last_success_at_deadline_keeps_release(self):
        result = subprocess.run(
            [BASH, "-c", 'source "$1"; release_ready() { SECONDS=$deadline; }; wait_release_ready 4 false true', "_",
             (HELPER.parent / "release-services.sh").as_posix()],
            text=True, capture_output=True, timeout=10, check=False,
        )
        self.assertEqual(result.returncode, 0, result.stderr)

    def assert_restored_previous_release(self, mode):
        result, restarts, _ = self.activate(mode)
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertTrue(result.stdout.rstrip().endswith("/old"))
        self.assertEqual(restarts.count("restart"), 2)
        self.assertIn("restored", result.stderr)

    def test_failed_candidate_restores_the_previous_release(self):
        for mode in ("peer_not_ready", "missing_socket", "restart_fails"):
            with self.subTest(mode=mode):
                self.assert_restored_previous_release(mode)

    def test_html_only_restores_the_previous_release(self):
        self.assert_restored_previous_release("html_only")

    def test_single_channel_does_not_require_the_second_socket(self):
        result, _, _ = self.activate("missing_socket", second=False)
        self.assertEqual(result.returncode, 0, result.stderr)


if __name__ == "__main__":
    unittest.main()

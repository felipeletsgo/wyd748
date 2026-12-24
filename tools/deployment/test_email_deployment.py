"""Check that the email setup script protects the key and the other settings."""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

COMPOSE = Path(__file__).resolve().parent / "vps/compose"
BASH = str(Path(os.environ.get("ProgramFiles", "C:/Program Files")) / "Git/bin/bash.exe") if os.name == "nt" else shutil.which("bash")
KEY = "re_" + "FixtureOnly_" * 2
BEFORE = "WYD_PLAYER_DATABASE_URL=postgres://fixture\nWYD_TURNSTILE_SECRET=fixture"
STUBS = r"""
id() { echo "${FAKE_UID:-0}"; }
chown() { :; }
docker() {
    echo "docker $*" >> calls
    env >> child-environment
    case "$*" in
        *' logs '*) echo "$LOG" ;;
        *' up '*) if [[ -n "$FAIL_ONCE" && ! -e failed ]]; then touch failed; return 1; fi ;;
    esac
}
export -f id chown docker
bash $TRACE ./enable-email.sh compose.yaml release.env "$@"
"""


class Setup(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory(ignore_cleanup_errors=True)))
        shutil.copy(COMPOSE / "enable-email.sh", self.root)
        shutil.copy(COMPOSE / "compose.yaml", self.root)
        (self.root / "state/private").mkdir(parents=True)
        (self.root / "release.env").write_bytes(b"WYD_IMAGE=wyd:fixture\nWYD_STATE_ROOT=state\n")
        self.player = self.root / "state/private/player.env"
        self.player.write_bytes(BEFORE.encode())

    def run_setup(self, *args, key=KEY, **env):
        clean = {k: v for k, v in os.environ.items() if not k.startswith(("WYD_", "COMPOSE_"))}
        result = subprocess.run([BASH, "-c", STUBS, "setup", *args], cwd=self.root, input=f"{key}\n".encode(),
                                env=clean | dict(TRACE="", LOG="ready", FAIL_ONCE="") | env, capture_output=True, timeout=60)
        self.output = (result.stdout + result.stderr).decode(errors="replace")
        path = self.root / "calls"
        self.calls = path.read_text().splitlines() if path.exists() else []
        visible = self.output + "\n".join(self.calls)
        if (self.root / "child-environment").exists():
            visible += (self.root / "child-environment").read_text(errors="replace")
        self.assertNotIn(key, visible)
        self.assertEqual(list(self.root.glob("**/.player-env-*")), [])
        return result.returncode

    def test_settings_and_key_replacement(self):
        self.assertEqual(self.run_setup("sender@example.com", TRACE="-x"), 0, self.output)
        smtp = "WYD_SMTP_ADDRESS={}\nWYD_SMTP_USERNAME={}\nWYD_SMTP_PASSWORD={}\nWYD_SMTP_FROM=WYD <sender@example.com>\n"
        self.assertEqual(self.player.read_text(), BEFORE + "\n" + smtp.format("smtp.resend.com:587", "resend", KEY))
        started = [call for call in self.calls if " up " in call]
        self.assertEqual(len(started), 1)
        self.assertTrue(started[0].endswith(" player") and " --no-deps " in started[0], started)
        other = "OtherFixture-Only-Key"
        self.assertEqual(self.run_setup("sender@example.com", "smtp.example.com:465", "name@example.com", key=other), 0, self.output)
        self.assertEqual(self.player.read_text(), BEFORE + "\n" + smtp.format("smtp.example.com:465", "name@example.com", other))

    def test_invalid_input_changes_nothing(self):
        for args, options, message in (
                ((), {}, "Use:"),
                (("sender",), {}, "sender must be"),
                (("a@example.com>",), {}, "sender must be"),
                (("a@example.com", "smtp.example.com"), {}, "Use:"),
                (("a@example.com", "smtp.example.com", "user"), {}, "host:port"),
                (("a@example.com", "smtp.example.com:587", "a b"), {}, "user name"),
                (("a@example.com",), {"key": "short"}, "16 or more"),
                (("a@example.com",), {"key": "value$with$dollar$signs"}, "16 or more"),
                (("a@example.com",), {"FAKE_UID": "1000"}, "root"),
                (("a@example.com",), {"WYD_IMAGE": "x"}, "shell override")):
            with self.subTest(message=message, args=args):
                self.assertNotEqual(self.run_setup(*args, **options), 0)
                self.assertIn(message, self.output)
        self.assertEqual(self.player.read_text(), BEFORE)
        self.assertEqual(self.calls, [])

    def test_a_failure_restores_the_previous_settings(self):
        for options in ({"FAIL_ONCE": "1"}, {"LOG": "password recovery is off"}):
            with self.subTest(options=options):
                self.assertNotEqual(self.run_setup("sender@example.com", **options), 0)
                self.assertIn("previous settings are active again", self.output)
                self.assertEqual(self.player.read_text(), BEFORE)


if __name__ == "__main__":
    unittest.main()

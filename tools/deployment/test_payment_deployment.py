"""Check that payments are optional and that their setup script protects the secrets."""
import importlib.util
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile
import unittest

TOOLS = Path(__file__).resolve().parent
COMPOSE = TOOLS / "vps/compose"
BASH = str(Path(os.environ.get("ProgramFiles", "C:/Program Files")) / "Git/bin/bash.exe") if os.name == "nt" else shutil.which("bash")
DOCKER = shutil.which("docker")
GAME = {"database", "channel1", "channel2", "player-grants", "player", "staff-socket", "player-socket"}
PAYMENTS = {"payment-grants", "payment", "payment-socket"}
KEY = {mode: f"rk_{mode}_" + "FixtureOnly" * 2 for mode in ("test", "live")}
HOOK = "whsec_" + "FixtureOnly" * 2
STUBS = r"""
id() { echo "${FAKE_UID:-0}"; }
chown() { :; }
python3() { "$PYTHON" "$@"; }
openssl() { printf '%064d\n' 7; }
docker() {
    echo "docker $*" >> calls
    env >> child-environment
    case "$*" in
        'run '*) [[ -z "$NO_EXECUTABLE" ]] ;;
        *' psql '*) cat > sql; [[ -z "$SQL_FAILS" ]] ;;
        *" up "*" $FAILS") return 1 ;;
    esac
}
export -f id chown python3 openssl docker
bash $TRACE ./enable-payments.sh compose.yaml release.env "$@"
"""


def services(text):
    return dict(re.findall(r"(?ms)^  ([a-z0-9-]+):\n(.*?)(?=^  [a-z0-9-]+:\n|^\S|\Z)", text.split("\nservices:\n")[1]))


class Setup(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory(ignore_cleanup_errors=True)))
        shutil.copy(COMPOSE / "enable-payments.sh", self.root)
        shutil.copy(COMPOSE / "compose.yaml", self.root)
        for name in ("private", "config"):
            (self.root / "state" / name).mkdir(parents=True)
        self.env = self.root / "release.env"
        self.env.write_bytes(b"WYD_IMAGE=wyd:fixture\nWYD_STATE_ROOT=state\nOTHER=value")
        self.packages = self.root / "state/config/payment-packages.json"
        self.packages.write_text(json.dumps({"version": 1, "currency": "brl", "packages": [
            {"id": "d1000", "donate": 1000, "amount": 1000}]}))
        self.packages.chmod(0o644)
        self.payment = self.root / "state/private/payment.env"

    def run_setup(self, *args, key=None, hook=HOOK, **env):
        key = KEY.get(args[0] if args else "", "") if key is None else key
        defaults = dict(NO_EXECUTABLE="", SQL_FAILS="", FAILS="none", TRACE="", PYTHON=sys.executable)
        clean = {k: v for k, v in os.environ.items() if not k.startswith(("WYD_", "COMPOSE_"))}
        result = subprocess.run([BASH, "-c", STUBS, "setup", *args], cwd=self.root, env=clean | defaults | env,
                                input=f"{key}\n{hook}\n".encode(), capture_output=True, timeout=60)
        self.output = (result.stdout + result.stderr).decode(errors="replace")
        path = self.root / "calls"
        self.calls = path.read_text().splitlines() if path.exists() else []
        visible = self.output + "\n".join(self.calls)
        if (self.root / "child-environment").exists():
            visible += (self.root / "child-environment").read_text(errors="replace")
        for secret in (key, hook, "0" * 63 + "7"):
            if secret:
                self.assertNotIn(secret, visible)
        self.assertEqual(list(self.root.glob("**/.payment-env-*")) + list(self.root.glob(".release-env-*")), [])
        return result.returncode

    def values(self):
        return dict(line.split("=", 1) for line in self.payment.read_text().splitlines())

    def test_first_run_and_key_replacement(self):
        self.assertEqual(self.run_setup("test", "Alpha,Beta01", TRACE="-x"), 0, self.output)
        self.assertEqual(self.values(), {
            "WYD_PAYMENT_DATABASE_URL": "postgres://wyd_payment:" + "0" * 63 + "7@database:5432/wydgo?sslmode=disable",
            "WYD_STRIPE_KEY": KEY["test"], "WYD_STRIPE_WEBHOOK_SECRET": HOOK,
            "WYD_PAYMENT_MODE": "test", "WYD_PAYMENT_TEST_ACCOUNTS": "Alpha,Beta01"})
        if os.name == "posix":
            self.assertEqual(self.payment.stat().st_mode & 0o777, 0o600)
        self.assertEqual(self.env.read_bytes(),
                         b"WYD_IMAGE=wyd:fixture\nWYD_STATE_ROOT=state\nOTHER=value\nCOMPOSE_PROFILES=payments\n")
        self.assertIn("\\set password '", (self.root / "sql").read_text())
        started = [call for call in self.calls if re.search(r" (up|run|stop|restart) ", call) and "compose" in call]
        self.assertEqual([call.split()[-1] for call in started], ["payment-grants", "payment", "payment-socket"])
        self.assertTrue(all(" --no-deps " in call for call in started), started)
        self.assertFalse([call for call in self.calls if "channel" in call or "player" in call])
        before = self.env.read_bytes()
        self.assertEqual(self.run_setup("live"), 0, self.output)
        self.assertEqual(self.values()["WYD_STRIPE_KEY"], KEY["live"])
        self.assertNotIn("WYD_PAYMENT_TEST_ACCOUNTS", self.values())
        # The shared key of another project and no webhook of this site.
        shared = "sk_live_" + "FixtureOnly" * 2
        self.assertEqual(self.run_setup("live", key=shared, hook=""), 0, self.output)
        self.assertEqual((self.values()["WYD_STRIPE_KEY"], self.values()["WYD_STRIPE_WEBHOOK_SECRET"]), (shared, ""))
        self.assertEqual(self.env.read_bytes(), before)

    def test_invalid_input_changes_nothing(self):
        before = self.env.read_bytes()
        for args, options, message in (
                (("test",), {}, "requires account names"),
                (("test", "bad name"), {}, "requires account names"),
                (("live", "Alpha"), {}, "does not accept"),
                (("other",), {}, "Use:"),
                (("test", "Alpha"), {"key": KEY["live"]}, "rk_test_"),
                (("live",), {"key": KEY["test"]}, "rk_live_"),
                (("live",), {"key": "pk_live_" + "FixtureOnly" * 2}, "rk_live_"),
                (("live",), {"hook": "FixtureOnly" * 2}, "whsec_"),
                (("live",), {"FAKE_UID": "1000"}, "root"),
                (("live",), {"COMPOSE_PROFILES": "x"}, "shell override"),
                (("live",), {"NO_EXECUTABLE": "1"}, "no payment executable")):
            with self.subTest(message=message, args=args):
                self.assertNotEqual(self.run_setup(*args, **options), 0)
                self.assertIn(message, self.output)
        for text in (None, "{", "[]", '{"version":1,"packages":[]}'):
            with self.subTest(packages=text):
                self.packages.unlink(missing_ok=True)
                if text is not None:
                    self.packages.write_text(text)
                self.assertNotEqual(self.run_setup("live"), 0)
                self.assertIn("package file", self.output)
        self.assertFalse(self.payment.exists())
        self.assertFalse((self.root / "sql").exists())
        self.assertEqual(self.env.read_bytes(), before)
        self.assertFalse([call for call in self.calls if "compose" in call])

    def test_failures_keep_the_profile_off(self):
        before = self.env.read_bytes()
        self.payment.write_text("previous")
        self.assertNotEqual(self.run_setup("live", SQL_FAILS="1"), 0)
        self.assertEqual(self.payment.read_text(), "previous")
        self.assertNotEqual(self.run_setup("live", FAILS="payment"), 0)
        self.assertTrue(self.calls[-1].endswith(" stop payment-socket payment"), self.calls)
        self.assertEqual(self.env.read_bytes(), before)


class Stack(unittest.TestCase):
    def config(self, profile, payment_env):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            (root / "state/private").mkdir(parents=True)
            for name in ("database", "channel1", "game", "grants", "player") + (("payment",) if payment_env else ()):
                (root / f"state/private/{name}.env").write_text("FIXTURE=1\n")
            env = root / "release.env"
            env.write_text(f"WYD_IMAGE=wyd:fixture\nWYD_STATE_ROOT={(root / 'state').as_posix()}\n" + profile)
            clean = {k: v for k, v in os.environ.items() if not k.startswith(("WYD_", "COMPOSE_"))}
            result = subprocess.run([DOCKER, "compose", "--env-file", str(env), "-f", str(COMPOSE / "compose.yaml"),
                                     "config", "--format", "json"], env=clean, capture_output=True, timeout=60)
        self.assertEqual(result.returncode, 0, result.stderr.decode(errors="replace"))
        return json.loads(result.stdout)["services"]

    @unittest.skipUnless(DOCKER, "The Docker CLI is not installed")
    def test_compose_selects_payments_only_with_the_profile(self):
        self.assertEqual(set(self.config("", False)), GAME)
        # A lost payment.env must not stop the commands for the channels.
        self.assertEqual(set(self.config("COMPOSE_PROFILES=payments\n", False)), GAME | PAYMENTS)
        stack = self.config("COMPOSE_PROFILES=payments\n", True)
        payment = stack["payment"]
        self.assertEqual(int(payment["mem_limit"]), 128 << 20)
        self.assertEqual(float(payment["cpus"]), 0.25)
        self.assertEqual(set(payment["networks"]), set(stack["player"]["networks"]))
        self.assertNotEqual(payment["user"], stack["player"]["user"])
        self.assertFalse(payment.get("ports"))
        mount, = payment["volumes"]
        self.assertTrue(mount["read_only"])
        self.assertEqual(mount["target"], payment["command"][-1])
        for name in GAME:
            self.assertFalse(set(stack[name].get("depends_on", {})) & PAYMENTS)

    def test_only_payment_services_use_the_profile(self):
        found = services((COMPOSE / "compose.yaml").read_text(encoding="utf-8"))
        self.assertEqual(set(found), GAME | PAYMENTS)
        self.assertEqual({name for name, body in found.items() if "    profiles: [payments]\n" in body}, PAYMENTS)

    def test_prepared_caddy_configuration_maps_every_upstream(self):
        script = (COMPOSE / "prepare-state.sh").read_text(encoding="utf-8")
        mapped = set(re.findall(r's\|(127\.0\.0\.1:\d+)\|unix/\$root/proxy/', script))
        site = (TOOLS / "vps/wyd-site.caddy").read_text(encoding="utf-8")
        self.assertEqual(mapped, set(re.findall(r"reverse_proxy (\S+)", site)))

    def test_archive_marks_the_payment_executable(self):
        spec = importlib.util.spec_from_file_location("release_archive", TOOLS / "create_release_archive.py")
        archive = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(archive)
        with tempfile.TemporaryDirectory() as temp:
            game = Path(temp) / "game"
            game.mkdir()
            for name in ("wyd-payment-api", "other"):
                (game / name).write_bytes(b"x")
            with tarfile.open(Path(temp) / "out.tar", "w") as output:
                archive.add_tree(output, game, "game")
            with tarfile.open(Path(temp) / "out.tar") as output:
                modes = {entry.name: entry.mode for entry in output}
        self.assertEqual((modes["game/wyd-payment-api"], modes["game/other"]), (0o755, 0o644))


if __name__ == "__main__":
    unittest.main()

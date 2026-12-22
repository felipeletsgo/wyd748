import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time
import unittest


BASH = shutil.which("bash")
if os.name == "nt":
    git_bash = Path(os.environ.get("ProgramFiles", "C:/Program Files")) / "Git/bin/bash.exe"
    if git_bash.is_file():
        BASH = str(git_bash)

SCRIPT = Path(__file__).resolve().parent / "vps" / "wait-player-schema.sh"


@unittest.skipUnless(BASH, "Bash is required")
class PlayerSchemaWaitTest(unittest.TestCase):
    def probe(self, action, limit):
        with tempfile.TemporaryDirectory() as tmp:
            fake = Path(tmp) / "runuser"
            fake.write_text(
                "#!/usr/bin/env bash\n"
                "cat > \"$SCHEMA_QUERY\"\n"
                "case \"$SCHEMA_ACTION\" in\n"
                "retry) if [ -e \"$SCHEMA_COUNT\" ]; then echo ready; else touch \"$SCHEMA_COUNT\"; echo public.web_auth_limits; fi ;;\n"
                "missing) echo 'public.player_public_guilds, public.web_auth_limits' ;;\n"
                "error) echo 'fixture connection refused' >&2; exit 1 ;;\n"
                "hang) trap '' TERM; sleep 30 ;;\n"
                "esac\n",
                encoding="utf-8",
            )
            fake.chmod(0o755)
            query = Path(tmp) / "query"
            env = dict(os.environ, PATH=tmp + os.pathsep + os.environ["PATH"], SCHEMA_ACTION=action,
                       SCHEMA_QUERY=query.as_posix(), SCHEMA_COUNT=(Path(tmp) / "attempt").as_posix())
            result = subprocess.run([BASH, SCRIPT.as_posix(), str(limit)], env=env, text=True,
                                    capture_output=True, timeout=8, check=False)
            return result, query.read_text(encoding="utf-8")

    def test_retries_partial_schema_until_all_relations_are_ready(self):
        result, query = self.probe("retry", 4)
        self.assertEqual(result.returncode, 0, result.stderr)
        for name in ("accounts", "web_auth_limits", "player_character_progression", "player_public_guilds"):
            self.assertIn(f"'{name}'", query)
        self.assertIn("relation.relkind", query)

    def test_fails_closed_on_missing_relations(self):
        result, _ = self.probe("missing", 1)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("public.player_public_guilds, public.web_auth_limits", result.stderr)

    def test_fails_closed_on_postgres_error(self):
        result, _ = self.probe("error", 1)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("fixture connection refused", result.stderr)

    def test_hanging_probe_has_a_deadline(self):
        started = time.monotonic()
        result, _ = self.probe("hang", 1)
        self.assertNotEqual(result.returncode, 0)
        self.assertLess(time.monotonic() - started, 5)


if __name__ == "__main__":
    unittest.main()

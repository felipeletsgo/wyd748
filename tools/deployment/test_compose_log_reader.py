"""Check generated systemd overrides with isolated host identity fixtures."""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

COMPOSE = Path(__file__).resolve().parent / "vps/compose"
BASH = str(Path(os.environ.get("ProgramFiles", "C:/Program Files")) / "Git/bin/bash.exe") if os.name == "nt" else shutil.which("bash")
STUBS = r"""
docker() {
    [[ "$*" == 'image inspect --format {{.Config.User}} -- fixture' ]] || return 1
    echo "$IMAGE_USER"
}
stat() { echo "$DIRECTORY"; }
getent() {
    case "$1:$2" in
        passwd:10048) echo "$ACCOUNT:x:10048:10048::/:/bin/false" ;;
        group:10048) echo "game-group:x:10048:" ;;
        group:game-group) echo "game-group:x:$GROUP_ID:" ;;
        *) return 2 ;;
    esac
}
id() {
    if [[ "$1" == -u ]]; then echo "$USER_ID"; else echo "$PRIMARY"; fi
}
export -f docker stat getent id
bash ./render-log-reader.sh "$PWD/state" fixture result
"""


class ComposeLogReader(unittest.TestCase):
    def render(self, **changes):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            (root / "state/log-reader").mkdir(parents=True)
            for name in ("render-log-reader.sh", "log-reader.service.conf.in", "log-reader.socket.conf.in"):
                shutil.copy(COMPOSE / name, root / name)
            env = dict(os.environ, ACCOUNT="wyd-compose-game", IMAGE_USER="10048:10048",
                       USER_ID="10048", PRIMARY="10048", GROUP_ID="10048", DIRECTORY="0:10048:755")
            env.update(changes)
            p = subprocess.run([BASH, "-c", STUBS], cwd=root, env=env, text=True, capture_output=True, timeout=10)
            result = root / "result"
            if changes:
                self.assertNotEqual(p.returncode, 0)
                self.assertIn("log-reader: ", p.stderr)
                self.assertFalse(result.exists())
                return
            self.assertEqual(p.returncode, 0, p.stderr)
            service = (result / "log-reader.service.conf").read_text()
            socket = (result / "log-reader.socket.conf").read_text()
            self.assertIn("ExecStart=\nExecStart=/srv/wyd-go/current/game/wyd-log-reader -allow-user wyd-compose-game -compose-journal", service)
            self.assertIn("ListenStream=\nListenStream=", socket)
            self.assertIn("/state/log-reader/socket\nSocketGroup=game-group", socket)
            self.assertNotIn("SocketMode=", socket)
            self.assertIn("SocketMode=0660", (COMPOSE.parent / "wyd-log-reader.socket").read_text())

    def test_pair(self):
        self.render()

    def test_reject_mismatch(self):
        for field, value in (("IMAGE_USER", "0:0"), ("USER_ID", "10049"), ("GROUP_ID", "10050"),
                             ("PRIMARY", "10049"), ("ACCOUNT", "bad name"), ("DIRECTORY", "0:10048:777")):
            with self.subTest(field=field):
                self.render(**{field: value})


if __name__ == "__main__":
    unittest.main()

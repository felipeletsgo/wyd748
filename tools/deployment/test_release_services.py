"""Run native release decisions with inert units and local temporary files."""
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest

VPS = Path(__file__).resolve().parent / "vps"
BASH = str(Path(os.environ.get("ProgramFiles", "C:/Program Files")) / "Git/bin/bash.exe") if os.name == "nt" else shutil.which("bash")


def source(name):
    return (VPS / name).read_text(encoding="utf-8")


def local_paths(script):
    for prefix in ("/etc/", "/usr/local/", "/srv/", "/proc/"):
        script = script.replace(prefix, "./" + prefix[1:])
    return script


STUBS = r"""
set -euo pipefail
declare -A stub_active=() stub_enabled=()
for u in wyd-game wyd-game@1 wyd-game@2 wyd-player wyd-backup.timer wyd-log-reader.service wyd-log-reader.socket; do
    stub_active[$u]=inactive
    stub_enabled[$u]=disabled
done
for u in $INITIAL; do stub_active[$u]=active; stub_enabled[$u]=enabled; done
event() { printf '%s\n' "$*" >> events; }
python3() { "$TEST_PYTHON" "$@"; }
clock=0
sleep() { clock=$((clock + $1)); }
timeout() {
    [[ $1 == -s && $2 == KILL && $3 =~ ^[123]s$ ]] || return 97
    event "timeout $3 $4"
    shift 3
    "$@"
}
ss() {
    if [[ "$*" == *established* ]]; then return 0; fi
    if [[ "$*" == *8282* && $FAIL == socket ]]; then return 0; fi
    echo LISTEN
}
curl() {
    local url=${@: -1}
    if [[ $FAIL == html || $FAIL == "bad${url:17:4}" ]]; then echo '<html>"status":"ready"</html>'; return; fi
    if [[ $FAIL == readiness && ! -e recovering ]]; then return 22; fi
    if [[ $url == *8083* ]]; then echo '{"version":1,"status":"ready"}'; else echo '{"status":"ready"}'; fi
}
systemctl() {
    local action=$1 u now=no
    shift
    if [[ ${1-} == --now ]]; then now=yes; shift; fi
    case "$action" in
        is-enabled) echo "${stub_enabled[$1]}"; return 0 ;;
        is-active)
            if [[ $1 == --quiet ]]; then [[ ${stub_active[$2]} == active && $FAIL != "missing:$2" ]]; return; fi
            echo "${stub_active[$1]}"; return 0 ;;
        show) echo 101; return 0 ;;
        daemon-reload) return 0 ;;
    esac
    event "$action $*"
    for u in "$@"; do
        case "$action" in
            enable) stub_enabled[$u]=enabled; if [[ $now == yes ]]; then stub_active[$u]=active; fi ;;
            disable) stub_enabled[$u]=disabled; if [[ $now == yes ]]; then stub_active[$u]=inactive; fi ;;
            start|restart) stub_active[$u]=active ;;
            stop) stub_active[$u]=inactive ;;
        esac
        if [[ $FAIL == "$action:$u" && ! -e failed ]]; then touch failed; return 43; fi
    done
    return 0
}
"""


@unittest.skipUnless(BASH, "Bash required")
class NativeReleaseServices(unittest.TestCase):
    def run_stub(self, script, fail="", initial="wyd-game", want=0):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            for d in ("etc/systemd/system", "etc/wyd-go", "srv/wyd-go", "config", "usr/local/sbin"):
                (root / d).mkdir(parents=True, exist_ok=True)
            for dest in ("config/server.txt", "etc/wyd-go/server.txt"):
                (root / dest).write_text("channel2_enabled=true\nchannel2_address=0.0.0.0:8282\n")
            shutil.copyfile(VPS / "channel-configs.py", root / "config/channel-configs.py")
            (root / "etc/systemd/system/wyd-game@.service").touch()
            shutil.copyfile(VPS / "player-privileges.sql", root / "player-privileges.sql")
            tool = root / "usr/local/sbin/wyd-channel-configs"
            tool.write_text("#!/usr/bin/env bash\nexit 0\n")
            tool.chmod(0o755)
            services = local_paths(source("release-services.sh")).replace("SECONDS", "clock")
            (root / "driver.sh").write_text(STUBS + "\n" + services + "\n" + script, encoding="utf-8", newline="\n")
            result = subprocess.run([BASH, "driver.sh"], cwd=root, text=True, capture_output=True,
                                    env=dict(os.environ, INITIAL=initial, FAIL=fail,
                                             TEST_PYTHON=Path(sys.executable).as_posix()), timeout=25)
            self.assertEqual(result.returncode, want, (fail, result.stdout, result.stderr))
            manifest = root / "etc/wyd-go/recovery-fixture/manifest"
            if manifest.exists():
                for entry in manifest.read_text().splitlines():
                    kind, path = entry.split()
                    if kind == 'file':
                        self.assertEqual((root / path).read_bytes(), b'original\n')
                    else:
                        self.assertFalse((root / path).exists())
            return result.stderr, (root / "events").read_text() if (root / "events").exists() else ""

    def channel_switch(self, mode):
        script = local_paths(source("channel-processes.sh"))
        script = script.replace('test "$EUID" -eq 0', 'set -- ' + mode).replace(
            'source ./usr/local/sbin/wyd-release-services', 'flock() { :; }')
        return 'cp config/channel-configs.py usr/local/sbin/wyd-channel-configs\n' + script

    def test_mode_failures(self):
        for mode, original, retire, target in [
            ("enable", "wyd-game", ["wyd-game"], ["wyd-game@1", "wyd-game@2"]),
            ("disable", "wyd-game@1 wyd-game@2", ["wyd-game@1", "wyd-game@2"], ["wyd-game"]),
        ]:
            script = self.channel_switch(mode).replace("trap - EXIT INT TERM", "touch recovering; trap - EXIT INT TERM")
            for fault in [*("disable:"+u for u in retire), *("enable:"+u for u in target), "readiness"]:
                with self.subTest(mode=mode, fault=fault):
                    error, log = self.run_stub(script, fault, original, 1 if fault == "readiness" else 43)
                    self.assertIn("Verified original unit state", error)
                    for unit in original.split():
                        self.assertIn("start " + unit, log)

    def test_deadline_and_payload(self):
        check = "wait_release_ready 2 true true wyd-game\n"
        for fault in ("bad8082", "bad8083", "html", "socket", "missing:wyd-player"):
            with self.subTest(fault=fault):
                error, log = self.run_stub(check, fault, "wyd-game wyd-player", 1)
                self.assertIn("timed out", error)
                self.assertIn("timeout 1s", log)
                self.assertNotIn("timeout 3s", log)
        self.run_stub(check, initial="wyd-game wyd-player")

    def initial_plan(self):
        first = source("first-install.sh")
        topology = next(line for line in first.splitlines() if line.startswith("second_channel=$("))
        plan = local_paths(first[first.index("install_channel_tools"):first.index("# The authoritative writer")])
        return ('install_channel_tools() { :; }\n' + topology + "\n" + plan
                + 'wait_release_ready 2 "$second_channel" true "${units[@]}"\n')

    def test_initial_profiles(self):
        plan = self.initial_plan()
        self.run_stub(plan, initial="wyd-player")
        self.run_stub(plan, "missing:wyd-game@2", "wyd-player", 1)
        self.run_stub("echo channel2_enabled=false >config/server.txt\n"+plan, "socket", "wyd-player")
        self.run_stub("echo channel2_enabled=false >config/server.txt\n"+plan, "missing:wyd-game", "wyd-player", 1)

    def test_initial_profile_uses_effective_config(self):
        plan = self.initial_plan()
        generator = '''
cat >usr/local/sbin/wyd-channel-configs <<'SH'
#!/usr/bin/env bash
exec "$TEST_PYTHON" -B config/channel-configs.py "$@"
SH
'''
        config = '''
cat >config/server.txt <<'CONFIG'
   CHANNEL2_ENABLED = "1"
   Channel_Id = 1
   LISTEN_ADDRESS = "0.0.0.0:8281"
   Channel2_Language = "pt"
   ; channel2_enabled=false
CONFIG
cp config/server.txt etc/wyd-go/server.txt
'''
        generated = '''
grep -qx 'channel_id=1' etc/wyd-go/server-ch1.txt
grep -qx 'channel_id=2' etc/wyd-go/server-ch2.txt
grep -qx 'listen_address=0.0.0.0:8282' etc/wyd-go/server-ch2.txt
grep -qx 'channel_language=pt' etc/wyd-go/server-ch2.txt
! grep -i '^ *channel2_enabled' etc/wyd-go/server-ch1.txt
'''
        _, enabled = self.run_stub(generator + config + plan + generated, initial="wyd-player")
        self.assertIn("enable wyd-game@1 wyd-game@2\n", enabled)
        error, _ = self.run_stub(generator + config + plan, "missing:wyd-game@1", "wyd-player", 1)
        self.assertIn("Readiness timed out", error)
        _, disabled = self.run_stub(config + 'echo "Channel2_Enabled=F" >>config/server.txt\n' + plan,
                                    initial="wyd-player")
        self.assertIn("enable wyd-game\n", disabled)
        self.assertNotIn("enable wyd-game@", disabled)
        for line, reason in (("CHANNEL2_ENABLED=yes", "Invalid channel2_enabled"),
                             ("channel2_address=127.0.0.1:8282", "Native release requires")):
            with self.subTest(line=line):
                error, events = self.run_stub(config + f'echo "{line}" >>config/server.txt\n' + plan,
                                              initial="wyd-player", want=1)
                self.assertIn(reason, error)
                self.assertEqual(events, "")

    def test_channel_switch_reads_the_active_config(self):
        config = '''
cat >etc/wyd-go/server.txt <<'CONFIG'
channel2_enabled=false
  CHANNEL2_ENABLED = "T"
  CHANNEL2_ADDRESS = "0.0.0.0:8282"
CONFIG
'''
        script = self.channel_switch("enable")
        _, events = self.run_stub(config + script + 'grep -qx "channel_id=2" etc/wyd-go/server-ch2.txt\n')
        self.assertIn("enable wyd-game@1 wyd-game@2\n", events)
        _, events = self.run_stub(config + 'echo "channel2_enabled=0" >>etc/wyd-go/server.txt\n' + script, want=1)
        self.assertEqual(events, "")

    def test_update_reads_the_effective_channel_profile(self):
        update = local_paths(source("update-release.sh"))
        prior = update[update.index("previous_second=$("):update.index('if [ "$game_only" = true ]; then\n    # Preserve')]
        candidate = update[update.index("second_channel=$("):update.index("connections=", update.index("second_channel=$("))]
        config = '''
echo '  CHANNEL2_ENABLED = "True"' >etc/wyd-go/server.txt
echo '  CHANNEL2_ENABLED = "0"' >config/server.txt
'''
        _, events = self.run_stub("channel_processes=false\n" + config + prior + candidate
                                  + 'event "installed=$previous_second staged=$second_channel"\n')
        self.assertEqual(events, "installed=true staged=false\n")
        error, events = self.run_stub("channel_processes=true\n" + config + prior + candidate + "event backup\n", want=1)
        self.assertIn("Switch to single-process mode", error)
        self.assertEqual(events, "")

    def test_initial_stages_units_and_channel_tools(self):
        units = ("wyd-game.service", "wyd-game@.service", "wyd-player.service", "wyd-backup.service",
                 "wyd-backup.timer", "wyd-log-reader.service", "wyd-log-reader.socket")
        tools = {"wyd-channel-configs": "channel-configs.py", "wyd-channel-processes": "channel-processes.sh",
                 "wyd-release-services": "release-services.sh"}
        first = source("first-install.sh")
        install_units = next(line for line in first.splitlines()
                             if line.startswith('install -m 644 "$stage/config/wyd-game.service"'))
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            for path in ("config", "etc/systemd/system", "usr/local/sbin"):
                (root / path).mkdir(parents=True)
            for name in (*units, *tools.values()):
                shutil.copyfile(VPS / name, root / "config" / name)
            script = "set -eu\nstage=.\n" + local_paths(source("release-services.sh") + "\n" + install_units)
            (root / "install.sh").write_text(script + "\ninstall_channel_tools\n", encoding="utf-8", newline="\n")
            completed = subprocess.run([BASH, "install.sh"], cwd=root, text=True, capture_output=True, timeout=10)
            self.assertEqual(completed.returncode, 0, completed.stderr)
            for names, destination in (({name: name for name in units}, "etc/systemd/system"), (tools, "usr/local/sbin")):
                installed = root / destination
                self.assertEqual(set(p.name for p in installed.iterdir()), set(names))
                for name, original in names.items():
                    self.assertEqual((installed / name).read_bytes(), (VPS / original).read_bytes(), name)

    def recovery(self):
        script = local_paths(source("release-recovery.sh"))
        if os.name == "nt":
            script = script.replace("mkdir -m 700", "mkdir")
        return """
units=(wyd-game)
channel_processes=false
stamp=fixture
previous=old
previous_second=true
game_touched=false
player_touched=false
""" + script.replace("$backup_root$", "$backup_root/$")

    def test_plan(self):
        self.run_stub(self.recovery() + r"""
for u in wyd-game.service wyd-game@.service wyd-player.service wyd-log-reader.service wyd-log-reader.socket wyd-backup.timer; do
    touch "config/$u" "etc/systemd/system/$u"
done
check_plan() {
    restart_game=false restart_player=false restart_log_reader=false restart_socket=false restart_timer=false
    echo change > "config/$1"
    plan_units
    [[ "$restart_game $restart_player $restart_log_reader $restart_socket $restart_timer" == "$2" ]]
    : > "config/$1"
}
check_plan wyd-game.service "true false false false false"
check_plan wyd-game@.service "false false false false false"
channel_processes=true
check_plan wyd-game.service "false false false false false"
check_plan wyd-game@.service "true false false false false"
check_plan wyd-player.service "false true false false false"
check_plan wyd-log-reader.service "false false true false false"
check_plan wyd-log-reader.socket "false false false true false"
check_plan wyd-backup.timer "false false false false true"
""")

    def test_recovery(self):
        script = self.recovery() + r"""
mkdir -p old/game proc/101
echo prior >proc/101/exe
for b in wyd-server wyd-player-api wyd-log-reader; do cp proc/101/exe "old/game/$b"; done
switch_to() { echo "$1" >current; }
readlink() { cat current; }
for path in "${release_files[@]}"; do
    mkdir -p "${path%/*}"
    case "$path" in *.socket|*rotation.py) continue;; esac
    echo original >"$path"
done
save_release_state
for path in "${release_files[@]}"; do
    echo changed >"$path"
    if [[ $FAIL == early ]]; then break; fi
done
if [[ $FAIL != early ]]; then
    game_touched=true player_touched=true timer_touched=true reader_touched=true
    echo candidate >current
fi
if [[ $FAIL == identity ]]; then echo candidate >proc/101/exe; fi
recover_release 47
"""
        for fault in ("early", "late", "reload:caddy", "identity"):
            with self.subTest(fault=fault):
                ok = fault in ("early", "late")
                error, log = self.run_stub(script, fault, "wyd-game wyd-player wyd-backup.timer wyd-log-reader.service wyd-log-reader.socket", 47 if ok else 2)
                self.assertIn("Verified recovery" if ok else "Recovery incomplete", error)
                if fault == "early":
                    self.assertNotIn("stop ", log)
                if fault == "reload:caddy":
                    self.assertIn("failed (43)", error)
                if fault == "identity":
                    self.assertIn("verify_process", error)

    def test_stalled_probe(self):
        script = """
timeout() {
    if [[ $4 == curl ]]; then event "stall $3"; return 124; fi
    shift 3
    "$@"
}
wait_release_ready 2 false false wyd-game
"""
        error, log = self.run_stub(script, want=1)
        self.assertEqual(log.splitlines(), ["stall 2s", "stall 1s"])
        self.assertIn("timed out", error)

    def test_pre_grant(self):
        update = source("update-release.sh")
        schema = source("wait-player-schema.sh").replace("SECONDS", "clock")
        gate = update.index("bash config/wait-player-schema.sh")
        self.assertLess(update.index("bash config/check-registration.sh"), gate)
        self.assertLess(gate, update.index("GRANT SELECT"))
        script = """
runuser() {
    if [[ $FAIL == blocked ]]; then return 124; fi
    echo "$FAIL"
}
set -- 2
(
""" + schema + """
)
event grant
"""
        for missing in ("public.accounts", "public.player_guild_mark_targets", "blocked"):
            error, log = self.run_stub(script, missing, want=1)
            self.assertIn("124" if missing == "blocked" else missing, error)
            self.assertNotIn("grant", log)
            self.assertIn("timeout 1s", log)

    def test_guild_mark_projection_read_only(self):
        grant = "GRANT SELECT ON public.player_guild_mark_targets TO wyd_player;"
        for name in ("player-privileges.sql", "update-release.sh"):
            with self.subTest(name=name):
                script = source(name)
                self.assertEqual(script.count(grant), 1)
                self.assertNotIn("player_guild_mark_targets", script.replace(grant, ""))
                self.assertNotIn("public.guild_rows", script)
        update = source("update-release.sh")
        self.assertLess(update.index("bash config/check-registration.sh"), update.index(grant))

    def test_restart_scope(self):
        update = source("update-release.sh")
        script = self.recovery() + """
capture_units "${release_units[@]}"
restart_timer=false restart_socket=false restart_log_reader=false restart_player=false
if [[ $FAIL == timer ]]; then restart_timer=true; else restart_player=true; fi
""" + update[update.index('if [ "$restart_player" = true ]; then player_touched='):update.index("wait_release_ready 30")]
        for item, target in (("timer", "wyd-backup.timer"), ("player", "wyd-player")):
            _, log = self.run_stub(script, item, "wyd-game wyd-player wyd-backup.timer")
            self.assertEqual(log.splitlines(), ["restart " + target, "reload caddy"] if item == "player"
                             else ["reload caddy", "restart " + target])

    def test_registration_revision(self):
        body = source("player-privileges.sql").split("FUNCTION public.wyd_check_player_registration()")[1].split("$$")[1]
        for revision in (body, body.replace("3980", "3981"), ""):
            digest = hashlib.sha256(revision.encode()).hexdigest() if revision else ""
            script = """
python3() { python "$@"; }
timeout() { [[ $3 == 5s && $4 == runuser ]] || return 97; echo "$FAIL"; }
""" + source("check-registration.sh")
            error, _ = self.run_stub(script, digest, want=0 if revision == body else 1)
            if revision != body:
                self.assertIn("revision mismatch", error)

    def test_full_release_checks_registration_before_backup(self):
        update = local_paths(source("update-release.sh"))
        start = update.index("grep -q '^wyd.forjago.com {")
        stop = update.index("systemctl start wyd-backup.service", start)
        preflight = update[start:stop] + "systemctl start wyd-backup.service\n"
        script = '''
channel_processes=false
printf 'wyd.forjago.com {\\n' > config/wyd-site.caddy
bash() {
    [[ $1 == config/check-registration.sh ]] || return 97
    event 'registration check'
    if [[ $FAIL == old ]]; then
        echo 'Registration revision mismatch' >&2
        return 49
    fi
}
''' + preflight
        error, log = self.run_stub(script, fail="old", want=49)
        self.assertIn("revision mismatch", error)
        self.assertEqual(log.splitlines(), ["registration check"])

        _, log = self.run_stub(script)
        self.assertEqual(log.splitlines(), ["registration check", "timeout 3s ss", "start wyd-backup.service"])

#!/usr/bin/env bash
# Relay one Unix socket to the loopback listener of the container that shares
# this network namespace. A restarted target gets a new namespace. Exit when the
# listener stays unreachable, so the restart policy joins the current one.
set -u
socket=${1:?Supply the Unix socket path}
port=${2:?Supply the loopback port}
interval=${RELAY_INTERVAL:-5}
trap 'exit 0' TERM INT

socat "UNIX-LISTEN:$socket,unlink-early,fork,max-children=${RELAY_CONNECTIONS:-200},mode=0660" "TCP4:127.0.0.1:$port" &
relay=$!
trap 'kill "$relay" 2>/dev/null' EXIT
misses=0
while ((misses < 4)); do
    sleep "$interval" &
    wait $!
    kill -0 "$relay" 2>/dev/null || { echo 'The relay process stopped' >&2; exit 1; }
    if (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; then misses=0; else misses=$((misses + 1)); fi
done
echo "Port $port is unreachable. Exit to rejoin the target network" >&2
exit 1

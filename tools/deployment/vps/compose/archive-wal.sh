#!/bin/sh
# PostgreSQL archive_command. Copy one WAL file to the spool that wyd-wal.service empties.
# Exit 0 lets PostgreSQL recycle the file. After any other status it keeps the file and tries again.
set -eu
umask 077
source=${1:?Supply the WAL path}
name=${2:?Supply the WAL file name}
spool=${WYD_WAL_SPOOL:-/var/spool/wyd-wal}
reserve=${WYD_WAL_RESERVE_MB:-3072}

# A full disk stops the game. Below the reserve, drop the file instead of keeping it.
# The next shipment reports the gap. Only a new base backup closes it.
for path in "$source" "$spool"; do
    free=$(df --output=avail -B1M "$path" | tail -n 1 | tr -d ' ')
    if [ "$free" -lt "$reserve" ]; then
        echo "WAL ARCHIVE GAP: dropped $name. Free space is $free MB, reserve is $reserve MB" >&2
        exit 0
    fi
done

target=$spool/$name
if [ -e "$target" ]; then
    # PostgreSQL can repeat a file after a crash. Never replace a different one.
    cmp -s "$source" "$target"
    exit
fi
dd if="$source" of="$target.tmp" bs=1M conv=fsync status=none
mv "$target.tmp" "$target"
sync "$spool"

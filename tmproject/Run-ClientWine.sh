#!/usr/bin/env bash
set -eu

usage() {
    printf '%s\n' 'Usage: bash Run-ClientWine.sh {setup|launcher|game} CLIENT_DIRECTORY [GAME_ARGUMENTS...]'
}

fail() {
    printf 'WYD: %s\n' "$1" >&2
    exit 1
}

if [[ ${1:-} == --help || ${1:-} == -h ]]; then
    usage
    exit 0
fi
if (( $# < 2 )) || { [[ $1 != game ]] && (( $# > 2 )); }; then
    usage >&2
    exit 2
fi

mode=$1
client_dir=$2
shift 2

case "$mode" in
    setup) program=prerequisites/vc_redist.x86.exe ;;
    launcher) program=WYDLauncher.exe ;;
    game) program=WYD.exe ;;
    *)
        usage >&2
        exit 2
        ;;
esac

[[ -n $client_dir && -d $client_dir ]] || fail "Client directory not found: $client_dir"
CDPATH= cd -P -- "$client_dir/."
[[ -f WYD.exe ]] || fail "WYD.exe is missing in $PWD. Use the full 7.48 client."
[[ -f $program ]] || fail "Missing file: $PWD/$program"
if [[ $mode == launcher && ! -f WYDLauncherLanguage.dll ]]; then
    fail "Missing file: $PWD/WYDLauncherLanguage.dll"
fi
command -v wine >/dev/null || fail 'Install Wine with support for 32-bit Windows applications.'

export WINEPREFIX="${WINEPREFIX:-${XDG_DATA_HOME:-$HOME/.local/share}/wyd748/wine-prefix}"
[[ $WINEPREFIX == /* ]] || fail 'WINEPREFIX must be an absolute path.'
mkdir -p -- "$(dirname -- "$WINEPREFIX")"

exec wine "$PWD/$program" "$@"

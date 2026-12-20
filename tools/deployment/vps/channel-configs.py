#!/usr/bin/env python3
"""Derive the channel-process configurations from server.txt (W9 phase 5).

server.txt stays the single source. Channel 1 keeps its listener, language and
staff panel; channel 2 takes channel2_address and channel2_language, has no
staff panel, and exports Guilds.txt to a private path. Each file names the
other channel in channel_peers. Usage: channel-configs.py SERVER_TXT OUT_DIR
Use --channel2-enabled SERVER_TXT to read the effective channel setting.
Use --native-topology SERVER_TXT to also validate the native second listener.
"""
import os
import sys
import tempfile

PEER_KEYS = ('channel2_enabled', 'channel2_address', 'channel2_language', 'channel_peers', 'channel_id')
DEFAULT_CHANNEL2_ADDRESS = '0.0.0.0:8282'


def channel2_enabled(value):
    # Match strconv.ParseBool in the server config reader.
    if value in ('1', 't', 'T', 'true', 'TRUE', 'True'):
        return True
    if value in ('0', 'f', 'F', 'false', 'FALSE', 'False'):
        return False
    raise SystemExit('Invalid channel2_enabled value')


def parse(path):
    lines, values = [], {}
    with open(path, encoding='utf-8') as source:
        for raw in source.read().splitlines():
            key, sep, value = raw.partition('=')
            if sep and not raw.lstrip().startswith(('#', ';')):
                key = key.strip().lower()
                value = value.strip().strip('"')
                if key == 'channel2_enabled':
                    channel2_enabled(value)
                values[key] = value
            lines.append(raw)
    return lines, values


def derive(lines, values, channel):
    overrides = {'channel_id': str(channel), 'channel_peers': '2' if channel == 1 else '1'}
    if channel == 2:
        overrides['listen_address'] = values.get('channel2_address', DEFAULT_CHANNEL2_ADDRESS)
        overrides['channel_language'] = values.get('channel2_language', 'en')
        overrides['web_admin_enabled'] = 'false'
        overrides['guilds_txt'] = '/var/lib/wyd-go/Guilds-ch2.txt'
    out, written = [], set()
    for raw in lines:
        key, sep, _ = raw.partition('=')
        key = key.strip().lower()
        if sep and not raw.lstrip().startswith(('#', ';')):
            if key in PEER_KEYS and key not in overrides:
                continue
            if key in overrides:
                out.append(f'{key}={overrides[key]}')
                written.add(key)
                continue
        out.append(raw)
    for key, value in overrides.items():
        if key not in written:
            out.append(f'{key}={value}')
    return '\n'.join(out) + '\n'


def main():
    if len(sys.argv) != 3:
        raise SystemExit(__doc__)
    mode = sys.argv[1]
    if mode in ('--channel2-enabled', '--native-topology'):
        _, values = parse(sys.argv[2])
        enabled = channel2_enabled(values.get('channel2_enabled', 'false'))
        if mode == '--native-topology' and enabled:
            if values.get('channel2_address', DEFAULT_CHANNEL2_ADDRESS) != DEFAULT_CHANNEL2_ADDRESS:
                raise SystemExit('Native release requires channel2_address=0.0.0.0:8282')
        print('true' if enabled else 'false')
        return
    lines, values = parse(mode)
    if not channel2_enabled(values.get('channel2_enabled', 'false')):
        raise SystemExit('server.txt must enable channel 2 before the channel processes')
    for channel in (1, 2):
        target = os.path.join(sys.argv[2], f'server-ch{channel}.txt')
        text = derive(lines, values, channel)
        handle, temporary = tempfile.mkstemp(dir=sys.argv[2], prefix=f'.server-ch{channel}.')
        with os.fdopen(handle, 'w', encoding='utf-8', newline='\n') as output:
            output.write(text)
        os.chmod(temporary, 0o644)
        os.replace(temporary, target)


if __name__ == '__main__':
    main()

#!/usr/bin/env python3
"""Plan or apply retention of inactive native server releases."""

import argparse
from collections import defaultdict
from contextlib import contextmanager
import os
from pathlib import Path
import re
import shutil
import sys
import time


ROOT = Path('/srv/wyd-go')
CONFIG = Path('/etc/wyd-go')
LINK_ROOTS = (CONFIG, Path('/etc/caddy'), Path('/var/lib/wyd-go'))
RELEASE_ID = re.compile(r'[0-9]{8}T[0-9]{6}Z')


def directory(path):
    return path.is_dir() and not path.is_symlink() and not path.is_junction()


def containing_release(base, path):
    if path.is_relative_to(base):
        relative = path.relative_to(base)
        if relative.parts and RELEASE_ID.fullmatch(relative.parts[0]):
            return relative.parts[0]
    return None


def mountpoints():
    # mountinfo includes bind mounts, including ones on the same device.
    with Path('/proc/self/mountinfo').open(encoding='utf-8', errors='surrogateescape') as content:
        for line in content:
            value = line.split()[4]
            yield Path(re.sub(r'\\([0-7]{3})', lambda m: chr(int(m[1], 8)), value))


def symlink_targets(root, mounts):
    def raise_error(error):
        raise error

    for parent, dirs, files in os.walk(root, onerror=raise_error, followlinks=False):
        for name in dirs + files:
            path = Path(parent) / name
            if path.is_symlink() or path.is_junction():
                if name in dirs:
                    dirs.remove(name)
                target = path.readlink()
                direct = Path(os.path.abspath(path.parent / target))
                yield path, direct
                yield path, path.resolve()
            elif path in mounts and name in dirs:
                dirs.remove(name)


def plan(root, rollback, keep, extra=(), link_roots=(), mounts=()):
    if keep < 1:
        raise ValueError('Keep at least one newest release')
    releases = root / 'releases'
    mounts = set(mounts)
    if not directory(root) or not directory(releases) or releases.resolve() != releases:
        raise ValueError('Invalid deployment release directory')
    if releases in mounts:
        raise ValueError('The release directory must not be a separate mount')
    candidates = {p.name: p for p in releases.iterdir() if RELEASE_ID.fullmatch(p.name) and directory(p)}
    current = root / 'current'
    if not (current.is_symlink() or current.is_junction()):
        raise ValueError('Current must be a link to an installed release')
    active = current.resolve(strict=True)
    if candidates.get(active.name) != active:
        raise ValueError('Current points outside the installed releases')
    if rollback == active.name or rollback not in candidates:
        raise ValueError('Rollback must name an installed, inactive release')

    protected = defaultdict(set)
    protected[active.name].add('active')
    protected[rollback].add('rollback')
    for name in extra:
        if name not in candidates:
            raise ValueError(f'Protected release does not exist: {name}')
        protected[name].add('explicit protection')
    for name in sorted(candidates, reverse=True)[:keep]:
        protected[name].add('newest releases')
    for mount in mounts:
        name = containing_release(releases, mount)
        if name:
            protected[name].add(f'mount at {mount}')
    for scan in (root, *link_roots):
        if not os.path.lexists(scan):
            continue
        if not directory(scan):
            raise ValueError(f'Cannot safely scan link root: {scan}')
        for source, target in symlink_targets(scan, mounts):
            name = containing_release(releases, target)
            if name and name != containing_release(releases, source):
                protected[name].add(f'link from {source}')
    return candidates, protected


def prune(root, rollback, keep, extra, link_roots, read_mounts, apply):
    if apply and not shutil.rmtree.avoids_symlink_attacks:
        raise ValueError('This system does not support safe release deletion')
    candidates, protected = plan(root, rollback, keep, extra, link_roots, read_mounts())
    for name, path in sorted(candidates.items()):
        if name in protected:
            print(f'KEEP {name}: {", ".join(sorted(protected[name]))}')
        elif not apply:
            print(f'WOULD REMOVE {name}')
        else:
            original = path.stat(follow_symlinks=False)
            current_candidates, current_protected = plan(root, rollback, keep, extra, link_roots, read_mounts())
            if (current_candidates.get(name) != path or name in current_protected
                    or path.resolve(strict=True) != path
                    or not os.path.samestat(original, path.stat(follow_symlinks=False))):
                raise ValueError(f'Retention plan changed: {name}; rerun dry-run')
            shutil.rmtree(path)
            print(f'REMOVED {name}')


def eligible_recovery_snapshot(path, releases, protected, mounts):
    candidate = path.name.removeprefix('recovery-')
    if (path.name != f'recovery-{candidate}' or not RELEASE_ID.fullmatch(candidate)
            or candidate in protected or not directory(path)
            or path.resolve() != path or any(mount.is_relative_to(path) for mount in mounts)):
        return False
    verified, previous = path / 'verified', path / 'previous'
    if any(not entry.is_file() or entry.is_symlink() for entry in (verified, previous)):
        return False
    prior = Path(previous.read_text(encoding='utf-8').strip())
    return prior.parent == releases and RELEASE_ID.fullmatch(prior.name) and prior.name not in protected


def prune_recovery(config, root, rollback, keep, extra, link_roots, read_mounts, apply):
    if not directory(config) or config.resolve() != config:
        raise ValueError('Invalid recovery snapshot directory')
    if apply and not shutil.rmtree.avoids_symlink_attacks:
        raise ValueError('This system does not support safe recovery deletion')
    mounts = tuple(read_mounts())
    _, protected = plan(root, rollback, keep, extra, link_roots, mounts)
    for path in sorted(config.glob('recovery-*')):
        if not eligible_recovery_snapshot(path, root / 'releases', protected, mounts):
            continue
        if not apply:
            print(f'WOULD REMOVE {path.name}')
            continue
        original = path.stat(follow_symlinks=False)
        current_mounts = tuple(read_mounts())
        _, current_protected = plan(root, rollback, keep, extra, link_roots, current_mounts)
        if (not eligible_recovery_snapshot(path, root / 'releases', current_protected, current_mounts)
                or not os.path.samestat(original, path.stat(follow_symlinks=False))):
            raise ValueError(f'Retention plan changed: {path.name}; rerun dry-run')
        shutil.rmtree(path)
        print(f'REMOVED {path.name}')


@contextmanager
def release_lock(root, timeout=30):
    import fcntl

    descriptor = os.open(root / '.release.lock', os.O_CREAT | os.O_NOFOLLOW | os.O_RDWR, 0o644)
    try:
        deadline = time.monotonic() + timeout
        while True:
            try:
                fcntl.flock(descriptor, fcntl.LOCK_EX | fcntl.LOCK_NB)
                break
            except BlockingIOError:
                if time.monotonic() >= deadline:
                    raise ValueError('Release lock is busy') from None
                time.sleep(0.1)
        yield
    finally:
        os.close(descriptor)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--rollback', required=True, metavar='RELEASE', help='installed inactive release to preserve')
    parser.add_argument('--keep', type=int, default=3, metavar='N', help='preserve the newest N releases (default: 3)')
    parser.add_argument('--protect', action='append', default=[], metavar='RELEASE', help='also preserve this release')
    parser.add_argument('--include-recovery', action='store_true', help='include verified recovery snapshots outside retention')
    parser.add_argument('--apply', action='store_true', help='remove planned releases (default: print only)')
    args = parser.parse_args()
    if sys.platform != 'linux' or not directory(ROOT) or ROOT.resolve() != ROOT:
        parser.error('Run on the Linux deployment host with an installed release tree')
    try:
        with release_lock(ROOT):
            prune(ROOT, args.rollback, args.keep, args.protect, LINK_ROOTS, mountpoints, args.apply)
            if args.include_recovery:
                prune_recovery(CONFIG, ROOT, args.rollback, args.keep, args.protect, LINK_ROOTS, mountpoints, args.apply)
    except (OSError, RuntimeError, ValueError) as error:
        parser.exit(1, f'{error}\n')


if __name__ == '__main__':
    main()

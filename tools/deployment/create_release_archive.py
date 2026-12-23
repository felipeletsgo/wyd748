"""Write a reproducible release archive from the staging tree."""

import argparse
import gzip
from pathlib import Path
import tarfile


EXECUTABLES = {"game/wyd-server", "game/wyd-player-api", "game/wyd-payment-api", "game/wyd-log-reader"}


def add_tree(archive, path, name):
    if path.is_symlink():
        raise ValueError(f"Unexpected symbolic link: {name}")
    entry = tarfile.TarInfo(name)
    if path.is_dir():
        entry.type = tarfile.DIRTYPE
        entry.mode = 0o755
        archive.addfile(entry)
        for child in sorted(path.iterdir(), key=lambda item: item.name):
            add_tree(archive, child, f"{name}/{child.name}")
    elif path.is_file():
        entry.mode = 0o755 if name in EXECUTABLES else 0o644
        with path.open("rb") as payload:
            entry.size = path.stat().st_size
            archive.addfile(entry, payload)
    else:
        raise ValueError(f"Unexpected archive entry: {name}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--game-only", action="store_true")
    args = parser.parse_args()
    created = False
    try:
        with args.output.open("xb") as output:
            created = True
            with gzip.GzipFile(filename="", fileobj=output, mode="wb", mtime=0) as compressed:
                with tarfile.open(fileobj=compressed, mode="w|", format=tarfile.PAX_FORMAT) as archive:
                    add_tree(archive, args.root / "game", "game")
                    if not args.game_only:
                        add_tree(archive, args.root / "web", "web")
    except BaseException:
        if created:
            args.output.unlink()
        raise


if __name__ == "__main__":
    main()

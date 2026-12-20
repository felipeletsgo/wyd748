"""Resolve common mesh dependencies of the shipped Field*.dat records."""
import argparse
import struct
from pathlib import Path

RUNTIME = Path(__file__).resolve().parents[2] / "SOURCE/CLIENT/client748"
# The 7.48 field requests these IDs. No reviewed list binds either occurrence.
UNBOUND = {("Field0529.dat", 44352, 674), ("Field0529.dat", 46820, 674)}
# TMObjectContainer::Load creates these additional TMEffectMesh objects.
COMPANION_MESHES = {
    1528: (1555,),
    1540: (1556,),
    1541: (1557,),
    1542: (1558,),
    1543: (1559,),
    1597: (1598,),
    1980: (1979, 1981),
}


def common_mesh(kind):
    # TMObjectContainer::Load handles animated actors, effects and null markers separately.
    return not (kind in {2, 4, 6, 7, 12, 121, 657, 658}
                or 331 <= kind <= 344 or 351 <= kind <= 378 or 501 <= kind <= 505)


def missing(runtime):
    meshes = {}
    for line in (runtime / "mesh/MeshList.txt").read_bytes().splitlines():
        if line.strip():
            index, name, *_ = line.split()
            meshes[int(index)] = runtime / name.decode("ascii").replace("\\", "/")
    fields = sorted((runtime / "Env").glob("Field*.dat"))
    if not fields:
        raise ValueError("No field records found")
    # The target filesystem is case insensitive. CI can run on Linux.
    available = {path.relative_to(runtime).as_posix().casefold()
                 for directory in runtime.iterdir() if directory.name.casefold() in {"mesh", "effect"}
                 for path in directory.iterdir() if path.is_file()}
    required = {}
    for path in fields:
        data = path.read_bytes()
        offset = 0
        while offset < len(data):
            kind, = struct.unpack_from("<I", data, offset)
            if common_mesh(kind):
                required.setdefault(kind, []).append((path.name, offset, kind))
            for dependency in COMPANION_MESHES.get(kind, ()):
                required.setdefault(dependency, []).append((path.name, offset, dependency))
            offset += 36 if 501 <= kind <= 506 or 511 <= kind <= 518 or 520 <= kind < 600 else 28
        if offset != len(data):
            raise ValueError(f"Invalid field record in {path}")
    return {site for key, sites in required.items()
            if key not in meshes or meshes[key].relative_to(runtime).as_posix().casefold() not in available for site in sites}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--allow-known", action="store_true", help="Accept only the two documented 7.48 gaps")
    args = parser.parse_args()
    gaps = missing(RUNTIME)
    for path, offset, index in sorted(gaps):
        print(f"Unresolved field mesh {index} in {path} at {offset}")
    if gaps - (UNBOUND if args.allow_known else set()):
        raise SystemExit(1)

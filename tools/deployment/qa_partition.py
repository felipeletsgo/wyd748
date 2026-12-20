"""Partition staged release content. Keep all beta inputs in the source tree."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import struct
from zipfile import BadZipFile, ZipFile

MANIFEST = Path(__file__).with_name("qa-content.json")
QA = json.loads(MANIFEST.read_text(encoding="utf-8"))
RESERVED = {int(k) for k in QA["items"]}
TEMPLATES = QA["templates"]
CATALOGS = ("catalog/itemlist.csv", "catalog/Itemname.csv")
CLIENT = [prefix + name for prefix in ("", "EN/", "PT/")
          for name in ("ItemList.bin", "Itemname.bin", "itemhelp.dat")] + ["ItemListWide.csv"]


def load(path):
    return json.loads(path.read_bytes())


def rows(blob):
    for line in blob.splitlines(keepends=True):
        key = line.split(b",", 1)[0].strip()
        yield int(key) if key.isdigit() else None, line


def references(path):
    for line in path.read_bytes().splitlines():
        match = re.match(rb"\s*(?:Leader|Follower)\s*:\s*(\S+)", line, re.I)
        if match:
            yield match[1].decode("ascii")


def validate_sources(data):
    overlays = ("NPCGenerTest.txt", "NPCGenerVisualQA.txt")
    names = {key for name in overlays for key in references(data / "spawns" / name)}
    if names != set(TEMPLATES.values()) or len(names) != len(TEMPLATES):
        raise ValueError("QA overlay and template manifest differ")
    for file, name in TEMPLATES.items():
        if load(data / "npcs" / file)["name"] != name:
            raise ValueError(f"QA template identity changed: {file}")
    for file in CATALOGS:
        found = {}
        for key, line in rows((data / file).read_bytes()):
            if key in RESERVED:
                if str(key) in found:
                    raise ValueError(f"Duplicate reserved ID {key}")
                found[str(key)] = line.split(b",")[1].strip().decode("ascii")
        if found != QA["items"]:
            raise ValueError(f"Reserved item identity changed in {file}")


def item_refs(value):
    if isinstance(value, list):
        for child in value:
            yield from item_refs(child)
    elif isinstance(value, dict):
        for key, child in value.items():
            if key == "index" and child:
                yield child
            yield from item_refs(child)


def check_stage(stage):
    names = set()
    items = set()
    for file in CATALOGS:
        ids = {key for key, _ in rows((stage / file).read_bytes()) if key}
        if RESERVED & ids:
            raise ValueError(f"Reserved items in {file}")
        if file == CATALOGS[0]:
            items = ids
    for path in (stage / "npcs").glob("*.json"):
        npc = load(path)
        key = npc["name"]
        if key in names or key in TEMPLATES.values() or path.name in TEMPLATES:
            raise ValueError(f"Duplicate or QA template {path.name}")
        missing = set(item_refs(npc)) - items
        if missing:
            raise ValueError(f"Unresolved items in {key}: {sorted(missing)}")
        names.add(key)
    roles = load(stage / "content/npc-roles.json")
    required = {v for v in roles.values() if isinstance(v, str)}
    required.add(roles["towerWar"]["template"])
    required.update(row["template"] for row in roles["noatumTowers"])
    for path in (stage / "spawns").rglob("*.txt"):
        required.update(references(path))
    if required - names:
        raise ValueError(f"Unresolved templates: {sorted(required - names)}")
    forbidden = [*TEMPLATES.values(), *(Path(k).stem for k in TEMPLATES), *QA["items"], *QA["items"].values()]
    marker = re.compile(rb"(?<!\w)(?:" + b"|".join(re.escape(k.encode()) for k in forbidden) + rb")(?!\w)", re.I)
    for path in stage.rglob("*"):
        if path.suffix.lower() in (".json", ".csv", ".txt", ".ini", ".lua") and path.is_file():
            match = marker.search(path.read_bytes())
            if match:
                raise ValueError(f"QA reference {match[0]!r} in {path}")
    print(f"Launch data verified: {len(names)} templates and {len(items)} items")


def partition(source, stage):
    if source.resolve() == stage.resolve():
        raise ValueError("Expected separate staging directory")
    validate_sources(source)
    for file in CATALOGS:
        path = stage / file
        path.write_bytes(b"".join(line for key, line in rows(path.read_bytes()) if key not in RESERVED))
    path = stage / "content/volatiles.json"
    rules = load(path)
    for key in QA["items"]:
        rules["items"].pop(key, None)
    path.write_text(json.dumps(rules, ensure_ascii=False, indent=2) + "\n", encoding="utf-8", newline="\n")
    check_stage(stage)


def check_portal(stage, dist):
    catalog = load(dist.parent / "catalog.generated.json")
    hashes = {row["file"]: row["sha256"] for row in catalog["sources"]}
    if not set(CATALOGS).issubset(hashes):
        raise ValueError("Missing portal catalog sources")
    for name, digest in hashes.items():
        if hashlib.sha256((stage / name).read_bytes()).hexdigest() != digest:
            raise ValueError(f"Portal source drift: {name}")
    ids = {row["id"] for row in catalog["items"]}
    pages = {int(p.parent.name) for p in (dist / "database/items").glob("*/index.html")
             if p.parent.name.isdigit()}
    if not ids or ids & RESERVED or ids != pages:
        raise ValueError("Portal item pages differ from launch catalog")
    print(f"Portal verified: {len(hashes)} source hashes and {len(pages)} item pages")


def client_bytes(name, blob):
    # Reuse the existing 7.48 codec without importing any game content.
    from runpy import run_path
    filename = Path(name).name
    if filename == "ItemList.bin":
        codec = run_path(str(Path(__file__).resolve().parents[1] / "client-assets/build_client_locales.py"))
        checksum = codec["checksum"]
        if len(blob) != 6500 * 140 + 4 or checksum(blob[:-4]) != struct.unpack("<I", blob[-4:])[0]:
            raise ValueError(f"Invalid catalog checksum or size: {name}")
        data = bytearray(blob[:-4])
        for key in RESERVED:
            data[key * 140:(key + 1) * 140] = b"\x5a" * 140
        return bytes(data) + struct.pack("<I", checksum(data))
    if filename == "Itemname.bin":
        if not blob or len(blob) % 68:
            raise ValueError(f"Invalid name table: {name}")
        data = bytearray(blob)
        for pos in range(0, len(blob), 68):
            if struct.unpack_from("<i", blob, pos)[0] in RESERVED:
                data[pos:pos+68] = struct.pack("<i", -1) + bytes(64)
        return bytes(data)
    if filename == "ItemListWide.csv":
        return b"".join(line for key, line in rows(blob) if key not in RESERVED)
    if filename == "itemhelp.dat":
        keep = True
        data = bytearray()
        for line in blob.splitlines(keepends=True):
            if line.strip().isdigit():
                keep = int(line) not in RESERVED
            if keep:
                data.extend(line)
        return bytes(data)
    raise ValueError(f"Unknown catalog path: {name}")


def check_client(bundle):
    for path in CLIENT:
        data = bundle.read(path)
        if client_bytes(path, data) != data:
            raise ValueError(f"Reserved item in {path}")


def verify_client_archive(path):
    with path.open("rb") as source:
        digest = hashlib.file_digest(source, "sha256").hexdigest()
        with ZipFile(source) as bundle:
            names = [entry.filename for entry in bundle.infolist()]
            required = set(CLIENT)
            if len(names) != len({name.replace("\\", "/").casefold() for name in names}):
                raise ValueError("Archive has duplicate Windows paths")
            missing = required - set(names)
            if missing:
                raise ValueError(f"Missing launch catalogs: {', '.join(sorted(missing))}")
            check_client(bundle)
        source.seek(0)
        if hashlib.file_digest(source, "sha256").hexdigest() != digest:
            raise ValueError("Archive changed during validation")
    return digest


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="operation", required=True)
    server = sub.add_parser("server")
    server.add_argument("source", type=Path)
    server.add_argument("stage", type=Path)
    sub.add_parser("verify").add_argument("stage", type=Path)
    portal = sub.add_parser("portal")
    portal.add_argument("stage", type=Path)
    portal.add_argument("dist", type=Path)
    sub.add_parser("paths")
    client = sub.add_parser("client")
    client.add_argument("name", choices=CLIENT)
    client.add_argument("file", type=Path)
    sub.add_parser("verify-client").add_argument("archive", type=Path)
    args = parser.parse_args()
    if args.operation == "paths":
        print("\n".join(CLIENT))
    elif args.operation == "client":
        args.file.write_bytes(client_bytes(args.name, args.file.read_bytes()))
    elif args.operation == "portal":
        check_portal(args.stage, args.dist)
    elif args.operation == "verify-client":
        try:
            print(verify_client_archive(args.archive))
        except (OSError, ValueError, BadZipFile) as error:
            parser.exit(1, f"{error}\n")
    elif args.operation == "server":
        partition(args.source, args.stage)
    else:
        check_stage(args.stage)

"""Exports 7.48 NewUI artwork from the client textures for the public portal.

UI/*.wyt textures are uncompressed TGA images behind a 4-byte "WT10" prefix.
Only the 7.48 NewUI sheets are used (ServerList2.wyt, loginbox2.wyt) plus the
7.48 login logo; the pre-7.48 classic sheets are not. This script writes, into
SOURCE/SERVER/web/portal/public/ui/:

* panel.png  - the empty stone window of the server list, for a CSS 9-slice;
* button.png - the login-box button, for a CSS 9-slice;
* field.png  - the login-box text field, for a CSS 9-slice;
* title.png  - the ornamented title plate under the login box, for a CSS 9-slice;
* logo.png   - the "WYD II FC" login logo (logo1.wyt + logo2.wyt).

Run from the repository root:  python -B -I tools/client-assets/export_portal_ui.py
"""
import shutil
import struct
import tempfile
import zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
UI = ROOT / "SOURCE/CLIENT" / "client748" / "UI"
OUT = ROOT / "SOURCE/SERVER" / "web" / "portal" / "public" / "ui"


# Each rectangle uses exclusive right and bottom coordinates.
CROPS = {
    "panel.png": (("ServerList2.wyt", 144, 0, 256, 256),),
    "button.png": (("loginbox2.wyt", 22, 86, 93, 106),),
    "field.png": (("loginbox2.wyt", 80, 33, 186, 49),),
    "title.png": (("loginbox2.wyt", 1, 176, 242, 200),),
    "logo.png": (("logo1.wyt", 2, 42, 256, 206), ("logo2.wyt", 0, 42, 251, 206)),
}


def read_wyt(path: Path):
    data = path.read_bytes()
    if len(data) < 22 or data[:4] != b"WT10":
        raise ValueError(f"{path.name} needs a complete WT10 header")
    id_length, palette, image_type = data[4:7]
    width, height, bpp, descriptor = struct.unpack_from("<HHBB", data, 16)
    if palette or image_type != 2 or bpp not in (24, 32) or descriptor & 0xD0:
        raise ValueError(f"{path.name} has an unsupported TGA layout")
    step = bpp // 8
    pixels = memoryview(data)[22 + id_length:]
    if not width or not height or len(pixels) < width * height * step:
        raise ValueError(f"{path.name} lacks complete pixel data for {width}x{height}")
    image = []
    for y in range(height):
        source = y if descriptor & 0x20 else height - 1 - y
        row = []
        for x in range(width):
            o = (source * width + x) * step
            b, g, r = pixels[o], pixels[o + 1], pixels[o + 2]
            row.append((r, g, b, pixels[o + 3] if step == 4 else 255))
        image.append(row)
    return image


def render(sheets, rectangles):
    height = len(sheets[rectangles[0][0]])
    rows = []
    for name, left, top, right, bottom in rectangles:
        sheet = sheets[name]
        if len(sheet) != height:
            raise ValueError("Logo sheets must have the same height")
        if right > len(sheet[0]) or bottom > height:
            raise ValueError(f"{name} cannot supply the rectangle ending at {right},{bottom}")
        part = [row[left:right] for row in sheet[top:bottom]]
        if not rows:
            rows = part
        else:
            for row, extra in zip(rows, part, strict=True):
                row.extend(extra)
    return rows


def write_png(path: Path, image, width: int, height: int):
    if len(image) != height or any(len(row) != width for row in image):
        raise ValueError(f"{path.name} must be {width}x{height}")
    raw = b"".join(b"\0" + bytes(c for px in row for c in px) for row in image)

    def chunk(kind, payload):
        return (struct.pack(">I", len(payload)) + kind + payload +
                struct.pack(">I", zlib.crc32(kind + payload) & 0xFFFFFFFF))

    encoded = (
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 6, 0, 0, 0))
        + chunk(b"IDAT", zlib.compress(raw, 9))
        + chunk(b"IEND", b"")
    )
    path.write_bytes(encoded)
    if path.read_bytes() != encoded:
        raise OSError(f"Could not verify {path.name}")


def install_set(stage: Path, output: Path):
    # Preserve unrelated files and keep a recovery copy until all moves succeed.
    output.mkdir(parents=True, exist_ok=True)
    backup = Path(tempfile.mkdtemp(prefix="previous-", dir=stage.parent))
    installed = []
    keep_backup = False
    try:
        for name in CROPS:
            current = output / name
            if current.is_symlink():
                raise ValueError(f"Expected a regular file at {current}")
            if current.exists():
                shutil.copy2(current, backup / name)
        for name in CROPS:
            (stage / name).replace(output / name)
            installed.append(name)
    except BaseException as cause:
        failures = []
        for name in reversed(installed):
            try:
                previous = backup / name
                if previous.exists():
                    previous.replace(output / name)
                else:
                    (output / name).unlink(missing_ok=True)
            except OSError as error:
                failures.append(str(error))
        if failures:
            keep_backup = True
            raise OSError(f"Restore remaining files from {backup}. {failures}") from cause
        raise
    finally:
        if not keep_backup:
            shutil.rmtree(backup)


def export(ui: Path, output: Path, work: Path):
    sheets = {}
    for rectangles in CROPS.values():
        for name, *_ in rectangles:
            if name not in sheets:
                sheets[name] = read_wyt(ui / name)
    work.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="stage-", dir=work) as folder:
        stage = Path(folder)
        for name, rectangles in CROPS.items():
            width = sum(right - left for _, left, _, right, _ in rectangles)
            height = rectangles[0][4] - rectangles[0][2]
            write_png(stage / name, render(sheets, rectangles), width, height)
        install_set(stage, output)


def main():
    try:
        export(UI, OUT, ROOT / "build/temporary/portal-ui")
    except (OSError, ValueError) as error:
        raise SystemExit(f"Portal UI export failed. {error}") from error
    for name in CROPS:
        print(OUT / name)


if __name__ == "__main__":
    main()

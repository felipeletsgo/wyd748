"""Read and replace dialog resources in the pinned native launcher image."""
import ctypes
import struct
from ctypes import wintypes
from pathlib import Path


def read_sz(b, o):
    w = struct.unpack_from("<H", b, o)[0]
    if w == 0:
        return "", o + 2
    if w == 0xFFFF:
        return struct.unpack_from("<H", b, o + 2)[0], o + 4
    e = o
    while struct.unpack_from("<H", b, e)[0]:
        e += 2
    return b[o:e].decode("utf-16le"), e + 2


def write_sz(v):
    if isinstance(v, int):
        return struct.pack("<HH", 0xFFFF, v)
    return v.encode("utf-16le") + b"\0\0"


def parse_dialog(b):
    ex = struct.unpack_from("<HH", b, 0) == (1, 0xFFFF)
    if ex:
        _, _, helpid, exstyle, style, n, x, y, cx, cy = struct.unpack_from("<HHIIIHhhhh", b, 0)
        o = 26
    else:
        style, exstyle, n, x, y, cx, cy = struct.unpack_from("<IIHhhhh", b, 0)
        helpid, o = 0, 18
    menu, o = read_sz(b, o)
    cls, o = read_sz(b, o)
    title, o = read_sz(b, o)
    font = None
    if style & 0x40:  # DS_SETFONT
        if ex:
            font = struct.unpack_from("<HHBB", b, o)
            o += 6
        else:
            font = (struct.unpack_from("<H", b, o)[0],)
            o += 2
        face, o = read_sz(b, o)
        font = font + (face,)
    items = []
    for _ in range(n):
        o = (o + 3) & ~3
        if ex:
            hid, es, st, ix, iy, icx, icy, iid = struct.unpack_from("<IIIhhhhI", b, o)
            o += 24
        else:
            st, es, ix, iy, icx, icy, iid = struct.unpack_from("<IIhhhhH", b, o)
            o += 18
            hid = 0
        c, o = read_sz(b, o)
        t, o = read_sz(b, o)
        ln = struct.unpack_from("<H", b, o)[0]
        extra = b[o + 2:o + 2 + ln]
        o += 2 + ln
        items.append(dict(help=hid, exstyle=es, style=st, x=ix, y=iy, cx=icx, cy=icy, id=iid,
                          cls=c, text=t, extra=extra))
    return dict(ex=ex, helpid=helpid, exstyle=exstyle, style=style, x=x, y=y, cx=cx, cy=cy,
                menu=menu, cls=cls, title=title, font=font, items=items)


def build_dialog(g):
    out = bytearray()
    if g["ex"]:
        out += struct.pack("<HHIIIHhhhh", 1, 0xFFFF, g["helpid"], g["exstyle"], g["style"],
                           len(g["items"]), g["x"], g["y"], g["cx"], g["cy"])
    else:
        out += struct.pack("<IIHhhhh", g["style"], g["exstyle"], len(g["items"]),
                           g["x"], g["y"], g["cx"], g["cy"])
    out += write_sz(g["menu"]) + write_sz(g["cls"]) + write_sz(g["title"])
    if g["font"] is not None:
        if g["ex"]:
            out += struct.pack("<HHBB", *g["font"][:4])
        else:
            out += struct.pack("<H", g["font"][0])
        out += write_sz(g["font"][-1])
    for it in g["items"]:
        while len(out) % 4:
            out += b"\0"
        if g["ex"]:
            out += struct.pack("<IIIhhhhI", it["help"], it["exstyle"], it["style"], it["x"], it["y"],
                               it["cx"], it["cy"], it["id"])
        else:
            out += struct.pack("<IIhhhhH", it["style"], it["exstyle"], it["x"], it["y"],
                               it["cx"], it["cy"], it["id"])
        out += write_sz(it["cls"]) + write_sz(it["text"]) + struct.pack("<H", len(it["extra"]))
        out += it["extra"]
    return bytes(out)


def rsrc_section(pe: bytes):
    """Returns (file offset, RVA) of .rsrc from the section table."""
    header = struct.unpack_from("<I", pe, 0x3C)[0]
    count, optional = struct.unpack_from("<H", pe, header + 6)[0], struct.unpack_from("<H", pe, header + 20)[0]
    for i in range(count):
        entry = header + 24 + optional + i * 40
        if pe[entry:entry + 6] == b".rsrc" + bytes(1):
            rva, _, raw = struct.unpack_from("<III", pe, entry + 12)
            return raw, rva
    raise SystemExit("image has no .rsrc section")


def resource(pe: bytes, type_id: int, name_id: int, lang: int) -> bytes:
    """Reads one resource by type, numeric name and language."""
    base_off, base_rva = rsrc_section(pe)

    def find(dir_off, key):
        named, ids = struct.unpack_from("<HH", pe, base_off + dir_off + 12)
        for i in range(named + ids):
            name, off = struct.unpack_from("<II", pe, base_off + dir_off + 16 + i * 8)
            if name == key:
                return off
        raise SystemExit(f"resource {type_id}/{name_id}/{lang} not found")

    off = find(find(find(0, type_id) & 0x7FFFFFFF, name_id) & 0x7FFFFFFF, lang)
    rva, size = struct.unpack_from("<II", pe, base_off + off)
    return pe[rva - base_rva + base_off:rva - base_rva + base_off + size]


def update_resources(path: Path, updates):
    k32 = ctypes.WinDLL("kernel32", use_last_error=True)
    k32.BeginUpdateResourceW.restype = wintypes.HANDLE
    k32.BeginUpdateResourceW.argtypes = [wintypes.LPCWSTR, wintypes.BOOL]
    k32.UpdateResourceW.argtypes = [wintypes.HANDLE, ctypes.c_void_p, ctypes.c_void_p, wintypes.WORD,
                                    ctypes.c_void_p, wintypes.DWORD]
    k32.EndUpdateResourceW.argtypes = [wintypes.HANDLE, wintypes.BOOL]
    handle = k32.BeginUpdateResourceW(str(path), False)
    if not handle:
        raise SystemExit(f"BeginUpdateResource failed: {ctypes.get_last_error()}")
    for type_id, name_id, lang, data in updates:
        buf = ctypes.create_string_buffer(data, len(data))
        if not k32.UpdateResourceW(handle, type_id, name_id, lang, buf, len(data)):
            k32.EndUpdateResourceW(handle, True)
            raise SystemExit(f"UpdateResource {type_id}/{name_id} failed: {ctypes.get_last_error()}")
    if not k32.EndUpdateResourceW(handle, False):
        raise SystemExit(f"EndUpdateResource failed: {ctypes.get_last_error()}")

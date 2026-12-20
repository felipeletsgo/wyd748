"""Exercise portal export in isolated directories. Never write to the public tree."""
import hashlib
from pathlib import Path
import struct
import tempfile
import unittest
from unittest.mock import patch
import zlib

import export_portal_ui as ui


EXPECTED = {
    "panel.png": (112, 256),
    "button.png": (71, 20),
    "field.png": (106, 16),
    "title.png": (241, 24),
    "logo.png": (505, 164),
}


def files(folder):
    return {path.name: path.read_bytes() for path in folder.iterdir()}


class PortalExportTests(unittest.TestCase):
    def setUp(self):
        work = ui.ROOT / "build/temporary/portal-ui-tests"
        work.mkdir(parents=True, exist_ok=True)
        temp = tempfile.TemporaryDirectory(dir=work)
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.target = self.root / "output"
        self.target.mkdir()
        for name in [*EXPECTED, "unrelated.txt"]:
            (self.target / name).write_bytes(name.encode())
        self.originals = files(self.target)

    def test_stock_matches_public_files(self):
        ui.export(ui.UI, self.target, self.root)
        self.assertEqual(set(files(self.target)), set(self.originals))
        for name, size in EXPECTED.items():
            with self.subTest(image=name):
                exported = self.png_pixel_digest(self.target / name, size)
                published = self.png_pixel_digest(ui.OUT / name, size)
                self.assertEqual(exported, published)
                print(name, exported)

    def png_pixel_digest(self, path, size):
        data = path.read_bytes()
        self.assertEqual(data[:8], b"\x89PNG\r\n\x1a\n")
        width, height = size
        offset = 8
        payloads = []
        for expected_kind in (b"IHDR", b"IDAT", b"IEND"):
            length, kind = struct.unpack_from(">I4s", data, offset)
            self.assertEqual(kind, expected_kind)
            end = offset + 8 + length
            payload = data[offset + 8:end]
            checksum, = struct.unpack_from(">I", data, end)
            self.assertEqual(checksum, zlib.crc32(kind + payload))
            payloads.append(payload)
            offset = end + 4
        self.assertEqual(offset, len(data))
        header, compressed, trailer = payloads
        self.assertEqual(header, struct.pack(">IIBBBBB", width, height, 8, 6, 0, 0, 0))
        self.assertEqual(trailer, b"")
        stride = 1 + 4 * width
        decoder = zlib.decompressobj()
        rows = decoder.decompress(compressed, stride * height + 1)
        self.assertTrue(decoder.eof)
        self.assertEqual(decoder.unused_data, b"")
        self.assertEqual(len(rows), stride * height)
        self.assertEqual(rows[::stride], bytes(height))
        return hashlib.sha256(rows).hexdigest()

    def test_invalid_sources_keep_previous_set(self):
        sources = self.root / "input"
        sources.mkdir()
        originals = {}
        for rectangles in ui.CROPS.values():
            for name, *_ in rectangles:
                originals[name] = (ui.UI / name).read_bytes()
                (sources / name).write_bytes(originals[name])
        for name, offset, value in [
            ("ServerList2.wyt", 16, 255),
            ("loginbox2.wyt", 16, 90),
            ("loginbox2.wyt", 18, 199),
            ("logo1.wyt", 16, 255),
            ("logo2.wyt", 16, 250),
            ("logo2.wyt", 18, 255),
        ]:
            with self.subTest(sheet=name, offset=offset):
                data = bytearray(originals[name])
                struct.pack_into("<H", data, offset, value)
                (sources / name).write_bytes(data)
                with self.assertRaises(ValueError):
                    ui.export(sources, self.target, self.root)
                self.assertEqual(files(self.target), self.originals)
                (sources / name).write_bytes(originals[name])
        last = sources / "logo2.wyt"
        for bad in [b"WT10", b"BAD!" + data[4:], originals[last.name][:-32]]:
            last.write_bytes(bad)
            with self.assertRaises(ValueError):
                ui.export(sources, self.target, self.root)
            self.assertEqual(files(self.target), self.originals)
        last.unlink()
        with self.assertRaises(FileNotFoundError):
            ui.export(sources, self.target, self.root)
        self.assertEqual(files(self.target), self.originals)

    def test_failed_replacement_restores_every_position(self):
        replace = Path.replace
        for name in EXPECTED:
            with self.subTest(position=name):
                stage = self.root / name
                stage.mkdir()
                for output in EXPECTED:
                    (stage / output).write_bytes(b"replacement")

                def fail(source, target):
                    if source == stage / name:
                        raise PermissionError(name)
                    return replace(source, target)

                with patch.object(Path, "replace", fail), self.assertRaises(PermissionError):
                    ui.install_set(stage, self.target)
                self.assertEqual(files(self.target), self.originals)

    def test_missing_previous_files_and_restore_failure(self):
        stage = self.root / "stage"
        stage.mkdir()
        for output in EXPECTED:
            (stage / output).write_bytes(b"replacement")
        (self.target / "field.png").unlink()
        replace = Path.replace

        def fail(source, target):
            if source == stage / "logo.png" or (source.parent != stage and source.name == "button.png"):
                raise PermissionError(source.name)
            return replace(source, target)

        with patch.object(Path, "replace", fail), self.assertRaisesRegex(OSError, "Restore remaining"):
            ui.install_set(stage, self.target)
        backup, = self.root.glob("previous-*")
        self.assertEqual((backup / "button.png").read_bytes(), self.originals["button.png"])
        self.assertFalse((self.target / "field.png").exists())
        for name in ("panel.png", "title.png", "logo.png", "unrelated.txt"):
            self.assertEqual((self.target / name).read_bytes(), self.originals[name])

    def test_corrupt_staged_write_aborts_before_replacement(self):
        write = Path.write_bytes

        def corrupt(path, data):
            return write(path, data[:-1] if path.name == "title.png" else data)

        with patch.object(Path, "write_bytes", corrupt), self.assertRaisesRegex(OSError, "title.png"):
            ui.export(ui.UI, self.target, self.root)
        self.assertEqual(files(self.target), self.originals)


if __name__ == "__main__":
    unittest.main()

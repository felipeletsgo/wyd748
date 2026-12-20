"""Exercise release rejection without changing source assets."""
import json
from pathlib import Path
import shutil
import tempfile
import unittest

import qa_partition as q


class LaunchGate(unittest.TestCase):
    def setUp(self):
        self.source = Path(__file__).resolve().parents[2] / "SOURCE/SERVER/data"
        self.stage = Path(self.enterContext(tempfile.TemporaryDirectory()))
        for name in (*q.CATALOGS, "content/npc-roles.json", "content/volatiles.json", "spawns/NPCGener.txt"):
            (self.stage / name).parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(self.source / name, self.stage / name)
        shutil.copytree(self.source / "npcs", self.stage / "npcs", ignore=shutil.ignore_patterns(*q.TEMPLATES))
        q.partition(self.source, self.stage)

    def test_reject_invalid_stage(self):
        qa_file = next(iter(q.TEMPLATES))
        for name, data, reason in [
            ("npcs/" + qa_file, (self.source / "npcs" / qa_file).read_bytes(), "QA template"),
            ("spawns/unknown.txt", b"Leader: AbsentTemplate", "Unresolved templates"),
            ("spawns/beta.txt", b"Follower: ShopShldDE", "Unresolved templates"),
            ("npcs/Bad.json", b'{"name":"Bad","carry":[{"index":6015}]}', "Unresolved items"),
            ("npcs/Bad.json", b'{"name":"Bad","carry":[{"index":65535}]}', "Unresolved items"),
            ("content/extra.json", b'{"item":6018}', "QA reference"),
        ]:
            with self.subTest(name=name, data=data[:40]):
                path = self.stage / name
                path.write_bytes(data)
                with self.assertRaisesRegex(ValueError, reason):
                    q.check_stage(self.stage)
                path.unlink()
        for name in q.CATALOGS:
            with self.subTest(name=name):
                path = self.stage / name
                clean = path.read_bytes()
                path.write_bytes((self.source / name).read_bytes())
                with self.assertRaisesRegex(ValueError, "Reserved items"):
                    q.check_stage(self.stage)
                path.write_bytes(clean)
        self.assertFalse(q.RESERVED.intersection(map(int, json.loads((self.stage / "content/volatiles.json").read_bytes())["items"])))


if __name__ == "__main__":
    unittest.main()

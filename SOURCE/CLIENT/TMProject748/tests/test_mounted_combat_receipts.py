import unittest
from datetime import datetime
from pathlib import Path
from tempfile import TemporaryDirectory

from mounted_combat_receipts import read_packets, reconcile, server_hits


class MountedCombatTests(unittest.TestCase):
    def test_each_hit_requires_distinct_server_and_observer_evidence(self):
        def log(second, message):
            return f"2026/11/26 21:14:{second:02} [#3] {message}"

        lines = [log(0, 'LOGIN account="rider"'),
                 log(1, 'ENTER-WORLD Rider id=1 @(1,2)'),
                 log(2, 'attacked mob id=1000 "Boar" dmg=487 hp=800/1000'),
                 log(4, 'skill=33 "Thunderbolt" mob=1000 dmg=349 base=331 magic=true'),
                 log(7, 'executed skill=33 "Thunderbolt" targets=1 base=331 magic=true'),
                 log(7, 'DROP gold +28'), log(7, 'KILLED mob id=1000 "Boar" (calculated_damage=349 applied=12)'),
                 log(9, 'KILLED mob id=1000 "Boar" (calculated_damage=349 applied=0)')]
        boot_epoch = datetime(2026, 11, 26, 21, 14, 0).timestamp()
        window = (boot_epoch, boot_epoch + 10)
        hits = server_hits(lines, "rider", 1, window)
        with self.assertRaises(ValueError):
            server_hits(lines, "rider", 2, window)
        with self.assertRaises(ValueError):
            server_hits(lines, "rider", 1, (boot_epoch + 86400, boot_epoch + 86410))
        own = [(2000, "outgoing", -1, 1, 1000, 487, 1)]
        own += [(t, "outgoing", 33, 1, 1000, 349, 1) for t in (4000, 4050, 7000, 40000)]
        own.append((4000, "outgoing", 33, 1, 1000, 349, 0))
        peers = [(tick + 10, "observer", skill, actor, mob, value, mount)
                 for tick, _, skill, actor, mob, value, mount in own]
        self.assertEqual(reconcile(own, peers, hits, boot_epoch - 86400), [])
        result = reconcile(own, peers, hits, boot_epoch)
        self.assertEqual([row[-2] for row in result], [2000, 4000, 7000])

    def test_missing_observer_or_wrong_target_cannot_confirm_damage(self):
        own = [(1000, "outgoing", -1, 1, 1000, 50, 1)]
        wrong = [(1000, "observer", -1, 1, 1001, 50, 1)]
        self.assertEqual(reconcile(own, wrong, {(-1, 1000, 50): [1]}, 0), [])


    def test_receipts_require_the_launch_token_window_and_single_field_entry(self):
        token = "a" * 32
        with TemporaryDirectory() as tmp:
            folder = Path(tmp)
            path = folder / f"RenderCombat-{token}.tsv"
            field = "1000\tfield\t-10\t1\t0\t4\t1\n"
            for header, rows in [("b" * 32, field), (token, field * 2),
                                 (token, field.replace("1000", "999")), (token, "")]:
                with self.subTest(header=header, rows=rows), self.assertRaises(ValueError):
                    path.write_text(f"session\t{header}\n{rows}", encoding="utf-8")
                    read_packets(folder, token, 1000, 2000)
            path.write_text(f"session\t{token}\n{field}", encoding="utf-8")
            self.assertEqual(len(read_packets(folder, token, 1000, 2000)), 1)


if __name__ == "__main__":
    unittest.main()

import importlib.util
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).parent / "vps/check_host.py"
SPEC = importlib.util.spec_from_file_location("check_host", SCRIPT)
check_host = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(check_host)

GOOD = {"processors": 4, "memory_gib": 7.7, "steal": 0.5, "shared_speed": 0.9, "flush_p99_ms": 2.0, "flush_max_ms": 40.0}


class CheckHostTest(unittest.TestCase):
    def test_steal_uses_the_eighth_field_and_ignores_guest_time(self):
        before = check_host.cpu_times("cpu  100 0 100 800 0 0 0 0 50 0\ncpu0 1 1 1 1 1 1 1 1 1 1\n")
        after = check_host.cpu_times("cpu  190 0 100 800 0 0 0 10 90 0\n")
        self.assertEqual(before, (1000, 0))
        self.assertAlmostEqual(check_host.steal_percent(before, after), 10.0)
        self.assertEqual(check_host.steal_percent(after, after), 0.0)
        with self.assertRaises(ValueError):
            check_host.cpu_times("intr 1 2 3\n")

    def test_verdict_names_each_failed_limit(self):
        self.assertEqual(check_host.verdict(GOOD), [])
        bad = {"processors": 2, "memory_gib": 3.8, "steal": 9.0, "shared_speed": 0.3, "flush_p99_ms": 25.0}
        self.assertEqual(sorted(check_host.verdict({**GOOD, **bad})), sorted(bad))
        for name, value in bad.items():
            self.assertEqual(check_host.verdict({**GOOD, name: value}), [name])

    def test_percentile_and_flush(self):
        self.assertEqual(check_host.percentile(list(range(100)), 0.99), 99)
        self.assertEqual(check_host.percentile([5], 0.99), 5)
        with tempfile.TemporaryDirectory() as directory:
            times = check_host.flush_times(directory, 5)
            self.assertEqual(len(times), 5)
            self.assertTrue(all(value >= 0 for value in times))
            self.assertEqual(list(Path(directory).iterdir()), [])

    @unittest.skipUnless(sys.platform.startswith("linux"), "reads /proc")
    def test_one_round_on_linux(self):
        # A separate process, because the worker processes import the script again.
        with tempfile.TemporaryDirectory() as directory:
            result = subprocess.run([sys.executable, "-B", str(SCRIPT), "--minutes", "1", "--directory", directory],
                                    capture_output=True, text=True, timeout=60)
        self.assertIn(result.returncode, (0, 1), result.stderr)
        self.assertRegex(result.stdout, r"steal=\d+\.\d%")
        self.assertIn("RESULT: ", result.stdout)


if __name__ == "__main__":
    unittest.main()

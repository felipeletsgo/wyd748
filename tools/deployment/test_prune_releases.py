import contextlib
import importlib.util
import io
from itertools import count
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch


spec = importlib.util.spec_from_file_location('retention', Path(__file__).parent / 'vps/prune-releases.py')
retention = importlib.util.module_from_spec(spec)
spec.loader.exec_module(retention)


def link(path, target):
    if os.name == 'nt':
        import _winapi
        _winapi.CreateJunction(str(target), str(path))
    else:
        path.symlink_to(target, target_is_directory=True)


class ReleaseRetentionTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        parent = Path(temporary.name).resolve()
        self.root = parent / 'deployment'
        self.base = self.root / 'releases'
        self.base.mkdir(parents=True)
        self.external = parent / 'outside'
        self.external.mkdir()
        self.names = [f'202611{n:02d}T000000Z' for n in range(1, 10)]
        self.paths = [self.base / name for name in self.names]
        for path in self.paths:
            path.mkdir()
        link(self.root / 'current', self.paths[1])
        self.rollback = self.names[2]

    def run_prune(self, apply=False, mounts=(), extra=()):
        with contextlib.redirect_stdout(io.StringIO()) as output:
            retention.prune(self.root, self.rollback, 2, extra, (self.external,), lambda: mounts, apply)
        return output.getvalue()

    def test_dry_run_protects_current_rollback_shared_latest_and_mounts(self):
        shared = self.paths[3] / 'web'
        shared.mkdir()
        (shared / 'index.html').write_text('shared', encoding='utf-8')
        link(self.paths[1] / 'web', shared)
        link(self.external / 'reference', self.paths[4])
        link(self.base / '20261001T000000Z', self.external)
        (self.base / 'notes').mkdir()
        output = self.run_prune(mounts=(self.paths[5] / 'mounted',), extra=(self.names[6],))
        self.assertEqual([line for line in output.splitlines() if line.startswith('WOULD REMOVE')],
                         [f'WOULD REMOVE {self.names[0]}'])
        for reason in ('active', 'rollback', 'link from', 'newest releases', 'mount at', 'explicit protection'):
            self.assertIn(reason, output)
        self.assertTrue(all(p.is_dir() for p in self.paths))

    def test_apply_is_idempotent_and_does_not_follow_directory_links(self):
        outside_data = self.external / 'shared.db'
        outside_data.touch()
        link(self.paths[0] / 'outside', self.external)
        # The production guard tests the Linux implementation. Windows can run
        # the same plan with an isolated fixture and its junction-aware rmtree.
        with patch.object(retention.shutil.rmtree, 'avoids_symlink_attacks', True):
            output = self.run_prune(apply=True)
            self.assertIn(f'REMOVED {self.names[0]}', output)
            self.assertNotIn('REMOVED', self.run_prune(apply=True))
        self.assertTrue(outside_data.is_file())
        self.assertTrue(self.paths[1].is_dir())
        self.assertTrue(self.paths[2].is_dir())

    def test_invalid_rollback_or_current_stops_the_plan(self):
        self.rollback = self.names[1]
        with self.assertRaisesRegex(ValueError, 'Rollback'):
            self.run_prune()
        self.rollback = self.names[2]
        with self.assertRaisesRegex(ValueError, 'separate mount'):
            self.run_prune(mounts=(self.base,))
        current = self.root / 'current'
        if os.name == 'nt':
            current.rmdir()
        else:
            current.unlink()
        link(current, self.external)
        with self.assertRaisesRegex(ValueError, 'Current'):
            self.run_prune()
        self.assertTrue(all(p.is_dir() for p in self.paths))

    def test_abort_if_a_release_becomes_referenced_during_apply(self):
        calls = count()

        def new_mount():
            return (self.paths[0] / 'bind',) if next(calls) else ()

        with patch.object(retention.shutil.rmtree, 'avoids_symlink_attacks', True):
            with contextlib.redirect_stdout(io.StringIO()):
                with self.assertRaisesRegex(ValueError, 'plan changed'):
                    retention.prune(self.root, self.rollback, 2, (), (), new_mount, True)
        self.assertTrue(self.paths[0].is_dir())

    def recovery_snapshot(self, candidate, prior, verified=True):
        snapshot = self.external / f'recovery-{self.names[candidate]}'
        snapshot.mkdir()
        (snapshot / 'previous').write_text(str(self.paths[prior]) + '\n', encoding='utf-8')
        if verified:
            (snapshot / 'verified').touch()
        return snapshot

    def test_recovery_retention_preserves_rollback_and_unverified_snapshots(self):
        old = self.recovery_snapshot(0, 3)
        active = self.recovery_snapshot(1, 0)
        rollback = self.recovery_snapshot(4, 2)
        unverified = self.recovery_snapshot(5, 0, verified=False)
        mounted = self.recovery_snapshot(6, 0)
        newest = self.recovery_snapshot(8, 0)
        outside_link = self.external / f'recovery-{self.names[3]}'
        link(outside_link, self.paths[7])

        def mounts():
            return (mounted / 'etc',)

        args = (self.external, self.root, self.rollback, 2, (), (self.external,), mounts)
        with contextlib.redirect_stdout(io.StringIO()) as preview:
            retention.prune_recovery(*args, False)
        self.assertEqual(preview.getvalue().splitlines(), [f'WOULD REMOVE {old.name}'])
        self.assertTrue(old.is_dir())
        with patch.object(retention.shutil.rmtree, 'avoids_symlink_attacks', True):
            with contextlib.redirect_stdout(io.StringIO()) as output:
                retention.prune_recovery(*args, True)
                retention.prune_recovery(*args, True)
        self.assertEqual(output.getvalue().splitlines(), [f'REMOVED {old.name}'])
        self.assertFalse(old.exists())
        self.assertTrue(all(p.is_dir() for p in (active, rollback, unverified, mounted, newest, outside_link)))

    def test_recovery_retention_stops_if_a_mount_appears(self):
        snapshot = self.recovery_snapshot(0, 3)
        calls = count()

        def mounts():
            return (snapshot / 'etc',) if next(calls) else ()

        with patch.object(retention.shutil.rmtree, 'avoids_symlink_attacks', True):
            with self.assertRaisesRegex(ValueError, 'plan changed'):
                retention.prune_recovery(self.external, self.root, self.rollback, 2, (), (), mounts, True)
        self.assertTrue(snapshot.is_dir())

    @unittest.skipIf(os.name == 'nt', 'Linux advisory lock')
    def test_busy_release_lock_times_out_and_then_retries(self):
        with retention.release_lock(self.root):
            with self.assertRaisesRegex(ValueError, 'lock is busy'):
                with retention.release_lock(self.root, timeout=0):
                    self.fail('acquired an existing release lock')
        with retention.release_lock(self.root, timeout=0):
            pass


if __name__ == '__main__':
    unittest.main()

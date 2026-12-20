from argparse import Namespace
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch
from zipfile import ZipFile

import build_native_client_release as packager


class NativeClientCaptureBindingTests(unittest.TestCase):
    def setUp(self):
        root = Path(self.enterContext(TemporaryDirectory())).resolve()
        build = root / 'build'
        client = root / 'SOURCE/CLIENT/client748'
        client.mkdir(parents=True)
        self.pair = {'WYD.exe': b'captured client', 'WydCrashReporter.dll': b'captured reporter'}
        default_release = build / 'temporary/client-build/TMProject748/Release'
        default_release.mkdir(parents=True)
        for name, payload in self.pair.items():
            (client / name).write_bytes(payload)
            (default_release / name).write_bytes(b'unapproved build output')
        launcher = client / 'WYDLauncher.exe'
        launcher.write_bytes(b'native launcher fixture')
        runtime = build / 'vc_redist.x86.exe'
        runtime.write_bytes(b'x86 runtime fixture')
        runtime_receipt = build / 'runtime-receipt.json'
        runtime_receipt.write_text(json.dumps({
            'destination': str(runtime), 'sha256': packager.sha(runtime),
            'signatureStatus': 'Valid', 'architecture': 'x86',
        }), encoding='utf-8')
        self.capture_pair = {name: packager.sha(client / name) for name in self.pair}
        self.output = build / 'full-client-fixture'
        self.args = Namespace(
            release='fixture', version=48207, output=self.output, dumpbin='fixture',
            runtime_receipt=runtime_receipt, client_sha256=self.capture_pair['WYD.exe'],
            reporter_sha256=self.capture_pair['WydCrashReporter.dll'],
        )
        self.enterContext(patch.multiple(
            packager, ROOT=root, DIRECTORIES=(), ROOT_FILES=(launcher.name,),
            NATIVE_SHA256=packager.sha(launcher),
        ))
        self.enterContext(patch.object(packager, 'read_native_imports', return_value=['d3d11.dll']))
        self.enterContext(patch.object(packager.qa_partition, 'check_client'))
        self.enterContext(patch.object(packager.subprocess, 'check_output', return_value='fixture\n'))

    def test_archives_the_captured_installed_pair(self):
        result = packager.build(self.args)
        self.assertTrue(result['verified'])
        receipt = json.loads((self.output / 'release.json').read_text(encoding='utf-8'))
        self.assertEqual(receipt['schemaVersion'], 2)
        self.assertEqual(receipt['capturePair'], self.capture_pair)
        with ZipFile(result['archive']) as archive:
            for name, payload in self.pair.items():
                self.assertEqual(archive.read(name), payload)

    def test_rejects_a_mismatch_in_either_binary_before_packaging(self):
        for argument, name in (('client_sha256', 'WYD.exe'), ('reporter_sha256', 'WydCrashReporter.dll')):
            with self.subTest(binary=name):
                args = Namespace(**vars(self.args))
                setattr(args, argument, '0' * 64)
                with self.assertRaisesRegex(ValueError, f'{name} differs from the crash capture receipt'):
                    packager.build(args)
                self.assertFalse(self.output.exists())

    def test_verifier_checks_new_capture_binding_and_reads_earlier_receipts(self):
        packager.build(self.args)
        path = self.output / 'release.json'
        receipt = json.loads(path.read_text(encoding='utf-8'))
        receipt['capturePair']['WYD.exe'] = '0' * 64
        path.write_text(json.dumps(receipt), encoding='utf-8')
        with self.assertRaisesRegex(ValueError, 'Archived client pair differs'):
            packager.verify(self.output)
        del receipt['capturePair']
        path.write_text(json.dumps(receipt), encoding='utf-8')
        with self.assertRaisesRegex(ValueError, 'Archived client pair differs'):
            packager.verify(self.output)
        receipt['schemaVersion'] = 1
        path.write_text(json.dumps(receipt), encoding='utf-8')
        self.assertTrue(packager.verify(self.output)['verified'])

    def test_verifier_requires_clean_install_dependencies(self):
        client = packager.ROOT / 'SOURCE/CLIENT/client748'
        language_dll = 'WYDLauncherLanguage.dll'
        mesh = 'mesh/fixture.msh'
        (client / language_dll).write_bytes(b'language selector')
        (client / 'mesh').mkdir()
        (client / mesh).write_bytes(b'mesh asset')
        with patch.multiple(packager, ROOT_FILES=('WYDLauncher.exe', language_dll), DIRECTORIES=('mesh',)):
            built = packager.build(self.args)
            self.assertTrue(built['verified'])
            receipt = json.loads((self.output / 'release.json').read_text(encoding='utf-8'))
            with ZipFile(built['archive']) as archive:
                payload = {entry: archive.read(entry) for entry in archive.namelist()}
            for missing, required in ((language_dll, language_dll),
                                      ('prerequisites/vc_redist.x86.exe', 'vc_redist.x86.exe'),
                                      ('config.txt', 'config.txt'), (mesh, 'mesh/')):
                with self.subTest(missing=missing):
                    folder = self.output / 'incomplete'
                    folder.mkdir(exist_ok=True)
                    archive_path = folder / 'client.zip'
                    with ZipFile(archive_path, 'w') as archive:
                        for name, content in payload.items():
                            if name != missing:
                                archive.writestr(name, content)
                    incomplete = dict(receipt, files=[entry for entry in receipt['files'] if entry['path'] != missing],
                                      archive=dict(path=archive_path.name, size=archive_path.stat().st_size,
                                                   sha256=packager.sha(archive_path)))
                    (folder / 'release.json').write_text(json.dumps(incomplete), encoding='utf-8')
                    with self.assertRaisesRegex(ValueError, 'Missing native client files') as error:
                        packager.verify(folder)
                    self.assertIn(required, str(error.exception))

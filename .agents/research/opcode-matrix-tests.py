"""Regression tests for opcode-matrix.py parsers."""
import importlib.util
import runpy
import tempfile
import unittest
from pathlib import Path

spec = importlib.util.spec_from_file_location('matrix', Path(__file__).with_name('opcode-matrix.py'))
matrix = importlib.util.module_from_spec(spec)
spec.loader.exec_module(matrix)
spec = importlib.util.spec_from_file_location('prune', Path(__file__).with_name('include-prune.py'))
prune = importlib.util.module_from_spec(spec)
spec.loader.exec_module(prune)

GATE = """uint FUN_0055890a(short *param_1)
{
    uVar1 = param_1[2];
    if (uVar1 < 0x36c) {
      if (uVar1 == 0x36b) {
        local_8 = (uint)(*param_1 != 0x3c);
      }
      else {
        switch(uVar1) {
        case 0x101:
          local_8 = (uint)(*param_1 != 0x6c);
          break;
        case 899:
          local_8 = (uint)(*param_1 != 0x9c);
          break;
        case 0x3ca:
          if (*param_1 != 0x24) {
            local_8 = 1;
          }
          break;
        }
      }
    }
    else if (uVar1 == 0x3c0f) {
      local_8 = (uint)(*param_1 != 0x754);
    }
}
"""

CORPUS = {
    'FUN_00400000': """void FUN_00400000(int param_1)
{
  if (*(short *)(param_1 + 4) == 0x36b) {
    return;
  }
  switch(*(short *)(param_1 + 4)) {
  case 899:
    break;
  }
}
""",
    'FUN_00400100': """void FUN_00400100(void)
{
  local_38 = 0x366;
  FUN_0055f2dd(local_3c,0x34);
}
""",
    'FUN_00400200': """void FUN_00400200(void)
{
  local_d28 = 0xed7;
  _memset(local_d2c,0,0x10);
  FUN_0055f2dd();
  *(undefined2 *)(DAT_013b71e8 + 0xd00) = 0x3a6;
}
""",
    'FUN_00400300': """void FUN_00400300(int param_1)
{
  *(undefined2 *)(param_1 + 0x162) = 0x118;
  *(undefined2 *)(param_1 + 0x162) = 0x119;
  *(undefined2 *)(param_1 + 0x162) = 0x125;
}
""",
    'FUN_00400400': """void FUN_00400400(void)
{
  _memset((void *)(local_1c + 0x26e54),0,0x20);
  *(undefined2 *)(local_1c + 0x26e58) = 0x3b8;
}
""",
    'FUN_0055f2dd': """void FUN_0055f2dd(int param_1)
{
  if (*(short *)(param_1 + 4) != 0x366) {
    return;
  }
}
""",
}


class OpcodeMatrixTests(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.dir = Path(directory.name)

    def test_gate_reads_equalities_cases_and_inequality_form(self):
        gate = self.dir / 'gate.c'
        gate.write_text(GATE, encoding='utf-8')
        self.assertEqual(matrix.native_gate(gate), {0x36b: 0x3c, 0x101: 0x6c, 0x383: 0x9c, 0x3ca: 0x24, 0x3c0f: 0x754})

    def test_corpus_receive_send_and_stored_forms(self):
        corpus = self.dir / 'decompiled'
        corpus.mkdir()
        for name, code in CORPUS.items():
            (corpus / f'{name}.c').write_text(code, encoding='utf-8')
        sites = matrix.native_corpus(corpus, opcodes={0x36b, 0x383, 0x366, 0xed7, 0x3a6, 0x119}, exports=self.dir)
        self.assertEqual(sites[0x36b]['recv'], {'FUN_00400000'})
        self.assertEqual(sites[0x383]['recv'], {'FUN_00400000'})         # decimal switch case
        self.assertEqual(sites[0x366]['send'], {'FUN_00400100'})         # header + send call
        self.assertEqual(sites[0x366]['send_sizes'], {0x34})
        self.assertEqual(sites[0x366]['recv'], set())                    # the send routine is no receiver
        self.assertEqual(sites[0xed7]['send_sizes'], {0x10})             # sized by the memset
        self.assertEqual(sites[0x3a6]['stored'], {'FUN_00400200'})       # prebuilt packet
        self.assertEqual(sites[0x119]['stored'], set())                 # selector field, not a packet
        self.assertEqual(sites[0x3b8]['stored'], {'FUN_00400400'})       # cleared header, unknown opcode
        self.assertEqual(sites[0x3b8]['send_sizes'], {0x20})
    def test_delete_control_acceptance_status(self):
        # No client grid had the delete type. The client sends no delete packet, and the wire handler stays.
        source = matrix.CLIENT / 'internal'
        mix = (source / 'app/scenes/TMFieldSceneMix.cpp').read_text(encoding='utf-8')
        self.assertIn('SetInventoryGridType(static_cast<TMEGRIDTYPE>(mixIndex * 2 + 11))', mix)
        grid = (source / 'ui/SGridCommerce.cpp').read_text(encoding='utf-8')
        self.assertNotIn('GRID_DELETE', grid)
        self.assertIsNone(matrix.re.search(r'MSG_DeleteItem_Opcode', grid + mix))
        report = (matrix.ROOT / 'DOCS/protocol/opcode-compatibility-matrix.md').read_text(encoding='utf-8')
        decision = report.split(matrix.DECISIONS_MARKER, 1)[1]
        self.assertRegex(decision, r'(?m)^\| 0x2E4 \| .*NOT SENT.*client')

    # The control sizes come from a compiled probe, which needs the options of a local Debug build.
    @unittest.skipUnless(prune.TLOG.is_file(), 'The Debug|Win32 client build is missing')
    def test_delete_control_resource(self):
        ui = runpy.run_path(str(Path(__file__).with_name('ui-matrix.py')))
        controls, parsed, _ = ui['resource_controls']()
        self.assertIn('FieldScene2.bin', parsed)
        self.assertIn('FieldScene2:grid', controls[337])

    def test_missing_corpus_fails(self):
        with self.assertRaises(FileNotFoundError):
            matrix.native_corpus(self.dir / "absent")

    def test_delivery_requires_a_session_sink(self):
        paths = [('send', '0x52A', 'migration'),
                 ('send', 'OpDeposit', 'session'),
                 ('builder', 'OpPremiumBuy', 'constructor'),
                 ('unresolved', '-', 'unknown')]
        actual = matrix.deliveries(paths, {'OpDeposit': 0x388, 'OpPremiumBuy': 0x7F21})
        self.assertEqual(dict(actual), {0x52A: {'migration'}, 0x388: {'session'}})

    def test_size_comparison_keeps_packet_directions_separate(self):
        self.assertEqual(matrix.size_gaps(92, 232, 12, True, True), ['D'])
        self.assertEqual(matrix.size_gaps(92, 92, 12, True, True), [])
        self.assertEqual(matrix.size_gaps(92, None, 12, True, True), ['U'])


class ExtensionTests(unittest.TestCase):
    def test_unknown_wire_symbol(self):
        constants = {name: i for i, name in enumerate(matrix.CLIENT_EXTENSIONS, 500)}
        usage = {constants[name]: dict(send=bool(rx), handled=bool(tx), size=tx)
                 for name, (rx, tx) in matrix.CLIENT_EXTENSIONS.items()}
        constants['OpNew'] = 0xFFFF
        with self.assertRaisesRegex(ValueError, 'OpNew'):
            matrix.merge_extensions([dict(opcode='0x0119')], constants, usage)

    def test_retained_extensions(self):
        rows = [dict(opcode='0x0119', native_size=44)]
        constants = {name: i for i, name in enumerate(matrix.CLIENT_EXTENSIONS, 500)}
        usage = {constants[name]: dict(send=bool(rx), handled=bool(tx), size=tx)
                 for name, (rx, tx) in matrix.CLIENT_EXTENSIONS.items()}
        for _ in range(2):
            matrix.merge_extensions(rows, constants, usage)
        self.assertEqual(len(rows), 1 + len(constants))
        self.assertEqual(rows[0]['native_size'], 44)
        self.assertEqual(rows[2]['client_gate_size'], 352)
        self.assertEqual(rows[2]['native_size'], '')
        usage[constants['OpMerchantListV1']]['send'] = False
        with self.assertRaisesRegex(ValueError, 'OpMerchantListV1'):
            matrix.merge_extensions(rows, constants, usage)


if __name__ == "__main__":
    unittest.main()

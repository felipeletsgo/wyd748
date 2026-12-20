import { test } from 'node:test';
import assert from 'node:assert/strict';
import { maintenanceConfirmation } from '../src/scripts/maintenance.ts';

for (const pt of [true, false]) for (const action of ['schedule', 'reschedule']) {
  for (const mode of ['restart', 'shutdown']) {
    test([pt ? 'PT' : 'EN', action, mode].join(' '), () => {
      const [question, warning, outcome, reason] = maintenanceConfirmation(action, mode, 17, 'Update 748', pt).split('\n');
      assert.ok(question.startsWith(action === 'schedule' ? (pt ? 'Agendar' : 'Schedule') : (pt ? 'Reagendar' : 'Reschedule')));
      assert.ok(question.includes('17 min'));
      assert.match(warning, pt ? /avisar.*jogadores.*salvar/ : /warn.*players.*save/);
      assert.equal(reason, pt ? 'Motivo: Update 748' : 'Reason: Update 748');
      assert.match(outcome, mode === 'restart' ? (pt ? /reiniciar/ : /restart/) : (pt ? /offline.*inicie/ : /offline.*starts/));
    });
  }
}

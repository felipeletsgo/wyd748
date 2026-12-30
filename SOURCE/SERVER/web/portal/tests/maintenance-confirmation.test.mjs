import { test } from 'node:test';
import assert from 'node:assert/strict';
import { loadPanel } from './panel-script.mjs';

const { maintenanceConfirmation } = loadPanel('maintenance', {});

for (const action of ['schedule', 'reschedule']) {
  for (const mode of ['restart', 'shutdown']) {
    test(['PT', action, mode].join(' '), () => {
      const [question, warning, outcome, reason] = maintenanceConfirmation(action, mode, 17, 'Update 748').split('\n');
      assert.ok(question.startsWith(action === 'schedule' ? 'Agendar' : 'Reagendar'));
      assert.ok(question.includes('17 min'));
      assert.match(warning, /avisar.*jogadores.*salvar/);
      assert.equal(reason, 'Motivo: Update 748');
      assert.match(outcome, mode === 'restart' ? /reiniciar/ : /offline.*inicie/);
    });
  }
}

package game

import (
	"context"
	"log"
	"wydgo/internal/control"
)

// MODERNIZACAO_COMPATIVEL: administrative access to the existing boss lifecycle.
type bossesReceipt = commandReceipt[control.BossesCommand, control.BossesResult]
type bossesRequest = actorRequest[control.BossesCommand, control.BossesResult]

func (w *World) BossesStatus(ctx context.Context) (control.BossesStatus, error) {
	r, err := w.enqueueBosses(&bossesRequest{ctx: ctx})
	return r.Status, err
}
func (w *World) BossesCommand(ctx context.Context, actor string, cmd control.BossesCommand, authorize func() bool) (control.BossesResult, error) {
	if err := cmd.Validate(); err != nil {
		return control.BossesResult{}, err
	}
	return w.enqueueBosses(&bossesRequest{ctx: ctx, actor: actor, command: &cmd, authorize: authorize})
}
func (w *World) enqueueBosses(req *bossesRequest) (control.BossesResult, error) {
	req.reply = make(chan control.BossesResult, 1)
	return askActor(w, req.ctx, &w.bossesPending, command{bosses: req}, req.reply)
}

func (w *World) bossesSnapshot() control.BossesStatus {
	ensureEpoch(&w.bossesEpoch)
	s := control.BossesStatus{Version: 1, Epoch: w.bossesEpoch, AsOf: w.now().UTC(), Bosses: make([]control.BossStatus, 0, len(w.bossSpawns))}
	for _, state := range w.bossSpawns {
		b := control.BossStatus{ID: state.config.ID, Name: state.def.Name, Revision: state.revision,
			Alive: state.mobID != 0, MobID: state.mobID, MaxHP: state.def.Score.MaxHP,
			X: state.config.Spawn.X, Y: state.config.Spawn.Y, SpawnX: state.config.Spawn.X, SpawnY: state.config.Spawn.Y}
		if mob := w.mobsByID[state.mobID]; mob != nil {
			b.HP, b.X, b.Y = mob.HP, mob.X, mob.Y
		}
		if runtime := w.bosses[state.mobID]; runtime != nil && state.mobID != 0 {
			b.Phase = int(runtime.Phase)
		}
		if !state.respawnAt.IsZero() {
			at := state.respawnAt.UTC()
			b.RespawnAt = &at
		}
		s.Bosses = append(s.Bosses, b)
	}
	return s
}

func (w *World) handleBosses(req *bossesRequest) {
	defer w.bossesPending.Store(false)
	if req.ctx.Err() != nil {
		return
	}
	result := control.BossesResult{Code: "ok", Status: w.bossesSnapshot()}
	if req.command == nil {
		req.reply <- result
		return
	}
	c := *req.command
	result.OperationID = c.OperationID
	finish := func(code string) { result.Code = code; req.reply <- result }
	if refusal := staffCommandRefusal(c, req.actor, req.authorize); refusal != "" {
		finish(refusal)
		return
	}
	if req.ctx.Err() != nil {
		return
	}
	if w.shuttingDown {
		finish("server_maintenance")
		return
	}
	if c.Epoch != w.bossesEpoch {
		finish("stale_boss")
		return
	}
	key := req.actor + ":" + c.OperationID
	previous, repeated, conflict := repeatedCommand(w.bossesReceipts, key, c, w.now())
	if conflict {
		finish("operation_conflict")
		return
	}
	if repeated {
		// Return the current state, not a copy from before later changes.
		previous.Replayed, previous.Status = true, w.bossesSnapshot()
		req.reply <- previous
		return
	}
	if !receiptRoom(w.bossesReceipts, w.now()) {
		finish("operation_capacity")
		return
	}
	code := "unknown_boss"
	for _, state := range w.bossSpawns {
		if state.config.ID != c.BossID {
			continue
		}
		switch {
		case state.revision != c.ExpectedRevision:
			code = "stale_boss"
		case state.mobID != 0:
			code = "boss_alive"
		default:
			code = "ok"
			if err := w.spawnBoss(state); err != nil {
				log.Printf("[web-admin] boss spawn failed boss=%q operation=%q: %v", c.BossID, c.OperationID, err)
				code = "spawn_failed"
			}
		}
		break
	}
	result.Code, result.Status = code, w.bossesSnapshot()

	// Only retain the receipt, not a full catalog per operation.
	receipt := result
	receipt.Status = control.BossesStatus{}
	keepReceipt(&w.bossesReceipts, key, c, receipt, w.now())
	log.Printf("[web-admin] bosses actor=%q operation=%q action=%q reason=%q result=%q boss=%q revision=%d",
		req.actor, c.OperationID, c.Action, c.Reason, code, c.BossID, c.ExpectedRevision)
	req.reply <- result
}

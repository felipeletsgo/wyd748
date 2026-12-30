package game

import (
	"context"
	"errors"
	"log"
	"wydgo/internal/control"
)

// MODERNIZACAO_COMPATIVEL: reuse the existing authoritative teleport lifecycle.
type teleportReceipt = commandReceipt[control.TeleportCommand, control.TeleportResult]
type teleportRequest struct {
	// remote marks a request of another channel process, which checked the
	// epoch; unmatched reports that no session here matched (W9).
	remote    bool
	unmatched bool
	ctx       context.Context
	actor     string
	command   control.TeleportCommand
	authorize func() bool
	reply     chan control.TeleportResult
}

func (w *World) TeleportCommand(ctx context.Context, actor string, c control.TeleportCommand, authorize func() bool) (control.TeleportResult, error) {
	if err := c.Validate(); err != nil {
		return control.TeleportResult{}, err
	}
	req := &teleportRequest{ctx: ctx, actor: actor, command: c, authorize: authorize, reply: make(chan control.TeleportResult, 1)}
	result, err := askActor(w, ctx, &w.teleportPending, command{teleport: req}, req.reply)
	if err != nil {
		return control.TeleportResult{}, err
	}
	if req.unmatched && w.remotePeers() > 0 {
		result = w.remoteTeleport(ctx, actor, c, result)
	}
	return result, nil
}

func (w *World) handleTeleport(req *teleportRequest) {
	if !req.remote {
		defer w.teleportPending.Store(false)
	}
	if req.ctx.Err() != nil {
		return
	}
	c := req.command
	r := control.TeleportResult{OperationID: c.OperationID}
	finish := func(code string) { r.Code = code; req.reply <- r }
	if refusal := staffCommandRefusal(c, req.actor, req.authorize); refusal != "" {
		finish(refusal)
		return
	}
	if req.ctx.Err() != nil {
		return
	}
	if !req.remote && c.Epoch != w.moderationEpoch() {
		finish("stale_target")
		return
	}
	key := req.actor + ":" + c.OperationID
	record := func(result control.TeleportResult) {
		keepReceipt(&w.teleportReceipts, key, c, result, w.now())
	}
	settle := func(code string, x, y uint16) {
		r.Code, r.X, r.Y = code, x, y
		record(r)
		log.Printf("[web-admin] teleport actor=%q operation=%q reason=%q result=%q uid=%q account=%q session=%d destination=%q x=%d y=%d", req.actor, c.OperationID, c.Reason, r.Code, c.UID, c.Account, c.ExpectedSessionID, c.Destination, r.X, r.Y)
		req.reply <- r
	}
	previous, repeated, conflict := repeatedCommand(w.teleportReceipts, key, c, w.now())
	if conflict {
		finish("operation_conflict")
		return
	}
	if repeated {
		previous.Replayed = true
		req.reply <- previous
		return
	}
	if w.shuttingDown {
		finish("server_maintenance")
		return
	}
	if !receiptRoom(w.teleportReceipts, w.now()) {
		finish("operation_capacity")
		return
	}
	r.Code = "stale_target"
	for _, p := range w.globalPlayers() {
		s := p.Session
		if s == nil || s.ID != c.ExpectedSessionID || p == nil || p.Session != s || !p.InWorld || p.Char == nil || p.Account == nil ||
			p.Char.UID != c.UID || accountSessionKey(p.Account.Name) != c.Account || s.IsClosed() {
			continue
		}

		owner := w.playerWorld(p)
		execute := func() {
			x, y, code := owner.adminTeleportDestination(p, c.Destination)
			if code != "ok" {
				settle(code, 0, 0)
				return
			}
			err := owner.queuePlayerTeleport(p, accountStateSnapshot(p.Account), x, y, "staff teleport", nil,
				func() {
					owner.finishAdminTeleport(p)
					settle("ok", p.X, p.Y)
				}, func() { settle("persistence_failed", 0, 0) })
			if err != nil {
				code = "persistence_failed"
				if errors.Is(err, errCriticalPersistenceBusy) || errors.Is(err, errCriticalPersistenceFull) {
					code = "player_busy"
				}
				settle(code, 0, 0)
				return
			}
			// Retrying a timed-out HTTP request cannot enqueue a second teleport.
			// An unknown transaction retains this receipt and its account fence;
			// it must never be reported as either success or certified rejection.
			r.Code = "operation_pending"
			record(r)
			return
		}
		if w.cluster != nil {
			w.cluster.inWorld(owner, execute)
		} else {
			execute()
		}
		return
	}
	req.unmatched = true
	if !req.remote && w.remotePeers() > 0 {
		// Nothing happened here; the owner process keeps the receipt.
		req.reply <- r
		return
	}
	settle(r.Code, r.X, r.Y)
}

func (w *World) adminTeleportDestination(p *Player, destination string) (uint16, uint16, string) {
	if p.PersistencePoisoned || w.criticalTradeReserved(p) || playerCurHP(p.Char) == 0 || w.activeTradeOpponent(p) != nil || p.GhostShop != nil {
		return 0, 0, "player_busy"
	}
	if w.gameplaySpaceForPlayer(p) != "" || w.itemInstanceForPlayer(p.ID) != nil || w.itemInstanceExitGraceForPlayer(p.ID) != nil {
		return 0, 0, "restricted_area"
	}
	if _, fighting := w.cityFighters[p]; fighting {
		return 0, 0, "restricted_area"
	}
	if towerWarArena.contains(p.X, p.Y) {
		return 0, 0, "restricted_area"
	}
	for _, zone := range cityWarZones {
		if zone.arena.contains(p.X, p.Y) {
			return 0, 0, "restricted_area"
		}
	}
	index := -1
	switch destination {
	case "armia":
		index = 0
	case "azran":
		index = 1
	case "erion":
		index = 2
	case "nippleheim":
		index = 3
	}
	if index < 0 {
		return 0, 0, "invalid_command"
	}
	zone := cityWarZones[index]
	x, y, ok := w.resolvePlayerTeleportDestination(p, zone.exitX, zone.exitY)
	// The normal resolver falls back to its input if every nearby tile is full.
	// Refuse that fallback and any candidate outside the public city.
	if !ok || !zone.city.contains(x, y) || w.positionOccupiedExcept(x, y, nil, p) {
		return 0, 0, "destination_unavailable"
	}
	return x, y, "ok"
}

func (w *World) finishAdminTeleport(p *Player) {
	// An in-flight walk must not resume from its pre-teleport origin next tick.
	clearPublishedPlayerMove(p)
	p.retireLesson()
	w.endShopBrowse(p, p.BrowsingGhostShopID)
	p.ShopNPC, p.CraftNPC, p.CargoNPC = 0, 0, 0
	clearCityWarContext(p)
	// Staff teleports are authorized; native GMs were exempt from the guard.
	w.grantQuestZoneEntry(p, p.X, p.Y)
}

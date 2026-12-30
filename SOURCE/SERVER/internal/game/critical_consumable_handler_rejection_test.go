package game

import (
	"reflect"
	"testing"

	"wydgo/internal/model"
)

func TestCriticalConsumableHandlersResyncDetachedPlayersWithoutSaving(t *testing.T) {
	for _, test := range []struct {
		name        string
		invoke      func(*World, *Player)
		wantPackets int
	}{
		{
			name: "basic",
			invoke: func(w *World, p *Player) {
				w.admitBasicConsumable(p, 0, model.VolatileRule{Action: "restore", Consume: true, HP: 100}, model.ItemDef{})
			},
			wantPackets: 2,
		},
		{
			name: "item reward",
			invoke: func(w *World, p *Player) {
				w.admitItemReward(p, 0, model.VolatileRule{Action: "loot_box", Consume: true})
			},
			wantPackets: 2,
		},
		{
			name: "item experience",
			invoke: func(w *World, p *Player) {
				w.admitItemExperience(p, 0, model.VolatileRule{Action: "grant_exp", Consume: true, Exp: 100}, 1)
			},
			wantPackets: 2,
		},
		{
			name: "sidecar",
			invoke: func(w *World, p *Player) {
				w.admitSidecarConsumable(p, 0, model.VolatileRule{Action: "buff", Consume: true})
			},
			wantPackets: 2,
		},
		{
			name: "mount",
			invoke: func(w *World, p *Player) {
				w.admitMountConsumable(p, 0, model.VolatileRule{Action: "mount_revive", Consume: true}, useItemRequest{}, false)
			},
			wantPackets: 2,
		},
		{
			name: "teleport",
			invoke: func(w *World, p *Player) {
				w.admitTeleportConsumable(p, 0, model.VolatileRule{Action: "teleport", Consume: true, X: 2200, Y: 2201}, useItemRequest{})
			},
			wantPackets: 1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			w, p, backend := useItemWorld(model.VolatileRule{})
			delete(w.players, p.Session)
			before := accountStateSnapshot(p.Account)

			test.invoke(w, p)

			if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) || p.Char.Inv[0].Index != 100 ||
				p.Session.QueuedPacketsForTest() != test.wantPackets || backend.saves != 0 {
				t.Fatalf("detached admission changed state or missed its resync: item=%d packets=%d saves=%d",
					p.Char.Inv[0].Index, p.Session.QueuedPacketsForTest(), backend.saves)
			}
		})
	}
}

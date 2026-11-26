package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestGuardCanDrawMonstersValidatesOwnerSpaceAndHealth(t *testing.T) {
	tests := []struct {
		name      string
		kind      guardKind
		ownerNil  bool
		noChar    bool
		configure func(*World, *Player, *Mob)
		want      bool
	}{
		{name: "missing owner", kind: guardAsder, ownerNil: true},
		{name: "owner left world", kind: guardAsder, configure: func(_ *World, owner *Player, _ *Mob) { owner.InWorld = false }},
		{name: "owner has no character", kind: guardAsder, noChar: true},
		{name: "different instance", kind: guardAsder, configure: func(w *World, owner *Player, guard *Mob) {
			w.playerInstance = make(map[uint16]string)
			w.playerInstance[owner.ID] = "owner-room"
			guard.InstanceID = "guard-room"
		}},
		{name: "outside summon leash", kind: guardAsder, configure: func(_ *World, owner *Player, guard *Mob) {
			guard.X = owner.X + uint16(summonLeashDistance+1)
		}},
		{name: "living owner with Asder", kind: guardAsder, want: true},
		{name: "dead owner with Asder", kind: guardAsder, configure: func(_ *World, owner *Player, _ *Mob) {
			setPlayerCurHP(owner.Char, 0)
		}},
		{name: "dead owner with Sophia", kind: guardSophia, configure: func(_ *World, owner *Player, _ *Mob) {
			setPlayerCurHP(owner.Char, 0)
		}, want: true},
		{name: "living owner with Sophia", kind: guardSophia},
		{name: "unknown guard", kind: guardKind(99)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			owner, _ := networkedTestPlayer(1, "Owner", 2100, 2100)
			world := worldWithNetworkedPlayers(owner)
			guard := &Mob{guardKind: test.kind, X: owner.X, Y: owner.Y}
			if test.noChar {
				owner.Char = nil
			}
			if test.configure != nil {
				test.configure(world, owner, guard)
			}
			if test.ownerNil {
				owner = nil
			}

			got := world.guardCanDrawMonsters(owner, guard)
			if got != test.want {
				t.Fatalf("guardCanDrawMonsters=%v, want %v", got, test.want)
			}
		})
	}
}

func TestGuardMonsterSpaceAllowedEnforcesWorldAndInstanceBoundaries(t *testing.T) {
	tests := []struct {
		name      string
		kind      guardKind
		configure func(*World, *Player, *Mob, *Mob)
		want      bool
	}{
		{name: "public monster allows Asder", kind: guardAsder, want: true},
		{name: "hidden owner blocks Asder", kind: guardAsder, configure: func(w *World, owner *Player, _, _ *Mob) {
			owner.Char.Affects[0] = model.Affect{Type: 28, ExpiresAt: w.now().Add(time.Minute)}
		}},
		{name: "hidden owner allows Sophia", kind: guardSophia, configure: func(w *World, owner *Player, _, _ *Mob) {
			owner.Char.Affects[0] = model.Affect{Type: 28, ExpiresAt: w.now().Add(time.Minute)}
		}, want: true},
		{name: "different gameplay space", kind: guardAsder, configure: func(_ *World, _ *Player, _ *Mob, guard *Mob) {
			guard.InstanceID = "another-room"
		}},
		{name: "same kingdom guard", kind: guardAsder, configure: func(_ *World, owner *Player, mob, _ *Mob) {
			owner.Char.Equip[model.CapeSlot] = model.Item{Index: 545}
			mob.Def = &model.NPCDef{Equip: model.Equip{Capa: model.Item{Index: 545}}}
		}},
		{name: "missing instance", kind: guardAsder, configure: func(_ *World, _ *Player, mob, _ *Mob) {
			mob.InstanceID = "missing-room"
		}},
		{name: "owner is not an instance member", kind: guardAsder, configure: func(w *World, owner *Player, mob, guard *Mob) {
			mob.InstanceID, guard.InstanceID = "private", "private"
			w.itemInstances = map[string]*ItemInstance{"private": privateTestInstance("private", owner.ID+1)}
		}},
		{name: "owner left the instance stage", kind: guardAsder, configure: func(w *World, owner *Player, mob, guard *Mob) {
			mob.InstanceID, guard.InstanceID = "private", "private"
			owner.X = 2300
			w.itemInstances = map[string]*ItemInstance{"private": privateTestInstance("private", owner.ID)}
		}},
		{name: "monster left the instance area", kind: guardAsder, configure: func(w *World, owner *Player, mob, guard *Mob) {
			mob.InstanceID, guard.InstanceID = "private", "private"
			mob.X = 2300
			w.itemInstances = map[string]*ItemInstance{"private": privateTestInstance("private", owner.ID)}
		}},
		{name: "valid private instance", kind: guardAsder, configure: func(w *World, owner *Player, mob, guard *Mob) {
			mob.InstanceID, guard.InstanceID = "private", "private"
			w.itemInstances = map[string]*ItemInstance{"private": privateTestInstance("private", owner.ID)}
		}, want: true},
		{name: "Rune Track instance blocks tanking", kind: guardAsder, configure: func(w *World, owner *Player, mob, guard *Mob) {
			mob.InstanceID, guard.InstanceID = "private", "private"
			inst := privateTestInstance("private", owner.ID)
			inst.RuneTrack = &runeTrackRuntime{}
			w.itemInstances = map[string]*ItemInstance{"private": inst}
		}},
		{name: "active scheduled Nightmare protection", kind: guardAsder, configure: func(w *World, owner *Player, mob, guard *Mob) {
			mob.InstanceID, guard.InstanceID = "nightmare", "nightmare"
			inst := privateTestInstance("nightmare", owner.ID)
			inst.Config.Mode, inst.Config.NightmareTier = "shared_timed_zone", "normal"
			inst.Config.Schedule = []model.VolatileInstanceWindow{{StartMinute: 1, DurationSeconds: 60}}
			inst.State = "combat"
			w.itemInstances = map[string]*ItemInstance{"nightmare": inst}
		}},
		{name: "scheduled Nightmare entry is not protected", kind: guardAsder, configure: func(w *World, owner *Player, mob, guard *Mob) {
			mob.InstanceID, guard.InstanceID = "nightmare", "nightmare"
			inst := privateTestInstance("nightmare", owner.ID)
			inst.Config.Mode, inst.Config.NightmareTier = "shared_timed_zone", "normal"
			inst.Config.Schedule = []model.VolatileInstanceWindow{{StartMinute: 1, DurationSeconds: 60}}
			inst.State = "entry"
			w.itemInstances = map[string]*ItemInstance{"nightmare": inst}
		}, want: true},
		{name: "Hell Gate protection blocks tanking", kind: guardAsder, configure: func(w *World, owner *Player, mob, guard *Mob) {
			mob.InstanceID, guard.InstanceID = "hell-gate", "hell-gate"
			inst := privateTestInstance("hell-gate", owner.ID)
			inst.Config.StateMachine = "hell_gate"
			inst.Config.HellGate = &model.VolatileHellGate{Version: 2}
			inst.State = "protection"
			w.itemInstances = map[string]*ItemInstance{"hell-gate": inst}
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			owner, _ := networkedTestPlayer(1, "Owner", 2200, 2200)
			w := worldWithNetworkedPlayers(owner)
			mob := &Mob{ID: 1001, X: 2200, Y: 2200}
			guard := &Mob{ID: 1002, X: 2200, Y: 2200, guardKind: test.kind}
			if test.configure != nil {
				test.configure(w, owner, mob, guard)
			}

			if got := w.guardMonsterSpaceAllowed(mob, owner, guard); got != test.want {
				t.Fatalf("guardMonsterSpaceAllowed=%v, want %v", got, test.want)
			}
		})
	}
}

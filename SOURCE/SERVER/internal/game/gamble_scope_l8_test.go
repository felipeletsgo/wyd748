package game

import (
	"errors"
	"fmt"
	"testing"
	"time"
	"wydgo/internal/model"
)

func TestL8WagerScopeCadence(t *testing.T) {
	stops := findGambleStops(t, func(r [5]byte) bool { return gamblePrize(1000, r) == 0 })
	for _, channel := range []byte{1, 2} {
		for _, mode := range []string{"commit", "reject", "unknown", "changed"} {
			t.Run(fmt.Sprintf("channel-%d/%s", channel, mode), func(t *testing.T) {
				w, p, _ := handlerTestWorld(t)
				clock := newFakeClock(time.Unix(100, 0))
				w.clock, w.channel, w.criticalAccountContainment = clock, channel, true
				bettor, _ := networkedTestPlayer(9, "Bettor", 2110, 2110)
				w.players[bettor.Session], w.playersByID[bettor.ID] = bettor, bettor
				claimCriticalTestPlayers(t, w, p, bettor)
				p.Char.Score.Attack, p.Char.Score.Dex, p.Char.Score.Accuracy, p.Char.Score.AttackRun = 1000, 50, 1000, 0x12
				applyScore(p.Char)
				mob := &Mob{ID: 1000, X: 2101, Y: 2100, HP: 1000000, Def: &model.NPCDef{Name: "Watch", Tipo: model.TipoMonstro, Score: testScore(model.Score{MaxHP: 1000000, CurHP: 1000000})}}
				w.mobs = append(w.mobs, mob)
				w.registerMobSpatial(mob)
				p.show(mob.ID)
				hit := func(tick uint32) int {
					t.Helper()
					before := int(mob.HP)
					w.onAttack(p.Session, physicalAttackPacket(tick, mob.ID, mob.X, mob.Y))
					if p.LastAttackTick != tick || int(mob.HP) >= before {
						t.Fatalf("missed attack %d at %d", tick, p.LastAttackTick)
					}
					return before - int(mob.HP)
				}
				w.rng = fixedRNG{value: 0}
				normal := hit(1000)
				configureCriticalGamble(w, bettor, stops)
				w.itemInstances = map[string]*ItemInstance{"other": {RuntimeID: "other", MemberIDs: []uint16{999}, Config: model.VolatileInstance{StateMachine: "hell_gate"}}}
				if w.validateInstanceStateOwnership() == nil {
					t.Fatal("expected incomplete unrelated room")
				}
				w.markInstanceGlobalsDirty()
				gate, release := criticalGate(t)
				base := &criticalTestStore{entered: make(chan criticalWrite, 2), release: gate}
				q := newCriticalTestQueue(t, &criticalInstanceRowsTestStore{&criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}}, 1, 4)
				t.Cleanup(release)
				w.criticalWrites = newCriticalPersistenceOwner(q)
				w.criticalWrites.activeWorld = w
				if err := w.queueGamble(bettor, 1, 1000); err != nil {
					t.Fatal(err)
				}
				write := awaitCriticalWrite(t, base.entered)
				state := write.instances
				if channel == 2 {
					state = state.Channels[channel]
				}
				if len(write.instanceKeys) != 1 || write.instanceKeys[0].Channel != channel || write.instanceKeys[0].RuntimeID != "" || len(write.accounts) != 1 || state == nil || len(state.Instances) != 0 || state.GamblePool != 230 || !w.gambleInstanceReserved() || w.criticalInstanceRuntimeReserved("other") {
					t.Fatal("wrong wager scope")
				}
				w.markInstanceRuntimeDirty("other")
				roomVersion := w.instanceDirtyRuntimes["other"]
				w.rng = fixedRNG{value: 0}
				clock.Advance(900 * time.Millisecond)
				if hit(1900) != normal {
					t.Fatal("pending wager changed damage")
				}
				release()
				r := awaitCriticalResult(t, q)
				switch mode {
				case "reject":
					r.err = criticalCertifiedRejection(t)
				case "unknown":
					r.err = errors.New("lost wager receipt")
				case "changed":
					w.markInstanceGlobalsDirty()
				}
				w.applyCriticalCompletion(r)
				frozen := mode == "unknown" || mode == "changed"
				if w.shuttingDown || w.gambleInstanceReserved() != frozen || w.criticalInstanceRuntimeReserved("other") || w.instanceDirtyRuntimes["other"] != roomVersion || (w.instanceDirtyRuntimes[""] == 0) != (mode == "commit") {
					t.Fatal("lost dirty state or incorrect quarantine")
				}
				if mode == "commit" {
					if bettor.Char.Gold != 9000 || w.gamblePool != 230 || w.gambleJackpot != state.GambleJackpot {
						t.Fatal("missing settlement")
					}
				} else if bettor.Char.Gold != 10000 || w.gamblePool != 200 || w.gambleJackpot != 100 {
					t.Fatal("published unsettled wager")
				}
				clock.Advance(900 * time.Millisecond)
				if hit(2800) != normal {
					t.Fatal("receipt changed damage")
				}
			})
		}
	}
}

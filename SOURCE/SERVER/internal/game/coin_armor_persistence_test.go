package game

import (
	"context"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

type heldCoinArmorStore struct {
	*store.PostgresStore
	writes  chan error
	release <-chan struct{}
}

func (s *heldCoinArmorStore) acknowledgeCoinArmor(err error) error {
	if s.writes != nil {
		s.writes <- err
		<-s.release
		s.writes = nil
	}
	return err
}

func (s *heldCoinArmorStore) SaveCriticalAccounts(accounts ...*model.Account) error {
	return s.acknowledgeCoinArmor(s.PostgresStore.SaveCriticalAccounts(accounts...))
}

func (s *heldCoinArmorStore) SavePlayerStateBatch(guilds *model.GuildRegistry, uid string,
	state *model.CharState, accounts ...*model.Account) error {
	return s.acknowledgeCoinArmor(s.PostgresStore.SavePlayerStateBatch(guilds, uid, state, accounts...))
}

func waitCoinArmorWrite(t *testing.T, writes <-chan error, reject bool) {
	t.Helper()
	select {
	case err := <-writes:
		if (err != nil) != reject || reject && !store.IsWriteRejected(err) {
			t.Fatalf("unexpected database outcome: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Coin Armor did not reach storage")
	}
}

func TestCoinArmorPostgresSettlement(t *testing.T) {
	for _, scenario := range []struct {
		name             string
		external         bool
		disconnectCaster bool
		disconnectTarget bool
		reject           bool
	}{
		{name: "caster_disconnect", disconnectCaster: true},
		{name: "external_caster_disconnect", external: true, disconnectCaster: true},
		{name: "external_target_disconnect", external: true, disconnectTarget: true},
		{name: "delivered", external: true},
		{name: "sidecar_rejected", external: true, reject: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			pg, conn := newIsolatedAccountStoreWithConn(t)
			caster, _ := networkedTestPlayer(1, "Huntress", 2100, 2100)
			caster.Char.Class, caster.Char.LearnedSkill = 3, 1<<14
			caster.Char.Gold, caster.Char.Score.Mastery[2] = 1000, 5
			applyScore(caster.Char)
			target := caster
			players := []*Player{caster}
			if scenario.external {
				target, _ = networkedTestPlayer(2, "Ally", 2101, 2100)
				players = append(players, target)
				party := &Party{Members: players}
				caster.Party, target.Party = party, party
				caster.show(target.ID)
				target.show(caster.ID)
			}
			for _, player := range players {
				player.Char.UID = ""
				if err := pg.CreateAccount(player.Account); err != nil {
					t.Fatal(err)
				}
			}
			if scenario.reject {
				if _, err := conn.Exec(context.Background(), `ALTER TABLE character_states
					ADD CONSTRAINT reject_coin_armor CHECK (false) NOT VALID`); err != nil {
					t.Fatal(err)
				}
			}
			w := worldWithNetworkedPlayers(players...)
			w.skills = map[int]model.SkillDef{coinArmorSkill: {
				Index: coinArmorSkill, Name: "Coin_Armor", ManaSpent: 120, Delay: 5,
				AffectType: 31, AffectTime: 30, MaxTarget: 1,
			}}
			claimCriticalTestPlayers(t, w, players...)
			gate, release := criticalGate(t)
			writes := make(chan error, 1)
			backend := &heldCoinArmorStore{PostgresStore: pg, writes: writes, release: gate}
			q := newCriticalTestQueue(t, backend, 1, 4)
			t.Cleanup(release)
			w.store, w.criticalWrites = pg, newCriticalPersistenceOwner(q)
			beforeMP := playerCurMP(caster.Char)
			mana := skillManaCost(w.skills[coinArmorSkill], 5, int(effectiveScore(caster.Char).SaveMana))
			req := skillCastRequest{Skill: coinArmorSkill, TargetID: target.ID, Motion: 5}
			w.onSkillAttack(caster, req)
			waitCoinArmorWrite(t, writes, scenario.reject)
			if caster.Char.Gold != 1000 || playerCurMP(caster.Char) != beforeMP ||
				hasActiveAffectAt(target.Char, 31, w.now()) || !caster.SkillReady[coinArmorSkill].IsZero() ||
				caster.Session.QueuedPacketsForTest() != 0 || target.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("Coin Armor changed or published live state before acknowledgement")
			}
			w.onSkillAttack(caster, req)

			var exiting *Player
			if scenario.disconnectCaster {
				exiting = caster
			} else if scenario.disconnectTarget {
				exiting = target
			}
			if exiting != nil {
				w.onDisconnect(exiting.Session)
				if w.criticalDisconnects[exiting.Session] == nil || w.players[exiting.Session] != exiting {
					t.Fatal("disconnect did not retain the reserved player")
				}
			}
			release()
			result := awaitCriticalResult(t, q)
			w.applyCriticalCompletion(result)
			if w.shuttingDown || caster.PersistencePoisoned || target.PersistencePoisoned {
				t.Fatal("certified outcome triggered containment")
			}
			if exiting != nil {
				final := awaitCriticalResult(t, q)
				if final.err != nil {
					t.Fatal(final.err)
				}
				w.applyCriticalCompletion(final)
				if w.players[exiting.Session] != nil || w.criticalDisconnects[exiting.Session] != nil {
					t.Fatal("final save did not release the disconnected player")
				}
			}

			wantGold, wantMP := uint32(500), beforeMP-uint32(mana)
			if scenario.reject {
				wantGold, wantMP = 1000, beforeMP
			}
			if caster.Char.Gold != wantGold || playerCurMP(caster.Char) != wantMP ||
				hasActiveAffectAt(target.Char, 31, w.now()) == scenario.reject ||
				caster.SkillReady[coinArmorSkill].IsZero() != scenario.reject {
				t.Fatalf("unexpected live settlement: gold=%d, MP=%d, affect=%v, cooldown=%v",
					caster.Char.Gold, playerCurMP(caster.Char), target.Char.Affects[0], caster.SkillReady[coinArmorSkill])
			}
			if scenario.name == "delivered" &&
				(caster.Session.QueuedPacketsForTest() == 0 || target.Session.QueuedPacketsForTest() == 0) {
				t.Fatal("live participants did not receive the committed cast updates")
			}
			if scenario.name == "delivered" {
				packets := caster.Session.QueuedPacketsForTest()
				w.onSkillAttack(caster, req)
				if caster.Session.QueuedPacketsForTest() != packets || caster.Char.Gold != wantGold ||
					w.criticalPlayerWriteReserved(caster) {
					t.Fatal("repeated cast bypassed cooldown")
				}
			}

			savedCaster, err := pg.LoadAccount(caster.Account.Name)
			if err != nil {
				t.Fatal(err)
			}
			savedTarget, err := pg.LoadAccount(target.Account.Name)
			if err != nil {
				t.Fatal(err)
			}
			reloadedTarget := &Player{Char: &savedTarget.Chars[0]}
			if err := w.loadCharStateInto(reloadedTarget); err != nil {
				t.Fatal(err)
			}
			if savedCaster.Chars[0].Gold != wantGold ||
				hasActiveAffectAt(reloadedTarget.Char, 31, w.now()) == scenario.reject {
				t.Fatalf("database split the Coin Armor charge and affect: gold=%d, affect=%v",
					savedCaster.Chars[0].Gold, reloadedTarget.Char.Affects[0])
			}
		})
	}
}

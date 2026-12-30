package game

import (
	"context"
	"os"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestL5GearPostgresFraction(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("isolated database required")
	}
	st, err := store.NewPostgresStore(context.Background(), store.PostgresConfig{URL: url, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	uid, err := model.NewCharacterUID()
	if err != nil {
		t.Fatal(err)
	}
	w, p, _ := newDeleteWorld(t, model.Char{Name: "Frac" + uid[:7], UID: uid, Score: &model.Score{Version: model.ScoreVersion, MaxHP: 1, CurHP: 1}})
	p.Account.Name = "frac" + uid[:7]
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1900000000, 150000000)
	end := now.Add(350 * time.Millisecond)
	actor := &Player{Char: &p.Account.Chars[0]}
	actor.Char.Affects[0] = model.Affect{Type: 20, ExpiresAt: end, NextTick: end, FinalTickAtExpiry: true}
	state := buildCharState(actor, now)
	if err := st.SavePlayerState(nil, p.Account, uid, state); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.LoadCharState(uid)
	if err != nil || loaded == nil {
		t.Fatalf("state read: %v", err)
	}
	restored := &Player{Char: &model.Char{}}
	w.applyCharState(restored, loaded, now)
	a := restored.Char.Affects[0]
	if !a.ExpiresAt.Equal(end) || !a.NextTick.Equal(end) || !a.FinalTickAtExpiry {
		t.Fatalf("lost fractional deadline: %+v", a)
	}
	state.Affects[0].ExpiresNanos = 1000000000
	if st.SavePlayerState(nil, p.Account, uid, state) == nil {
		t.Fatal("accepted invalid nanoseconds")
	}
}

func TestPoisonDeadlineFormatsThroughPostgresExpiry(t *testing.T) {
	for _, format := range []struct {
		name        string
		nanoseconds int64
	}{{"whole-seconds", 0}, {"fractional", 450_000_000}} {
		t.Run(format.name, func(t *testing.T) {
			pg, conn := newIsolatedAccountStoreWithConn(t)
			w, target, caster, _ := bmSummonPvPWorld(t, 2000)
			w.unindexPlayerCharacter(target)
			target.Char.UID = ""
			if err := pg.CreateAccount(target.Account); err != nil {
				t.Fatal(err)
			}
			w.store = pg
			claimCriticalTestPlayers(t, w, target)
			start := time.Unix(1_900_000_000, format.nanoseconds)
			clock := newFakeClock(start)
			w.clock = clock
			target.Char.Affects[0] = model.Affect{Type: 20, Level: 2, Value: 9,
				OwnerID: caster.ID, OwnerCharacterUID: caster.Char.UID,
				NextTick: start.Add(8 * time.Second), ExpiresAt: start.Add(32 * time.Second), FinalTickAtExpiry: true}
			target.SpecialCoins = map[string]uint32{"fame": 7}
			if err := pg.SavePlayerState(nil, target.Account, target.Char.UID, buildCharState(target, start)); err != nil {
				t.Fatal(err)
			}
			var expiryFraction, tickFraction bool
			fractional := format.nanoseconds != 0
			if err := conn.QueryRow(t.Context(), `SELECT (payload->'affects'->0) ? 'expiresNanos', (payload->'affects'->0) ? 'nextTickNanos'
				FROM character_states WHERE character_uid=$1::text::uuid`, target.Char.UID).Scan(&expiryFraction, &tickFraction); err != nil ||
				expiryFraction != fractional || tickFraction != fractional {
				t.Fatalf("unexpected deadline storage format, expiry=%t tick=%t: %v", expiryFraction, tickFraction, err)
			}
			clear(target.Char.Affects[:])
			target.SpecialCoins = nil
			clock.Advance(time.Second)
			if err := loadSidecar(w, target); err != nil {
				t.Fatal(err)
			}
			if target.SpecialCoins["fame"] != 7 {
				t.Fatal("loading the affect lost its character's sidecar balance")
			}
			start = start.Add(time.Second) // the time offline does not spend the poison
			queue := newCriticalTestQueue(t, pg, 1, 2)
			w.criticalWrites = newCriticalPersistenceOwner(queue)
			initialHP := playerCurHP(target.Char)
			for pulse := 1; pulse <= 4; pulse++ {
				deadline := start.Add(time.Duration(pulse) * 8 * time.Second)
				clock.Advance(deadline.Add(-time.Nanosecond).Sub(clock.Now()))
				w.tickPlayerAffects(clock.Now())
				if hp := playerCurHP(target.Char); hp != initialHP-uint32(pulse-1)*10 || target.Char.Affects[0].Type != 20 {
					t.Fatalf("pulse %d ran early or the affect expired: HP=%d", pulse, hp)
				}
				clock.Advance(time.Nanosecond)
				w.tickPlayerAffects(clock.Now())
				w.tickPlayerAffects(clock.Now())
				if hp := playerCurHP(target.Char); hp != initialHP-uint32(pulse)*10 {
					t.Fatalf("pulse %d did not apply once at its stored deadline: HP=%d", pulse, hp)
				}
			}
			if target.Char.Affects[0].Type != 0 || len(queue.pending) != 1 {
				t.Fatal("final pulse did not expire the affect and queue one sidecar update")
			}
			result := awaitCriticalResult(t, queue)
			if result.err != nil {
				t.Fatal(result.err)
			}
			w.applyCriticalCompletion(result)
			if saved, err := pg.LoadCharState(target.Char.UID); err != nil || saved == nil || len(saved.Affects) != 0 || saved.SpecialCoins["fame"] != 7 {
				t.Fatalf("cleanup did not remove only the expired effect: %+v, %v", saved, err)
			}
		})
	}
}

func TestL5GearActiveDeadlines(t *testing.T) {
	now := time.Unix(1900000000, 0)
	w := newZoneTestWorld()
	w.clock = newFakeClock(now)
	p := addZonePlayer(w, 1, 2200, 2200, 400)
	p.Char.Equip[model.CostumeSlot] = model.Item{Index: 12, ExpiresUnix: now.Unix()}
	p.Char.Equip[mountSlot] = model.Item{Index: 15, ExpiresUnix: now.Unix() + 5}
	if w.activeGear(p.Char.Equip[model.CostumeSlot]) || !w.activeGear(p.Char.Equip[mountSlot]) {
		t.Fatal("eligibility mismatch")
	}
	if nextEquipmentDeadline(p.Char, now.Unix()-1) != now.Unix() || nextEquipmentDeadline(p.Char, now.Unix()) != now.Unix()+5 {
		t.Fatal("deadline lost")
	}
}

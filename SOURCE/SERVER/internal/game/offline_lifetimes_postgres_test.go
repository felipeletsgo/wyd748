package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

// Every way out of the world must keep the same remaining lifetimes through
// PostgreSQL, and entry must restart them. Each entry uses a fresh World.
func TestLifetimesSurviveEveryExitThroughPostgres(t *testing.T) {
	for _, exit := range []string{"selection", "disconnect", "crash after autosave", "shutdown"} {
		t.Run(exit, func(t *testing.T) {
			pg, _ := newIsolatedAccountStoreWithConn(t)
			clock := newFakeClock(time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC))
			account := newOfflineLifetimeAccount(clock.Now())
			if err := pg.CreateAccount(account); err != nil {
				t.Fatal(err)
			}
			uid := account.Chars[0].UID
			if err := pg.SavePlayerState(nil, account, uid, &model.CharState{Version: model.CharStateVersion, SavedUnixNano: clock.Now().UnixNano(),
				Affects: []model.PersistedAffect{
					{Type: 2, Value: 1, ExpiresUnix: clock.Now().Add(time.Hour).Unix()},
					{Type: 4, Value: 1, SourceItemIndex: 787, ExpiresUnix: clock.Now().Add(2 * time.Hour).Unix()},
					{Type: 30, Value: 1, SourceItemIndex: 3378, ExpiresUnix: clock.Now().Add(30 * 24 * time.Hour).Unix()},
				}}); err != nil {
				t.Fatal(err)
			}
			start := clock.Now()
			w, p, session := enterOfflineLifetimeWorld(t, pg, clock, account.Name)
			clock.Advance(10 * time.Minute) // in play
			switch exit {
			case "selection":
				w.onCharacterLogout(session, inboundPacket(wire.OpCharacterLogout, 12))
				settleOfflineLifetime(t, w, func() bool { return !p.InWorld })
			case "disconnect":
				w.handle(command{s: session})
				settleOfflineLifetime(t, w, func() bool { return w.players[session] == nil })
			case "crash after autosave":
				if err := w.queueAccountAutoSave(p, w.now()); err != nil {
					t.Fatal(err)
				}
				settleOfflineLifetime(t, w, func() bool { return len(w.criticalWrites.queue.pending) == 0 })
			case "shutdown":
				done := make(chan error, 1)
				w.runShutdown(done)
				if err := <-done; err != nil {
					t.Fatal(err)
				}
			}
			const offline = 9 * 24 * time.Hour
			clock.Advance(offline)
			_, back, _ := enterOfflineLifetimeWorld(t, pg, clock, account.Name)
			now := clock.Now()
			for kind, want := range map[byte]time.Duration{2: 50 * time.Minute, 4: 110 * time.Minute, 30: start.Add(30 * 24 * time.Hour).Sub(now)} {
				got := activePlayerAffectAt(back.Char, kind, now)
				if got == nil || got.ExpiresAt.Sub(now) != want {
					t.Errorf("affect %d: %+v, want %s left", kind, got, want)
				}
			}
			if left := time.Duration(back.Char.Equip[fairySlot].ExpiresUnix-now.Unix()) * time.Second; left != 5*time.Hour-10*time.Minute || back.Char.Equip[fairySlot].PausedUnix != 0 {
				t.Errorf("fairy has %s left: %+v", left, back.Char.Equip[fairySlot])
			}
			form := back.Char.AlternateCelestial
			if form == nil || form.AffectsPausedUnix != 0 || form.Affects[0].ExpiresAt.Sub(now) != 20*time.Minute {
				t.Errorf("stored form: %+v", form)
			}
		})
	}
}

func newOfflineLifetimeAccount(now time.Time) *model.Account {
	ch := model.Char{Name: "Offline", Class: 2, Evolution: "celestial", Score: testScore(model.Score{
		Level: 10, Str: 500, Int: 600, Dex: 700, Con: 800, MaxHP: 5000, CurHP: 4000, MaxMP: 3000, CurMP: 2000})}
	ch.Equip[0] = model.Item{Index: 17}
	ch.Equip[fairySlot] = model.Item{Index: 3914, UID: "33333333333343338333333333333341", ActivatedUnix: now.Add(-time.Hour).Unix(),
		ExpiresUnix: now.Add(5 * time.Hour).Unix(), PausedUnix: now.Unix()}
	ch.AlternateCelestial = &model.CelestialForm{Evolution: "subcelestial", Class: 1, Face: model.Item{Index: 7},
		Score: testScore(model.Score{Level: 10, MaxHP: 1000, CurHP: 1000}), AffectsPausedUnix: now.Unix(),
		Affects: [16]model.Affect{{Type: 11, Value: 1, ExpiresAt: now.Add(30 * time.Minute)}}}
	return &model.Account{Name: "offlinelife", PasswordHash: "test-only", Chars: []model.Char{ch}}
}

func enterOfflineLifetimeWorld(t *testing.T, pg *store.PostgresStore, clock *fakeClock, name string) (*World, *Player, *net.Session) {
	t.Helper()
	account, err := pg.LoadAccount(name)
	if err != nil || account == nil {
		t.Fatalf("load account: %v", err)
	}
	w, p, session := newEnterWorldPlayer(t, 1000, 1000)
	w.clock, w.store, p.Account = clock, pg, account
	claimPlayers(w)
	w.items = map[uint16]model.ItemDef{3914: premiumTestDef(3914, fairySlot)}
	w.volatiles = model.VolatileCatalog{
		ItemCodes: map[uint16]int{787: 10, 3378: 67},
		Rules:     map[int]model.VolatileRule{10: {Action: "buff"}},
		Items:     map[uint16]model.VolatileRule{3378: {Action: "buff", CalendarExpiry: true}},
	}
	if !w.claimAccountSession(session, account.Name) {
		t.Fatal("account admission failed")
	}
	queue := newCriticalTestQueue(t, pg, 1, 2)
	queue.now = w.now
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	w.onEnterWorld(session, enterWorldPacket(0))
	settleWrites(w)
	settleOfflineLifetime(t, w, func() bool { return p.InWorld })
	settleWrites(w)
	return w, p, session
}

// settleOfflineLifetime applies acknowledged writes until done reports true.
func settleOfflineLifetime(t *testing.T, w *World, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("critical write did not settle")
		}
		w.processCriticalCompletions(4)
		settleWrites(w)
		w.resumeCriticalDisconnects(4)
		settleWrites(w)
	}
}

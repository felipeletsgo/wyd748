package game

import (
	"bytes"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func TestRequestPlayerTeleportRejectsInvalidLegacyDestinationWithoutMutation(t *testing.T) {
	w, p, store := useItemWorld(model.VolatileRule{})
	oldX, oldY := p.X, p.Y
	acknowledged := false
	if w.requestPlayerTeleport(p, 0, 0, func() { acknowledged = true }, nil) {
		t.Fatal("invalid destination was admitted")
	}
	if p.X != oldX || p.Y != oldY || p.Char.X != oldX || p.Char.Y != oldY || store.saves != 0 || acknowledged {
		t.Fatalf("rejected teleport mutated state: pos=(%d,%d) char=(%d,%d) saves=%d ack=%t",
			p.X, p.Y, p.Char.X, p.Char.Y, store.saves, acknowledged)
	}
}

func TestRequestPlayerTeleportRejectsMissingCriticalIdentity(t *testing.T) {
	w := &World{criticalWrites: &criticalPersistenceOwner{}}
	if w.requestPlayerTeleport(nil, 100, 100, nil, nil) {
		t.Fatal("nil player was admitted for a critical teleport")
	}
	p, _ := networkedTestPlayer(1, "Teleport", 2100, 2100)
	p.Account = nil
	claimPlayers(w)
	if w.requestPlayerTeleport(p, 100, 100, nil, nil) {
		t.Fatal("player without an account was admitted for a critical teleport")
	}
}

func TestCriticalTeleportCorrectsOriginAfterPostgresRejection(t *testing.T) {
	pg, conn := newIsolatedAccountStoreWithConn(t)
	const oldX, oldY, newX, newY = 2100, 2100, 2140, 2100
	p, _ := networkedTestPlayer(1, "TeleportOwner", oldX, oldY)
	uid, err := model.NewCharacterUID()
	if err != nil {
		t.Fatal(err)
	}
	p.Char.UID, p.Char.Gold = uid, 100
	if err := pg.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	exec := func(query string) {
		t.Helper()
		if _, err := conn.Exec(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	exec(`ALTER TABLE accounts ADD CONSTRAINT teleport_test_gold CHECK ((payload #>> '{chars,0,gold}')::int >= 100)`)
	w := worldWithNetworkedPlayers(p)
	claimCriticalTestPlayers(t, w, p)
	queue := newCriticalTestQueue(t, pg, 1, 2)
	w.store, w.criticalWrites = pg, newCriticalPersistenceOwner(queue)
	const remainingGold = 75
	tile := criticalTile(newX, newY, "")
	submit := func() criticalPersistenceResult {
		t.Helper()
		proposal := accountStateSnapshot(p.Account)
		proposal.Chars[0].Gold = remainingGold
		if err := w.queuePlayerTeleport(p, proposal, newX, newY, "test paid teleport", nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		result := awaitCriticalResult(t, queue)
		if w.criticalTeleportTiles[tile] != p || p.X != oldX || p.Y != oldY || p.Char.Gold != 100 ||
			p.Session.QueuedPacketsForTest() != 0 {
			t.Fatal("teleport published before acknowledgement")
		}
		return result
	}
	assertSettlement := func(want []byte, x, y uint16, gold uint32) {
		t.Helper()
		actions := 0
		for _, packet := range readPvPTestPackets(t, p) {
			header := wire.ParseHeader(packet)
			if header.Type != wire.OpAction {
				continue
			}
			if header.ID != p.ID || !bytes.Equal(packet[12:], want[12:]) {
				t.Fatal("unexpected teleport settlement action")
			}
			actions++
		}
		account, err := pg.LoadAccount(p.Account.Name)
		if err != nil || account == nil || account.Chars[0].Gold != gold || p.Char.Gold != gold ||
			p.X != x || p.Y != y || p.Char.X != x || p.Char.Y != y || actions != 1 ||
			w.criticalTeleportTiles[tile] != nil || w.criticalPlayerReserved(p) {
			t.Fatalf("teleport settlement mismatch at (%d,%d), actions=%d, load error=%v", p.X, p.Y, actions, err)
		}
	}
	result := submit()
	var violation *pgconn.PgError
	if !store.IsWriteRejected(result.err) || !errors.As(result.err, &violation) ||
		violation.ConstraintName != "teleport_test_gold" {
		t.Fatalf("PostgreSQL did not certify the expected rejection: %v", result.err)
	}
	w.applyCriticalCompletion(result)
	assertSettlement(wire.ActionRouteCorrection(p.ID, oldX, oldY), oldX, oldY, 100)

	exec("ALTER TABLE accounts DROP CONSTRAINT teleport_test_gold")
	result = submit()
	if result.err != nil {
		t.Fatal(result.err)
	}
	w.applyCriticalCompletion(result)
	assertSettlement(wire.ActionStop(p.ID, newX, newY), newX, newY, remainingGold)
}

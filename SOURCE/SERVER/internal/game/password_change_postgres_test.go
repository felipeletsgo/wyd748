package game

import (
	"context"
	"errors"
	"testing"

	"wydgo/internal/account"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

// The website changes the password while the player is in the world. Autosave,
// logout and a server restart keep the new password and the game progress.
func TestPasswordChangeSurvivesGameSessionPostgres(t *testing.T) {
	ctx := context.Background()
	conn, database := isolatedAuditProcessSchema(t, ctx)
	open := func() *store.PostgresStore {
		t.Helper()
		st, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: database, MaxConns: 2})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(st.Close)
		return st
	}
	st := open()
	world, p, _ := handlerTestWorld(t)
	world.unindexPlayerCharacter(p)
	oldHash, err := account.HashPassword("Before123")
	if err != nil {
		t.Fatal(err)
	}
	newHash, err := account.HashPassword("After4567")
	if err != nil {
		t.Fatal(err)
	}
	uid, err := model.NewCharacterUID()
	if err != nil {
		t.Fatal(err)
	}
	p.Account.Name, p.Account.PasswordHash, p.Char.UID = "pwsession", oldHash, uid
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	if p.Account, err = account.Authenticate(st, "pwsession", "Before123"); err != nil {
		t.Fatal(err)
	}
	p.Char = &p.Account.Chars[0]
	claimCriticalTestPlayers(t, world, p)
	world.store = st
	queue := newCriticalTestQueue(t, st, 1, 2)
	world.criticalWrites = newCriticalPersistenceOwner(queue)

	var changed bool
	if err := conn.QueryRow(ctx, `SELECT wyd_change_account_password('pwsession',$1,$2)`, oldHash, newHash).Scan(&changed); err != nil || !changed {
		t.Fatalf("change during the session: %t %v", changed, err)
	}
	check := func(when string, st *store.PostgresStore, gold uint32) {
		t.Helper()
		loaded, err := account.Authenticate(st, "pwsession", "After4567")
		if err != nil || loaded.Chars[0].Gold != gold {
			t.Fatalf("%s: new password or progress lost: %v", when, err)
		}
		if _, err := account.Authenticate(st, "pwsession", "Before123"); !errors.Is(err, account.ErrInvalidCredentials) {
			t.Fatalf("%s: previous password: %v", when, err)
		}
	}
	p.Char.Gold = 111
	if err := world.queueAccountAutoSave(p, world.now()); err != nil {
		t.Fatal(err)
	}
	awaitReadyCriticalResults(t, queue, 1)
	world.processCriticalCompletions(1)
	check("autosave", st, 111)

	p.Char.Gold = 222
	world.onDisconnect(p.Session)
	awaitReadyCriticalResults(t, queue, 1)
	world.processCriticalCompletions(1)
	if world.players[p.Session] != nil {
		t.Fatal("logout did not finish")
	}
	check("logout", st, 222)

	st.Close()
	check("restart", open(), 222)
}

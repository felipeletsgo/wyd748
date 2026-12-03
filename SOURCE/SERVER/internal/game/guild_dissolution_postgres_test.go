package game

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestGuildDissolutionRemovesIncomingRelationsPostgres(t *testing.T) {
	backend, conn := newIsolatedAccountStoreWithConn(t)
	ctx := context.Background()
	if _, err := conn.Exec(ctx, `
		CREATE TABLE guild_state (LIKE public.guild_state INCLUDING ALL);
		CREATE TABLE guild_registry_state (LIKE public.guild_registry_state INCLUDING ALL);
		CREATE TABLE guild_rows (LIKE public.guild_rows INCLUDING ALL);`); err != nil {
		t.Fatal(err)
	}
	owner, _ := networkedTestPlayer(1, "LastMember", 2100, 2100)
	owner.Char.UID, owner.Char.GuildID, owner.Char.GuildRank = "", 1, model.GuildRankLeader
	if err := backend.CreateAccount(owner.Account); err != nil {
		t.Fatal(err)
	}
	initial := &model.GuildRegistry{Version: model.GuildRegistryVersion, Guilds: []model.Guild{
		{ID: 1, Name: "Dissolving", Members: []model.GuildMember{{
			Character: owner.Char.Name, Account: owner.Account.Name, Rank: model.GuildRankLeader,
		}}},
		{ID: 2, Name: "Alliance", Ally: 1, Members: []model.GuildMember{{
			Character: "AllyLead", Account: "ally-lead", Rank: model.GuildRankLeader,
		}}},
		{ID: 3, Name: "Declaration", WarTarget: 1, Members: []model.GuildMember{{
			Character: "WarLead", Account: "war-lead", Rank: model.GuildRankLeader,
		}}},
		{ID: 4, Name: "Unrelated", Ally: 3, WarTarget: 2, Members: []model.GuildMember{{
			Character: "OtherLead", Account: "other-lead", Rank: model.GuildRankLeader,
		}}},
	}}
	if err := backend.SaveCriticalGameState(initial, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	w, _ := guildFlowWorld(owner)
	w.store, w.guildVersioning = backend, true
	if err := w.loadGuildRowVersions(); err != nil {
		t.Fatal(err)
	}
	queue := newCriticalTestQueue(t, backend, 1, 8)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	w.criticalWrites.versioned = w
	if !w.claimAccountSession(owner.Session, owner.Account.Name) {
		t.Fatal("last member could not claim the account")
	}
	leave := func() error {
		t.Helper()
		w.guildCommandLeave(owner.Session, owner, "")
		if len(queue.pending) != 1 {
			t.Fatal("departure was not queued")
		}
		result := awaitCriticalResult(t, queue)
		w.applyCriticalCompletion(result)
		if w.shuttingDown || len(queue.pending) != 0 {
			t.Fatal("departure did not settle")
		}
		return result.err
	}
	rows := func() []store.GuildRowState {
		t.Helper()
		loaded, err := backend.LoadGuildRowStates([]uint16{1, 2, 3, 4})
		if err != nil || len(loaded) != 4 {
			t.Fatalf("could not read the four guild rows: %v", err)
		}
		byID := make([]store.GuildRowState, 5)
		for _, row := range loaded {
			byID[row.GuildID] = row
		}
		return byID
	}
	assertOwner := func(id uint16) {
		t.Helper()
		loaded, err := backend.LoadAccount(owner.Account.Name)
		if err != nil || loaded == nil || loaded.Chars[0].GuildID != id || owner.Char.GuildID != id {
			t.Fatalf("owner membership did not settle to %d in both states: %v", id, err)
		}
	}
	// Reject the last changed row after the guild delete and alliance update.
	if _, err := conn.Exec(ctx, `ALTER TABLE guild_rows ADD CONSTRAINT keep_declaration
		CHECK (guild_id <> 3 OR payload ? 'warTarget')`); err != nil {
		t.Fatal(err)
	}
	var rejected *pgconn.PgError
	if err := leave(); !errors.As(err, &rejected) || rejected.ConstraintName != "keep_declaration" {
		t.Fatalf("departure did not reach the intended PostgreSQL rejection: %v", err)
	}
	after := rows()
	assertOwner(1)
	if !after[1].Present || after[2].Version != 1 || after[3].Version != 1 ||
		after[2].Guild.Ally != 1 || after[3].Guild.WarTarget != 1 || w.guilds.FindByID(1) == nil ||
		w.guilds.FindByID(2).Ally != 1 || w.guilds.FindByID(3).WarTarget != 1 {
		t.Fatal("rejected departure changed the guild or incoming relations")
	}
	if _, err := conn.Exec(ctx, `ALTER TABLE guild_rows DROP CONSTRAINT keep_declaration`); err != nil {
		t.Fatal(err)
	}
	if err := leave(); err != nil {
		t.Fatalf("departure retry did not commit: %v", err)
	}
	after = rows()
	assertOwner(0)
	if after[1].Present || after[2].Version != 2 || after[3].Version != 2 || after[4].Version != 1 ||
		after[2].Guild.Ally != 0 || after[3].Guild.WarTarget != 0 || after[4].Guild.Ally != 3 ||
		after[4].Guild.WarTarget != 2 || w.guilds.FindByID(1) != nil ||
		w.guilds.FindByID(2).Ally != 0 || w.guilds.FindByID(3).WarTarget != 0 {
		t.Fatal("committed dissolution did not clear just the incoming relations")
	}
}

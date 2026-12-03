package game

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"wydgo/internal/store"
)

func TestGuildInvitationAcrossStandaloneChannelsPostgres(t *testing.T) {
	ctx := context.Background()
	_, database := isolatedAuditProcessSchema(t, ctx, `
		CREATE TABLE accounts (LIKE public.accounts INCLUDING ALL);
		CREATE TABLE character_names (LIKE public.character_names INCLUDING ALL);
		CREATE TABLE characters (LIKE public.characters INCLUDING ALL);
		CREATE TABLE character_states (LIKE public.character_states INCLUDING ALL);
		CREATE TABLE item_instances (LIKE public.item_instances INCLUDING ALL);
		CREATE TABLE guild_state (LIKE public.guild_state INCLUDING ALL);
		CREATE TABLE guild_registry_state (LIKE public.guild_registry_state INCLUDING ALL);
		CREATE TABLE guild_rows (LIKE public.guild_rows INCLUDING ALL);`)
	open := func() *store.PostgresStore {
		t.Helper()
		backend, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: database, MaxConns: 2})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(backend.Close)
		return backend
	}
	localStore, peerStore := open(), open()
	clock := newFakeClock(time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC))
	world := func(backend *store.PostgresStore, channel byte, players ...*Player) *World {
		t.Helper()
		w, _ := guildFlowWorld(players...)
		w.store, w.clock, w.channel = backend, clock, channel
		w.commands = make(chan command, 8)
		w.guildVersioning = true
		if err := w.loadGuildRowVersions(); err != nil {
			t.Fatal(err)
		}
		w.criticalWrites = newCriticalPersistenceOwner(newCriticalTestQueue(t, backend, 1, 8))
		w.criticalWrites.versioned = w
		for _, p := range players {
			if !w.claimAccountSession(p.Session, p.Account.Name) {
				t.Fatal("could not claim the account on its active channel")
			}
		}
		return w
	}
	settle := func(w *World) error {
		t.Helper()
		queue := w.criticalWrites.queue
		if len(queue.pending) != 1 {
			t.Fatalf("expected one guild write, found %d", len(queue.pending))
		}
		result := awaitCriticalResult(t, queue)
		w.applyCriticalCompletion(result)
		if w.shuttingDown || len(queue.pending) != 0 {
			t.Fatal("guild write did not settle")
		}
		return result.err
	}
	lead, _ := networkedTestPlayer(1, "InitialLead", 2100, 2100)
	before, _ := networkedTestPlayer(2, "BeforeGuest", 2100, 2100)
	after, _ := networkedTestPlayer(3, "AfterGuest", 2100, 2100)
	replacement, _ := networkedTestPlayer(4, "NewLead", 2100, 2100)
	for _, p := range []*Player{lead, before, after, replacement} {
		p.Char.UID = ""
		if err := localStore.CreateAccount(p.Account); err != nil {
			t.Fatal(err)
		}
	}
	local := world(localStore, 1, lead, before, after)
	local.guildCommandCreate(lead.Session, lead, "SameGuild")
	if err := settle(local); err != nil {
		t.Fatal(err)
	}
	id := lead.Char.GuildID
	original := local.guilds.FindByID(id)
	if original == nil {
		t.Fatal("initial guild was not committed")
	}
	originalInstance, originalTime := original.Incarnation, original.CreatedAt
	for _, guest := range []*Player{before, after} {
		local.guildCommandInvite(lead.Session, lead, guest.Char.Name)
		if guest.GuildInviteFrom != id {
			t.Fatal("expected a pending invitation on the original channel")
		}
	}

	// The leader leaves this channel and disbands the guild on its peer.
	local.releaseAccountSession(lead.Session, lead.Account)
	delete(local.players, lead.Session)
	peerLead, _ := networkedTestPlayer(1, lead.Char.Name, 2100, 2100)
	loaded, err := peerStore.LoadAccount(lead.Account.Name)
	if err != nil || loaded == nil || loaded.Chars[0].GuildID != id {
		t.Fatalf("could not load the leader on the peer: %v", err)
	}
	peerLead.Account, peerLead.Char = loaded, &loaded.Chars[0]
	peer := world(peerStore, 2, peerLead, replacement)
	peer.guildCommandLeave(peerLead.Session, peerLead, "")
	if err := settle(peer); err != nil {
		t.Fatal(err)
	}
	peer.guildCommandCreate(replacement.Session, replacement, "SameGuild")
	if err := settle(peer); err != nil {
		t.Fatal(err)
	}
	current := peer.guilds.FindByID(id)
	if current == nil || replacement.Char.GuildID != id || current.Name != original.Name ||
		!current.CreatedAt.Equal(originalTime) || local.guildVersions[id] != peer.guildVersions[id] {
		t.Fatalf("fixture did not reproduce guild reuse: guild=%+v, ID=%d, version=%d/%d",
			current, replacement.Char.GuildID, local.guildVersions[id], peer.guildVersions[id])
	}
	if originalInstance == "" || current.Incarnation == originalInstance {
		t.Fatal("the reused guild unexpectedly kept the original incarnation")
	}
	// Refresh just the header so only the guild row can reject the stale write.
	header, err := localStore.LoadGuildRowStates([]uint16{0})
	if err != nil || len(header) != 1 {
		t.Fatalf("could not refresh the registry header: %v", err)
	}
	local.onGuildSync(&guildSyncEvent{ids: []uint16{0}, loaded: true, states: header})

	// The first accept reaches PostgreSQL before the pending refresh. Its old
	// invitation remains valid in the local actor but must fail atomically.
	local.guildCommandAccept(before.Session, before, "")
	if err := settle(local); !errors.Is(err, store.ErrGuildRowConflict) ||
		!strings.HasSuffix(err.Error(), fmt.Sprintf(": guild %d", id)) {
		t.Fatalf("stale accept did not conflict on the reused guild row: %v", err)
	}
	if before.Char.GuildID != 0 || !local.guildRefreshInFlight {
		t.Fatal("a stale accept did not reject and request a row refresh")
	}
	select {
	case cmd := <-local.commands:
		local.onGuildSync(cmd.guildSync)
	case <-time.After(2 * time.Second):
		t.Fatal("replacement guild refresh did not finish")
	}
	installed := local.guilds.FindByID(id)
	if installed == nil || installed.Incarnation != current.Incarnation ||
		before.GuildInviteFrom != 0 || after.GuildInviteFrom != 0 {
		t.Fatal("replacement refresh did not retire the original invitations")
	}
	local.guildCommandAccept(after.Session, after, "")
	if len(local.criticalWrites.queue.pending) != 0 || after.Char.GuildID != 0 {
		t.Fatal("an invalidated invitation started another guild write")
	}
	for _, guest := range []*Player{before, after} {
		loaded, err := localStore.LoadAccount(guest.Account.Name)
		if err != nil || loaded == nil || loaded.Chars[0].GuildID != 0 {
			t.Fatalf("old invitation changed persisted membership: %v", err)
		}
	}
	rows, err := localStore.LoadGuildRowStates([]uint16{id})
	if err != nil || len(rows) != 1 || rows[0].Guild.Incarnation != current.Incarnation ||
		len(rows[0].Guild.Members) != 1 || rows[0].Guild.Member(replacement.Char.Name) == nil {
		t.Fatalf("stale acceptance changed the replacement row: %v", err)
	}
}

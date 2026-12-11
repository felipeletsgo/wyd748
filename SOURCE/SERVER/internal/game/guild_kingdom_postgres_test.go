package game

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"wydgo/internal/lang"
	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func TestGuildKingdomCapacityAndCoHostedChannelsPostgres(t *testing.T) {
	pg, conn := newIsolatedAccountStoreWithConn(t)
	ctx := context.Background()
	if _, err := conn.Exec(ctx, `
		CREATE TABLE guild_state (LIKE public.guild_state INCLUDING ALL);
		CREATE TABLE guild_registry_state (LIKE public.guild_registry_state INCLUDING ALL);
		CREATE TABLE guild_rows (LIKE public.guild_rows INCLUDING ALL);`); err != nil {
		t.Fatal(err)
	}
	leader, _ := networkedTestPlayer(1, "Leader", 2100, 2100)
	remote, _ := networkedTestPlayer(1, "Remote", 2100, 2100)
	first := worldWithNetworkedPlayers(leader)
	second := worldWithNetworkedPlayers(remote)
	configureGuildKingdom(first, leader, remote)
	if !first.claimAccountSession(leader.Session, leader.Account.Name) {
		t.Fatal("claim leader before attaching the channels")
	}
	gate, release := criticalGate(t)
	backend := &criticalHeldTreasuryPostgresStore{&criticalHeldPostgresStore{
		PostgresStore: pg, entered: make(chan criticalWrite, 1), release: gate,
	}}
	queue := newCriticalTestQueue(t, backend, 1, 4)
	t.Cleanup(release)
	owner := newCriticalPersistenceOwner(queue)
	cluster := &ChannelCluster{store: backend, owner: owner}
	for i, world := range []*World{first, second} {
		world.channel, world.store, world.criticalWrites = byte(i+1), backend, owner
		world.clock, world.terrain = first.clock, loadedFlatTerrain()
		if err := cluster.attach(world); err != nil {
			t.Fatal(err)
		}
	}
	cluster.enter(first)
	registry := first.guilds.FindByID(1)
	newMember := func(account *model.Account, ch *model.Char) {
		ch.GuildID, ch.GuildRank = 1, model.GuildRankMember
		ch.Equip[model.CapeSlot] = model.Item{Index: 3192}
		registry.Members = append(registry.Members, member(ch.Name, account.Name, ch.GuildRank))
	}
	register := func(world *World, p *Player) {
		t.Helper()
		// Account creation assigns durable UIDs before the World indexes them.
		if err := pg.CreateAccount(p.Account); err != nil {
			t.Fatal(err)
		}
		world.players[p.Session] = p
		if p.InWorld {
			world.playersByID[p.ID] = p
			world.updatePlayerSpatial(p)
			world.indexPlayerCharacter(p)
		}
		if !world.claimAccountSession(p.Session, p.Account.Name) {
			t.Fatalf("claim %s", p.Account.Name)
		}
	}
	for i, p := range []*Player{leader, remote} {
		cluster.worlds[i].unindexPlayerCharacter(p)
		p.Char.UID = ""
		p.Char.Inv[0].UID, p.Char.Equip[model.CapeSlot].UID = "", ""
	}
	register(first, leader)
	register(second, remote)
	inactive, _ := networkedTestPlayer(2, "InactiveHost", 2101, 2100)
	inactive.Account.Chars = append(inactive.Account.Chars, model.Char{Name: "InactiveCape", Score: &model.Score{Version: model.ScoreVersion}})
	inactive.Char, inactive.Account.Chars[0].UID = &inactive.Account.Chars[0], ""
	newMember(inactive.Account, &inactive.Account.Chars[1])
	register(second, inactive)
	for i := 3; i < criticalPersistenceMaxAccounts-1; i++ {
		p, _ := networkedTestPlayer(uint16(i+1), fmt.Sprintf("Local%02d", i), 2300, 2300)
		p.Char.UID = ""
		newMember(p.Account, p.Char)
		register(first, p)
	}
	localPeer, _ := networkedTestPlayer(120, "LocalPeer", 2101, 2100)
	remotePeer, _ := networkedTestPlayer(120, "RemotePeer", 2101, 2100)
	localPeer.Char.UID, remotePeer.Char.UID = "", ""
	register(first, localPeer)
	register(second, remotePeer)
	localPeer.show(leader.ID)
	remotePeer.show(remote.ID)
	for _, pair := range [][2]*Player{{leader, localPeer}, {remote, remotePeer}} {
		pair[0].Trade = &TradeState{OpponentID: pair[1].ID}
		pair[1].Trade = &TradeState{OpponentID: pair[0].ID}
	}
	late, _ := networkedTestPlayer(121, "LateMember", 2100, 2100)
	late.Char.UID = ""
	newMember(late.Account, late.Char)
	late.InWorld, late.ID, late.Char, late.CharSlot = false, 0, nil, -1
	register(second, late)
	if err := pg.SaveCriticalGameState(first.guilds, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	assertNotice := func(p *Player, want []byte) {
		t.Helper()
		pkt, ok := p.Session.DequeuePacketForTest()
		if !ok || !wire.Decrypt(pkt) || wire.ParseHeader(pkt).Type != wire.OpMessagePanel {
			t.Fatalf("%s did not receive a readable panel for %q (queued=%t, bytes=%d)", p.Account.Name, want, ok, len(pkt))
		}
		if got := bytes.TrimRight(pkt[12:], "\x00"); !bytes.Equal(got, want) {
			t.Fatalf("%s received %q, want %q", p.Account.Name, got, want)
		}
	}
	seeds, _, err := first.guildKingdomAccounts(leader, accountStateSnapshot(leader.Account), 1, model.KingdomNeutral)
	if err != nil || len(seeds) != criticalPersistenceMaxAccounts-1 {
		t.Fatalf("fixture has %d in-world guild accounts: %v", len(seeds), err)
	}
	for _, p := range append(seeds, localPeer, remotePeer) {
		if !bindCriticalPlayer(p).current(first) {
			t.Fatalf("fixture account %s is not bound to its actor", p.Account.Name)
		}
	}
	changeCape := kingdomCapeChange{Index: 3193, Preserve: true}
	if err := first.queueKingdomCape(leader, model.KingdomNeutral, changeCape, kingdomLeaveCost, false, nil); !errors.Is(err, errGuildAccountLimit) {
		t.Fatalf("above-limit proposal returned %v", err)
	}
	for _, language := range []lang.Language{lang.English, lang.Portuguese} {
		first.language = language
		first.leaveKingdom(leader.Session, leader, first.now())
		msg := first.msg("_WG_Guild_Kingdom_Account_Limit", criticalPersistenceMaxAccounts)
		if len(msg) > 95 || !bytes.Contains([]byte(msg), []byte("64")) {
			t.Fatalf("invalid account limit notice %q", msg)
		}
		assertNotice(leader, []byte(msg))
	}
	if len(queue.pending) != 0 || sapphireCount(leader.Char) != 40 || leader.Trade == nil || localPeer.Trade == nil {
		t.Fatal("admission above the distinct-account limit changed live state")
	}
	leader.Trade, localPeer.Trade = nil, nil
	if _, err := conn.Exec(ctx, `ALTER TABLE guild_rows ADD CONSTRAINT reject_kingdom_change
		CHECK (guild_id <> 1 OR payload->>'kingdom' IS NOT DISTINCT FROM '8')`); err != nil {
		t.Fatal(err)
	}
	enter := make([]byte, characterLoginPacketSize)
	change := func(held bool) error {
		t.Helper()
		first.leaveKingdom(leader.Session, leader, first.now())
		proposal := awaitCriticalWrite(t, backend.entered)
		if len(proposal.accounts) != criticalPersistenceMaxAccounts || !second.criticalPlayerReserved(remote) ||
			!second.criticalPlayerReserved(inactive) || !second.criticalPlayerReserved(remotePeer) {
			t.Fatal("cross-channel accounts and reciprocal trade partner were not reserved")
		}
		second.onEnterWorld(late.Session, enter)
		assertCharacterEntryRejection(t, second, late, "_WG_Guild_Kingdom_Change_In_Progress")
		if late.InWorld || remote.Char.Equip[model.CapeSlot].Index != 3192 || remotePeer.Session.QueuedPacketsForTest() != 0 {
			t.Fatal("pending proposal published new equipment or admitted a late guild member")
		}
		// Entry preparation can finish after the first admission check.
		late.CharSlot, late.Char = 0, &late.Account.Chars[0]
		second.publishCharacterEntry(late, 0)
		assertCharacterEntryRejection(t, second, late, "_WG_Guild_Kingdom_Change_In_Progress")
		if late.InWorld || late.Char != nil || late.CharSlot != -1 {
			t.Fatal("prepared entry bypassed the hold or failed to return to selection")
		}
		first.leaveKingdom(leader.Session, leader, first.now())
		if len(queue.pending) != 1 || sapphireCount(leader.Char) != 40 {
			t.Fatal("repeating the action before acknowledgement changed the transaction")
		}
		if held {
			release()
		}
		result := awaitCriticalResult(t, queue)
		first.applyCriticalCompletion(result)
		if first.shuttingDown || len(queue.pending) != 0 || second.guildKingdomEntryPending(&late.Account.Chars[0]) {
			t.Fatal("guild change did not release the entry fence")
		}
		return result.err
	}
	assertState := func(kingdom byte, cape uint16, sapphires uint32) {
		t.Helper()
		rows, err := pg.LoadGuildRowStates([]uint16{1})
		if err != nil || len(rows) != 1 || rows[0].Guild.Kingdom != kingdom || first.guilds.FindByID(1).Kingdom != kingdom {
			t.Fatalf("guild kingdom did not settle to %d: %v", kingdom, err)
		}
		for _, p := range []*Player{leader, remote, inactive} {
			slot := 0
			if p == inactive {
				slot = 1
			}
			loaded, err := pg.LoadAccount(p.Account.Name)
			if err != nil || loaded.Chars[slot].Equip[model.CapeSlot].Index != cape ||
				loaded.Chars[slot].Equip[model.CapeSlot] != p.Account.Chars[slot].Equip[model.CapeSlot] {
				t.Fatalf("%s live and persisted capes did not settle to %d: %v", p.Account.Name, cape, err)
			}
			if p == leader && (sapphireCount(p.Char) != sapphires || sapphireCount(&loaded.Chars[0]) != sapphires) {
				t.Fatalf("kingdom charge did not settle to %d sapphires", sapphires)
			}
		}
	}
	var pgErr *pgconn.PgError
	if err := change(true); !store.IsWriteRejected(err) || !errors.As(err, &pgErr) || pgErr.ConstraintName != "reject_kingdom_change" {
		t.Fatalf("expected certified PostgreSQL rejection, got %v", err)
	}
	assertState(model.KingdomAkelonia, 3192, 40)
	drainPackets(leader)
	if _, err := conn.Exec(ctx, `ALTER TABLE guild_rows DROP CONSTRAINT reject_kingdom_change`); err != nil {
		t.Fatal(err)
	}
	if err := change(false); err != nil {
		t.Fatal(err)
	}
	assertState(model.KingdomNeutral, 3193, 24)
	var observedRemote bool
	for _, observer := range []*Player{localPeer, remotePeer} {
		for {
			pkt, ok := observer.Session.DequeuePacketForTest()
			if !ok {
				break
			}
			if wire.Decrypt(pkt) && wire.ParseHeader(pkt).Type == wire.OpCreateMob && bytes.Contains(pkt, []byte(remote.Char.Name)) {
				if observer != remotePeer {
					t.Fatal("another channel received the remote cape publication")
				}
				observedRemote = true
			}
		}
	}
	if !observedRemote || remote.Session.QueuedPacketsForTest() == 0 {
		t.Fatal("the committed cape was not published to the remote owner and observer")
	}
	second.onEnterWorld(late.Session, enter)
	if len(queue.pending) != 0 {
		// The existing cape can require an emblem write before publication.
		awaitCriticalWrite(t, backend.entered)
		result := awaitCriticalResult(t, queue)
		second.applyCriticalCompletion(result)
		if result.err != nil {
			t.Fatal(result.err)
		}
	}
	if !late.InWorld || late.Char.Equip[model.CapeSlot].Index != 3193 {
		t.Fatal("late admission did not use the committed cape")
	}
}

package game

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/model"
	gameNet "wydgo/internal/net"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

type heldChannelTransferStore struct {
	*store.PostgresStore
	entered chan string
	release <-chan struct{}
}

func (s *heldChannelTransferStore) SavePlayerStateBatch(guilds *model.GuildRegistry, uid string,
	state *model.CharState, accounts ...*model.Account) error {
	s.entered <- uid
	<-s.release
	return s.PostgresStore.SavePlayerStateBatch(guilds, uid, state, accounts...)
}

// W9 phase 2 on PostgreSQL: channel 1 and channel 2 run in separate
// processes. The source stores a durable ticket, reveals it only after the
// final write, and the target consumes it with the account lease. The ticket
// cannot be replayed, and a plain login waits while the transfer is pending.
func TestDurableChannelTicketMovesThePlayerBetweenProcessesPostgres(t *testing.T) {
	testDurableChannelTicketBetweenProcesses(t, "W9Transfer", "w9-test/channel-", false)
}

func TestRemoteTransferRefreshesTicketAfterSlowFinalSavePostgres(t *testing.T) {
	testDurableChannelTicketBetweenProcesses(t, "W9SlowXfer", "w9-test/slow-transfer-", true)
}

func testDurableChannelTicketBetweenProcesses(t *testing.T, account, processPrefix string, expireReservation bool) {
	t.Helper()
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL is not configured for an isolated database")
	}
	ctx := context.Background()
	pg, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: url, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	key := strings.ToLower(account)
	sourceProcess, targetProcess, replayProcess := processPrefix+"1", processPrefix+"2", processPrefix+"2b"
	cleanup := func() {
		_, _ = conn.Exec(ctx, `DELETE FROM channel_tickets WHERE account_key=$1`, key)
		_, _ = conn.Exec(ctx, `DELETE FROM account_leases WHERE account_key=$1`, key)
		_, _ = conn.Exec(ctx, `DELETE FROM game_processes WHERE process LIKE $1`, processPrefix+"%")
		_, _ = conn.Exec(ctx, `DELETE FROM accounts WHERE name_key=$1`, key)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); _ = conn.Close(ctx) })
	for _, process := range []string{sourceProcess, targetProcess, replayProcess} {
		if _, err := conn.Exec(ctx, `INSERT INTO game_processes(process) VALUES($1)`, process); err != nil {
			t.Fatal(err)
		}
	}

	// Source process: channel 1 with the player in the world.
	one, p, source := newEnterWorldPlayer(t, 742, 1000)
	uid, err := model.NewCharacterUID()
	if err != nil {
		t.Fatal(err)
	}
	p.Account.Name, p.Account.Chars[0].Name, p.Account.Chars[0].UID = account, account+"Hero", uid
	claimPlayers(one)
	oldHash := "pbkdf2-sha256$600000$" + strings.Repeat("a", 22) + "$" + strings.Repeat("a", 43)
	newHash := "pbkdf2-sha256$600000$" + strings.Repeat("b", 22) + "$" + strings.Repeat("b", 43)
	p.Account.PasswordHash = oldHash
	p.Account.Chars[0].Gold = 321
	one.onEnterWorld(source, enterWorldPacket(0))
	settleWrites(one)
	if !p.InWorld {
		t.Fatal("source did not enter")
	}
	for source.QueuedPacketsForTest() > 0 {
		source.DequeuePacketForTest()
	}
	if err := pg.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	p.Char.Gold = 4321
	gate, release := criticalGate(t)
	backend := &heldChannelTransferStore{PostgresStore: pg, entered: make(chan string, 1), release: gate}
	queue := newCriticalTestQueue(t, backend, 1, 2)
	t.Cleanup(release)
	one.criticalWrites = newCriticalPersistenceOwner(queue)
	one.store, one.channel = backend, 1
	one.commands = make(chan command, 4)
	one.leases = &AccountLeases{store: pg, tickets: pg, process: sourceProcess}
	WithRemoteChannels(2)(one)
	settleWrites(one)
	connectTestChannelArrival(t, one)
	settleWrites(one)
	one.accountSessions = map[string]*gameNet.Session{key: source}
	claimPlayers(one)
	if err := one.leases.claim(account, 1, source.ID, store.LeaseOrigin{}); err != nil {
		t.Fatalf("source lease: %v", err)
	}
	one.holdAccountLease(source, account, true)
	settleWrites(one)
	// The website changes the password while the player is on channel 1.
	var changed bool
	if err := conn.QueryRow(ctx, `SELECT wyd_change_account_password($1,$2,$3)`, key, oldHash, newHash).Scan(&changed); err != nil || !changed {
		t.Fatalf("password change during the session: %t %v", changed, err)
	}

	one.requestChannelTransfer(p, "2")
	settleWrites(one)
	if one.remoteTransfers[source] == nil || source.QueuedPacketsForTest() != 0 {
		t.Fatal("remote transfer did not wait for the durable ticket")
	}
	cmd := <-one.commands
	if cmd.channelTicket == nil || cmd.channelTicket.err != nil {
		t.Fatalf("destination reservation failed: %+v", cmd.channelTicket)
	}
	// A plain login of the account is refused while the ticket waits.
	if err := (&AccountLeases{store: pg, process: targetProcess}).claim(account, 2, 99, store.LeaseOrigin{}); err != errAccountTransferPending {
		t.Fatalf("plain login during the transfer: %v", err)
	}
	one.onChannelTicketReserved(cmd.s, cmd.channelTicket)
	settleWrites(one)
	select {
	case got := <-backend.entered:
		if got != uid {
			t.Fatalf("unexpected character in final save: %q", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("transfer did not start the final account and character save")
	}
	reservationHash := cmd.channelTicket.transfer.activation.ticket.Hash
	if valid, err := pg.ChannelTicketValid(reservationHash, account, 2); err != nil || valid {
		t.Fatalf("ticket before final save: valid=%t err=%v", valid, err)
	}
	if _, err := pg.ClaimAccountLeaseWithTicket(account, targetProcess, 2, 99, reservationHash, store.LeaseOrigin{}); !errors.Is(err, store.ErrChannelTicketInvalid) {
		t.Fatalf("target attempted to consume before the final save: %v", err)
	}
	before, err := pg.LoadAccount(account)
	if err != nil || before == nil || before.Chars[0].Gold != 321 || source.QueuedPacketsForTest() != 0 {
		t.Fatalf("source published state before the final save: err=%v", err)
	}
	if expireReservation {
		if tag, err := conn.Exec(ctx, `UPDATE channel_tickets SET expires_at=now() - interval '1 second' WHERE account_key=$1`, key); err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("age the reservation during the final save: rows=%d err=%v", tag.RowsAffected(), err)
		}
	}
	release()
	result := awaitCriticalResult(t, queue)
	if result.err != nil || result.channelTicketErr != nil {
		t.Fatalf("final save: %v, ticket activation: %v", result.err, result.channelTicketErr)
	}
	one.applyCriticalCompletion(result)
	settleWrites(one)
	packet, ok := source.DequeuePacketForTest()
	if !ok || !wire.Decrypt(packet) || wire.ParseHeader(packet).Type != 0x52A {
		t.Fatal("missing migration response")
	}
	token := cstr(packet[28:80])
	if !strings.HasPrefix(token, "*2.") || one.players[source] != nil {
		t.Fatalf("source did not detach after the ticket: token=%q", token)
	}

	// Target process: channel 2 consumes the ticket with the account lease.
	destination := gameNet.NewTestSessionWithRemoteIP(20, 256, "192.0.2.20")
	two := newZoneTestWorld()
	two.gameplay = one.gameplay
	two.store, two.channel = pg, 2
	two.accountSessions = make(map[string]*gameNet.Session)
	claimPlayers(two)
	two.authPending = map[*gameNet.Session]bool{destination: true}
	two.leases = &AccountLeases{store: pg, tickets: pg, process: targetProcess}
	hash := channelTicketHash(token)
	if valid, err := pg.ChannelTicketValid(hash, account, 2); err != nil || !valid {
		t.Fatalf("target ticket check: valid=%t err=%v", valid, err)
	}
	committed, err := pg.LoadAccount(account)
	if err != nil || committed == nil || committed.Chars[0].Gold != 4321 {
		t.Fatalf("final gold was not committed: %v", err)
	}
	two.onLoginResult(destination, &loginResult{accountName: account, account: committed, durableTicket: hash})
	settleWrites(two)
	arrived := two.players[destination]
	if arrived == nil || !arrived.InWorld || arrived.Char.UID != uid || arrived.Char.Gold != 4321 {
		t.Fatalf("target did not enter the committed character: %+v", arrived)
	}
	if arrived.Account.PasswordHash != newHash {
		t.Fatal("the transfer restored the password of the source session")
	}
	var owner string
	var session int64
	if err := conn.QueryRow(ctx, `SELECT process, session FROM account_leases WHERE account_key=$1`, key).Scan(&owner, &session); err != nil ||
		owner != targetProcess || session != destination.ID {
		t.Fatalf("lease after transfer: %q/%d err=%v", owner, session, err)
	}

	// The same token cannot admit another session.
	replay := gameNet.NewTestSessionWithRemoteIP(21, 64, "192.0.2.21")
	three := newZoneTestWorld()
	three.store, three.channel = pg, 2
	three.accountSessions = make(map[string]*gameNet.Session)
	claimPlayers(three)
	three.authPending = map[*gameNet.Session]bool{replay: true}
	three.leases = &AccountLeases{store: pg, tickets: pg, process: replayProcess}
	three.onLoginResult(replay, &loginResult{accountName: account, account: committed, durableTicket: hash})
	settleWrites(three)
	pkt, ok := replay.DequeuePacketForTest()
	if !ok || !wire.Decrypt(pkt) || !strings.Contains(string(pkt[12:]), three.msg("_WG_Channel_Transfer_Expired_Sign_Again")) ||
		three.players[replay] != nil {
		t.Fatal("a replayed ticket admitted another session")
	}
	// The source's lease release does not remove the target's lease.
	waitFor(t, func() bool {
		var count int
		_ = conn.QueryRow(ctx, `SELECT count(*) FROM account_leases WHERE account_key=$1 AND process=$2`, key, targetProcess).Scan(&count)
		return count == 1
	})
	time.Sleep(50 * time.Millisecond)
	if err := conn.QueryRow(ctx, `SELECT process FROM account_leases WHERE account_key=$1`, key).Scan(&owner); err != nil || owner != targetProcess {
		t.Fatalf("source release changed the target lease: %q err=%v", owner, err)
	}
}

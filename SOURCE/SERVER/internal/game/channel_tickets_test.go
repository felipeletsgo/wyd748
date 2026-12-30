package game

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	gameNet "wydgo/internal/net"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

// W9 phase 2: a durable ticket that will not be delivered is cancelled.

type fakeTicketStore struct {
	reserveErr  error
	activateErr error
	reserved    chan []byte
	activated   chan []byte
	cancelled   chan []byte
}

func newFakeTicketStore() *fakeTicketStore {
	return &fakeTicketStore{reserved: make(chan []byte, 4), activated: make(chan []byte, 4), cancelled: make(chan []byte, 4)}
}

func (f *fakeTicketStore) ReserveChannelTicket(_ context.Context, ticket store.ChannelTicketReservation, _ time.Duration) error {
	f.reserved <- ticket.Hash
	return f.reserveErr
}

func (f *fakeTicketStore) ActivateChannelTicket(_ context.Context, ticket store.ChannelTicketReservation, _ time.Duration) error {
	f.activated <- ticket.Hash
	return f.activateErr
}
func (f *fakeTicketStore) ChannelTicketValid([]byte, string, byte) (bool, error) { return true, nil }
func (f *fakeTicketStore) ClaimAccountLeaseWithTicket(string, string, byte, int64, []byte, store.LeaseOrigin) (int, error) {
	return 0, nil
}
func (f *fakeTicketStore) CancelChannelTicket(hash []byte) error {
	f.cancelled <- hash
	return nil
}

func remoteTransferWorld(t *testing.T, failure error) (*World, *Player, *gameNet.Session, *fakeTicketStore, *criticalTestStore) {
	t.Helper()
	w, p, s := newEnterWorldPlayer(t, 742, 1000)
	p.Account.Chars[0].UID = "remote-transfer"
	claimPlayers(w)
	w.onEnterWorld(s, enterWorldPacket(0))
	settleWrites(w)
	if !p.InWorld {
		t.Fatal("player did not enter")
	}
	for s.QueuedPacketsForTest() > 0 {
		s.DequeuePacketForTest()
	}
	base := &criticalTestStore{entered: make(chan criticalWrite, 4), failure: failure}
	w.store = &channelTransferStore{criticalStateTestStore: &criticalStateTestStore{criticalBatchTestStore: &criticalBatchTestStore{base}}}
	w.channel, w.commands = 1, make(chan command, 4)
	tickets := newFakeTicketStore()
	w.leases = &AccountLeases{store: newFakeLeaseStore(), tickets: tickets, process: "p1"}
	WithRemoteChannels(2)(w)
	settleWrites(w)
	connectTestChannelArrival(t, w)
	settleWrites(w)
	claimCriticalTestPlayers(t, w, p)
	settleWrites(w)
	return w, p, s, tickets, base
}

func connectTestChannelArrival(t *testing.T, source *World) {
	t.Helper()
	peer := newZoneTestWorld()
	peer.channel = 2
	peer.leases = source.leases
	WithRemoteChannels(source.channel)(peer)
	settleWrites(peer)
	source.outbox = &ChannelOutbox{channel: source.channel, queue: make(chan store.ChannelMessage, 1)}
	peer.outbox = &ChannelOutbox{channel: peer.channel, queue: make(chan store.ChannelMessage, 1)}
	// Drive both actor endpoints without a database poll interval.
	// The test still uses the actual arrival and confirmation handlers.
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	t.Cleanup(func() { cancel(); <-done })
	go func() {
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				return
			case message := <-source.outbox.queue:
				var payload outboxPayload
				if message.Kind == outboxArrivalReservation && json.Unmarshal(message.Payload, &payload) == nil {
					peer.onArrivalReservation(&message, payload)
					settleWrites(peer)
					select {
					case reply := <-peer.outbox.queue:
						source.outbox.deliverReply(reply.Payload)
					case <-ctx.Done():
						return
					}
				}
			}
		}
	}()
}

func awaitTicket(t *testing.T, ch chan []byte, what string) []byte {
	t.Helper()
	select {
	case hash := <-ch:
		return hash
	case <-time.After(10 * time.Second):
		t.Fatalf("ticket was not %s", what)
		return nil
	}
}

func TestRemoteTransferCancelsTicketWhenPlayerLeavesDuringReservation(t *testing.T) {
	w, p, s, tickets, _ := remoteTransferWorld(t, nil)
	w.requestChannelTransfer(p, "2")
	reserved := awaitTicket(t, tickets.reserved, "reserved")
	cmd := <-w.commands
	delete(w.players, s) // the player left while the ticket was stored
	w.onChannelTicketReserved(cmd.s, cmd.channelTicket)
	if cancelled := awaitTicket(t, tickets.cancelled, "cancelled"); string(cancelled) != string(reserved) {
		t.Fatal("a different ticket was cancelled")
	}
	if len(w.remoteTransfers) != 0 {
		t.Fatal("remote transfer stayed pending")
	}
}

func TestRemoteTransferCancelsTicketWhenFinalWriteFails(t *testing.T) {
	w, p, s, tickets, base := remoteTransferWorld(t, errors.New("injected final write failure"))
	w.requestChannelTransfer(p, "2")
	reserved := awaitTicket(t, tickets.reserved, "reserved")
	cmd := <-w.commands
	w.onChannelTicketReserved(cmd.s, cmd.channelTicket)
	settleWrites(w)
	awaitCriticalWrite(t, base.entered)
	if cancelled := awaitTicket(t, tickets.cancelled, "cancelled"); string(cancelled) != string(reserved) {
		t.Fatal("a different ticket was cancelled")
	}
	if w.players[s] != p || !p.InWorld {
		t.Fatal("a failed transfer detached the player")
	}
	if len(tickets.activated) != 0 {
		t.Fatal("a failed final write activated the ticket")
	}
}

func TestRemoteTransferReportsPendingTicket(t *testing.T) {
	w, p, s, tickets, base := remoteTransferWorld(t, nil)
	tickets.reserveErr = store.ErrChannelTransferPending
	w.requestChannelTransfer(p, "2")
	awaitTicket(t, tickets.reserved, "reserved")
	if w.channelRefusalFor(p, nil) != transferPending {
		t.Fatal("a second transfer is allowed while the first ticket is stored")
	}
	cmd := <-w.commands
	w.onChannelTicketReserved(cmd.s, cmd.channelTicket)
	if len(base.entered) != 0 || w.players[s] != p || len(w.remoteTransfers) != 0 {
		t.Fatal("a refused ticket started the final write or stayed pending")
	}
	select {
	case <-tickets.cancelled:
		t.Fatal("a refused ticket was cancelled")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestRemoteTransferKeepsPlayerWhenActivationFailsAfterCommit(t *testing.T) {
	w, p, s, tickets, base := remoteTransferWorld(t, nil)
	tickets.activateErr = errors.New("injected activation failure")
	queue := newCriticalTestQueue(t, w.store, 1, 2)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	w.requestChannelTransfer(p, "2")
	cmd := <-w.commands
	w.onChannelTicketReserved(cmd.s, cmd.channelTicket)
	awaitCriticalWrite(t, base.entered)
	result := awaitCriticalResult(t, queue)
	if result.err != nil || !errors.Is(result.channelTicketErr, tickets.activateErr) {
		t.Fatalf("save=%v activation=%v", result.err, result.channelTicketErr)
	}
	w.applyCriticalCompletion(result)
	awaitTicket(t, tickets.cancelled, "cancelled")
	checkRemoteTransferSourceRetained(t, w, p, s)
}

func TestRemoteTransferKeepsPlayerWhenActorReceivesLateCommit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, p, s, tickets, _ := remoteTransferWorld(t, nil)
		queue := newCriticalTestQueue(t, w.store, 1, 2)
		w.criticalWrites = newCriticalPersistenceOwner(queue)
		// Account for the time already spent in the actor's command backlog.
		w.requestChannelTransfer(p, "2", chatCommandInput{receivedAt: time.Now().Add(-channelTransferDeadline + time.Second)})
		cmd := <-w.commands
		w.onChannelTicketReserved(cmd.s, cmd.channelTicket)
		synctest.Wait()
		result, ok := queue.poll()
		if !ok || result.err != nil || result.channelTicketErr != nil {
			t.Fatalf("ready=%t save=%v activation=%v", ok, result.err, result.channelTicketErr)
		}
		activated := awaitTicket(t, tickets.activated, "activated")
		time.Sleep(time.Second)
		w.applyCriticalCompletion(result)
		cancelled := awaitTicket(t, tickets.cancelled, "cancelled")
		if string(cancelled) != string(activated) {
			t.Fatal("a different ticket was cancelled")
		}
		checkRemoteTransferSourceRetained(t, w, p, s)
	})
}

func checkRemoteTransferSourceRetained(t *testing.T, w *World, p *Player, s *gameNet.Session) {
	t.Helper()
	if w.players[s] != p || !p.InWorld || s.IsClosed() ||
		len(w.remoteTransfers) != 0 || w.criticalPlayerReserved(p) {
		t.Fatal("source did not retain the live player after the transfer failed")
	}
	for _, packet := range channelIsolationPackets(t, p) {
		if wire.ParseHeader(packet).Type == 0x52A {
			t.Fatal("source sent a migration packet")
		}
	}
}

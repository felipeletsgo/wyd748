package game

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"wydgo/internal/model"
	gameNet "wydgo/internal/net"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

const (
	channelTicketTTL = 30 * time.Second
	// TMScene::ChannelTransferPending accepts the packet and disconnect within
	// 15 seconds of the request. Leave one second for delivery and socket close.
	channelTransferDeadline   = 14 * time.Second
	channelTransferCloseDelay = 300 * time.Millisecond
)

type channelTicket struct {
	account string
	channel byte
	slot    int
	expires time.Time
	session *gameNet.Session
}

func (c *ChannelCluster) expireTickets(now time.Time) {
	for token, ticket := range c.tickets {
		if !now.Before(ticket.expires) {
			c.removeTicket(token, ticket)
		}
	}
}

func (c *ChannelCluster) removeTicket(token string, ticket *channelTicket) {
	delete(c.tickets, token)
	if c.transfers[ticket.account] == ticket {
		delete(c.transfers, ticket.account)
	}
}

// newChannelTicketToken makes the token that the client returns to the
// target channel in the login packet.
func newChannelTicketToken(channel byte) (string, error) {
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", err
	}
	token := fmt.Sprintf("*%d.%s", channel, base64.RawURLEncoding.EncodeToString(secret[:]))
	if len(token) >= 52 {
		return "", errors.New("channel ticket exceeds wire field")
	}
	return token, nil
}

// channelTicketHash is the stored form of a durable ticket token.
func channelTicketHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func (c *ChannelCluster) issueTicket(account string, channel byte, slot int, now time.Time) (string, error) {
	c.expireTickets(now)
	if c.world(channel) == nil || slot < 0 || slot >= maxCharactersPerAccount || len(c.tickets) >= 1000 {
		return "", errors.New("channel transfer unavailable")
	}
	token, err := newChannelTicketToken(channel)
	if err != nil {
		return "", err
	}
	if c.tickets == nil {
		c.tickets = make(map[string]*channelTicket)
		c.transfers = make(map[string]*channelTicket)
	}
	key := accountSessionKey(account)
	if c.transfers[key] != nil {
		return "", errors.New("account transfer already pending")
	}
	ticket := &channelTicket{account: key, channel: channel, slot: slot, expires: now.Add(channelTicketTTL)}
	c.tickets[token], c.transfers[key] = ticket, ticket
	return token, nil
}

// Consume on the actor before asynchronous account loading. A claimed ticket
// cannot authenticate another socket, channel, account, or a later replay.
func (w *World) consumeTicket(token, account string, s *gameNet.Session) (*channelTicket, bool) {
	if w.cluster == nil {
		return nil, false
	}
	c := w.cluster
	c.expireTickets(w.now())
	ticket := c.tickets[token]
	if ticket == nil || ticket.session != nil || ticket.channel != w.channel ||
		ticket.account != accountSessionKey(account) || c.transfers[ticket.account] != ticket {
		return nil, false
	}
	ticket.session = s
	return ticket, true
}

func (w *World) transferAdmissionAllowed(name string, s *gameNet.Session) bool {
	if w.cluster == nil {
		return true
	}
	w.cluster.expireTickets(w.now())
	ticket := w.cluster.transfers[accountSessionKey(name)]
	return ticket == nil || ticket.channel == w.channel && ticket.session == s
}

// WithRemoteChannels names the channels that other game processes serve
// (W9). A transfer to one of them uses a durable ticket in PostgreSQL.
func WithRemoteChannels(channels ...byte) WorldOption {
	return func(w *World) {
		w.remoteChannels = make(map[byte]bool, len(channels))
		for _, channel := range channels {
			w.remoteChannels[channel] = true
		}
	}
}

// durableTickets reports whether this World admits and issues durable
// channel tickets: it runs without a cluster and has lease support.
func (w *World) durableTickets() bool {
	return w.cluster == nil && w.leases != nil && w.leases.tickets != nil
}

func (w *World) channelTransferBlocked(p *Player) bool {
	return p == nil || p.Session == nil || p.Account == nil || p.Char == nil || !p.InWorld ||
		p.Session.IsClosed() || p.PersistencePoisoned || w.shuttingDown || w.shutdownLoginsBlocked(w.now()) ||
		playerCurHP(p.Char) == 0 || w.criticalTradeReserved(p) || w.gameplaySpaceForPlayer(p) != "" ||
		p.Trade != nil || p.GhostShop != nil || w.channelWarParticipant(p) || w.remoteTransfers[p.Session] != nil
}

func (w *World) requestChannelTransfer(p *Player, argument string, command ...chatCommandInput) {
	var input chatCommandInput
	if len(command) != 0 {
		input = command[0]
	}
	parsed, err := strconv.ParseUint(strings.TrimSpace(argument), 10, 8)
	channel := byte(parsed)
	var target *World
	if w.cluster != nil {
		target = w.cluster.world(channel)
	}
	remote := target == nil && w.remoteChannels[channel] && w.durableTickets()
	if err != nil || channel == w.channel || target == nil && !remote {
		w.sendChannelTransferRefusal(p, "transfer_destination", input.channelTransferID)
		return
	}
	if w.channelTransferBlocked(p) || target != nil && (target.shuttingDown || target.shutdownLoginsBlocked(target.now())) {
		w.sendChannelTransferRefusal(p, "transfer_busy", input.channelTransferID)
		return
	}
	start := time.Now()
	if !input.receivedAt.IsZero() {
		start = input.receivedAt
	}
	deadline := start.Add(channelTransferDeadline)
	if !time.Now().Before(deadline) {
		w.sendChannelTransferRefusal(p, "transfer_failed", input.channelTransferID)
		return
	}
	if remote {
		w.requestRemoteChannelTransfer(p, channel, deadline, input.channelTransferID)
		return
	}
	w.commitChannelTransfer(p, target, nil, deadline, input.channelTransferID)
}

// The account stays reserved until the final save and remote activation settle.
// Only the actor can publish the ticket and end the source session.
func (w *World) commitChannelTransfer(p *Player, target *World, remote *remoteTransfer, deadline time.Time, requestID uint32) {
	s := p.Session
	cancel := func() {
		if remote != nil {
			w.discardChannelTransfer(s, remote)
		}
	}
	failed := func(p *Player) {
		cancel()
		w.sendChannelTransferRefusal(p, "transfer_failed", requestID)
	}
	publish := func(result criticalPersistenceResult) error {
		if s.IsClosed() || w.shuttingDown ||
			remote != nil && w.remoteTransfers[s] != remote {
			cancel()
			return nil
		}
		if !time.Now().Before(deadline) || w.shutdownLoginsBlocked(w.now()) ||
			target != nil && (target.shuttingDown || target.shutdownLoginsBlocked(target.now())) {
			failed(p)
			return nil
		}
		var token string
		if remote == nil {
			var err error
			token, err = w.cluster.issueTicket(p.Account.Name, target.channel, p.CharSlot, w.now())
			if err != nil {
				failed(p)
				return nil
			}
		} else {
			if result.channelTicketErr != nil {
				log.Printf("[#%d] channel transfer activation failed: %v", s.ID, result.channelTicketErr)
				failed(p)
				return nil
			}
			token = remote.token
		}
		if !s.TrySend(wire.ChannelMigration(p.ID, p.Account.Name, token)) {
			if remote == nil {
				w.cluster.removeTicket(token, w.cluster.tickets[token])
			} else {
				cancel()
			}
			return nil
		}
		if remote != nil {
			delete(w.remoteTransfers, s)
			remote.cancel()
		}
		w.finishDisconnectAfterInstances(s, p)
		w.releaseAuthenticatedClientSlot(s)
		time.AfterFunc(channelTransferCloseDelay, s.Close)
		return nil
	}
	if w.criticalWrites != nil {
		write := criticalWrite{accounts: []*model.Account{accountPersistenceSnapshot(p.Account)},
			character: &criticalCharacterState{uid: p.Char.UID, state: buildCharState(p, w.now())}}
		if remote != nil {
			write.channelTicket = remote.activation
		}
		_, err := w.submitCriticalWriteWithRejection(write, []*Player{p}, false,
			func(criticalPersistenceResult) error { return nil }, publish,
			w.rejectDetachedProposal("channel transfer", "", failed, p))
		if err != nil {
			failed(p)
		}
		return
	}
	if err := w.saveAccountAndCharStateResult(p); err != nil {
		failed(p)
		return
	}
	var result criticalPersistenceResult
	if remote != nil {
		result.channelTicketErr = remote.activation.activate()
	}
	_ = publish(result)
}

// remoteTransfer tracks one session until cancellation or publication.
type remoteTransfer struct {
	player     *Player
	token      string
	requestID  uint32
	activation *channelTicketActivation
	cancel     context.CancelFunc
}

// Only detached transfer data crosses into the persistence worker.
type channelTicketActivation struct {
	ctx     context.Context
	backend channelTicketStore
	ticket  store.ChannelTicketReservation
}

func (a *channelTicketActivation) activate() error {
	if err := a.ctx.Err(); err != nil {
		return err
	}
	return a.backend.ActivateChannelTicket(a.ctx, a.ticket, channelTicketTTL)
}

type channelTicketReserved struct {
	transfer *remoteTransfer
	err      error
}

// Reserve the ticket off the actor before submitting the final write.
func (w *World) requestRemoteChannelTransfer(p *Player, channel byte, deadline time.Time, requestID uint32) {
	token, err := newChannelTicketToken(channel)
	if err != nil || p.CharSlot < 0 || p.CharSlot >= maxCharactersPerAccount {
		w.sendChannelTransferRefusal(p, "transfer_failed", requestID)
		return
	}
	leases, s := w.leases, p.Session
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	ticket := store.ChannelTicketReservation{Hash: channelTicketHash(token), Account: p.Account.Name, Channel: channel,
		Slot: p.CharSlot, SourceProcess: leases.process, SourceSession: s.ID}
	transfer := &remoteTransfer{player: p, token: token, requestID: requestID, cancel: cancel,
		activation: &channelTicketActivation{ctx: ctx, backend: leases.tickets, ticket: ticket}}
	if w.remoteTransfers == nil {
		w.remoteTransfers = make(map[*gameNet.Session]*remoteTransfer)
	}
	w.remoteTransfers[s] = transfer
	go func() {
		err := leases.tickets.ReserveChannelTicket(ctx, ticket, channelTicketTTL)
		select {
		case w.commands <- command{s: s, queuedAt: time.Now(), channelTicket: &channelTicketReserved{transfer: transfer, err: err}}:
		case <-s.Done():
			cancel()
			leases.cancelTicket(ticket.Hash)
		}
	}()
}

func (w *World) cancelRemoteChannelTransfer(s *gameNet.Session) {
	if transfer := w.remoteTransfers[s]; transfer != nil {
		w.discardChannelTransfer(s, transfer)
	}
}

func (w *World) discardChannelTransfer(s *gameNet.Session, transfer *remoteTransfer) {
	if w.remoteTransfers[s] == transfer {
		delete(w.remoteTransfers, s)
	}
	transfer.cancel()
	w.leases.cancelTicket(transfer.activation.ticket.Hash)
}

func (w *World) onChannelTicketReserved(s *gameNet.Session, reserved *channelTicketReserved) {
	transfer := reserved.transfer
	hash := transfer.activation.ticket.Hash
	if w.remoteTransfers[s] != transfer {
		w.discardChannelTransfer(s, transfer)
		return
	}
	delete(w.remoteTransfers, s)
	p := transfer.player
	if reserved.err != nil {
		transfer.cancel()
		log.Printf("[#%d] channel transfer reservation failed: %v", s.ID, reserved.err)
		if errors.Is(reserved.err, store.ErrChannelTransferPending) {
			w.sendChannelTransferRefusal(p, "transfer_busy", transfer.requestID)
		} else {
			// The reservation may have committed before its reply failed.
			w.leases.cancelTicket(hash)
			w.sendChannelTransferRefusal(p, "transfer_failed", transfer.requestID)
		}
		return
	}
	if w.players[s] != p || w.channelTransferBlocked(p) {
		transfer.cancel()
		w.leases.cancelTicket(hash)
		if w.players[s] == p && !s.IsClosed() {
			w.sendChannelTransferRefusal(p, "transfer_busy", transfer.requestID)
		}
		return
	}
	w.remoteTransfers[s] = transfer
	if transfer.activation.ctx.Err() != nil {
		w.cancelRemoteChannelTransfer(s)
		w.sendChannelTransferRefusal(p, "transfer_failed", transfer.requestID)
		return
	}
	deadline, _ := transfer.activation.ctx.Deadline()
	w.commitChannelTransfer(p, nil, transfer, deadline, transfer.requestID)
}

func (w *World) channelWarParticipant(p *Player) bool {
	_, city := w.cityFighters[p]
	return city || towerWarArena.contains(p.X, p.Y)
}

// channelMessages maps channel-transfer results to catalog keys.
var channelMessages = map[string]string{
	"transfer_destination": "_WG_Channel_Transfer_Destination",
	"transfer_busy":        "_WG_Channel_Transfer_Busy",
	"transfer_failed":      "_WG_Channel_Transfer_Failed",
	"leave_guild_first":    "_WG_Leave_Guild_Before_Citizenship",
}

func (w *World) sendChannelTransferRefusal(p *Player, key string, requestID uint32) {
	if p == nil || p.Session == nil {
		return
	}
	p.Session.Send(wire.ChannelTransferRefusal(w.msg(channelMessages[key]), requestID))
}

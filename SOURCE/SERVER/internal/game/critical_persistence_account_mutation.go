package game

import (
	"log"
	"maps"
	"reflect"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

type criticalAccountMutationHooks struct {
	// Include detached recipient accounts in the owner's transaction.
	recipients []partyExperienceProposal
	check      func() error
	reject     func()
	// Some slot actions restore only the attempted cells after a rejection.
	rejectResult func(criticalPersistenceResult) error
	// A pending invite has one owner and requires no peer account write.
	cancelPendingInvite bool
	// Lifecycle cleanup must run even when the transport closed while saving.
	afterAck          func()
	releaseQuarantine func(status string)
}

// A producer prepares its account on the actor and installs only its changed
// fields after acknowledgement. Reciprocal trades retain both account snapshots
// and offers; admission and certified rejection never cancel a live trade.
func (w *World) queueCriticalAccountMutation(p *Player, proposed *model.Account, operation, failure string,
	apply, publish func(), cancelTrade ...bool) error {
	return w.queueCriticalAccountWrite(p, proposed, criticalWrite{}, operation, failure, apply, publish,
		len(cancelTrade) != 0 && cancelTrade[0], criticalAccountMutationHooks{})
}

func (w *World) queueCriticalAccountWrite(p *Player, proposed *model.Account, write criticalWrite,
	operation, failure string, apply, publish func(), cancelTrade bool, hooks criticalAccountMutationHooks) error {
	if p == nil || p.Account == nil || p.Char == nil || proposed == nil || proposed == p.Account || apply == nil ||
		!bindCriticalPlayer(p).current(w) || accountSessionKey(proposed.Name) != accountSessionKey(p.Account.Name) {
		return errCriticalPersistenceIdentity
	}
	if w.criticalTradeReserved(p) {
		return errCriticalPersistenceBusy
	}
	participants, accounts := []*Player{p}, []*model.Account{proposed}
	before, trade := accountStateSnapshot(p.Account), p.Trade
	coinsBefore := maps.Clone(p.SpecialCoins)
	var peer *Player
	var peerBefore *model.Account
	var peerCoins map[string]uint32
	var peerTrade *TradeState
	var offer, peerOffer TradeState
	pendingInvite := trade != nil && trade.invitation.session != nil && hooks.cancelPendingInvite
	if trade != nil {
		offer = *trade
	}
	if trade != nil && !pendingInvite {
		peer = w.playerByID(trade.OpponentID)
		if peer == nil || peer == p || peer.Account == nil || !bindCriticalPlayer(peer).current(w) ||
			peer.Trade == nil || peer.Trade.OpponentID != p.ID {
			return errCriticalPersistenceIdentity
		}
		peerBefore, peerTrade = accountStateSnapshot(peer.Account), peer.Trade
		peerCoins = maps.Clone(peer.SpecialCoins)
		peerOffer = *peerTrade
		participants, accounts = append(participants, peer), append(accounts, peerBefore)
	}
	recipientStart := len(participants)
	for _, proposal := range hooks.recipients {
		member, account := proposal.player, proposal.account
		if member == nil || member == p || member.Account == nil || account == nil || account == member.Account ||
			accountSessionKey(account.Name) != accountSessionKey(member.Account.Name) || !bindCriticalPlayer(member).current(w) {
			return errCriticalPersistenceIdentity
		}
		if w.criticalTradeReserved(member) {
			return errCriticalPersistenceBusy
		}
		if member == peer {
			// The trade already retains this account. Write its reward exactly once.
			accounts[1] = account
			continue
		}
		participants, accounts = append(participants, member), append(accounts, account)
	}
	var retained []criticalPreimage
	if len(participants) > recipientStart {
		retained = criticalPreimages(participants[recipientStart:]...)
	}
	check := func() error {
		for _, r := range retained {
			if !reflect.DeepEqual(accountStateSnapshot(r.player.Account), r.account) || !maps.Equal(r.player.SpecialCoins, r.coins) {
				return errCriticalPersistenceIdentity
			}
		}
		if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) || !maps.Equal(p.SpecialCoins, coinsBefore) ||
			p.Trade != trade || trade != nil && *trade != offer ||
			peer != nil && (peer.Trade != peerTrade || *peerTrade != peerOffer ||
				!reflect.DeepEqual(accountStateSnapshot(peer.Account), peerBefore) || !maps.Equal(peer.SpecialCoins, peerCoins)) {
			return errCriticalPersistenceIdentity
		}
		if hooks.check != nil {
			return hooks.check()
		}
		return nil
	}
	// The captures share this actor turn. Compare them after the worker settles.
	if hooks.check != nil {
		if err := hooks.check(); err != nil {
			return err
		}
	}
	write.accounts = accounts
	id, err := w.submitCriticalWriteWithRejection(write, participants, false,
		func(criticalPersistenceResult) error {
			if err := check(); err != nil {
				return err
			}
			apply()
			return nil
		}, func(criticalPersistenceResult) error {
			if cancelTrade && pendingInvite {
				w.closeTradeContext(p, operation)
			} else if cancelTrade && trade != nil {
				p.Trade, peer.Trade = nil, nil
				for _, participant := range []*Player{p, peer} {
					if !participant.Session.IsClosed() {
						participant.Session.Send(wire.CloseTrade(participant.ID))
					}
				}
			}
			if hooks.afterAck != nil {
				hooks.afterAck()
			}
			if !p.Session.IsClosed() && publish != nil {
				publish()
			}
			return nil
		}, func(result criticalPersistenceResult) error {
			if err := check(); err != nil {
				return err
			}
			if hooks.rejectResult != nil {
				return hooks.rejectResult(result)
			}
			if hooks.reject != nil {
				hooks.reject()
			}
			if !p.Session.IsClosed() {
				p.Session.Send(wire.MessagePanel(w.trFor(p, failure)))
				w.resendInventory(p)
			}
			log.Printf("[#%d] %s persistence rejected: %v", p.Session.ID, operation, result.err)
			return nil
		})
	if err == nil && hooks.releaseQuarantine != nil && w.criticalWrites != nil {
		if continuation := w.criticalWrites.continuations[id]; continuation != nil {
			continuation.releaseQuarantine = hooks.releaseQuarantine
		}
	}
	return err
}

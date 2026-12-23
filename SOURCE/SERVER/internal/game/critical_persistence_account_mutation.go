package game

import (
	"log"
	"maps"
	"reflect"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// Invitations only retain the sender. An accepted exchange also retains the
// other offer and its account until the worker reports the outcome.
type retainedTradeState struct {
	trade, other      *TradeState
	offer, otherOffer TradeState
	peer              *Player
	account           *model.Account
}

func (w *World) retainTradeState(p *Player) (retainedTradeState, bool) {
	r := retainedTradeState{trade: p.Trade}
	if r.trade == nil {
		return r, true
	}
	r.offer = *r.trade
	if r.trade.invitation.session != nil {
		return r, true
	}
	peer := w.activeTradeOpponent(p)
	if peer == nil || peer == p || !peer.InWorld || peer.Account == nil || peer.Session == nil || peer.Session.IsClosed() ||
		!bindCriticalPlayer(peer).current(w) || accountSessionKey(peer.Account.Name) == accountSessionKey(p.Account.Name) {
		return r, false
	}
	r.peer, r.other, r.otherOffer = peer, peer.Trade, *peer.Trade
	r.account = accountStateSnapshot(peer.Account)
	return r, true
}

func (r *retainedTradeState) unchanged(p *Player) bool {
	if p.Trade != r.trade || (r.trade != nil && *r.trade != r.offer) {
		return false
	}
	return r.peer == nil || (r.peer.Trade == r.other && *r.other == r.otherOffer &&
		reflect.DeepEqual(accountStateSnapshot(r.peer.Account), r.account))
}

type criticalAccountMutationHooks struct {
	// Include detached recipient accounts in the owner's transaction.
	recipients []partyExperienceProposal
	check      func() error
	reject     func()
	// Some slot actions restore only the attempted cells after a rejection.
	rejectResult func(criticalPersistenceResult) error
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
	_, err := w.queueCriticalAccountWriteID(p, proposed, write, operation, failure, apply, publish, cancelTrade, hooks)
	return err
}

func (w *World) queueCriticalAccountWriteID(p *Player, proposed *model.Account, write criticalWrite,
	operation, failure string, apply, publish func(), cancelTrade bool, hooks criticalAccountMutationHooks) (uint64, error) {
	if p == nil || p.Account == nil || p.Char == nil || proposed == nil || proposed == p.Account || apply == nil ||
		!bindCriticalPlayer(p).current(w) || accountSessionKey(proposed.Name) != accountSessionKey(p.Account.Name) {
		return 0, errCriticalPersistenceIdentity
	}
	if conflict := w.criticalTradeConflict(p); conflict != noConflict {
		return 0, conflict.busy()
	}
	participants, accounts := []*Player{p}, []*model.Account{proposed}
	before := accountStateSnapshot(p.Account)
	coinsBefore := maps.Clone(p.SpecialCoins)
	retainedTrade, validTrade := w.retainTradeState(p)
	if !validTrade {
		return 0, errCriticalPersistenceIdentity
	}
	peer := retainedTrade.peer
	var peerCoins map[string]uint32
	if peer != nil {
		peerCoins = maps.Clone(peer.SpecialCoins)
		participants, accounts = append(participants, peer), append(accounts, retainedTrade.account)
	}
	recipientStart := len(participants)
	for _, proposal := range hooks.recipients {
		member, account := proposal.player, proposal.account
		if member == nil || member == p || member.Account == nil || account == nil || account == member.Account ||
			accountSessionKey(account.Name) != accountSessionKey(member.Account.Name) || !bindCriticalPlayer(member).current(w) {
			return 0, errCriticalPersistenceIdentity
		}
		if conflict := w.criticalTradeConflict(member); conflict != noConflict {
			return 0, conflict.busy()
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
			!retainedTrade.unchanged(p) || peer != nil && !maps.Equal(peer.SpecialCoins, peerCoins) {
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
			return 0, err
		}
	}
	write.accounts = accounts
	if write.economy == nil {
		write.economy = economyOf(operation)
	}
	id, err := w.submitCriticalWriteWithRejection(write, participants, false,
		func(criticalPersistenceResult) error {
			if err := check(); err != nil {
				return err
			}
			apply()
			return nil
		}, func(criticalPersistenceResult) error {
			if cancelTrade && retainedTrade.trade != nil {
				w.closeTradeContext(p, operation)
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
	return id, err
}

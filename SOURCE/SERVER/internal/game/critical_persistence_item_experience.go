package game

import (
	"errors"
	"log"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// Experience rewards are planned once on World. Workers receive only the
// account proposal; neither progression nor item consumption is visible early.
func (w *World) queueItemExperience(p *Player, slot byte, rule model.VolatileRule, code int) error {
	if p == nil || !p.InWorld || p.Session == nil || p.Session.IsClosed() || p.PersistencePoisoned ||
		p.Account == nil || p.Char == nil || p.Char.Score == nil || p.CharSlot < 0 || p.CharSlot >= len(p.Account.Chars) ||
		w.players[p.Session] != p || &p.Account.Chars[p.CharSlot] != p.Char || int(slot) >= model.PlayerCarrySlots ||
		p.Char.Inv[slot].Index == 0 || !criticalItemExperience(rule.Action) {
		return errCriticalPersistenceIdentity
	}
	if w.criticalWrites == nil && rule.Action != "quest_reward" || w.criticalWrites != nil && !bindCriticalPlayer(p).current(w) {
		return errCriticalPersistenceIdentity
	}
	if conflict := w.criticalTradeConflict(p); conflict != noConflict {
		return conflict.busy()
	}
	proposed := accountStateSnapshot(p.Account)
	ch := &proposed.Chars[p.CharSlot]
	reward, gold := rule.Exp, uint32(0)
	var partyShare uint32
	if rule.Action == "grant_next_level" {
		var allowed bool
		reward, allowed = nextLevelItemExperience(ch)
		if !allowed {
			return &nativeConsumableRejection{}
		}
	}
	if rule.Action == "quest_reward" {
		if !questRewardAllowed(ch, rule) {
			return &nativeConsumableRejection{message: "This reward cannot be used at this level or evolution."}
		}
		base := scaledQuestExperience(rule.Exp, w.gameplay)
		if index := ch.Inv[slot].Index; index >= 4117 && index <= 4121 && rule.Consume {
			partyShare = base / 10
		}
		reward = expWithDoubleBuffAt(ch, base, w.now())
		gold = rule.Gold
		if reward == 0 {
			return &nativeConsumableRejection{message: "Experience gain is disabled."}
		}
	}
	oldHP, oldMP := playerCurHP(ch), playerCurMP(ch)
	levels, applied := grantExp(ch, reward)
	if applied == 0 {
		return &nativeConsumableRejection{}
	}
	cytheraChanged := levels > 0 && updateCelestialCythera(ch)
	beforeGold := ch.Gold
	if gold > 0 {
		if gold >= maxCharacterGold || ch.Gold > maxCharacterGold-gold {
			ch.Gold = maxCharacterGold
		} else {
			ch.Gold += gold
		}
	}
	goldApplied := ch.Gold - beforeGold
	index := ch.Inv[slot].Index
	if rule.Consume {
		consumeOne(&ch.Inv[slot])
	}
	recalculate := func(character *model.Char) {
		w.recalcPlayer(character)
		if oldHP > 0 {
			setPlayerCurHP(character, minU32(oldHP, playerMaxHP(character)))
		}
		if oldMP > 0 {
			setPlayerCurMP(character, minU32(oldMP, playerMaxMP(character)))
		}
	}
	recalculate(ch)
	recipients, err := w.planQuestPartyExperience(p, partyShare)
	if err != nil {
		return err
	}
	apply := func() {
		p.Char.Inv[slot], p.Char.Equip[1] = ch.Inv[slot], ch.Equip[1]
		p.Char.Exp, p.Char.Gold, p.Char.Score.Level = ch.Exp, ch.Gold, ch.Score.Level
		p.Char.CP = ch.CP
		p.Char.CelestialCytheraTier = ch.CelestialCytheraTier
		syncProgression(p.Char)
		recalculate(p.Char)
		for _, grant := range recipients {
			grant.install(w)
		}
	}
	publishRecipients := func() {
		if len(recipients) > 0 {
			// Publish the final roster once, even if several players leveled.
			w.syncParty(p.Party)
			for _, grant := range recipients {
				grant.publish(w)
			}
		}
	}
	publish := func() {
		if levels > 0 {
			w.syncPlayerVitalsToObservers(p)
		} else {
			w.syncPlayerVitals(p)
		}
		if len(recipients) == 0 {
			w.updatePartyMember(p)
		}
		if levels > 0 {
			p.Session.Send(playerScorePacket(p))
			w.syncPlayerChaos(p)
		}
		if cytheraChanged {
			p.Session.Send(wire.SendItem(p.ID, placeEquip, 1, p.Char.Equip[1]))
			w.refreshAppearance(p)
		}
		p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
		resyncUsedItem(p.Session, p, slot)
		if rule.Action == "quest_reward" {
			p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Reward_Received_D_EXP_D_Gold", applied, goldApplied)))
		}
		log.Printf("[#%d] %s item=%d volatile=%d experience=+%d gold=+%d levels=+%d",
			p.Session.ID, rule.Action, index, code, applied, goldApplied, levels)
	}
	const failure = "Save failed. The reward was not consumed."
	if w.criticalWrites != nil {
		return w.queueCriticalAccountWrite(p, proposed, criticalWrite{economy: economy(model.EconomyReasonConsumable, rule.Action)}, rule.Action, failure, apply, publish, true,
			criticalAccountMutationHooks{recipients: recipients, afterAck: publishRecipients})
	}
	// Synchronous worlds must also commit every share with the consumed item.
	if len(recipients) == 0 {
		err = w.saveAccount(proposed)
	} else {
		accounts := []*model.Account{proposed}
		for _, grant := range recipients {
			accounts = append(accounts, grant.account)
		}
		err = w.saveAccountsAtomic(accounts...)
	}
	if err != nil {
		log.Printf("[#%d] %s item=%d save failed: %v", p.Session.ID, rule.Action, index, err)
		return &nativeConsumableRejection{message: failure}
	}
	apply()
	publishRecipients()
	publish()
	return nil
}

func criticalItemExperience(action string) bool {
	return action == "grant_exp" || action == "quest_reward" || action == "grant_next_level"
}

func (w *World) admitItemExperience(p *Player, slot byte, rule model.VolatileRule, code int) {
	if err := w.queueItemExperience(p, slot, rule, code); err != nil {
		resyncUsedItem(p.Session, p, slot)
		var rejection *nativeConsumableRejection
		if errors.As(err, &rejection) {
			if rejection.message != "" {
				p.Session.Send(wire.MessagePanel(w.trFor(p, rejection.message)))
			}
			return
		}
		p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Reward_Use_Unavailable_Please_Try_Again")))
		log.Printf("[#%d] %s admission rejected: %v", p.Session.ID, rule.Action, err)
	}
}

package game

import (
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

// cloneCharacterState retains progression, nested scores and sidecar fields.
// Restoring only an item would leave a level-up applied after a failed save.
func cloneCharacterState(ch *model.Char) model.Char {
	clone := *ch
	clone.QuestsDone = append([]int32(nil), ch.QuestsDone...)
	if ch.Score != nil {
		extended := *ch.Score
		clone.Score = &extended
	}
	if ch.RuntimeScore != nil {
		runtime := *ch.RuntimeScore
		clone.RuntimeScore = &runtime
	}
	if ch.AlternateCelestial != nil {
		alternate := *ch.AlternateCelestial
		if ch.AlternateCelestial.Score != nil {
			extended := *ch.AlternateCelestial.Score
			alternate.Score = &extended
		}
		clone.AlternateCelestial = &alternate
	}
	return clone
}

// expRewardOutcome distinguishes a capped reward from a persistence failure.
// Both outcomes leave the character and item unchanged in the legacy path.
type expRewardOutcome struct {
	Levels int
	Exp    uint32
	Gold   uint32
	OK     bool
	Err    error
}

// MODERNIZACAO_COMPATIVEL: Fairy Dust grants one level in every evolution,
// using its own EXP table without bypassing progression locks or level caps.
func nextLevelItemExperience(ch *model.Char) (uint32, bool) {
	if !canReceiveMortalExperience(ch) || ch.Score.Level >= progressionMaxLevel(ch) {
		return 0, false
	}
	next := progressionTable(ch)[ch.Score.Level+1]
	if ch.Exp >= next || next > progressionExperienceCap(ch) {
		return 0, false
	}
	return next - ch.Exp, true
}

// grantItemExpReward is the synchronous nil-owner reward transaction. Callers
// validate requirements and calculate raw or rate/buff-adjusted experience.
// The coordinated path prepares the same changes in queueItemExperience.
func (w *World) grantItemExpReward(s *net.Session, p *Player, item *model.Item,
	slot byte, exp, gold uint32, consume bool) expRewardOutcome {
	snapshot := cloneCharacterState(p.Char)
	// Preserve buffed resources across grantExp's unmodified score calculation.
	oldHP, oldMP := playerCurHP(p.Char), playerCurMP(p.Char)

	levels, applied := grantExp(p.Char, exp)
	if applied == 0 {
		// The cap granted nothing; restore runtime fields and resync the item.
		*p.Char = snapshot
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		return expRewardOutcome{}
	}
	cytheraChanged := levels > 0 && updateCelestialCythera(p.Char)

	var goldApplied uint32
	if gold > 0 {
		before := p.Char.Gold
		if gold >= maxCharacterGold || p.Char.Gold > maxCharacterGold-gold {
			p.Char.Gold = maxCharacterGold
		} else {
			p.Char.Gold += gold
		}
		goldApplied = p.Char.Gold - before
	}
	if consume {
		consumeOne(item)
	}

	// Reapply equipment and affects, then restore resources before persistence.
	w.recalcPlayer(p.Char)
	if oldHP > 0 {
		setPlayerCurHP(p.Char, minU32(oldHP, playerMaxHP(p.Char)))
	}
	if oldMP > 0 {
		setPlayerCurMP(p.Char, minU32(oldMP, playerMaxMP(p.Char)))
	}

	if err := w.saveAccount(p.Account); err != nil {
		*p.Char = snapshot
		s.Send(wire.SendItem(p.ID, placeInv, slot, p.Char.Inv[slot]))
		return expRewardOutcome{Err: err}
	}

	w.syncPlayerVitals(p)
	w.updatePartyMember(p)
	if levels > 0 {
		s.Send(playerScorePacket(p))
		w.syncPlayerChaos(p)
	}
	if cytheraChanged {
		s.Send(wire.SendItem(p.ID, placeEquip, 1, p.Char.Equip[1]))
		w.refreshAppearance(p)
	}
	s.Send(wire.UpdateEtc(p.ID, *p.Char))
	s.Send(wire.SendItem(p.ID, placeInv, slot, p.Char.Inv[slot]))
	return expRewardOutcome{Levels: levels, Exp: applied, Gold: goldApplied, OK: true}
}

func questRewardAllowed(ch *model.Char, rule model.VolatileRule) bool {
	if ch == nil || ch.Score == nil {
		return false
	}
	if rule.MortalOnly && !matchesEvolution(ch, "mortal") {
		return false
	}
	level := ch.Score.Level
	return level >= rule.MinLevel && level < rule.MaxLevelExclusive
}

// Resolve the same authoritative source for inline and queued quest rewards.
func (w *World) useQuestReward(s *net.Session, p *Player, item *model.Item, slot byte,
	rule model.VolatileRule, code int) {
	if p == nil || p.Session != s || p.Char == nil || int(slot) >= model.PlayerCarrySlots ||
		item != &p.Char.Inv[slot] || w.criticalTradeReserved(p) {
		return
	}
	w.admitItemExperience(p, slot, rule, code)
}

// Displayed level 350 is the last eligible level. The next milestone
// is internal level 350 (displayed 351).
const questPartyLevelLimit = 350

type partyExperienceProposal struct {
	player  *Player
	account *model.Account
	applied uint32
	levels  int
}

// A quest item gives each other Mortal a separate share. Combat sectors,
// equipment and individual experience buffs do not affect this reward.
func (w *World) planQuestPartyExperience(owner *Player, share uint32) ([]partyExperienceProposal, error) {
	party := owner.Party
	if share == 0 || party == nil || party.indexOf(owner) < 0 {
		return nil, nil
	}
	limit := mortalNextLevel[questPartyLevelLimit]
	var grants []partyExperienceProposal
	seen := map[*model.Account]bool{owner.Account: true}
	for _, member := range party.Members {
		if member == nil || member.Party != party || !member.InWorld || member.Session == nil ||
			member.Session.IsClosed() || member.Account == nil || seen[member.Account] ||
			w.players[member.Session] != member || w.playersByID[member.ID] != member ||
			!w.playersShareGameplaySpace(owner, member) {
			continue
		}
		ch := member.Char
		if !matchesEvolution(ch, "mortal") || ch.Score == nil || ch.Score.Level >= questPartyLevelLimit || ch.Exp >= limit {
			continue
		}
		if member.CharSlot < 0 || member.CharSlot >= len(member.Account.Chars) ||
			&member.Account.Chars[member.CharSlot] != ch || member.PersistencePoisoned {
			return nil, errCriticalPersistenceIdentity
		}
		if conflict := w.criticalTradeConflict(member); conflict != noConflict {
			return nil, conflict.busy()
		}
		seen[member.Account] = true
		proposed := accountStateSnapshot(member.Account)
		target := &proposed.Chars[member.CharSlot]
		levels, applied := grantExp(target, min(share, limit-ch.Exp))
		if applied > 0 {
			w.recalcQuestRecipient(target, ch)
			grants = append(grants, partyExperienceProposal{member, proposed, applied, levels})
		}
	}
	return grants, nil
}

func (w *World) recalcQuestRecipient(target, before *model.Char) {
	hp, mp := playerCurHP(before), playerCurMP(before)
	w.recalcPlayer(target)
	setPlayerCurHP(target, hp)
	setPlayerCurMP(target, mp)
}

func (grant partyExperienceProposal) install(w *World) {
	p := grant.player
	next := &grant.account.Chars[p.CharSlot]
	p.Char.Exp, p.Char.CP, p.Char.Score.Level = next.Exp, next.CP, next.Score.Level
	syncProgression(p.Char)
	w.recalcQuestRecipient(p.Char, next)
}

func (grant partyExperienceProposal) publish(w *World) {
	p := grant.player
	if p.Session.IsClosed() {
		return
	}
	if grant.levels > 0 {
		p.Session.Send(playerScorePacket(p))
		w.syncPlayerVitalsToObservers(p)
		w.syncPlayerChaos(p)
	}
	p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
	p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Quest_Party_EXP", grant.applied)))
}

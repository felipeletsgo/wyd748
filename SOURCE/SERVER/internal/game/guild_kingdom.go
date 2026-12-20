package game

import "wydgo/internal/model"

// Guild kingdom is canonical; cape color is its character projection. Keep the
// cape family, identity and effects, rather than issuing a replacement item.
func alignGuildCape(ch *model.Char, kingdom byte) bool {
	if ch == nil || characterKingdom(ch) == kingdom {
		return false
	}
	tier, ok := model.KingdomCapeTierOf(ch.Equip[model.CapeSlot].Index)
	if !ok {
		if neutral, convertible := model.NeutralCape(ch.Equip[model.CapeSlot].Index); convertible {
			tier, ok = model.KingdomCapeTierOf(neutral)
		}
	}
	index, valid := model.KingdomCapeAtTier(tier, kingdom)
	if !ok || !valid {
		return false // Empty slots and unrelated items are not free cape grants.
	}
	ch.Equip[model.CapeSlot].Index = index
	return true
}

func (w *World) guildKingdomChangeAllowed(ch *model.Char, kingdom byte) bool {
	guild, member := w.guildOf(ch)
	return guild == nil || member.Rank == model.GuildRankLeader ||
		(characterKingdom(ch) == kingdom && guild.Kingdom == kingdom)
}

// Include inactive characters on connected accounts, even when their selected
// character belongs to another guild. Offline/selection accounts reconcile at
// entry from the durable registry, without loading or overwriting offline data.
func (w *World) guildKingdomAccounts(actor *Player, proposedActor *model.Account,
	guildID uint16, kingdom byte) ([]*Player, map[*Player]*model.Account, error) {
	seeds := []*Player{actor}
	changes := map[*Player]*model.Account{actor: proposedActor}
	for _, p := range w.globalPlayers() {
		if p == actor || p.Account == nil {
			continue
		}
		for i := range p.Account.Chars {
			if guild, _ := w.guildOf(&p.Account.Chars[i]); guild != nil && guild.ID == guildID {
				if w.criticalWrites != nil && len(seeds) == criticalPersistenceMaxAccounts {
					return nil, nil, errGuildAccountLimit
				}
				seeds = append(seeds, p)
				changes[p] = accountStateSnapshot(p.Account)
				break
			}
		}
	}
	for _, account := range changes {
		for i := range account.Chars {
			ch := &account.Chars[i]
			if guild, _ := w.guildOf(ch); guild != nil && guild.ID == guildID && alignGuildCape(ch, kingdom) && ch.Score != nil {
				w.recalcPlayer(ch)
			}
		}
	}
	return seeds, changes, nil
}

// Install all durable slots. Publish payment for the initiator and visible cape changes only.
func installKingdomAccounts(changes map[*Player]*model.Account, initiator *Player) []*Player {
	var recipients []*Player
	for p, account := range changes {
		if p == initiator || p.InWorld && p.Char != nil && p.CharSlot >= 0 && p.CharSlot < len(account.Chars) &&
			p.Char.Equip[model.CapeSlot] != account.Chars[p.CharSlot].Equip[model.CapeSlot] {
			recipients = append(recipients, p)
		}
		for i := range account.Chars {
			installed := cloneCharacterState(&account.Chars[i])
			if score := p.Account.Chars[i].Score; score != nil && installed.Score != nil {
				*score = *installed.Score
				installed.Score = score
			}
			p.Account.Chars[i] = installed
		}
	}
	return recipients
}

func (w *World) publishGuildKingdomAccounts(recipients []*Player) {
	for _, p := range recipients {
		owner := w.playerWorld(p)
		if owner == nil {
			continue
		}
		if owner == w {
			w.syncKingdomChange(p)
		} else {
			w.cluster.inWorld(owner, func() { owner.syncKingdomChange(p) })
		}
	}
}

// A member who enters after admission would miss the transaction's account set.
// Wait for the guild row to settle before publishing that character's cape.
func (w *World) guildKingdomEntryPending(ch *model.Char) bool {
	for _, channel := range w.channelWorlds() {
		if len(channel.pendingGuildKingdomChanges) == 0 {
			continue
		}
		if guild, _ := w.guildOf(ch); guild != nil {
			if _, pending := channel.pendingGuildKingdomChanges[guild.ID]; pending {
				return true
			}
		}
	}
	return false
}

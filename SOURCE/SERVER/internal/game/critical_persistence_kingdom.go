package game

import (
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func (w *World) queueKingdomCape(p *Player, kingdom byte, change kingdomCapeChange, cost uint32,
	useEmblem bool, publish func()) error {
	if p == nil || p.Char == nil || p.Char.Score == nil || p.Account == nil || !bindCriticalPlayer(p).current(w) {
		return errCriticalPersistenceIdentity
	}
	if conflict := w.criticalGuildKingdomConflict(p); conflict != noConflict {
		return conflict.busy()
	}
	if !w.guildKingdomChangeAllowed(p.Char, kingdom) {
		return errCriticalPersistenceIdentity
	}
	proposed := accountStateSnapshot(p.Account)
	ch := &proposed.Chars[p.CharSlot]
	if useEmblem {
		ch.Equip[13] = model.Item{}
	} else if !consumeSapphires(ch, cost) {
		return errCriticalPersistenceIdentity
	}
	cape, err := change.materialize(ch.Equip[model.CapeSlot])
	if err != nil {
		return err
	}
	ch.Equip[model.CapeSlot] = cape
	w.ensureCapeEmblem(ch)
	w.recalcPlayer(ch)
	guild, member := w.guildOf(p.Char)
	leader := guild != nil && member.Rank == model.GuildRankLeader
	if leader && guild.Kingdom != kingdom {
		id := guild.ID
		seeds, changes, err := w.guildKingdomAccounts(p, proposed, id, kingdom)
		if err != nil {
			return err
		}
		registry := w.criticalGuildSnapshot()
		registry.FindByID(id).Kingdom = kingdom
		clearPending := func() { delete(w.pendingGuildKingdomChanges, id) }
		var recipients []*Player
		err = w.queueGuildAccountChange(p, seeds, registry, changes,
			"Save failed. The kingdom was not changed.", func() {
				recipients = installKingdomAccounts(changes, p)
			}, func() {
				clearPending()
				w.publishGuildKingdomAccounts(recipients)
				if publish != nil {
					publish()
				}
			}, criticalGuildChangeHooks{reject: clearPending, economy: economyOf("kingdom cape")})
		if err == nil {
			if w.pendingGuildKingdomChanges == nil {
				w.pendingGuildKingdomChanges = make(map[uint16]struct{})
			}
			w.pendingGuildKingdomChanges[id] = struct{}{}
		}
		return err
	}
	registry := w.guilds
	write := criticalWrite{}
	var plan *criticalGuildPlan
	// Kingdom admission reads guild membership even for non-leaders. Validate
	// only the membership dependency without rewriting unrelated guild rows.
	if registry != nil {
		retained, proposedGuilds := w.criticalGuildSnapshot(), w.criticalGuildSnapshot()
		plan = newCriticalGuildPlan(registry, retained, proposedGuilds, w.criticalGuildRowsSupported())
		if guild != nil {
			plan.readGuild(guild.ID)
		} else {
			plan.requireNoGuild(p.Char.Name)
		}
		write.guilds = proposedGuilds
		write.guildKeys = plan.keys()
	}
	hooks := criticalAccountMutationHooks{
		check: func() error {
			if plan != nil {
				if !plan.unchanged(w) {
					return errCriticalPersistenceIdentity
				}
			} else if w.guilds != registry {
				return errCriticalPersistenceIdentity
			}
			return nil
		},
		reject: func() {
			if !p.Session.IsClosed() {
				p.Session.Send(wire.SendItem(p.ID, placeEquip, 13, p.Char.Equip[13]))
				p.Session.Send(wire.SendItem(p.ID, placeEquip, model.CapeSlot, p.Char.Equip[model.CapeSlot]))
			}
		},
	}
	return w.queueCriticalAccountWrite(p, proposed, write, "kingdom cape", "Save failed. The kingdom was not changed.", func() {
		installed, score := cloneCharacterState(ch), p.Char.Score
		*score = *installed.Score
		installed.Score = score
		*p.Char = installed
		if plan != nil {
			plan.install(w)
		}
	}, func() {
		w.syncKingdomChange(p)
		if publish != nil {
			publish()
		}
	}, !leader, hooks)
}

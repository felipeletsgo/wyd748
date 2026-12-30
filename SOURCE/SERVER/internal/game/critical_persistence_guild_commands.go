package game

import (
	"fmt"
	"log"
	"reflect"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func (w *World) criticalGuildSnapshot() *model.GuildRegistry {
	return w.guilds.Clone()
}

// Create a private registry/account proposal. Guild commands still on the
// legacy path are fenced before mutation while this aggregate is retained.
func (w *World) queueGuildCreate(p *Player, name string) error {
	if w.criticalWrites == nil || w.guilds == nil || p == nil || p.Account == nil || p.Char == nil ||
		!p.InWorld || p.Session == nil || p.Session.IsClosed() || !p.holdsCharSlot() || !bindCriticalPlayer(p).current(w) {
		return errCriticalPersistenceIdentity
	}
	if conflict := w.criticalGuildKingdomConflict(p); conflict != noConflict {
		return conflict.busy()
	}
	q := w.criticalWrites.queue
	if w.shuttingDown || q.stopping {
		return errCriticalPersistenceStopping
	}
	if len(q.pending)-q.quarantined >= q.capacity {
		return errCriticalPersistenceFull
	}
	if err := model.ValidateGuildName(name); err != nil {
		return err
	}
	if guild, _ := w.guildOf(p.Char); guild != nil || w.guilds.FindByName(name) != nil {
		return fmt.Errorf("guild creation conflicts with existing membership or name")
	}
	id, err := w.guilds.NextGuildID()
	if err != nil {
		return err
	}
	registry := w.guilds
	retained, proposedGuilds := w.criticalGuildSnapshot(), w.criticalGuildSnapshot()
	before, proposed := accountStateSnapshot(p.Account), accountStateSnapshot(p.Account)
	participants, accounts := []*Player{p}, []*model.Account{proposed}
	retainedTrade, validTrade := w.retainTradeState(p)
	if !validTrade {
		return errCriticalPersistenceIdentity
	}
	if retainedTrade.peer != nil {
		participants = append(participants, retainedTrade.peer)
		accounts = append(accounts, retainedTrade.account)
	}
	proposedGuilds.Guilds = append(proposedGuilds.Guilds, newGuild(id, name, p, w.now().UTC()))
	proposed.Chars[p.CharSlot].GuildID, proposed.Chars[p.CharSlot].GuildRank = id, model.GuildRankLeader
	// Pruning is pure registry work; never run it against the retained live state.
	(&World{guilds: proposedGuilds}).pruneGuildWarReferences()
	proposedGuilds = proposedGuilds.Clone()
	plan := newCriticalGuildPlan(registry, retained, proposedGuilds)
	plan.requireNoGuild(p.Char.Name)
	checkRetained := func() error {
		if !plan.unchanged(w) ||
			!reflect.DeepEqual(accountStateSnapshot(p.Account), before) || !retainedTrade.unchanged(p) {
			return errCriticalPersistenceIdentity
		}
		return nil
	}
	_, err = w.submitCriticalWriteWithRejection(criticalWrite{guilds: proposedGuilds, guildKeys: plan.keys(), accounts: accounts, economy: economy(model.EconomyReasonGuild, "guild creation")}, participants, false,
		func(criticalPersistenceResult) error {
			if err := checkRetained(); err != nil {
				return err
			}
			plan.install(w)
			p.Char.GuildID, p.Char.GuildRank = id, model.GuildRankLeader
			return nil
		}, func(criticalPersistenceResult) error {
			if !p.Session.IsClosed() {
				p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Guild_Q_Created", name)))
			}
			// Visibility publication follows commit even if the initiating transport
			// closed; Session.Send suppresses packets to closed recipients.
			w.publishGuildIdentity(p)
			log.Printf("[#%d] GUILD created id=%d %q by %q", p.Session.ID, id, name, p.Char.Name)
			return nil
		}, func(result criticalPersistenceResult) error {
			if err := checkRetained(); err != nil {
				return err
			}
			if !p.Session.IsClosed() {
				p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Save_Failed_Guild_Was_Not_Created")))
			}
			log.Printf("[#%d] ERROR /create persistence %q: %v", p.Session.ID, name, result.err)
			return nil
		})
	return err
}

// queueGuildJoin receives a recruitment that the target accepted. The actor owns admission and settlement; the worker only sees
// detached registry/accounts. Reciprocal trades extend the retained account set.
func (w *World) queueGuildJoin(actor, target *Player, guild *model.Guild, cost, inviteType uint32) error {
	if w.criticalWrites == nil || w.guilds == nil || guild == nil || w.guilds.FindByID(guild.ID) != guild ||
		actor == nil || target == nil || actor == target {
		return errCriticalPersistenceIdentity
	}
	if conflict := w.criticalGuildMutationConflict(actor, target); conflict != noConflict {
		return conflict.busy()
	}
	q := w.criticalWrites.queue
	if w.shuttingDown || q.stopping {
		return errCriticalPersistenceStopping
	}
	if len(q.pending)-q.quarantined >= q.capacity {
		return errCriticalPersistenceFull
	}
	participants := []*Player{actor, target}
	type retainedParticipant struct {
		player  *Player
		account *model.Account
		trade   *TradeState
		offer   TradeState
	}
	retainedPlayers := make([]retainedParticipant, 0, 4)
	accounts := make([]*model.Account, 0, 4)
	seenAccounts := make(map[string]bool)
	for i := 0; i < len(participants); i++ {
		p := participants[i]
		if p == nil || p.Account == nil || p.Char == nil || !p.InWorld || p.Session == nil || p.Session.IsClosed() ||
			!bindCriticalPlayer(p).current(w) || seenAccounts[accountSessionKey(p.Account.Name)] ||
			len(participants) > criticalPersistenceMaxAccounts {
			return errCriticalPersistenceIdentity
		}
		seenAccounts[accountSessionKey(p.Account.Name)] = true
		before := retainedParticipant{player: p, account: accountStateSnapshot(p.Account), trade: p.Trade}
		if p.Trade != nil {
			before.offer = *p.Trade
		}
		if p.Trade != nil && p.Trade.invitation.session == nil {
			peer := w.activeTradeOpponent(p)
			if peer == nil || peer == p || peer.Trade == nil || peer.Trade.OpponentID != p.ID {
				return errCriticalPersistenceIdentity
			}
			found := false
			for _, participant := range participants {
				found = found || participant == peer
			}
			if !found {
				participants = append(participants, peer)
			}
		}
		retainedPlayers = append(retainedPlayers, before)
		accounts = append(accounts, accountStateSnapshot(p.Account))
	}
	if actor.Char.Gold < cost || target.Char.GuildID != 0 {
		return errCriticalPersistenceIdentity
	}
	registry, retained := w.guilds, w.criticalGuildSnapshot()
	proposedGuilds := w.criticalGuildSnapshot()
	id, name := guild.ID, guild.Name
	proposedGuild := proposedGuilds.FindByID(id)
	rank, ok := guildInviteRank(proposedGuild, inviteType)
	if !ok {
		return errCriticalPersistenceIdentity
	}
	proposedGuild.Members = append(proposedGuild.Members, model.GuildMember{
		Character: target.Char.Name, Account: target.Account.Name,
		Rank: rank, JoinedAt: w.now().UTC(),
	})
	accounts[0].Chars[actor.CharSlot].Gold = goldAfterCost(accounts[0].Chars[actor.CharSlot].Gold, cost)
	accounts[1].Chars[target.CharSlot].GuildID = id
	accounts[1].Chars[target.CharSlot].GuildRank = rank
	(&World{guilds: proposedGuilds}).pruneGuildWarReferences()
	plan := newCriticalGuildPlan(registry, retained, proposedGuilds)
	invitation := target.guildInvitation
	cooldown := actor.NextGuildInvite
	checkRetained := func() error {
		if !plan.unchanged(w) || actor.NextGuildInvite != cooldown || target.guildInvitation != invitation {
			return errCriticalPersistenceIdentity
		}
		for _, before := range retainedPlayers {
			p := before.player
			if !reflect.DeepEqual(accountStateSnapshot(p.Account), before.account) || p.Trade != before.trade ||
				(p.Trade != nil && *p.Trade != before.offer) {
				return errCriticalPersistenceIdentity
			}
		}
		return nil
	}
	_, err := w.submitCriticalWriteWithRejection(criticalWrite{guilds: proposedGuilds, guildKeys: plan.keys(), accounts: accounts, economy: economy(model.EconomyReasonGuild, "guild recruitment")},
		participants, false,
		func(criticalPersistenceResult) error {
			if err := checkRetained(); err != nil {
				return err
			}
			plan.install(w)
			actor.Char.Gold = goldAfterCost(actor.Char.Gold, cost)
			target.Char.GuildID, target.Char.GuildRank = id, rank
			return nil
		}, func(criticalPersistenceResult) error {
			w.publishGuildRecruitment(actor, target, id, name)
			log.Printf("[#%d] GUILD join guild=%d character=%q type=%d cost=%d",
				actor.Session.ID, id, target.Char.Name, inviteType, cost)
			return nil
		}, func(result criticalPersistenceResult) error {
			if err := checkRetained(); err != nil {
				return err
			}
			actor.Session.Send(wire.MessagePanel(w.msgFor(actor, "_WG_Save_Failed_Recruitment_Was_Not_Applied")))
			target.Session.Send(wire.MessagePanel(w.msgFor(target, "_WG_Save_Failed_Did_Not_Join_Guild")))
			log.Printf("[#%d] ERROR guild join persistence: %v", actor.Session.ID, result.err)
			return nil
		})
	return err
}

package game

import (
	"fmt"
	"log"
	"reflect"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func (w *World) criticalGuildSnapshot() *model.GuildRegistry {
	return w.guilds.Clone()
}

// The actor prepares a private payout and guild debit. The worker sees neither
// live state nor sessions; every response follows durable commit and actor ack.
func (w *World) queueCityTreasury(p *Player, city int) error {
	if w.guildFameWars() {
		return fmt.Errorf("gold treasury collection is disabled for guild-fame wars")
	}
	if w.criticalWrites == nil || w.guilds == nil || p == nil || p.Account == nil || p.Char == nil ||
		!p.InWorld || p.Session == nil || p.Session.IsClosed() || p.CharSlot < 0 ||
		p.CharSlot >= len(p.Account.Chars) || p.Char != &p.Account.Chars[p.CharSlot] ||
		city < 0 || city >= len(cityWarZones) || !bindCriticalPlayer(p).current(w) {
		return errCriticalPersistenceIdentity
	}
	if conflict := w.criticalGuildMutationConflict(p); conflict != noConflict {
		return conflict.busy()
	}
	q := w.criticalWrites.queue
	if w.shuttingDown || q.stopping {
		return errCriticalPersistenceStopping
	}
	if len(q.pending)-q.quarantined >= q.capacity {
		return errCriticalPersistenceFull
	}
	if _, ok := q.store.(criticalGameStateStore); !ok {
		return errCriticalPersistenceUnsupported
	}
	// Keep this internal entry point subject to the same domain checks as the
	// collector handler; no alternative caller may bypass Saturday or ownership.
	if w.cityWarLocal(w.now()).Weekday() == time.Saturday {
		return fmt.Errorf("treasury collection is closed during Saturday registration")
	}
	guild, err := w.requireGuildLeader(p.Char)
	if err != nil {
		return err
	}
	if w.criticalGuildIDReserved(guild.ID) {
		return guildConflict.busy()
	}
	territory := w.guilds.Wars.Cities.Territories[city]
	if territory.Owner != guild.ID || territory.Treasury == 0 || territory.Treasury > model.GuildWarTreasuryCap {
		return fmt.Errorf("city treasury has no collectible balance for this owner")
	}
	before, proposed := accountStateSnapshot(p.Account), accountStateSnapshot(p.Account)
	registry := w.guilds
	retained, proposedGuilds := w.criticalGuildSnapshot(), w.criticalGuildSnapshot()
	participants, accounts := []*Player{p}, []*model.Account{proposed}
	retainedTrade, validTrade := w.retainTradeState(p)
	if !validTrade {
		return errCriticalPersistenceIdentity
	}
	if retainedTrade.peer != nil {
		participants = append(participants, retainedTrade.peer)
		accounts = append(accounts, retainedTrade.account)
	}
	prepared := &proposed.Chars[p.CharSlot]
	amount, units := territory.Treasury, 0
	if amount < cityWarChequeValue {
		if uint64(prepared.Gold)+amount > uint64(maxCharacterGold) {
			return fmt.Errorf("not enough room for the treasury gold")
		}
		prepared.Gold = goldAfterCredit(prepared.Gold, uint32(amount))
	} else {
		limit := amount / cityWarChequeValue
		for slot := 0; slot < model.PlayerCarrySlots && uint64(units) < limit; slot++ {
			if prepared.Inv[slot].Index != 0 {
				continue
			}
			item, err := materializeItem(model.Item{Index: cityWarChequeItem})
			if err != nil {
				return fmt.Errorf("create treasury cheque: %w", err)
			}
			prepared.Inv[slot] = item
			units++
		}
		if units == 0 {
			return fmt.Errorf("inventory is full for treasury cheques")
		}
		amount = uint64(units) * cityWarChequeValue
	}
	remaining := territory.Treasury - amount
	proposedGuilds.Wars.Cities.Territories[city].Treasury = remaining
	proposedGuilds = proposedGuilds.Clone()
	plan := newCriticalGuildPlan(registry, retained, proposedGuilds, w.criticalGuildRowsSupported())
	plan.readGuild(guild.ID)
	checkRetained := func() error {
		if !plan.unchanged(w) ||
			!reflect.DeepEqual(accountStateSnapshot(p.Account), before) || !retainedTrade.unchanged(p) {
			return errCriticalPersistenceIdentity
		}
		return nil
	}
	_, err = w.submitCriticalWriteWithRejection(criticalWrite{guilds: proposedGuilds, guildKeys: plan.keys(), accounts: accounts, economy: economy(model.EconomyReasonTreasury, "city treasury")}, participants, false,
		func(criticalPersistenceResult) error {
			if err := checkRetained(); err != nil {
				return err
			}
			p.Char.Gold, p.Char.Inv = prepared.Gold, prepared.Inv
			plan.install(w)
			return nil
		}, func(criticalPersistenceResult) error {
			if !p.Session.IsClosed() {
				p.Session.Send(wire.UpdateCarry(p.ID, p.Char.Inv[:], p.Char.Gold))
				p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
				message := fmt.Sprintf("Collected %d gold from the city treasury.", amount)
				if units != 0 {
					message = fmt.Sprintf("Collected %d billion-gold cheque(s) from the city treasury.", units)
				}
				p.Session.Send(wire.MessagePanel(w.trFor(p, message)))
			}
			log.Printf("[#%d] collected city treasury %s: gold=%d cheques=%d remaining=%d", p.Session.ID,
				cityWarZones[city].name, amount, units, remaining)
			return nil
		}, func(result criticalPersistenceResult) error {
			if err := checkRetained(); err != nil {
				return err
			}
			if !p.Session.IsClosed() {
				p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_City_Treasury_Collection_Could_Not_Completed")))
			}
			log.Printf("[#%d] city treasury persistence rejected: %v", p.Session.ID, result.err)
			return nil
		})
	return err
}

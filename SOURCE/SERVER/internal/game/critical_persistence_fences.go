package game

import (
	"wydgo/internal/model"
	"wydgo/internal/store"
)

// These queries belong to the World actor, just like coordinator admission.
// They protect persistence/readmission boundaries, not all gameplay consumers.
// Production activation still requires combat, resource and lifecycle coverage.
func (w *World) criticalAccountReserved(name string) bool {
	return w.criticalWrites != nil && (w.criticalWrites.queue.accounts[accountSessionKey(name)] != 0 ||
		w.criticalWrites.queue.failedAccounts[accountSessionKey(name)] != 0)
}

func (w *World) criticalCharacterReserved(uid string) bool {
	return w.criticalWrites != nil && (w.criticalWrites.queue.characters[uid] != 0 ||
		w.criticalWrites.queue.failedCharacters[uid] != 0)
}

// Input variants ignore a background autosave (W7). It carries a detached
// snapshot, and any later write of the same participants parks behind it, so
// gameplay may continue. Persistence and admission boundaries use the
// variants above, which include every pending write.
func (q *criticalPersistence) holdsInput(id uint64) bool {
	if id == 0 {
		return false
	}
	pending := q.pending[id]
	return pending == nil || !pending.background || pending.quarantined
}

func (w *World) criticalAccountInputReserved(name string) bool {
	if w.criticalWrites == nil {
		return false
	}
	q, key := w.criticalWrites.queue, accountSessionKey(name)
	return q.failedAccounts[key] != 0 || q.holdsInput(q.accounts[key])
}

func (w *World) criticalCharacterInputReserved(uid string) bool {
	if w.criticalWrites == nil {
		return false
	}
	q := w.criticalWrites.queue
	return q.failedCharacters[uid] != 0 || q.holdsInput(q.characters[uid])
}

func (w *World) criticalPlayerInputReserved(p *Player) bool {
	return w.criticalPlayerInputConflict(p) != noConflict
}

func (w *World) criticalPlayerInputConflict(p *Player) criticalConflict {
	if p == nil || w.criticalWrites == nil {
		return noConflict
	}
	if p.Account != nil {
		if w.criticalAccountInputReserved(p.Account.Name) {
			return accountConflict
		}
		for i := range p.Account.Chars {
			if w.criticalCharacterInputReserved(p.Account.Chars[i].UID) {
				return characterConflict
			}
		}
		// The actor already checked this UID in the account's character list.
		if p.Char != nil && uint(p.CharSlot) < uint(len(p.Account.Chars)) &&
			p.Account.Chars[p.CharSlot].UID == p.Char.UID {
			return noConflict
		}
	}
	if p.Char != nil && w.criticalCharacterInputReserved(p.Char.UID) {
		return characterConflict
	}
	return noConflict
}

func (w *World) criticalGuildReserved() bool {
	if w.criticalWrites == nil {
		return false
	}
	q := w.criticalWrites.queue
	return q.guilds != 0 || q.failedGuilds != 0 || len(q.guildKeys) > 0 || len(q.failedGuildKeys) > 0
}

// criticalGuildWholeReserved reports a pending or failed whole-registry write.
func (w *World) criticalGuildWholeReserved() bool {
	return w.criticalWrites != nil && (w.criticalWrites.queue.guilds != 0 || w.criticalWrites.queue.failedGuilds != 0)
}

// criticalGuildIDReserved reports a write that owns this guild (W8), through
// its key or the whole registry. ID 0 is the registry participant.
func (w *World) criticalGuildIDReserved(id uint16) bool {
	if w.criticalGuildWholeReserved() {
		return true
	}
	if w.criticalWrites == nil {
		return false
	}
	q, name := w.criticalWrites.queue, guildRowKey(store.GuildParticipant{GuildID: id})
	return q.guildKeys[name] != 0 || q.failedGuildKeys[name] != 0
}

func (w *World) criticalGuildRowsSupported() bool {
	if w == nil || w.criticalWrites == nil || w.criticalWrites.queue == nil {
		return false
	}
	_, ok := w.criticalWrites.queue.store.(criticalGameStateRowsStore)
	return ok
}

func (w *World) criticalGuildMemberReserved(character string) bool {
	if w.criticalGuildWholeReserved() {
		return true
	}
	if w.criticalWrites == nil || character == "" {
		return false
	}
	q, name := w.criticalWrites.queue, guildMemberKey(character)
	return q.guildKeys[name] != 0 || q.failedGuildKeys[name] != 0
}

func (w *World) criticalGuildNameReserved(name string) bool {
	if w.criticalGuildWholeReserved() {
		return true
	}
	if w.criticalWrites == nil || model.NormalizeGuildName(name) == "" {
		return false
	}
	q, key := w.criticalWrites.queue, guildNameKey(name)
	return q.guildKeys[key] != 0 || q.failedGuildKeys[key] != 0
}

// Tower captures and Kefra deaths retain the mob as well as the registry.
// These public-world entities cannot move, expire, retarget or be replaced
// while the shared registry transaction remains unacknowledged.
func (w *World) criticalGuildMobReserved(m *Mob) bool {
	return m != nil && (m.GuildWarTower || m.noatumActor != 0 || isKefraBoss(m)) && w.criticalGuildReserved()
}

// criticalGuildKingdomReserved checks whole-registry, own-guild, and trade
// reservations without letting unrelated header or peer-guild writes block
// independent kingdom or creation operations.
func (w *World) criticalGuildKingdomReserved(p *Player) bool {
	return w.criticalGuildKingdomConflict(p) != noConflict
}

func (w *World) criticalGuildKingdomConflict(p *Player) criticalConflict {
	if w.criticalGuildWholeReserved() {
		return guildConflict
	}
	if p != nil && p.Char != nil {
		if p.Char.GuildID != 0 && w.criticalGuildIDReserved(p.Char.GuildID) {
			return guildConflict
		}
		if guild, _ := w.guildOf(p.Char); guild != nil && w.criticalGuildIDReserved(guild.ID) {
			return guildConflict
		}
	}
	owner := w
	if w.cluster != nil {
		if channel := w.playerWorld(p); channel != nil {
			owner = channel
		}
	}
	return owner.criticalTradeConflict(p)
}

// Check before any guild, invitation or account mutation. A save-time check is
// too late: even a rolled-back mutation can invalidate another retained plan.
func (w *World) criticalGuildMutationReserved(players ...*Player) bool {
	return w.criticalGuildMutationConflict(players...) != noConflict
}

func (w *World) criticalGuildMutationConflict(players ...*Player) criticalConflict {
	// A pending write of the registry header or of a player's own guild holds
	// the command (W8); writes of unrelated guilds do not. The queue still
	// refuses any proposal whose participants are reserved.
	if w.criticalGuildIDReserved(0) {
		return guildConflict
	}
	for _, p := range players {
		if p != nil && p.Char != nil && p.Char.GuildID != 0 && w.criticalGuildIDReserved(p.Char.GuildID) {
			return guildConflict
		}
		owner := w
		if w.cluster != nil {
			if channel := w.playerWorld(p); channel != nil {
				owner = channel
			}
		}
		if conflict := owner.criticalTradeConflict(p); conflict != noConflict {
			return conflict
		}
	}
	return noConflict
}

func (w *World) criticalAccountStateReserved(account *model.Account) bool {
	return w.criticalAccountStateConflict(account) != noConflict
}

func (w *World) criticalAccountStateConflict(account *model.Account) criticalConflict {
	if account != nil && !w.shuttingDown {
		session := w.accountSessions[accountSessionKey(account.Name)]
		if retained := w.criticalDisconnects[session]; retained != nil && retained.player.Account != nil &&
			accountSessionKey(retained.player.Account.Name) == accountSessionKey(account.Name) {
			return accountConflict
		}
	}
	return w.criticalAccountWriteConflict(account)
}

func (w *World) criticalAccountWriteReserved(account *model.Account) bool {
	return w.criticalAccountWriteConflict(account) != noConflict
}

func (w *World) criticalAccountWriteConflict(account *model.Account) criticalConflict {
	if account == nil || w.criticalWrites == nil {
		return noConflict
	}
	if w.criticalAccountReserved(account.Name) {
		return accountConflict
	}
	for i := range account.Chars {
		if w.criticalCharacterReserved(account.Chars[i].UID) {
			return characterConflict
		}
	}
	return noConflict
}

// criticalPlayerReserved gates gameplay input and interaction with p.
func (w *World) criticalPlayerReserved(p *Player) bool {
	if w.criticalPlayerConflict(p) != noConflict {
		return true
	}
	// A published wave alone does not grant play. Keep input, combat and
	// party rewards fenced even between rejected or capacity-limited writes.
	// The writer checks actual conflicts so it can still finalize the debit.
	if w.criticalWrites == nil || p == nil || p.Char == nil || p.Char.ColosseumPendingCredit == "" {
		return false
	}
	return w.colosseum.isPublishedCredit(p.Char.ColosseumPendingCredit, colosseumCharacterKey(p, p.Char))
}

func (w *World) criticalPlayerConflict(p *Player) criticalConflict {
	if p != nil && !w.shuttingDown {
		if retained := w.criticalDisconnects[p.Session]; retained != nil && retained.player == p {
			return accountConflict
		}
	}
	return w.criticalPlayerInputConflict(p)
}

// Pending disconnect intent also fences gameplay when the bounded queue is
// full. Admission/resumption must query actual writes, not its own intent fence.
func (w *World) criticalPlayerWriteReserved(p *Player) bool {
	return p != nil && (w.criticalAccountWriteReserved(p.Account) ||
		(p.Char != nil && w.criticalCharacterReserved(p.Char.UID)))
}

// criticalKillParticipantsReserved must be checked before damage, not after a
// lethal hit has already been published. Keep reward eligibility unchanged:
// dropping a reserved party member would silently change EXP and party bonuses.
func (w *World) criticalKillParticipantsReserved(killer *Player, targets ...*Mob) bool {
	if killer == nil {
		return w.criticalGuildReserved() || w.criticalInstanceReserved()
	}
	// Whole-registry guild writes and whole-aggregate instance writes fence
	// shared kills; keyed W8 writes fence only their owning runtime or guild mob.
	if w.criticalGuildWholeReserved() || w.criticalInstanceWholeReserved() || w.criticalPlayerReserved(killer) {
		return true
	}
	for _, target := range targets {
		if target != nil && target.InstanceID != "" {
			if inst := w.instanceForMob(target); inst != nil && inst.RuneTrack != nil &&
				!w.now().Before(inst.RuneTrack.Start.Add(runeTrackDuration)) {
				return true
			}
		}
	}
	if w.criticalWrites == nil {
		return false
	}
	_, instanceRows := w.criticalWrites.queue.store.(criticalInstanceRowsStore)
	if space := w.gameplaySpaceForPlayer(killer); space != "" {
		if w.criticalInstanceRuntimeReserved(space) {
			return true
		}
		if !instanceRows {
			if inst := w.itemInstances[space]; scheduledNightmare(inst) && inst.NightmareBossSpawned &&
				!inst.NightmareBossKilled && w.criticalInstanceReserved() {
				return true
			}
		}
	}
	for _, target := range targets {
		if w.criticalGuildMobReserved(target) {
			return true
		}
		if isKefraBoss(target) {
			if guild, _ := w.guildOf(killer.Char); guild != nil && w.criticalGuildIDReserved(guild.ID) {
				return true
			}
		}
		if space := mobGameplaySpace(target); space != "" && w.criticalInstanceRuntimeReserved(space) {
			return true
		}
	}
	partyReserved := func(target *Mob) bool {
		for _, share := range w.partyKillRewardShares(killer, target, 1, 0) {
			if w.criticalPlayerReserved(share.player) {
				return true
			}
			if space := w.gameplaySpaceForPlayer(share.player); space != "" && w.criticalInstanceRuntimeReserved(space) {
				return true
			}
		}
		return false
	}
	if len(targets) == 0 {
		return partyReserved(nil)
	}
	for _, target := range targets {
		if partyReserved(target) {
			return true
		}
	}
	return false
}

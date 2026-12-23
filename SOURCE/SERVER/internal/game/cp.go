package game

import (
	"log"
	"slices"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// tickChaosRecovery retains the 450-second negative-CP recovery contract and
// save-before-confirm ordering. Process at most one due save per tick instead
// of synchronously saving every account that entered in the same interval.
// Oldest deadline first (then ID) prevents starvation under continuous entry.
func (w *World) tickChaosRecovery(now time.Time) {
	var due *Player
	for _, p := range w.players {
		if p == nil || !p.InWorld || p.Char == nil || p.Account == nil || p.PersistencePoisoned || w.criticalPlayerReserved(p) {
			continue
		}
		if p.NextCPRecovery.IsZero() {
			p.NextCPRecovery = now.Add(chaosRecoveryInterval)
			continue
		}
		if now.Before(p.NextCPRecovery) || p.backgroundPersistenceDeferred(now) {
			continue
		}
		if p.Char.CP >= 0 {
			p.NextCPRecovery = now.Add(chaosRecoveryInterval)
			continue
		}
		if due == nil || p.NextCPRecovery.Before(due.NextCPRecovery) ||
			(p.NextCPRecovery.Equal(due.NextCPRecovery) && p.ID < due.ID) {
			due = p
		}
	}
	if due == nil {
		return
	}
	p := due
	if w.criticalWrites != nil {
		if err := w.submitChaosRecovery(p, now); err != nil {
			p.persistenceRetryAt = now.Add(backgroundPersistenceRetryDelay)
			log.Printf("CP recovery admission rejected: %v", err)
		}
		return
	}
	p.NextCPRecovery = now.Add(chaosRecoveryInterval)
	oldCP := p.Char.CP
	p.Char.CP = model.ClampCP(int(p.Char.CP) + 1)
	if err := w.saveAccount(p.Account); err != nil {
		p.Char.CP = oldCP
		var sessionID int64
		if p.Session != nil {
			sessionID = p.Session.ID
		}
		log.Printf("[#%d] CP recovery was not persisted: %v", sessionID, err)
		return
	}
	w.publishChaosRecovery(p)
}

// Propose only detached state: a held worker must not expose recovered CP or
// consume its deadline. The actor applies the result before releasing fences.
func (w *World) submitChaosRecovery(p *Player, now time.Time) error {
	if p.CharSlot < 0 || p.CharSlot >= len(p.Account.Chars) || p.Char != &p.Account.Chars[p.CharSlot] {
		return errCriticalPersistenceIdentity
	}
	proposal := accountStateSnapshot(p.Account)
	newCP := model.ClampCP(int(p.Char.CP) + 1)
	proposal.Chars[p.CharSlot].CP = newCP
	_, err := w.submitCriticalWriteWithRejection(criticalWrite{accounts: []*model.Account{proposal}, economy: economy(model.EconomyReasonSession, "CP recovery")}, []*Player{p}, false,
		func(criticalPersistenceResult) error {
			p.Char.CP = newCP
			p.NextCPRecovery = now.Add(chaosRecoveryInterval)
			w.publishChaosRecovery(p)
			return nil
		}, nil, w.rejectBackgroundProposal(p))
	return err
}

func (w *World) publishChaosRecovery(p *Player) {
	if p.Session != nil && !p.Session.IsClosed() {
		p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
		w.syncPlayerChaos(p)
		p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Chaos_Point_Increased_D", p.Char.CP)))
	}
}

// nativeCPKillDelta uses MobKilled.cpp's raw CP+75 byte (75 is neutral).
// Killing a neutral character costs 3 CP; deeply negative PKs can cost zero.
func nativeCPKillDelta(victimCP int16) int {
	raw := int(model.ClampCP(int(victimCP))) + 75
	delta := 3 * raw / -25
	if delta < -3 {
		return -3
	}
	if delta > 0 {
		return 0
	}
	return delta
}

type pvpKillMutation struct {
	images   []criticalPreimage
	accounts []*model.Account
	publish  func()
	reject   func()
}

// preparePvPKillMutation stages the lethal part of a combat action. The
// candidates still have positive HP. Earlier hits and attack costs stand.
// An ordinary kill makes the death and its penalties one account write.
func (w *World) preparePvPKillMutation(killer *Player, killerID uint16, publishHit func(bool),
	victims ...*Player) *pvpKillMutation {
	if len(victims) == 0 {
		publishHit(true)
		return nil
	}
	type death struct {
		player    *Player
		mountSlot int
		war       bool
		penalty   bool
	}
	deaths := make([]death, 0, len(victims))
	participants := make([]*Player, 1, len(victims)+1)
	participants[0] = killer
	ordinary := false
	for _, victim := range victims {
		if victim == nil || victim == killer || victim.Char == nil {
			continue
		}
		if slices.Contains(participants, victim) {
			continue
		}
		_, challenge := w.challengePvP(killer, victim)
		_, war := w.guildWarPvP(killer, victim)
		penalty := !challenge && !war
		ordinary = ordinary || penalty
		deaths = append(deaths, death{player: victim, war: !challenge && war, penalty: penalty})
		participants = append(participants, victim)
	}
	for _, player := range participants {
		if w.criticalPlayerReserved(player) || (ordinary && player.Account == nil) {
			publishHit(false)
			return nil
		}
	}
	var images []criticalPreimage
	var accounts []*model.Account
	if ordinary {
		images = criticalPreimages(participants...)
		accounts = make([]*model.Account, 0, len(images))
		for _, image := range images {
			accounts = append(accounts, image.player.Account)
		}
	}
	for i := range deaths {
		death := &deaths[i]
		victim := death.player
		death.mountSlot = w.stageMountRiderDeath(victim)
		if death.penalty {
			killer.Char.CP = model.ClampCP(int(killer.Char.CP) + nativeCPKillDelta(victim.Char.CP))
			if victim.Char.CP < 0 {
				victim.Char.CP = model.ClampCP(int(victim.Char.CP) + 1)
			}
			addHeldExperienceDeathDebt(victim.Char)
			w.recalcPlayer(victim.Char)
		}
		setPlayerCurHP(victim.Char, 0)
	}
	publish := func() {
		for _, death := range deaths {
			victim := death.player
			w.cancelTrade(victim, "character died")
			victim.DeadAt = w.now()
			w.receiveDeathLetter(victim, killer.Char.Name, "player")
			if death.mountSlot >= 0 && victim.Session != nil {
				slot := byte(death.mountSlot)
				victim.Session.Send(wire.SendItem(victim.ID, placeEquip, slot, victim.Char.Equip[slot]))
			}
			if death.war {
				if _, fighting := w.cityFighters[victim]; fighting && victim.Session != nil {
					victim.Session.Send(wire.WarInfo())
				}
				delete(w.cityFighters, victim)
			}
		}
		publishHit(true)
		for _, death := range deaths {
			victim := death.player
			w.publishPlayerDeath(victim, killerID)
			if death.penalty && victim.Session != nil && !victim.Session.IsClosed() {
				victim.Session.Send(wire.UpdateEtc(victim.ID, *victim.Char))
				w.syncPlayerChaos(victim)
				victim.Session.Send(playerScorePacket(victim))
			}
		}
		if ordinary && killer.Session != nil && !killer.Session.IsClosed() {
			killer.Session.Send(wire.UpdateEtc(killer.ID, *killer.Char))
			w.syncPlayerChaos(killer)
		}
	}
	if !ordinary {
		publish()
		return nil
	}
	return &pvpKillMutation{images: images, accounts: accounts, publish: publish, reject: func() { publishHit(false) }}
}

func (w *World) commitPvPKillMutation(mutation *pvpKillMutation) {
	if mutation == nil {
		return
	}
	if w.criticalWrites != nil {
		if err := w.queueCriticalLiveMutation("PvP death", mutation.images, mutation.publish,
			criticalLiveMutationOptions{reject: mutation.reject}); err != nil {
			log.Printf("PvP CP changes were not admitted: %v", err)
			mutation.reject()
		}
		return
	}
	if err := w.saveAccountsAtomic(mutation.accounts...); err != nil {
		w.restoreCriticalPreimages(mutation.images)
		log.Printf("PvP CP changes were not persisted: %v", err)
		mutation.reject()
		return
	}
	mutation.publish()
}

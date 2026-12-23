package game

import (
	"fmt"
	"slices"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// Check the durable identities in one background read. Offline players and
// players with full inventories keep their claims as long as the UID exists.
type warMedalRecipientStore interface {
	MissingWarMedalRecipients([]string) (map[string]bool, error)
}

const warMedalSweepInterval = 5 * time.Minute

type warMedalSweep struct {
	next   time.Time
	result <-chan warMedalSweepResult
}

type warMedalSweepResult struct {
	missing map[string]bool
	err     error
}

func (w *World) sweepWarMedals(now time.Time) error {
	sweep := &w.warMedalSweep
	if sweep.result != nil {
		select {
		case result := <-sweep.result:
			sweep.result = nil
			if result.err != nil {
				return result.err
			}
			return w.removeOrphanWarMedals(result.missing)
		default:
			return nil
		}
	}
	if now.Before(sweep.next) || len(w.guilds.Wars.Medals) == 0 {
		return nil
	}
	storage, ok := w.store.(warMedalRecipientStore)
	if !ok {
		return nil
	}
	seen := make(map[string]bool)
	var uids []string
	for _, claim := range w.guilds.Wars.Medals {
		if !seen[claim.CharacterUID] {
			uids = append(uids, claim.CharacterUID)
			seen[claim.CharacterUID] = true
		}
	}
	result := make(chan warMedalSweepResult, 1)
	sweep.next, sweep.result = now.Add(warMedalSweepInterval), result
	go func() {
		missing, err := storage.MissingWarMedalRecipients(uids)
		result <- warMedalSweepResult{missing: missing, err: err}
	}()
	return nil
}

func (w *World) removeOrphanWarMedals(missing map[string]bool) error {
	isOrphan := func(claim model.WarMedalClaim) bool { return missing[claim.CharacterUID] }
	if !slices.ContainsFunc(w.guilds.Wars.Medals, isOrphan) {
		return nil
	}
	// Character UIDs are never reused. Recheck the current ledger and persist
	// the active channel change through the versioned guild header transaction.
	if w.criticalWrites != nil {
		return w.queueScheduledGuildChange(func(registry *model.GuildRegistry) error {
			registry.Wars.Medals = slices.DeleteFunc(registry.Wars.Medals, isOrphan)
			return nil
		}, nil)
	}
	return w.warCommit(func() error {
		w.guilds.Wars.Medals = slices.DeleteFunc(w.guilds.Wars.Medals, isOrphan)
		return nil
	})
}

func (w *World) startTowerRound(day string, start time.Time) {
	startTowerRound(w.guilds, day, start)
}

func startTowerRound(registry *model.GuildRegistry, day string, start time.Time) {
	var kingdom byte
	if owner := registry.FindByID(registry.Wars.Castle.Owner); owner != nil {
		kingdom = owner.Kingdom
	}
	// The reference spawns each daily tower for the castle's defending realm,
	// with no capturing guild yet. Its divisor survives unchanged-realm rounds.
	divisor := max(registry.Wars.Tower.DefenderCaptures, 1)
	registry.Wars.Tower = model.TowerWarState{Day: day, StartsAt: start, EndsAt: start.Add(towerWarDuration), Kingdom: kingdom, InitialKingdom: kingdom, DefenderCaptures: divisor}
}

func (w *World) publishTowerFinish() {
	s := w.guilds.Wars.Tower
	w.removeWarTower()
	w.ejectTowerOpponents(s.Kingdom)
	if s.Kingdom == 0 {
		w.warNotice("Tower war over without a winning kingdom.")
	} else if s.Kingdom != s.InitialKingdom && w.guilds.FindByID(s.Owner) != nil {
		w.warNotice(fmt.Sprintf("Tower war over! Kingdom %d won; guild %s receives 100 fame. Eligible players receive a random medal.", s.Kingdom, w.warGuildName(s.Owner)))
	} else {
		w.warNotice(fmt.Sprintf("Tower war over! Kingdom %d defended; no guild fame awarded. Eligible players receive a random medal.", s.Kingdom))
	}
}

func (w *World) ejectTowerOpponents(kingdom byte) {
	for _, p := range w.players {
		if !validPlayerMobParticipant(p) || w.gameplaySpaceForPlayer(p) != "" || !towerWarArena.contains(p.X, p.Y) {
			continue
		}
		g, _ := w.guildOf(p.Char)
		if g != nil && g.Kingdom != kingdom {
			w.requestPlayerTeleport(p, 2453, 2000, nil, nil)
		}
	}
}

func (w *World) towerRewardGuild(p *Player) *model.Guild {
	if p == nil || p.Account == nil || p.Session == nil || p.Session.IsClosed() || !towerWarArena.contains(p.X, p.Y) ||
		!validPlayerMobParticipant(p) || w.gameplaySpaceForPlayer(p) != "" {
		return nil
	}
	return w.warGuildOf(p)
}

// Select each color with exactly one of the three equally likely Intn results.
// The roll and recipient identity are persisted with the event, not at delivery.
func (w *World) addTowerMedals(registry *model.GuildRegistry, phase string) {
	s := registry.Wars.Tower
	if s.Kingdom != 7 && s.Kingdom != 8 {
		return
	}
	event := fmt.Sprintf("tower/%s/%s/%d", s.Day, phase, s.Captures)
	if phase == "finish" {
		t := &w.towerDeadline
		if t.day == s.Day && t.channel == w.channel && t.end.Equal(s.EndsAt) && t.day != "" {
			seen := map[string]bool{}
			for _, claim := range registry.Wars.Medals {
				if claim.Event == event {
					seen[claim.CharacterUID] = true
				}
			}
			for i := range t.participants {
				candidate := &t.participants[i]
				if candidate.kingdom != s.Kingdom || seen[candidate.claim.CharacterUID] {
					continue
				}
				if candidate.claim.Item == 0 {
					candidate.claim.Item = [...]uint16{model.WarMedalGreen, model.WarMedalGold, model.WarMedalRed}[w.intn(3)]
				}
				candidate.claim.Event = event
				registry.Wars.Medals = append(registry.Wars.Medals, candidate.claim)
				seen[candidate.claim.CharacterUID] = true
			}
			return
		}
	}
	for _, p := range w.players {
		g := w.towerRewardGuild(p)
		if g == nil || g.Kingdom != s.Kingdom {
			continue
		}
		pending := false
		for _, claim := range registry.Wars.Medals {
			if claim.Event == event && claim.CharacterUID == p.Char.UID {
				pending = true
				break
			}
		}
		if pending {
			continue
		}
		item := [...]uint16{model.WarMedalGreen, model.WarMedalGold, model.WarMedalRed}[w.intn(3)]
		registry.Wars.Medals = append(registry.Wars.Medals, model.WarMedalClaim{Event: event, Account: p.Account.Name, CharacterUID: p.Char.UID, Item: item})
	}
}

// Deliver one available claim per tick. The durable claim queue allows any
// number of recipients without one all-player transaction or inventory loss.
func (w *World) deliverWarMedal() error {
	findPlayer := w.playerLookupForBatch(len(w.guilds.Wars.Medals))
	now := w.now()
	claims := w.guilds.Wars.Medals
	for offset := range claims {
		i := (w.medalTurn + offset) % len(claims)
		claim := claims[i]
		p := findPlayer(claim.CharacterUID)
		if p == nil || p.medalRetry.waiting(claim.CharacterUID, now) || !p.InWorld || p.Account == nil || p.Char == nil || p.Session == nil || p.Session.IsClosed() ||
			p.CharSlot < 0 || p.CharSlot >= len(p.Account.Chars) || p.Char != &p.Account.Chars[p.CharSlot] ||
			accountSessionKey(p.Account.Name) != accountSessionKey(claim.Account) || w.activeTradeOpponent(p) != nil || w.criticalTradeReserved(p) {
			continue
		}
		slot := -1
		for j := 0; j < model.PlayerCarrySlots; j++ {
			if p.Char.Inv[j].Index == 0 {
				slot = j
				break
			}
		}
		if slot < 0 {
			continue
		}
		w.medalTurn = (i + 1) % len(claims)
		postpone := func() { p.medalRetry.postpone(claim.CharacterUID, w.now()) }
		item, err := materializeItem(model.Item{Index: claim.Item})
		if err != nil {
			postpone()
			return err
		}
		publish := func() {
			p.medalRetry = claimRetry{}
			p.Session.Send(wire.SendItem(p.ID, placeInv, byte(slot), item))
			key := "_WG_Tower_Medal_Green"
			switch item.Index {
			case model.WarMedalGold:
				key = "_WG_Tower_Medal_Gold"
			case model.WarMedalRed:
				key = "_WG_Tower_Medal_Red"
			}
			p.Session.Send(wire.MessagePanel(w.msgFor(p, key)))
		}
		if w.criticalWrites != nil {
			proposed, account := w.criticalGuildSnapshot(), accountStateSnapshot(p.Account)
			proposed.Wars.Medals = append(proposed.Wars.Medals[:i], proposed.Wars.Medals[i+1:]...)
			account.Chars[p.CharSlot].Inv[slot] = item
			err := w.queueGuildAccountChange(p, []*Player{p}, proposed, map[*Player]*model.Account{p: account},
				"Medal delivery could not be saved. Your reward remains pending.", func() { p.Char.Inv[slot] = item }, publish, criticalGuildChangeHooks{reject: postpone,
					economy: economy(model.EconomyReasonGuild, "war medal")})
			if err != nil {
				postpone()
			}
			return err
		}
		if err := w.guildEconomyCommit(p, func() error {
			p.Char.Inv[slot] = item
			w.guilds.Wars.Medals = append(w.guilds.Wars.Medals[:i], w.guilds.Wars.Medals[i+1:]...)
			return nil
		}); err != nil {
			postpone()
			return err
		}
		publish()
		return nil
	}
	return nil
}

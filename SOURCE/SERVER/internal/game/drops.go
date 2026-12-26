package game

import (
	"strings"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

type plannedDrop struct {
	globalDrop   *globalDropReservation
	player       *Player
	inventoryPos int
	item         model.Item
	x, y         uint16
	instanceID   string
	source       string
	sourceSlot   int
}

// Mob-kill loot uses the historical MobKilled.cpp slot-based drop rates.
// The killer receives items directly; ground drops are the full-inventory fallback.

// dropRateForSlot applies the shared native slot rule; the staff content
// index uses the same function, so both always agree.
func (w *World) dropRateForSlot(slot int, mobLevel int) (rate int, guaranteed bool) {
	return model.DropRateForSlot(w.dropRates, slot, mobLevel)
}

// dropBonusFor returns the current total, including timed fairy effects.
func (w *World) dropBonusFor(p *Player) int {
	if p == nil || p.Char == nil {
		return 0
	}
	return w.baseDropBonusFor(p) + w.activeFairyBonus(p.Char).dropPercent
}

// baseDropBonusFor reads the bonus sources that stay fixed during a kill.
func (w *World) baseDropBonusFor(p *Player) int {
	bonus := model.CitizenDropBonus(p.Char.Citizenship, w.channel, p.Char.Exp) +
		w.gemBonusesWithoutFairy(p.Char).dropPercent
	if p.Char.Class == 3 && learnedLocal(p.Char, 91-72) {
		bonus += 10 + int(playerMastery(p.Char, 3))/10
	}
	return bonus
}

// totalDropPercent adds the player bonus to the configured drop_rate, as the
// native server adds DropBonus to g_pDropBonus.
func (w *World) totalDropPercent(playerBonus int) int {
	return w.gameplay.DropPercent() + playerBonus
}

// rollDropRate uses the exact chance. A rounded one-in-N rate would turn a 25%
// drop at drop_rate=300 into a drop on every kill.
func (w *World) rollDropRate(rate, percent int) bool {
	if rate <= 0 {
		return true
	}
	if rate == 1 || percent == 100 {
		return w.intn(rate) == 0
	}
	return w.intn(rate*100) < percent
}

func (w *World) rollMobDrops(p *Player, m *Mob) {
	w.publishPlannedDrops(w.planMobDrops(p, m))
}

// planMobDrops mutates only the authoritative inventory. Ground publication
// and client packets are deferred until the enclosing kill transaction has
// committed.
func (w *World) planMobDrops(p *Player, m *Mob) []plannedDrop {
	if p == nil || p.Char == nil || m == nil || m.Def == nil {
		return nil
	}
	planned := make([]plannedDrop, 0, len(m.Def.Carry))
	lvl := int(m.Def.Score.Level)
	baseBonus, bonusReady := 0, false
	for i, item := range m.Def.Carry {
		if i >= len(w.dropRates) {
			break
		}
		var percent int
		item.Index, percent = model.CarryDropForSlot(m.Def, w.items, i)
		if item.Index == 0 {
			continue
		}
		if !bonusReady {
			baseBonus = w.baseDropBonusFor(p)
			bonusReady = true
		}
		if percent > 0 {
			if w.intn(100) >= percent {
				continue
			}
		} else {
			rate, guaranteed := w.dropRateForSlot(i, lvl)
			// A fairy can expire between rolls while the equipment bonus stays fixed.
			percent := w.totalDropPercent(baseBonus + w.activeFairyBonus(p.Char).dropPercent)
			if !guaranteed && !w.rollDropRate(rate, percent) {
				continue
			}
		}
		// MobKilled runs SetItemBonus on each carry drop before PutItem.
		item = w.applyDropItemBonus(item, lvl, baseBonus+w.activeFairyBonus(p.Char).dropPercent)
		if def, exists := w.items[item.Index]; exists {
			if rule, _, ok := w.volatiles.Rule(item.Index); ok && rule.Action == "ground_gold" {
				value := volatileGoldValue(rule, item, def)
				if value > 0 && p.Char.Gold <= maxCharacterGold && value <= maxCharacterGold-p.Char.Gold {
					p.Char.Gold = goldAfterCredit(p.Char.Gold, value)
					continue
				}
				// Preserve the coin on the ground if its full value cannot fit.
				planned = append(planned, plannedDrop{player: p, inventoryPos: -1,
					item: item, x: m.X, y: m.Y, instanceID: strings.TrimSpace(m.InstanceID),
					source: m.Def.Name, sourceSlot: i})
				continue
			}
		}
		if slots, ok := w.receiveLoot(p.Char, item, -1); ok {
			for _, slot := range slots {
				planned = append(planned, plannedDrop{player: p, inventoryPos: slot,
					item: p.Char.Inv[slot], source: m.Def.Name, sourceSlot: i})
			}
		} else {
			planned = append(planned, plannedDrop{player: p, inventoryPos: -1,
				item: item, x: m.X, y: m.Y, instanceID: strings.TrimSpace(m.InstanceID),
				source: m.Def.Name, sourceSlot: i})
		}
	}
	return planned
}

func (w *World) publishPlannedDrops(drops []plannedDrop) {
	w.publishPlannedDropsWithNoSpaceNotice(drops, nil)
}

func (w *World) publishPlannedDropsWithNoSpaceNotice(drops []plannedDrop, noSpaceNotified map[*Player]struct{}) {
	for _, drop := range drops {
		// Inventory rewards are already durable, even if the socket has gone.
		if drop.inventoryPos >= 0 {
			w.settleGlobalDrop(drop.globalDrop, true)
		}
		if drop.player == nil || drop.player.Session == nil {
			w.settleGlobalDrop(drop.globalDrop, false)
			continue
		}
		if drop.inventoryPos >= 0 {
			drop.player.Session.Send(wire.SendItem(drop.player.ID, placeInv,
				byte(drop.inventoryPos), drop.player.Char.Inv[drop.inventoryPos]))
			w.gameplayLogf("drop", "[#%d] DROP slot=%d item=%d -> inv[%d] (%q)",
				drop.player.Session.ID, drop.sourceSlot, drop.item.Index,
				drop.inventoryPos, drop.source)
			continue
		}
		owner := ownerOf(drop.player)
		if drop.globalDrop != nil {
			if drop.globalDrop.settled {
				continue
			}
			owner = drop.globalDrop.owner
		}
		created, result := w.createGroundDropCellWithResult(drop.x, drop.y, drop.item, false, drop.instanceID, owner)
		w.settleGlobalDrop(drop.globalDrop, created != nil)
		if created == nil {
			if result == groundDropNoSpace {
				if noSpaceNotified == nil {
					noSpaceNotified = make(map[*Player]struct{})
				}
				if _, sent := noSpaceNotified[drop.player]; !sent {
					noSpaceNotified[drop.player] = struct{}{}
					drop.player.Session.Send(wire.MessagePanel(w.msgFor(drop.player, "_NN_Cant_Drop_Here")))
				}
			}
			continue
		}
		w.publishItemSpawn(created)
		w.gameplayLogf("drop", "[#%d] DROP slot=%d item=%d -> GROUND (%q)",
			drop.player.Session.ID, drop.sourceSlot, drop.item.Index, drop.source)
	}
}

// rollMobGold uses the historical level-band chance and capped gold formula.
// Gold is credited directly; killMobState's UpdateEtc updates the display.
func (w *World) rollMobGold(p *Player, m *Mob) uint32 {
	coin := int(m.Def.Gold)
	if coin <= 0 {
		return 0
	}
	unk := 18
	switch lvl := int(m.Def.Score.Level); {
	case lvl < 10:
		unk = 2
	case lvl < 20:
		unk = 4
	case lvl < 30:
		unk = 6
	case lvl < 50:
		unk = 9
	}
	if w.intn(unk+1) != 0 {
		return 0
	}
	amount := 4 * (w.intn((coin+1)/4+1) + (coin+1)/4 + coin)
	if amount > 2000 {
		amount = 2000
	}
	if p.Char.Gold >= maxCharacterGold {
		return 0
	}
	credited := min(uint32(amount), maxCharacterGold-p.Char.Gold)
	p.Char.Gold = goldAfterCredit(p.Char.Gold, credited)
	return credited
}

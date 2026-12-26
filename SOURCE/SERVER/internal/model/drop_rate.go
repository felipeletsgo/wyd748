package model

import "strings"

// CarryDropForSlot returns the projected item and its fixed percentage, if any.
// Repeated copies of a quest item share one roll at the first occupied slot.
// Preserve all other slot positions, including on channel-specific templates.
func CarryDropForSlot(npc *NPCDef, items map[uint16]ItemDef, slot int) (uint16, int) {
	index := LaunchCarryDropIndex(npc, items, npc.Carry[slot].Index)
	percent := 0
	switch index {
	case 4038:
		switch npc.Name {
		case "Rei_Gremlin", "Rei_Gremlin_", "Chefe_Krill", "Chefe_Krill_", "Javali", "Lobo":
			percent = 10
		}
	case 4039:
		switch npc.Name {
		case "Dreadtaurs", "Dreadtaurs_", "Carb_High", "Carb_High_":
			percent = 10
		}
	case 4080:
		if npc.Name == "Rei_Taurus@" {
			percent = 30
		}
	}
	if percent > 0 {
		for i := 0; i < slot; i++ {
			if npc.Carry[i].Index == index {
				return 0, 0
			}
		}
	}
	return index, percent
}

// LaunchCarryDropIndex projects ordinary carry drops. Boss and event reward
// tables use their own paths. Resolve mount level from the adult item.
func LaunchCarryDropIndex(npc *NPCDef, items map[uint16]ItemDef, index uint16) uint16 {
	switch index {
	case 412, 413, 4141:
		runeTrack := strings.HasPrefix(npc.Name, "RT_") || npc.Name == "HellAmonChief"
		colosseum := strings.HasPrefix(npc.Name, "COL_")
		if npc.Name == "HG_Lich" || npc.CombatRole == "boss" && !runeTrack && !colosseum {
			return index
		}
		if index == 412 {
			return 419
		}
		return 420
	}

	const mountEssenceBase = 2390
	var mountType int
	switch {
	case IsMountEgg(index):
		mountType = MountType(index)
	case index >= mountEssenceBase && index < mountEssenceBase+MountTypeCount:
		mountType = int(index - mountEssenceBase)
	default:
		return index
	}
	if items[MountAdultBase+uint16(mountType)].ReqLevel > 200 {
		return 0
	}
	return index
}

// DropRateForSlot applies the MobKilled level-band adjustments to a monster
// carry slot's base rate. The bands below level 60 are tenths, as in the native
// 7.59 server (TMSRVIN.c near line 74862). A kill drops the
// slot when guaranteed is true, when rate is zero, or when rand()%rate == 0;
// the killer's drop bonus is applied afterwards by the World.
func DropRateForSlot(base [MaxCarry]int, slot int, mobLevel int) (rate int, guaranteed bool) {
	rate = base[slot]
	if slot < 60 {
		if pos := slot / 8; pos <= 2 {
			switch {
			case mobLevel < 10:
				rate = 3 * rate / 10
			case mobLevel < 20:
				rate = 4 * rate / 10
			case mobLevel < 30:
				rate = 5 * rate / 10
			case mobLevel < 40:
				rate = 6 * rate / 10
			case mobLevel < 50:
				rate = 7 * rate / 10
			case mobLevel < 60:
				rate = 8 * rate / 10
			default:
				rate = 99 * rate / 100
			}
		}
	} else {
		switch {
		case mobLevel < 170:
			rate = 90 * rate / 100
		case mobLevel < 200:
			rate = 60 * rate / 100
		case mobLevel < 230:
			rate = 50 * rate / 100
		case mobLevel < 255:
			rate = 43 * rate / 100
		case mobLevel < 320:
			rate = 38 * rate / 100
		default:
			rate = 50 * rate / 100
		}
	}
	// Special slots: 8-10 force rate 4; slot 11 guarantees the drop.
	if slot >= 8 && slot <= 10 {
		rate = 4
	}
	if slot == 11 {
		return 0, true
	}
	if rate > 32000 {
		rate = 32000
	}
	return rate, false
}

// DropChance applies a total drop percentage to a one-in-N rate: 100 keeps the
// rate and 300 makes the drop three times as frequent. A drop on every kill
// (rate 0 or 1) does not change.
func DropChance(rate, percent int) float64 {
	if rate <= 1 {
		return 1
	}
	return min(1, float64(max(0, percent))/float64(100*rate))
}

// DisplayDropRate returns the nearest whole one-in-N value of DropChance. Only
// a certain drop shows one in 1.
func DisplayDropRate(rate, percent int) int {
	chance := DropChance(rate, percent)
	if rate <= 1 || chance <= 0 {
		return rate
	}
	if chance >= 1 {
		return 1
	}
	return max(2, int(1/chance+0.5))
}

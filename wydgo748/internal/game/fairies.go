package game

import (
	"log"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

const fairySlot = 13
const (
	silverFlashIndex = 3451
	goldFlashIndex   = 3452
	silverFairyIndex = 3914
	goldFairyIndex   = 3915
)

type fairyBonus struct {
	expPercent  int
	dropPercent int
}

// fairyBonusByIndex contains only the functional fairy progression. Lifetime
// is owned by the UID-bound timed-item subsystem in timed_items.go.
func fairyBonusByIndex(index uint16) fairyBonus {
	switch index {
	case 3900, 3903, 3906: // Green Angel
		return fairyBonus{expPercent: 16}
	case 3911, 3912, 3913: // Green Angel with increased EXP
		return fairyBonus{expPercent: 32}
	case 3901, 3904, 3907: // Blue Angel
		return fairyBonus{dropPercent: 32}
	case 3902, 3905, 3908: // Red Angel
		return fairyBonus{expPercent: 16, dropPercent: 32}
	case silverFairyIndex: // Silver Angel
		return fairyBonus{expPercent: 16, dropPercent: 32}
	case goldFairyIndex: // Gold Angel
		return fairyBonus{expPercent: 18, dropPercent: 50}
	default:
		return fairyBonus{}
	}
}

func isFairyIndex(index uint16) bool {
	return fairyBonusByIndex(index) != (fairyBonus{})
}

func (w *World) activeFairyBonus(ch *model.Char) fairyBonus {
	if w == nil || ch == nil {
		return fairyBonus{}
	}
	item := ch.Equip[fairySlot]
	bonus := fairyBonusByIndex(item.Index)
	if bonus == (fairyBonus{}) || item.PausedUnix != 0 {
		return fairyBonus{}
	}
	def, ok := w.items[item.Index]
	if !ok || timedItemDuration(def, item.Index, fairySlot) <= 0 {
		return fairyBonus{}
	}
	// The normal equip/enter path activates the UID before the first score is
	// published. Accepting zero here only covers the transient plan phase.
	if item.ExpiresUnix == 0 || item.ExpiresUnix > w.now().Unix() {
		return bonus
	}
	return fairyBonus{}
}

func (w *World) hasActiveSilverFairy(ch *model.Char) bool {
	if ch == nil || ch.Equip[fairySlot].Index != silverFairyIndex {
		return false
	}
	bonus := w.activeFairyBonus(ch)
	return bonus.expPercent == 16 && bonus.dropPercent == 32
}

// Right-click use sends an empty target. Upgrade only the active fairy in Equip.
// Keep its UID and deadline, and consume the Flash in the same durable write.
func (w *World) useFairyFlash(p *Player, slot byte, req useItemRequest) {
	flash := p.Char.Inv[slot].Index
	current := p.Char.Equip[fairySlot]
	now := w.now().Unix()
	reject := func() {
		resyncUsedItem(p.Session, p, slot)
		p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Fairy_Flash_Requires_Color")))
	}
	if req.dstType != 0 || req.dstPos != 0 || p.Account == nil ||
		!bindCriticalPlayer(p).current(w) || current.UID == "" ||
		current.ActivatedUnix <= 0 || current.ActivatedUnix > now ||
		current.ExpiresUnix <= now || current.PausedUnix != 0 || w.timedItemDuration(current, fairySlot) <= 0 {
		reject()
		return
	}
	var replacement uint16
	switch {
	case flash == silverFlashIndex && (current.Index == 3902 || current.Index == 3905 || current.Index == 3908):
		replacement = silverFairyIndex
	case flash == goldFlashIndex && current.Index == silverFairyIndex:
		replacement = goldFairyIndex
	default:
		reject()
		return
	}
	current.Index = replacement
	if _, ok := w.items[flash]; !ok || w.timedItemDuration(current, fairySlot) <= 0 {
		reject()
		return
	}

	proposed := accountStateSnapshot(p.Account)
	ch := &proposed.Chars[p.CharSlot]
	consumeOne(&ch.Inv[slot])
	ch.Equip[fairySlot] = current
	err := w.queueCriticalAccountMutation(p, proposed, "fairy upgrade",
		"Item use could not be saved. Please try again later.", func() {
			p.Char.Inv[slot] = ch.Inv[slot]
			p.Char.Equip[fairySlot] = current
			w.recalcPlayer(p.Char)
		}, func() {
			resyncUsedItem(p.Session, p, slot)
			p.Session.Send(wire.SendItem(p.ID, placeEquip, fairySlot, current))
			p.Session.Send(playerScorePacket(p))
			w.refreshAppearance(p)
		}, true)
	if err != nil {
		resyncUsedItem(p.Session, p, slot)
		p.Session.Send(wire.MessagePanel(w.trFor(p, "Item use could not be saved. Please try again later.")))
		log.Printf("[#%d] fairy upgrade admission rejected: %v", p.Session.ID, err)
	}
}

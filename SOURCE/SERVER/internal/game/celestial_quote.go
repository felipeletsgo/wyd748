package game

import (
	"crypto/rand"
	"encoding/binary"
	"strings"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

const celestialFuryFame = 500

type celestialInputs struct {
	terms                               wire.CelestialTerms
	character                           *model.Char
	uid, evolution                      string
	form, level, balance                uint32
	class                               byte
	source, face, helmet, cape, sefirot model.Item
	stones                              [4]model.Item
	positions                           [4]byte
}

type pendingCelestialQuote struct {
	inputs  celestialInputs
	token   [16]byte
	expires time.Time
}

func celestialSnapshot(p *Player, slot byte) (celestialInputs, bool) {
	ch := p.Char
	q := celestialInputs{character: ch, uid: ch.UID, evolution: strings.ToLower(strings.TrimSpace(ch.Evolution)), form: p.formRevision,
		level: ch.Score.Level, class: ch.Class, source: ch.Inv[slot], face: ch.Equip[0], helmet: ch.Equip[cytheraEquipSlot]}
	a := &q.terms
	a.Item, a.Slot, a.Class, a.Chance = q.source.Index, slot, q.class, 100
	switch a.Item {
	case idealStoneItem:
		switch q.evolution {
		case archEvolution:
			a.Operation = wire.CelestialAscend
			q.cape = ch.Equip[model.CapeSlot]
		case "celestial":
			q.sefirot = ch.Equip[sefirotSlot]
			class, ok := archClassFromSefirot(q.sefirot)
			if !ok || ch.AlternateCelestial != nil {
				return q, false
			}
			a.Operation, a.Class, a.Fame = wire.CelestialCreate, byte(class), subCelestialFameCost
			a.Ingredient, a.Count = q.sefirot.Index, 1
		default:
			return q, false
		}
	case furyStoneItem:
		if !isCelestialEvolution(ch) {
			return q, false
		}
		a.Fame = celestialFuryFame
		if q.level < maxCelestialLevel {
			if ch.CelestialLevel90Unlocked || q.level < 89 {
				return q, false
			}
			a.Operation, a.Chance = wire.CelestialUnlock, celestialFuryUnlockChance
		} else {
			if ch.CelestialArcana || !arcanaBaseCythera(q.helmet.Index) {
				return q, false
			}
			a.Operation, a.Chance = wire.CelestialArcana, celestialArcanaChance
			a.Ingredient, a.Count = 5334, 4
			for n, it := range ch.Inv[:model.PlayerCarrySlots] {
				if it.Index < 5334 || it.Index > 5337 {
					continue
				}
				k := it.Index - 5334
				if q.stones[k].Index == 0 {
					q.stones[k], q.positions[k] = it, byte(n)
				}
			}
		}
	default:
		return q, false
	}
	if a.Fame > 0 {
		q.balance = counterBalance(p, fameCounter)
	}
	return q, true
}

// The legacy packet has no proof of consent for irreversible evolution.
func (w *World) onUnquotedItem(s *net.Session, pkt []byte) {
	if p := w.players[s]; p != nil && p.InWorld && p.Char != nil {
		if r, ok := parseUseItemRequest(pkt); ok {
			switch p.Char.Inv[r.srcPos].Index {
			case idealStoneItem, furyStoneItem:
				return
			}
		}
	}
	w.onUseItem(s, pkt)
}

func (w *World) onCelestialDecision(s *net.Session, b []byte) {
	p := w.players[s]
	if p == nil || !p.InWorld || p.Char == nil || p.Char.Score == nil || len(b) != wire.CelestialDecisionSize || b[12] != 1 || b[14] >= model.PlayerCarrySlots || b[15] != 0 {
		return
	}
	slot := b[14]
	var token [16]byte
	copy(token[:], b[20:])
	q := p.celestialQuote
	if b[13] != 0 {
		if q == nil || token != q.token || slot != q.inputs.terms.Slot {
			return
		}
		p.celestialQuote = nil
		if b[13] != 1 {
			return
		}
		if !w.now().Before(q.expires) {
			s.Send(wire.MessagePanel(w.msgFor(p, "_WG_Celestial_Item_Use_Unavailable_Please_Try")))
			return
		}
	} else {
		p.celestialQuote = nil
		if token != ([16]byte{}) || binary.LittleEndian.Uint32(b[16:]) == 0 {
			return
		}
	}
	if w.criticalTradeReserved(p) || playerCurHP(p.Char) == 0 {
		return
	}
	current, ok := celestialSnapshot(p, slot)
	if !ok {
		resyncUsedItem(s, p, slot)
		message := w.msgFor(p, "_WG_Celestial_Item_Use_Unavailable_Please_Try")
		if current.source.Index == idealStoneItem && current.evolution == "celestial" && p.Char.AlternateCelestial == nil {
			message = w.trFor(p, "Equip the SubCelestial class Sefirot.")
		}
		s.Send(wire.MessagePanel(message))
		return
	}
	if b[13] == 0 {
		q = &pendingCelestialQuote{inputs: current, expires: w.now().Add(30 * time.Second)}
		if _, err := rand.Read(q.token[:]); err != nil {
			return
		}
		p.celestialQuote = q
		s.Send(current.terms.Packet(p.ID, binary.LittleEndian.Uint32(b[16:]), q.token))
		return
	}
	if current != q.inputs || binary.LittleEndian.Uint32(b[16:]) != 0 {
		resyncUsedItem(s, p, slot)
		return
	}
	use := wire.Build(wire.OpUseItem, p.ID, 36)
	use[12], use[16] = placeInv, slot
	w.onUseItem(s, use)
}

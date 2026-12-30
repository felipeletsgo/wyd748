package game

import (
	"encoding/binary"
	"log"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

const (
	effectAmount     = model.EffectAmount
	maxCharacterGold = model.MaxGoldBalance

	// One potion delays the next one for HP and MP. A potion that restores both
	// (Great Potion) waits longer, so it gives the same recovery per second.
	// The client uses the same values in PotionDelayPolicy.h.
	potionCooldown     = 500 * time.Millisecond
	fullPotionCooldown = 2 * time.Second
	// potionEarlyLimit accepts a packet that the network delivers early.
	potionEarlyLimit = 100 * time.Millisecond

	buffAlreadyActiveMessage = "This item cannot be used because the buff is already active."
	buffRejectedMessage      = "This buff cannot be applied right now."
)

// useItemRequest is native MSG_UseItem 0x373 (36 bytes). Validate DWORD fields
// before conversion so forged values cannot truncate to a valid slot.
type useItemRequest struct {
	srcType, srcPos uint32
	dstType, dstPos uint32
	gridX, gridY    uint16
	warpID          uint32
}

func parseUseItemRequest(pkt []byte) (useItemRequest, bool) {
	// MSG_UseItem/p373 is a fixed 36-byte layout. Accepting an oversized
	// packet here would let a forged trailer bypass the opcode size policy, and
	// reading only the low half of WarpID would truncate a malicious DWORD.
	if len(pkt) != 36 {
		return useItemRequest{}, false
	}
	r := useItemRequest{
		srcType: binary.LittleEndian.Uint32(pkt[12:16]),
		srcPos:  binary.LittleEndian.Uint32(pkt[16:20]),
		dstType: binary.LittleEndian.Uint32(pkt[20:24]),
		dstPos:  binary.LittleEndian.Uint32(pkt[24:28]),
		gridX:   binary.LittleEndian.Uint16(pkt[28:30]),
		gridY:   binary.LittleEndian.Uint16(pkt[30:32]),
		warpID:  binary.LittleEndian.Uint32(pkt[32:36]),
	}
	// The 7.54 plugin accepts use only from Carry/Inv. Validate the destination
	// even when potions and gold bars do not use it.
	if r.srcType != placeInv || r.srcPos >= model.PlayerCarrySlots ||
		r.dstType > placeStorage || r.dstPos >= model.PlayerCarrySlots {
		return useItemRequest{}, false
	}
	return r, true
}

// consumeOne ports AmountMinus: EF_AMOUNT (61) represents a stack. Without it,
// STRUCT_ITEM represents one unit and consumption must clear the slot.
func consumeOne(item *model.Item) {
	for i := 0; i < 3; i++ {
		if item.Eff[i*2] != effectAmount {
			continue
		}
		if item.Eff[i*2+1] > 1 {
			item.Eff[i*2+1]--
		} else {
			*item = model.Item{}
		}
		return
	}
	*item = model.Item{}
}

func volatileGoldValue(rule model.VolatileRule, item model.Item, def model.ItemDef) uint32 {
	switch rule.ValueSource {
	case "price":
		return def.Price
	case "coin_effects":
		return uint32(itemAbility(item, def, "EF_HWORDCOIN")*256 + itemAbility(item, def, "EF_LWORDCOIN"))
	default:
		return rule.Gold
	}
}

type potionRestore struct{ hp, mp int }

func potionRestoreFor(item model.Item, def model.ItemDef, rule model.VolatileRule) potionRestore {
	if rule.ValueSource == "item_effects" {
		return potionRestore{
			hp: itemAbility(item, def, "EF_HP") + itemAbility(item, def, "EF_HPADD") + itemAbility(item, def, "EF_HPADD2"),
			mp: itemAbility(item, def, "EF_MP") + itemAbility(item, def, "EF_MPADD") + itemAbility(item, def, "EF_MPADD2"),
		}
	}
	return potionRestore{hp: rule.HP, mp: rule.MP}
}

func (r potionRestore) cooldown() time.Duration {
	if r.hp > 0 && r.mp > 0 {
		return fullPotionCooldown
	}
	return potionCooldown
}

// potionReady reports if the next potion can be used.
func potionReady(readyAt, now time.Time) bool {
	return !now.Before(readyAt.Add(-potionEarlyLimit))
}

// nextPotionAt starts the delay at the due time of an early packet, so early
// packets cannot raise the average rate.
func (r potionRestore) nextPotionAt(readyAt, now time.Time) time.Time {
	if readyAt.After(now) {
		now = readyAt
	}
	return now.Add(r.cooldown())
}

func (r potionRestore) canRestore(ch *model.Char) bool {
	score := effectiveScore(ch)
	return r.hp > 0 && uint32(r.hp) != 0 && score.CurHP < score.MaxHP ||
		r.mp > 0 && uint32(r.mp) != 0 && score.CurMP < score.MaxMP
}

func (r potionRestore) apply(ch *model.Char) (hp, mp uint32) {
	if r.hp > 0 {
		hp = restorePlayerHP(ch, uint32(r.hp))
	}
	if r.mp > 0 {
		mp = restorePlayerMP(ch, uint32(r.mp))
	}
	return hp, mp
}

// resyncUsedItem publishes the authoritative result of an item-use intent.
// Rejections and persistence failures keep the source unchanged.
func resyncUsedItem(s *net.Session, p *Player, slot byte) {
	s.Send(wire.SendItem(p.ID, placeInv, slot, p.Char.Inv[slot]))
}

// onUseItem handles MSG_UseItem 0x373 using authoritative items and catalog
// definitions. Never trust the item ID or effect claimed by the client.
func (w *World) onUseItem(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || p.Char == nil || !p.InWorld {
		return
	}
	// A reserved operation publishes only after its durable completion.
	// Repeated intents cannot publish an intermediate state or start another use.
	if w.criticalTradeReserved(p) {
		return
	}
	// Resolve only a bounded Carry source before state and destination checks.
	// A rejected request must restore a stale visual, including an empty slot.
	rejectSource := func() {
		if len(pkt) == 36 && binary.LittleEndian.Uint32(pkt[12:16]) == placeInv {
			source := binary.LittleEndian.Uint32(pkt[16:20])
			if source < model.PlayerCarrySlots {
				resyncUsedItem(s, p, byte(source))
			}
		}
	}
	req, ok := parseUseItemRequest(pkt)
	if !ok {
		log.Printf("[#%d] invalid item-use packet", s.ID)
		rejectSource()
		return
	}
	if playerCurHP(p.Char) == 0 {
		rejectSource()
		return
	}
	slot := byte(req.srcPos)
	item := &p.Char.Inv[slot]
	if item.Index == silverFlashIndex || item.Index == goldFlashIndex {
		w.useFairyFlash(p, slot, req)
		return
	}
	rule, code, registered := w.volatiles.Rule(item.Index)
	// Intercept configured OX tickets even when the event is closed.
	if registered && rule.QuizArena != nil {
		oxRule := model.VolatileRule{Action: "ox_ticket", Consume: true, X: rule.QuizArena.X, Y: rule.QuizArena.Y}
		w.useOXTicket(s, p, item, slot, oxRule)
		return
	}
	if registered && isDonateCoinRule(rule) {
		if _, exists := w.items[item.Index]; exists {
			w.admitDonateCoin(p, slot, rule)
		} else {
			resyncUsedItem(s, p, slot)
		}
		return
	}
	if registered && rule.Action == "grant_counter" && !canGrantItemCounters(p, item.Index, rule) {
		resyncUsedItem(s, p, slot)
		s.Send(wire.MessagePanel(w.msgFor(p, "_WG_Counter_Reward_No_Room")))
		return
	}
	// A durable use reserves both trade participants and cancels the trade
	// only after acknowledgement.
	if registered {
		if criticalTeleportConsumable(rule.Action) {
			if _, exists := w.items[item.Index]; exists {
				w.admitTeleportConsumable(p, slot, rule, req)
			} else {
				resyncUsedItem(s, p, slot)
			}
			return
		}
		if rule.Action == "gate_key" || rule.Action == "summon_contract" {
			if _, exists := w.items[item.Index]; !exists {
				resyncUsedItem(s, p, slot)
			} else if rule.Action == "gate_key" {
				w.useGateKey(s, p, item, slot, rule, code)
			} else {
				w.admitContractSummon(p, slot, rule)
			}
			return
		}
		if criticalCelestialConsumable(rule.Action) {
			if _, exists := w.items[item.Index]; exists {
				w.admitCelestialConsumable(p, slot, rule.Action)
			} else {
				resyncUsedItem(s, p, slot)
			}
			return
		}
		if rule.Action == "mount" {
			if _, exists := w.items[item.Index]; exists {
				w.applyMountItem(p, s, item, slot, rule, code, req)
			} else {
				resyncUsedItem(s, p, slot)
			}
			return
		}
		if criticalEquipmentConsumable(rule.Action) {
			if _, exists := w.items[item.Index]; !exists {
				resyncUsedItem(s, p, slot)
			} else if egg, eggType, eggSlot := w.destEggTarget(p, req); rule.Action == "refine" && egg != nil {
				w.incubateEgg(p, s, item, slot, egg, eggType, eggSlot, code)
			} else {
				w.admitEquipmentConsumable(p, slot, req, rule)
			}
			return
		}
		if criticalItemReward(rule.Action) {
			if _, exists := w.items[item.Index]; exists {
				w.admitItemReward(p, slot, rule)
			} else {
				resyncUsedItem(s, p, slot)
			}
			return
		}
		if criticalSidecarConsumable(rule.Action) {
			if _, exists := w.items[item.Index]; exists {
				w.admitSidecarConsumable(p, slot, rule)
			} else {
				resyncUsedItem(s, p, slot)
			}
			return
		}
		if criticalBasicConsumable(rule.Action) {
			if def, exists := w.items[item.Index]; exists {
				w.admitBasicConsumable(p, slot, rule, def)
			} else {
				resyncUsedItem(s, p, slot)
			}
			return
		}
		if criticalItemExperience(rule.Action) {
			if _, exists := w.items[item.Index]; exists {
				w.admitItemExperience(p, slot, rule, code)
			} else {
				resyncUsedItem(s, p, slot)
			}
			return
		}
		if rule.Action == "equipment_gem" || rule.Action == "ore_upgrade" {
			if _, exists := w.items[item.Index]; !exists {
				resyncUsedItem(s, p, slot)
				return
			}
			if rule.Action == "equipment_gem" {
				w.useEquipmentGem(s, p, item, slot, rule, req)
			} else {
				w.useOreUpgrade(s, p, item, slot, rule, req)
			}
			return
		}
		if criticalNativeConsumable(rule.Action) {
			if _, exists := w.items[item.Index]; exists {
				w.admitNativeConsumable(p, item, slot, rule, code)
			} else {
				resyncUsedItem(s, p, slot)
			}
			return
		}
		if rule.Action == "instance_ticket" {
			w.admitCriticalInstanceTicket(p, slot, rule, "")
			return
		}
	}
	w.cancelTrade(p, "item consumed")
	if item.Index == 0 {
		resyncUsedItem(s, p, slot)
		return
	}
	_, ok = w.items[item.Index]
	if !ok {
		log.Printf("[#%d] use rejected: item %d missing from server-side catalog", s.ID, item.Index)
		resyncUsedItem(s, p, slot)
		return
	}
	if !registered {
		log.Printf("[#%d] use rejected: item %d has no server-side EF_VOLATILE", s.ID, item.Index)
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		return
	}

	switch rule.Action {
	case "no_direct_use":
		w.useNoDirectItem(s, p, item, slot, "")

	case "celestial_capsule":
		w.useCelestialCapsule(s, p, item, slot)

	case "generic":
		// Unconfigured volatile fallback: retain state and item. Log all fields
		// needed to identify behavior when the rule is configured.
		log.Printf("[#%d] GENERIC VOLATILE code=%d item=%d src=%d/%d dst=%d/%d grid=(%d,%d) packetItem=%d",
			s.ID, code, item.Index, req.srcType, req.srcPos, req.dstType, req.dstPos,
			req.gridX, req.gridY, req.warpID)
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))

	default:
		log.Printf("[#%d] item %d volatile=%d action=%s has no active handler yet",
			s.ID, item.Index, code, rule.Action)
		s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
	}
}

func (w *World) applyRepliction(dest *model.Item, def model.ItemDef, sourceID uint16) (model.ReplictionBonus, error) {
	if sourceID == 6017 || sourceID == 6018 {
		if !isArmorSetPiece(def) || dest.Index >= 3500 && dest.Index <= 3507 {
			return model.ReplictionBonus{}, clientError("Repliction works only on defensive equipment.")
		}
		// Two existing byte effects store 320 without changing STRUCT_ITEM.
		// Replace options, as Repliction does, and preserve refinement/tint.
		effect := byte(2)
		if sourceID == 6018 {
			effect = 60
		}
		sancEffect, sancValue := byte(43), byte(0)
		for i := 0; i < 3; i++ {
			code := dest.Eff[2*i]
			if code == 43 || code >= 116 && code <= 125 {
				sancEffect, sancValue = code, dest.Eff[2*i+1]
				break
			}
		}
		dest.Eff = [6]byte{sancEffect, sancValue, effect, 160, effect, 160}
		return model.ReplictionBonus{Effect1: int(effect), Value1: 160, Effect2: int(effect), Value2: 160}, nil
	}
	rule, ok := w.volatiles.Repliction.Items[sourceID]
	if !ok {
		return model.ReplictionBonus{}, clientError("This repliction is not configured.")
	}
	pool := w.volatiles.Repliction.Pools[def.Pos]
	if len(pool) == 0 {
		return model.ReplictionBonus{}, clientError("Repliction works only on defensive equipment.")
	}
	if dest.Index >= 3500 && dest.Index <= 3507 {
		return model.ReplictionBonus{}, clientError("Repliction cannot be used on Cythera.")
	}
	if sanc := itemSanc(*dest); sanc > rule.MaxSanc {
		return model.ReplictionBonus{}, clientError("The refinement level is too high for this repliction.")
	}
	mobType := itemAbility(*dest, def, "EF_MOBTYPE")
	if mobType != 0 && mobType != 2 {
		return model.ReplictionBonus{}, clientError("This item type cannot receive Repliction.")
	}
	if itemAbility(*dest, def, "EF_ITEMLEVEL") != rule.ItemLevel {
		return model.ReplictionBonus{}, clientError("The repliction grade does not match the item.")
	}

	// Preserve refinement or tint regardless of its old effect slot.
	// An unrefined item receives EF_SANC +0, as in SetItemBonus2.
	sancEffect, sancValue := byte(0), byte(0)
	for id, name := range def.DynamicEffectNames {
		if name == "EF_SANC" {
			sancEffect = id
			break
		}
	}
	if sancEffect == 0 {
		return model.ReplictionBonus{}, clientError("EF_SANC is missing from ItemEffect.")
	}
	for i := 0; i < 3; i++ {
		effect := dest.Eff[i*2]
		if effect == sancEffect || (effect >= 116 && effect <= 125) {
			sancEffect, sancValue = effect, dest.Eff[i*2+1]
			break
		}
	}
	bonus := pool[w.intn(len(pool))]
	dest.Eff = [6]byte{
		sancEffect, sancValue,
		byte(bonus.Effect1), byte(bonus.Value1),
		byte(bonus.Effect2), byte(bonus.Value2),
	}
	return bonus, nil
}

// refineChance returns the configured chance for the current level.
// World.rollPercent uses a uniform 1..100 domain and success when roll <= chance.
// refinePowderChance decides whether a "refine" powder may act on an item at
// the given level. Below RefineMax it uses the native rate table. A +10 item
// can additionally reach +11 at RefineTenChance. Ordinary +9 equipment still
// requires Aylin; equipmentPowderChance handles the equipped-earring exception.
func refinePowderChance(level int, rule model.VolatileRule) (int, bool) {
	limit := rule.RefineMax
	if limit <= 0 || limit > 15 {
		limit = 15
	}
	if level < limit {
		return refineChance(level), true
	}
	if level == 10 && rule.RefineTenChance > 0 {
		return clampInt(rule.RefineTenChance, 0, 100), true
	}
	return 0, false
}

// earringPowderRefine reports the W2PP "Refinar brincos" branch: Lac
// (volatile 5) on the earring equipped in slot 8, at +9 or +10. W2PP
// _MSG_UseItem accepts rand()%100 <= 15 (16 outcomes) and destroys the earring
// on failure (BASE_ClearItem). Its +12..+15 extension is not imported: the
// server caps powder refinement at +11.
func earringPowderRefine(item model.Item, def model.ItemDef, destType, destPos uint32,
	powderCode int, rule model.VolatileRule) bool {
	level := itemSanc(item)
	return (level == 9 || level == 10) && powderCode == 5 && rule.RefineMax == 9 &&
		destType == placeEquip && destPos == 8 && def.Pos == 1<<8
}

// equipmentPowderChance applies a rule's fixed RefineChance to every step the
// rule allows; the earring keeps its breaking branch, which a 100% chance
// never reaches.
func equipmentPowderChance(item model.Item, def model.ItemDef, destType, destPos uint32,
	powderCode int, rule model.VolatileRule) (int, bool) {
	chance, allowed := 16, true
	if !earringPowderRefine(item, def, destType, destPos, powderCode, rule) {
		chance, allowed = refinePowderChance(itemSanc(item), rule)
	}
	if allowed && rule.RefineChance > 0 {
		chance = clampInt(rule.RefineChance, 0, 100)
	}
	return chance, allowed
}

func refineChance(sanc int) int {
	if sanc < 0 || sanc >= len(celestialRate) {
		return 0
	}
	return clampInt(celestialRate[sanc], 0, 100)
}

// destRefineTarget resolves the 0x373 DestType/DestPos refinement target.
// Only equipped items are allowed: the 7.48 client's SGrid:2324 permits Ori/Lac
// dragging only onto equipment. Inventory/cargo returns nil; refineItem asks
// the player to equip the target first.
func (w *World) destRefineTarget(p *Player, req useItemRequest) (*model.Item, uint32, uint32) {
	if req.dstType == placeEquip && req.dstPos < model.MaxEquipSlots &&
		clientEquipSlotSupported(byte(req.dstPos)) {
		return &p.Char.Equip[req.dstPos], req.dstType, req.dstPos
	}
	return nil, 0, 0
}

// destItemTarget accepts equipment or inventory for tinting. Exclude cargo:
// the client does not drag a consumable onto storage.
func (w *World) destItemTarget(p *Player, req useItemRequest) (*model.Item, uint32, uint32) {
	switch req.dstType {
	case placeEquip:
		if req.dstPos < model.MaxEquipSlots && clientEquipSlotSupported(byte(req.dstPos)) {
			return &p.Char.Equip[req.dstPos], req.dstType, req.dstPos
		}
	case placeInv:
		if int(req.dstPos) < len(p.Char.Inv) {
			return &p.Char.Inv[req.dstPos], req.dstType, req.dstPos
		}
	}
	return nil, 0, 0
}

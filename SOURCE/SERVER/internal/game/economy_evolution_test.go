package game

import (
	"encoding/binary"
	"fmt"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// The evolution profile changes characters. A character can become an item (a
// filled seal) and return, so characters and seals are also conserved.
const (
	economyFace       = uint16(21) // valid for each class offset
	economyCape       = uint16(3193)
	economyFame       = uint32(5000)
	economyLindyID    = uint16(1540)
	economyEhreID     = uint16(1549)
	economyKibitaID   = uint16(1541)
	economyMasterID   = uint16(1542)
	economySecretItem = uint16(5334)
	economySeals      = 6 // empty and filled seals of each holder
)

func TestEconomyEvolutionSimulation(t *testing.T) {
	runEconomySeeds(t, economyConfig{evolution: true}, 4)
}

func (e *economySimulation) addEvolution() {
	add := func(id, merchant uint16, name string) {
		npc := &Mob{ID: id, X: economyBaseX + id%5, Y: economyBaseY + 3, Def: &model.NPCDef{Name: name, Tipo: model.TipoNPC,
			Score: &model.Score{Merchant: uint32(merchant), MaxHP: 10, CurHP: 10}}}
		e.w.mobs = append(e.w.mobs, npc)
		e.w.mobsByID[npc.ID] = npc
		e.w.registerMobSpatial(npc)
	}
	add(economyLindyID, uint16(craftingMerchant), "Lindy")
	add(economyEhreID, uint16(craftingMerchant), "Ehre")
	add(economyKibitaID, 0, "Kibita")
	add(economyMasterID, 0, "Knight Leader")
	quest := &model.QuestDef{ID: 89, NPC: "Kibita", Repeatable: true}
	quest.Rewards.Citizenship = true
	e.w.questsByNPC = map[string]*model.QuestDef{model.NormalizeQuestNPC("Kibita"): quest}
	e.w.charSpawn = model.CharacterSpawn{X: economyBaseX, Y: economyBaseY}
	e.w.channel = 1
	e.evolved = map[string]bool{}
	e.w.charNames = map[string]struct{}{normalizeCharacterNameKey("Occupied"): {}}
	for i := range economyPlayers {
		e.w.charNames[normalizeCharacterNameKey(fmt.Sprintf("Economy%02d", i))] = struct{}{}
	}
}

// prepareEvolution gives each account one character stage.
func (e *economySimulation) prepareEvolution(i int, account *model.Account, item func(uint16, byte) model.Item) {
	char := &account.Chars[0]
	char.Gold = max(char.Gold, 1_000_000_000)
	char.Citizenship = 1
	char.Equip[0], char.Equip[model.CapeSlot] = item(economyFace, 0), item(economyCape, 0)
	level := func(evolution string, value uint32) { char.Evolution, char.Score.Level = evolution, value }
	switch i {
	case 0, 1, 2:
		for k := range economySeals {
			account.Cargo[40+k] = item(model.CelestialSealItem, 0)
			if k%3 != 0 {
				continue
			}
			id := uint16(k + 1)
			seal := model.NewCelestialSeal(item(model.CelestialSealItem, 0).UID, id)
			char.Inv[40+k] = seal
			source := fmt.Sprintf("%032x", 0xD000+100*i+k)
			sealed := model.Char{UID: source, Name: fmt.Sprintf("Sealed%d%d", i, k), Class: 1, Evolution: "celestial",
				Score: &model.Score{Version: model.ScoreVersion, Level: 190, Str: 1000}}
			sealed.Equip[0], sealed.Equip[model.CapeSlot] = item(economyFace+1, 0), item(economyCape, 0)
			markCelestialFace(&sealed.Equip[0], "celestial")
			account.CelestialCapsules = append(account.CelestialCapsules, model.CelestialCapsule{ID: id, ItemUID: seal.UID,
				SourceUID: source, Character: sealed, CreatedUnix: 1})
		}
	case 3:
		level(archEvolution, archLockLevel355)
	case 4:
		level(archEvolution, archLockLevel370)
		char.ArchLevel355 = true
	case 5:
		level(archEvolution, 399)
		char.ArchMortalLevel = model.CelestialMinimumMortalLevel
	case 6, 7:
		level("celestial", 130)
		char.CelestialArchTier = 5
		markCelestialFace(&char.Equip[0], "celestial")
	default:
		level("", kibitaSoulSkillLevel)
	}
}

// need supplies the items that the first character does not carry. It reports
// whether they are all present and gives their slots.
func (e *economySimulation) need(i int, items ...model.Item) ([]int, bool) {
	p := e.players[i]
	used := map[int]bool{}
	var slots []int
	var missing []model.Item
	for _, want := range items {
		slot := -1
		for k, have := range p.Char.Inv[:model.PlayerCarrySlots] {
			if !used[k] && have.Index == want.Index && have.Eff == want.Eff {
				slot = k
				break
			}
		}
		if slot < 0 {
			missing = append(missing, want)
			continue
		}
		used[slot], slots = true, append(slots, slot)
	}
	if len(missing) != 0 {
		e.supply(i, missing)
		return nil, false
	}
	return slots, true
}

func (e *economySimulation) twice(i int, action string, b []byte) {
	e.send(i, action, b)
	if e.rng.Intn(2) == 0 {
		e.send(i, action+" repeat", b)
	}
}

func (e *economySimulation) lindy(i int) {
	want := []model.Item{amountOf(3448, 10), amountOf(3448, 10), {Index: 4127}, {Index: 413}, {Index: 413}, {Index: 413}, {Index: 413}}
	slots, ready := e.need(i, want...)
	if !ready {
		return
	}
	b := e.packet(wire.OpCombineLindy, e.players[i], combinePacketSize)
	for k := range combineSlots {
		b[76+k] = 0xFF
	}
	for k, slot := range slots {
		wire.PutItem(b, 12+k*8, e.players[i].Char.Inv[slot])
		b[76+k] = byte(slot)
	}
	e.twice(i, "lindy", b)
}

// stone asks for the terms of a Celestial stone and accepts them.
func (e *economySimulation) stone(i int, index uint16, extra ...model.Item) {
	p := e.players[i]
	slots, ready := e.need(i, append([]model.Item{{Index: index}}, extra...)...)
	if !ready {
		return
	}
	b := e.packet(wire.OpCelestialDecision, p, wire.CelestialDecisionSize)
	b[12], b[14], b[16] = 1, byte(slots[0]), 42
	e.send(i, "stone terms", b)
	if p.celestialQuote == nil {
		return
	}
	b[13], b[16] = 1, 0
	copy(b[20:], p.celestialQuote.token[:])
	e.twice(i, "stone", b)
}

// purify risks one Blessed Refinement for two Sapphires and experience.
func (e *economySimulation) purify(i int) {
	p := e.players[i]
	slots, ready := e.need(i, model.Item{Index: 697}, model.Item{Index: 697}, model.Item{Index: 3338})
	if !ready {
		return
	}
	if !e.w.criticalPlayerReserved(p) {
		p.Char.Exp = max(p.Char.Exp, 5_000_000)
	}
	b := e.packet(wire.OpCombineEhre, p, combinePacketSize)
	for k := range combineSlots {
		b[76+k] = 0xFF
	}
	for k, slot := range slots {
		wire.PutItem(b, 12+k*8, p.Char.Inv[slot])
		b[76+k] = byte(slot)
	}
	e.twice(i, "purify", b)
}

func (e *economySimulation) switchForm(i int) {
	if slots, ready := e.need(i, model.Item{Index: mysteriousStoneItem}); ready {
		b := e.packet(wire.OpUseItem, e.players[i], 36)
		b[12], b[16] = placeInv, byte(slots[0])
		e.twice(i, "switch", b)
	}
}

// exchange clicks an NPC that shows a price, and accepts it.
func (e *economySimulation) exchange(i int, npc uint16, action string) {
	p := e.players[i]
	e.click(i, npc, action+" terms")
	if !e.online(i) || p.kibitaQuote == nil {
		return
	}
	b := e.packet(wire.OpKibitaConfirm, p, wire.KibitaConfirmSize)
	binary.LittleEndian.PutUint16(b[12:], wire.KibitaQuoteVersion)
	b[14] = p.kibitaQuote.data.Action
	binary.LittleEndian.PutUint16(b[16:], npc)
	copy(b[20:], p.kibitaQuote.data.Token[:])
	e.twice(i, action, b)
}

// extract turns a filled seal into a character of the account.
func (e *economySimulation) extract(i int) {
	p := e.players[i]
	for slot, item := range p.Char.Inv[:model.PlayerCarrySlots] {
		if _, filled := model.CelestialSealID(item); !filled {
			continue
		}
		b := e.packet(wire.OpSealSelectionV1, p, 28)
		b[12], b[13], b[16] = 1, byte(slot), 7
		wire.PutItem(b, 20, item)
		e.send(i, "seal terms", b)
		if p.sealSelection.token == 0 {
			return
		}
		e.requests++
		name := []byte("Soul")
		for n := e.requests; n != 0; n /= 26 {
			name = append(name, byte('a'+n%26))
		}
		if e.rng.Intn(4) == 0 {
			name = []byte("Occupied") // another account uses this name
		}
		b = append(putoutSealPacket(placeInv, uint32(slot), economyBaseX, economyBaseY, string(name)), make([]byte, 8)...)
		copy(b, e.packet(wire.OpSealExtractV1, p, 60)[:12])
		binary.LittleEndian.PutUint64(b[52:], p.sealSelection.token)
		e.twice(i, "extract", b)
		return
	}
}

// seal moves an empty seal from the cargo to the extracted character and uses
// it. The character then becomes a filled seal.
func (e *economySimulation) seal(i int) {
	p := e.players[i]
	if !e.online(i) || e.w.criticalPlayerReserved(p) {
		return
	}
	empty := func(items []model.Item) int {
		for slot, item := range items {
			if _, filled := model.CelestialSealID(item); item.Index == model.CelestialSealItem && !filled {
				return slot
			}
		}
		return -1
	}
	slot := empty(p.Char.Inv[:model.PlayerCarrySlots])
	if slot < 0 {
		from := empty(p.Account.Cargo[:model.PlayerCargoSlots])
		if from < 0 {
			return
		}
		b := e.packet(wire.OpSwapItem, p, 20)
		b[12], b[13], b[14], b[15] = placeStorage, byte(from), placeInv, 0
		binary.LittleEndian.PutUint32(b[16:], uint32(e.bank.ID))
		e.send(i, "seal move", b)
		if slot = empty(p.Char.Inv[:model.PlayerCarrySlots]); slot < 0 {
			return
		}
	}
	b := e.packet(wire.OpUseItem, p, 36)
	b[12], b[16] = placeInv, byte(slot)
	e.twice(i, "seal", b)
}

func (e *economySimulation) clear(i int) {
	b := wire.MessageWhisper(e.players[i].ID, "limparinv", "", 0)
	e.twice(i, "clear", b)
}

func (e *economySimulation) evolve(i int) string {
	p := e.players[i]
	if p.CharSlot != 0 {
		if e.rng.Intn(4) == 0 {
			e.disconnect(i)
			return "disconnect"
		}
		e.seal(i)
		return "seal"
	}
	if !e.w.criticalPlayerReserved(p) && !e.w.criticalTradeReserved(p) {
		p.SpecialCoins = map[string]uint32{fameCounter: economyFame}
	}
	if e.rng.Intn(200) == 0 {
		e.clear(i)
		return "clear"
	}
	if e.rng.Intn(4) == 0 {
		stones := make([]model.Item, sephiraStoneCount)
		for k := range stones {
			stones[k] = model.Item{Index: uint16(sephiraFirstStone + k)}
		}
		if _, ready := e.need(i, stones...); ready {
			e.exchange(i, economyMasterID, "sefirot")
		}
		return "sefirot"
	}
	switch i {
	case 0, 1, 2:
		e.extract(i)
		return "extract"
	case 3, 4:
		e.lindy(i)
		return "lindy"
	case 5:
		e.stone(i, idealStoneItem)
	case 6, 7:
		switch {
		case p.Char.AlternateCelestial == nil && e.rng.Intn(2) == 0:
			e.wearSefirot(i)
			e.stone(i, idealStoneItem)
		case p.Char.AlternateCelestial != nil && e.rng.Intn(2) == 0:
			e.switchForm(i)
		case e.rng.Intn(3) == 0:
			e.purify(i)
			return "purify"
		default:
			e.stone(i, furyStoneItem)
		}
	default:
		if _, ready := e.need(i, model.Item{Index: economySecretItem}); ready {
			e.exchange(i, economyKibitaID, "soul")
		}
		return "soul"
	}
	return "stone"
}

// wearSefirot equips the class Sefirot through the ordinary move packet.
func (e *economySimulation) wearSefirot(i int) {
	p := e.players[i]
	if p.Char.Equip[sefirotSlot].Index != 0 {
		return
	}
	if slots, ready := e.need(i, model.Item{Index: sefirotFirstItem + 1}); ready {
		b := e.packet(wire.OpSwapItem, p, 20)
		b[12], b[13], b[14], b[15] = placeInv, byte(slots[0]), placeEquip, sefirotSlot
		binary.LittleEndian.PutUint32(b[16:], uint32(e.bank.ID))
		e.send(i, "wear", b)
	}
}

// declareEvolution lists the permitted results of one packet. Each account
// makes a one-time change once.
func (e *economySimulation) declareEvolution(i int, pkt []byte) (string, func(economyDelta) bool) {
	is := func(delta economyDelta, gold int64, changes ...int64) bool {
		want := economyDelta{gold: gold, items: map[uint16]int64{}}
		for k := 0; k < len(changes); k += 2 {
			index := uint16(changes[k])
			if want.items[index] += changes[k+1]; want.items[index] == 0 {
				delete(want.items, index)
			}
		}
		return delta.equal(want)
	}
	once := func(name string, ok bool) bool {
		key := fmt.Sprintf("%s %d", name, i)
		ok = ok && !e.evolved[key]
		e.evolved[key] = e.evolved[key] || ok
		return ok
	}
	cape := func(tier model.KingdomCapeTier) int64 {
		index, _ := model.KingdomCapeAtTier(tier, model.KingdomNeutral)
		return int64(index)
	}
	ideal, fury, mystery := int64(idealStoneItem), int64(furyStoneItem), int64(mysteriousStoneItem)
	old := int64(economyCape)
	switch wire.ParseHeader(pkt).Type {
	case wire.OpCombineEhre:
		return "purify", func(delta economyDelta) bool {
			return (i == 6 || i == 7) && (is(delta, 0, 697, -2) || is(delta, 0, 697, -2, 3338, -1))
		}
	case wire.OpCombineLindy:
		return "lindy", func(delta economyDelta) bool {
			if i == 3 {
				return once("lindy", is(delta, 0, 3448, -20, 4127, -1, 413, -4, old, -1, cape(model.CapeTierElite), 1))
			}
			return i == 4 && once("lindy", is(delta, 0, 3448, -20, 4127, -1, 413, -4))
		}
	case wire.OpCelestialDecision:
		return "stone", func(delta economyDelta) bool {
			switch i {
			case 5:
				return once("ascend", is(delta, 0, ideal, -1, int64(celestialCytheraForTier(5)), 1, old, -1, cape(model.CapeTierMaster), 1))
			case 6, 7:
				return once("sub", is(delta, 0, ideal, -1, sefirotFirstItem+1, -1, mystery, 10, int64(economyFace+1), 1)) ||
					is(delta, 0, fury, -1) ||
					once("fury", is(delta, 0, fury, -1, int64(celestialCytheraForTier(5)), 1))
			}
			return false
		}
	case wire.OpKibitaConfirm:
		if pkt[14] == wire.KibitaActionSefirot {
			return "sefirot", func(delta economyDelta) bool {
				changes := []int64{sefirotFirstItem, 1}
				for k := range int64(sephiraStoneCount) {
					changes = append(changes, sephiraFirstStone+k, -1)
				}
				return is(delta, -sefirotGoldCost, changes...)
			}
		}
		return "soul", func(delta economyDelta) bool {
			return i >= 8 && once("soul", is(delta, 0, int64(economySecretItem), -1, old, -1, cape(model.CapeTierHero), 1))
		}
	case wire.OpSealExtractV1:
		// The capsule already owns the face and the cape of the character.
		return "extract", func(delta economyDelta) bool { return is(delta, 0, int64(model.CelestialSealItem), -1) }
	case wire.OpMessageWhisper:
		return "clear", func(delta economyDelta) bool {
			for _, units := range delta.items {
				if units > 0 {
					return false
				}
			}
			return delta.gold == 0
		}
	}
	return "", nil
}

// unpaidForm finds a change of the Celestial form that consumed no stone.
func (e *economySimulation) unpaidForm(before, now economyCount) error {
	for i, form := range now.forms {
		if i != 6 && i != 7 || form == before.forms[i] || before.forms[i] == "" {
			continue
		}
		if now.owned[i][mysteriousStoneItem] != before.owned[i][mysteriousStoneItem]-1 {
			return fmt.Errorf("%s changed its form without a stone", e.names[i])
		}
		e.switched++
	}
	return nil
}

// checkSouls compares the characters and the seals of the durable accounts.
func (e *economySimulation) checkSouls() error {
	souls, capsules := 0, 0
	for _, name := range e.names {
		account := e.st.load(name)
		seals := map[string]uint16{}
		collect := func(items []model.Item) {
			for _, item := range items {
				if id, filled := model.CelestialSealID(item); filled {
					seals[item.UID] = id
				}
			}
		}
		collect(account.Cargo[:])
		for c := range account.Chars {
			if account.Chars[c].Name != "" {
				souls++
			}
			collect(account.Chars[c].Inv[:])
		}
		if len(seals) != len(account.CelestialCapsules) {
			return fmt.Errorf("%s has %d filled seal(s) and %d sealed character(s)", name, len(seals), len(account.CelestialCapsules))
		}
		capsules += len(account.CelestialCapsules)
		for _, capsule := range account.CelestialCapsules {
			souls++
			if seals[capsule.ItemUID] != capsule.ID {
				return fmt.Errorf("sealed character %d of %s has no seal", capsule.ID, name)
			}
		}
	}
	if e.souls == 0 {
		e.souls, e.capsules = souls, capsules
	}
	e.sealed += max(0, capsules-e.capsules)
	e.released += max(0, e.capsules-capsules)
	e.capsules = capsules
	if souls != e.souls {
		return fmt.Errorf("the number of characters changed from %d to %d", e.souls, souls)
	}
	return nil
}

// economyEvolutionActions gives the required changes of one session.
var economyEvolutionActions = map[string]int{"sefirot": 20, "stone": 5, "lindy": 1, "purify": 1, "soul": 1, "extract": 1, "clear": 1}

func (e *economySimulation) evolutionActivity() error {
	for action, least := range economyEvolutionActions {
		if e.settled[action] < least {
			return fmt.Errorf("evolution %q changed the economy %d time(s) in %d steps: %v", action, e.settled[action], e.cfg.steps, e.settled)
		}
	}
	if e.sealed < 1 || e.released < 2 || e.switched < 1 {
		return fmt.Errorf("sealed=%d released=%d switched=%d character(s): %v", e.sealed, e.released, e.switched, e.settled)
	}
	return nil
}

func economyStart(evolution bool) time.Time {
	hour := 12
	if evolution {
		hour = 21
	}
	return time.Date(2026, 12, 22, hour, 0, 0, 0, time.UTC)
}

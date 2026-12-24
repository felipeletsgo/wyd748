package game

import (
	"encoding/binary"
	"log"
	"strings"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

const (
	capsuleGridLimit = uint16(4096)
	maxCapsuleName   = 12
)

func celestialEvolution(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "celestial", "subcelestial":
		return true
	default:
		return false
	}
}

func (w *World) capsuleByID(account *model.Account, id uint16) (*model.CelestialCapsule, int) {
	if account == nil || id == 0 {
		return nil, -1
	}
	for i := range account.CelestialCapsules {
		if account.CelestialCapsules[i].ID == id {
			return &account.CelestialCapsules[i], i
		}
	}
	return nil, -1
}

func accountOwnsCapsuleSeal(account *model.Account, capsule *model.CelestialCapsule) bool {
	if account == nil || capsule == nil {
		return false
	}
	matches := 0
	check := func(item model.Item) {
		if item.UID != capsule.ItemUID {
			return
		}
		if id, ok := model.CelestialSealID(item); ok && id == capsule.ID {
			matches++
		}
	}
	for i := 0; i < model.PlayerCargoSlots; i++ {
		check(account.Cargo[i])
	}
	for charIndex := range account.Chars {
		if account.Chars[charIndex].Name == "" {
			continue
		}
		for slot := 0; slot < model.PlayerCarrySlots; slot++ {
			check(account.Chars[charIndex].Inv[slot])
		}
	}
	return matches == 1
}

func nextCelestialCapsuleID(account *model.Account) (uint16, bool) {
	if account == nil {
		return 0, false
	}
	used := make(map[uint16]struct{}, len(account.CelestialCapsules))
	for _, capsule := range account.CelestialCapsules {
		used[capsule.ID] = struct{}{}
	}
	for n := 1; n <= 65535; n++ {
		id := uint16(n)
		if _, exists := used[id]; !exists {
			return id, true
		}
	}
	return 0, false
}

func firstCargoSlot(account *model.Account) int {
	if account == nil {
		return -1
	}
	for i := 0; i < model.PlayerCargoSlots; i++ {
		if account.Cargo[i].Index == 0 {
			return i
		}
	}
	return -1
}

func validCapsuleCharacterName(name string) bool {
	return len(name) >= 4 && len(name) <= maxCapsuleName && validCharacterName(name)
}

func capsuleInfoFor(capsule *model.CelestialCapsule) wire.CapsuleInfoData {
	var info wire.CapsuleInfoData
	if capsule == nil || capsule.Character.Score == nil {
		return info
	}
	ch := &capsule.Character
	e := ch.Score
	info.Class = capsuleDisplayClass(ch)
	info.Level = clampCapsuleStat(e.Level)
	info.Str = clampCapsuleStat(e.Str)
	info.Int = clampCapsuleStat(e.Int)
	info.Dex = clampCapsuleStat(e.Dex)
	info.Con = clampCapsuleStat(e.Con)
	info.Mastery[0] = clampCapsuleStat(e.Mastery[0])
	info.Mastery[1] = clampCapsuleStat(e.Mastery[1])
	info.Skill = capsuleSkillSummary(ch.Class, ch.LearnedSkill)
	// The 7.48 client reads Quest as four cumulative nibbles. A Celestial
	// character completes the Arch chain by owning all four crystals.
	if ch.ArchCrystals >= 4 {
		info.Quest = 0x1000
	}
	return info
}

func capsuleDisplayClass(ch *model.Char) uint16 {
	if ch == nil {
		return 0
	}
	celestialClass := ch.Class
	if ch.AlternateCelestial == nil {
		return uint16(celestialClass) * 10
	}
	subClass := ch.AlternateCelestial.Class
	if strings.EqualFold(strings.TrimSpace(ch.Evolution), "subcelestial") {
		celestialClass, subClass = ch.AlternateCelestial.Class, ch.Class
	}
	// The UI decodes C*10+(S+6) as "SubCelestial [Celestial]".
	return uint16(celestialClass)*10 + uint16(subClass) + 6

}

func capsuleSkillSummary(class byte, learned uint32) [9]uint16 {
	var result [9]uint16
	for branch := 0; branch < 3; branch++ {
		var learnedInBranch []uint16
		for local := branch * 8; local < branch*8+8; local++ {
			if learned&(uint32(1)<<local) != 0 {
				learnedInBranch = append(learnedInBranch, uint16(int(class)*24+local))
			}
		}
		if len(learnedInBranch) > 3 {
			learnedInBranch = learnedInBranch[len(learnedInBranch)-3:]
		}
		for slot, skill := range learnedInBranch {
			if skill == 0 {
				skill = wire.CapsuleSkillZero
			}
			result[branch*3+slot] = skill
		}
	}
	return result
}

func clampCapsuleStat(value uint32) uint16 {
	const maxClientShort = uint32(32767)
	if value > maxClientShort {
		return uint16(maxClientShort)
	}
	return uint16(value)
}

// useCelestialCapsule implements the _MSG_UseItem.cpp branch WYD 7.48 reserves
// for an empty Spirit's Seal. The character leaves the world only after the
// transaction commits: on failure, item, character and charstate stay intact.
func (w *World) useCelestialCapsule(s *net.Session, p *Player, item *model.Item, slot byte) {
	resend := func() {
		if p != nil && p.ID != 0 && item != nil {
			s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
		}
	}
	if p == nil || p.Account == nil || p.Char == nil || item == nil ||
		item.Index != model.CelestialSealItem || item.Eff[0] != 0 {
		resend()
		return
	}
	if !celestialEvolution(p.Char.Evolution) {
		resend()
		s.Send(wire.MessagePanel(w.msg("_WG_Only_Celestial_Can_Use_Empty_Spirits")))
		return
	}
	if p.Char.UID == "" || p.Char.Score == nil {
		resend()
		return
	}
	if w.characterHoldsGuildMembership(p.Account, p.CharSlot, p.Char) {
		resend()
		s.Send(wire.MessagePanel(w.msg("_WG_Leave_Guild_Before_Sealing")))
		return
	}
	for _, carried := range p.Char.Inv[:model.PlayerCarrySlots] {
		if _, filled := model.CelestialSealID(carried); filled {
			resend()
			s.Send(wire.MessagePanel(w.msg("_WG_Move_Filled_Spirits_Seals_To_Cargo")))
			return
		}
	}
	for _, capsule := range p.Account.CelestialCapsules {
		if capsule.SourceUID == p.Char.UID {
			resend()
			s.Send(wire.MessagePanel(w.msg("_WG_Character_Already_Sealed")))
			return
		}
	}
	if characterHasCapsuleAssets(p.Char, int(slot)) {
		resend()
		s.Send(wire.MessagePanel(w.msgFor(p, "_WG_Move_Items_Gold_To_Cargo")))
		return
	}
	if w.criticalGuildIDReserved(0) || w.criticalGuildMemberReserved(p.Char.Name) ||
		w.hasPendingCelestialSealRewards(p.Char.UID) {
		resend()
		s.Send(wire.MessagePanel(w.msgFor(p, "_WG_Pending_Rewards_Before_Sealing")))
		return
	}
	id, ok := nextCelestialCapsuleID(p.Account)
	if !ok {
		resend()
		s.Send(wire.MessagePanel(w.msg("_WG_No_Capsule_Identifiers_Available")))
		return
	}
	seal, err := materializeItem(model.NewCelestialSeal("", id))
	if err != nil {
		resend()
		return
	}
	cargoSlot := firstCargoSlot(p.Account)
	if cargoSlot < 0 {
		resend()
		s.Send(wire.MessagePanel(w.msg("_WG_Cargo_Full")))
		return
	}

	charSlot := p.CharSlot
	oldName := p.Char.Name
	if charSlot < 0 || charSlot >= len(p.Account.Chars) {
		resend()
		return
	}
	releasesName := !accountUsesNameExcludingSlot(p.Account, charSlot, oldName)
	var nameClaim *criticalNameClaim
	if w.criticalWrites != nil && releasesName {
		claim, claimed := w.claimCharacterName(oldName)
		if !claimed {
			resend()
			s.Send(wire.MessagePanel(w.msg("_WG_Character_Could_Not_Sealed")))
			return
		}
		nameClaim = &criticalNameClaim{claim: claim, release: true}
	}
	images := criticalPreimages(p)
	oldChar := cloneCharacterState(p.Char)
	oldChars := append([]model.Char(nil), p.Account.Chars...)
	oldCargo := p.Account.Cargo
	oldCapsules := append([]model.CelestialCapsule(nil), p.Account.CelestialCapsules...)
	sealedCharacter := cloneCharacterState(p.Char)
	// Timed affects are session state, not progression. The native capsule file
	// stores the character snapshot but does not keep active server timers.
	sealedCharacter.Affects = [16]model.Affect{}
	sealedCharacter.RuntimeScore = nil
	sealedCharacter.ArchMortalUID = ""
	sealedCharacter.X, sealedCharacter.Y = w.charSpawn.X, w.charSpawn.Y
	consumeOne(&sealedCharacter.Inv[slot])
	p.Account.CelestialCapsules = append(p.Account.CelestialCapsules, model.CelestialCapsule{
		ID: id, ItemUID: seal.UID, SourceUID: p.Char.UID, Character: sealedCharacter,
		CreatedUnix: w.now().Unix(),
	})
	p.Account.Cargo[cargoSlot] = seal
	p.Account.Chars[charSlot] = model.Char{}
	publishSeal := func() {
		if !w.transactionalCharacterNames() && w.charNames != nil && !accountUsesName(p.Account, oldName) {
			delete(w.charNames, normalizeCharacterNameKey(oldName))
		}
		// The persisted slot is empty; teardown still needs the old character
		// to close shop, trade, party and summons with the right identity.
		p.Char = &oldChar
		w.returnToCharacterSelectionAfterCommittedChange(p, "Celestial sealing")
		if !s.IsClosed() {
			s.Send(wire.MessagePanel(w.msg("_WG_Celestial_Character_Sealed_Successfully")))
		}
		log.Printf("[#%d] Celestial %q sealed id=%d cargo=%d", s.ID, oldName, id, cargoSlot)
	}
	if w.criticalWrites != nil {
		// The cleared slot and the deleted sidecar commit together.
		err := w.queueCriticalLiveMutation("Celestial sealing", images, publishSeal, criticalLiveMutationOptions{
			character:             &criticalCharacterState{uid: oldChar.UID},
			nameClaim:             nameClaim,
			removeActiveCharacter: true,
			leavesWorld:           true,
			reject: func() {
				if !s.IsClosed() {
					resend()
					s.Send(wire.MessagePanel(w.msg("_WG_Character_Could_Not_Sealed")))
				}
			},
		})
		if err != nil {
			log.Printf("[#%d] Celestial sealing admission rejected: %v", s.ID, err)
			resend()
		}
		return
	}
	if err := w.saveAccountAndCharStateForUID(p.Account, oldChar.UID, nil); err != nil {
		p.Account.Chars = oldChars
		p.Account.Cargo = oldCargo
		p.Account.CelestialCapsules = oldCapsules
		p.Char = &p.Account.Chars[charSlot]
		log.Printf("[#%d] Celestial sealing canceled: %v", s.ID, err)
		resend()
		return
	}
	publishSeal()
}

type putoutSealRequest struct {
	sourceType, sourcePos uint32
	destType, destPos     uint32
	gridX, gridY          uint16
	warpID                uint16
	name                  string
}

func parsePutoutSealRequest(pkt []byte) (putoutSealRequest, bool) {
	if len(pkt) != 52 {
		return putoutSealRequest{}, false
	}
	req := putoutSealRequest{
		sourceType: binary.LittleEndian.Uint32(pkt[12:16]),
		sourcePos:  binary.LittleEndian.Uint32(pkt[16:20]),
		destType:   binary.LittleEndian.Uint32(pkt[20:24]),
		destPos:    binary.LittleEndian.Uint32(pkt[24:28]),
		gridX:      binary.LittleEndian.Uint16(pkt[28:30]),
		gridY:      binary.LittleEndian.Uint16(pkt[30:32]),
		warpID:     binary.LittleEndian.Uint16(pkt[32:34]),
		name:       cstr(pkt[34:50]),
	}
	return req, true
}

// onCapsuleInfo answers the hover of item 3443. The ID comes from the two
// EF_VALUE bytes; a client-claimed index is never accepted without checking the
// item and the snapshot persisted on the account.
func (w *World) onCapsuleInfo(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || p.Account == nil || !p.InWorld || len(pkt) != 16 {
		return
	}
	id := uint16(binary.LittleEndian.Uint32(pkt[12:16]))
	capsule, _ := w.capsuleByID(p.Account, id)
	if capsule == nil || !accountOwnsCapsuleSeal(p.Account, capsule) {
		return
	}
	s.Send(wire.CNFCapsuleInfo(uint16(s.ID), id, capsuleInfoFor(capsule)))
}

func characterHasCapsuleAssets(ch *model.Char, consumedSlot int) bool {
	if ch == nil {
		return false
	}
	if ch.Gold != 0 {
		return true
	}
	for i, eq := range ch.Equip {
		if i != 0 && i != model.CapeSlot && eq.Index != 0 {
			return true
		}
	}
	if consumedSlot >= len(ch.Inv) {
		return true
	}
	for i, inv := range ch.Inv {
		if inv.Index == 0 {
			continue
		}
		if consumedSlot >= 0 && i == consumedSlot &&
			inv.Index == model.CelestialSealItem && inv.Eff[0] == 0 &&
			itemStackAmount(inv) == 1 {
			if _, filled := model.CelestialSealID(inv); !filled {
				continue
			}
		}
		return true
	}
	return false
}

func (w *World) hasPendingCelestialSealRewards(uid string) bool {
	uid = strings.TrimSpace(uid)
	if w == nil || uid == "" {
		return false
	}
	// The live view supersedes its saved copy. Other channels can retain
	// medals even when their worlds are not hosted by this process.
	if registry := w.guilds; registry != nil {
		if hasTowerMedal(registry.Wars.Medals, uid) {
			return true
		}
		active := max(registry.ActiveWarChannel, 1)
		for channel, wars := range registry.ChannelWars {
			if channel != active && hasTowerMedal(wars.Medals, uid) {
				return true
			}
		}
	}
	for _, channel := range w.channelWorlds() {
		if channel != nil && channel.blocksSealForRewards(uid) {
			return true
		}
	}
	return false
}

func hasTowerMedal(claims []model.WarMedalClaim, uid string) bool {
	for _, claim := range claims {
		if strings.TrimSpace(claim.CharacterUID) == uid {
			return true
		}
	}
	return false
}

func (w *World) blocksSealForRewards(uid string) bool {
	// Whole writes and the deferred reward row can change claim ownership.
	// A frozen claim remains visible until its runtime write is acknowledged.
	if w.criticalInstanceRuntimeReserved("") {
		return true
	}
	if w.guilds != nil {
		// Co-hosted channels share the registry. Read inactive channels without
		// switching the actor or replacing the live view with its older copy.
		wars := &w.guilds.Wars
		if active := w.guilds.ActiveWarChannel; active != 0 && w.channel != 0 && w.channel != active {
			stored := w.guilds.ChannelWars[w.channel]
			wars = &stored
		}
		// The cutoff survives guild departure before the finish write starts.
		round, cutoff := &wars.Tower, &w.towerDeadline
		if !round.Finished && round.Day != "" && cutoff.day == round.Day &&
			cutoff.channel == w.channel && cutoff.end.Equal(round.EndsAt) {
			for _, candidate := range cutoff.participants {
				if candidate.kingdom == round.Kingdom && strings.TrimSpace(candidate.claim.CharacterUID) == uid {
					return true
				}
			}
		}
	}
	if len(w.runeTrackRewards[uid]) != 0 {
		return true
	}
	for _, claim := range w.hellGateRewards {
		if strings.TrimSpace(claim.CharacterUID) == uid {
			return true
		}
	}
	for _, inst := range w.itemInstances {
		if inst == nil {
			continue
		}
		for _, claim := range inst.HellGatePendingRewards {
			if strings.TrimSpace(claim.CharacterUID) == uid {
				return true
			}
		}
	}
	return false
}

// onPutoutSeal ports _MSG_PutoutSeal. The extracted character is created in a
// free account slot and keeps face/cape and Celestial progression, but loses
// equipment, carry, gold and guild as in the native DBSrv.
func (w *World) onPutoutSeal(s *net.Session, pkt []byte) {
	w.extractSelectedSeal(s, pkt, sealSelection{})
}

func (w *World) extractSelectedSeal(s *net.Session, pkt []byte, selection sealSelection) {
	p := w.players[s]
	if p == nil || p.Account == nil || p.Char == nil || !p.InWorld ||
		playerCurHP(p.Char) == 0 {
		return
	}
	// DBSrv closes any trade before touching the seal. Besides reproducing the
	// native flow, this prevents the same item from being reserved by a trade
	// window and the extraction at the same time.
	if p.Trade != nil && p.Trade.invitation.session != nil {
		w.cancelTrade(p, "invitation superseded")
	}
	if p.Trade != nil {
		w.cancelTrade(p, "Celestial extraction")
		return
	}
	req, ok := parsePutoutSealRequest(pkt)
	if !ok || req.gridX >= capsuleGridLimit || req.gridY >= capsuleGridLimit ||
		(req.sourceType != placeInv && req.sourceType != placeStorage) {
		return
	}
	var maxSource uint32 = model.PlayerCarrySlots
	if req.sourceType == placeStorage {
		maxSource = model.PlayerCargoSlots
	}
	if req.sourcePos >= maxSource {
		return
	}
	if req.sourceType == placeStorage && !w.nearCargoNPC(p) {
		s.Send(wire.MessagePanel(w.msg("_WG_Open_Cargo_Near_Cargo_Keeper_First")))
		return
	}
	source := playerSlotOf(p, byte(req.sourceType), byte(req.sourcePos))
	if source == nil || source.Index != model.CelestialSealItem {
		s.Send(wire.MessagePanel(w.msg("_WG_Not_Spirits_Seal")))
		return
	}
	id, ok := model.CelestialSealID(*source)
	if !ok || source.UID == "" {
		s.Send(wire.MessagePanel(w.msg("_WG_Spirits_Seal_Empty_Or_Invalid")))
		return
	}
	capsule, capsuleIndex := w.capsuleByID(p.Account, id)
	if capsule == nil || capsule.ItemUID != source.UID || !accountOwnsCapsuleSeal(p.Account, capsule) {
		s.Send(wire.MessagePanel(w.msg("_WG_Spirits_Seal_Data_Unavailable")))
		return
	}
	if characterHasCapsuleAssets(&capsule.Character, -1) {
		s.Send(wire.MessagePanel(w.msgFor(p, "_WG_Spirits_Seal_Recovery_Required")))
		return
	}
	if !validCapsuleCharacterName(req.name) {
		s.Send(wire.MessagePanel(w.msgFor(p, "_WG_Invalid_Character_Name")))
		w.retrySealName(p, selection)
		return
	}
	if accountUsesName(p.Account, req.name) {
		s.Send(wire.MessagePanel(w.msgFor(p, "_WG_Character_Name_Already_Use")))
		w.retrySealName(p, selection)
		return
	}
	taken, err := w.characterNameTaken(req.name)
	if err != nil || taken {
		s.Send(wire.MessagePanel(w.msgFor(p, "_WG_Character_Name_Already_Use")))
		w.retrySealName(p, selection)
		return
	}
	newSlot := -1
	for i := 0; i < maxCharactersPerAccount; i++ {
		if i >= len(p.Account.Chars) || p.Account.Chars[i].Name == "" {
			newSlot = i
			break
		}
	}
	if newSlot < 0 {
		s.Send(wire.MessagePanel(w.msg("_NN_NoEmptySlot")))
		return
	}
	newUID, err := model.NewCharacterUID()
	if err != nil {
		return
	}
	created := cloneCharacterState(&capsule.Character)
	created.UID, created.Name = newUID, req.name
	created.ArchMortalUID = ""
	created.X, created.Y = w.charSpawn.X, w.charSpawn.Y
	created.RuntimeScore = nil
	created.Affects = [16]model.Affect{}
	// WYD 7.48 keeps only the face and cape (Equip[0] and Equip[15]) from the
	// capsule. All carry is cleared before the new character is committed.
	face, cape := created.Equip[0], created.Equip[model.CapeSlot]
	created.Equip = [16]model.Item{}
	created.Equip[0], created.Equip[model.CapeSlot] = face, cape
	created.Inv = [64]model.Item{}
	created.Gold = 0
	created.GuildID, created.GuildRank = 0, 0
	w.recalcPlayer(&created)
	setPlayerCurHP(&created, playerMaxHP(&created))
	setPlayerCurMP(&created, playerMaxMP(&created))

	if w.criticalWrites != nil {
		// Grow empty slots before the pre-image so it matches the proposal;
		// growth can move the backing array, so repoint Player.Char first.
		for len(p.Account.Chars) <= newSlot {
			p.Account.Chars = append(p.Account.Chars, model.Char{})
		}
		p.Char = &p.Account.Chars[p.CharSlot]
		source = playerSlotOf(p, byte(req.sourceType), byte(req.sourcePos))
		if source == nil || source.Index != model.CelestialSealItem {
			return
		}
		claim, claimed := w.claimCharacterName(req.name)
		if !claimed {
			s.Send(wire.MessagePanel(w.msgFor(p, "_WG_Character_Name_Already_Use")))
			w.retrySealName(p, selection)
			return
		}
		images := criticalPreimages(p)
		activeUID := p.Char.UID
		activeState := buildCharState(p, w.now())
		p.Account.Chars[newSlot] = created
		*source = model.Item{}
		p.Account.CelestialCapsules = append(p.Account.CelestialCapsules[:capsuleIndex],
			p.Account.CelestialCapsules[capsuleIndex+1:]...)
		err := w.queueCriticalLiveMutation("Celestial extraction", images, func() {
			w.returnToCharacterSelectionAfterCommittedChange(p, "Celestial extraction")
			if !s.IsClosed() {
				s.Send(wire.MessagePanel(w.msg("_WG_Celestial_Character_Extracted_Successfully")))
			}
			log.Printf("[#%d] Celestial capsule id=%d extracted as %q slot=%d", s.ID, id, req.name, newSlot)
		}, criticalLiveMutationOptions{
			character:   &criticalCharacterState{uid: activeUID, state: activeState},
			leavesWorld: true,
			nameClaim:   &criticalNameClaim{claim: claim},
			rejectErr: func(err error) {
				if !s.IsClosed() {
					msgKey := "_WG_Character_Could_Not_Extracted"
					if isCharacterNameConflict(err) {
						msgKey = "_WG_Character_Name_Already_Use"
					}
					s.Send(wire.MessagePanel(w.msgFor(p, msgKey)))
					w.retrySealName(p, selection)
				}
			},
		})
		if err != nil {
			log.Printf("[#%d] Celestial extraction admission rejected: %v", s.ID, err)
			s.Send(wire.MessagePanel(w.msg("_WG_Character_Could_Not_Extracted")))
		}
		return
	}
	oldChars := append([]model.Char(nil), p.Account.Chars...)
	oldCargo := p.Account.Cargo
	oldCapsules := append([]model.CelestialCapsule(nil), p.Account.CelestialCapsules...)
	activeUID := p.Char.UID
	activeState := buildCharState(p, w.now())
	if newSlot >= len(p.Account.Chars) {
		for len(p.Account.Chars) <= newSlot {
			p.Account.Chars = append(p.Account.Chars, model.Char{})
		}
	}
	p.Account.Chars[newSlot] = created
	// append may move the backing array; Player.Char must always point back to
	// the authoritative character inside Account.Chars.
	p.Char = &p.Account.Chars[p.CharSlot]
	// Appending a character can reallocate the slice; resolve the source again
	// instead of writing through a stale pointer into the old backing array.
	source = playerSlotOf(p, byte(req.sourceType), byte(req.sourcePos))
	if source == nil || source.Index != model.CelestialSealItem {
		p.Account.Chars = oldChars
		p.Account.Cargo = oldCargo
		p.Account.CelestialCapsules = oldCapsules
		p.Char = &p.Account.Chars[p.CharSlot]
		return
	}
	*source = model.Item{}
	p.Account.CelestialCapsules = append(p.Account.CelestialCapsules[:capsuleIndex],
		p.Account.CelestialCapsules[capsuleIndex+1:]...)
	if err := w.saveAccountAndCharStateForUID(p.Account, activeUID, activeState); err != nil {
		p.Account.Chars = oldChars
		p.Account.Cargo = oldCargo
		p.Account.CelestialCapsules = oldCapsules
		p.Char = &p.Account.Chars[p.CharSlot]
		msgKey := "_WG_Character_Could_Not_Extracted"
		if isCharacterNameConflict(err) {
			msgKey = "_WG_Character_Name_Already_Use"
		}
		s.Send(wire.MessagePanel(w.msgFor(p, msgKey)))
		w.retrySealName(p, selection)
		return
	}
	if !w.transactionalCharacterNames() && w.charNames != nil {
		w.charNames[normalizeCharacterNameKey(req.name)] = struct{}{}
	}
	w.returnToCharacterSelectionAfterCommittedChange(p, "Celestial extraction")
	s.Send(wire.MessagePanel(w.msg("_WG_Celestial_Character_Extracted_Successfully")))
	log.Printf("[#%d] Celestial capsule id=%d extracted as %q slot=%d", s.ID, id, req.name, newSlot)
}

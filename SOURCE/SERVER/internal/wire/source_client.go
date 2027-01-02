package wire

import (
	"time"

	"wydgo/internal/model"
)

// CharacterTransferUnavailable answers the native 0xFAA without confirming a
// transfer this World cannot persist. Result=4 takes the 7.48 scene's generic
// error branch and releases its pending operation.
func CharacterTransferUnavailable(slot int32) []byte {
	b := Build(OpCharacterTransfer, 0, 52)
	putU32(b, 12, 4)
	putU32(b, 16, uint32(slot))
	return b
}

// CharacterFaceItem projects the cosmetic cape variant into the native face
// metadata without changing the persisted item or domain citizenship.
func CharacterFaceItem(ch model.Char) model.Item {
	face := ch.Equip[0]
	face.Eff[5] = model.AppearanceCapeEmblem(ch)
	return face
}

// putSelChar writes TMProject's 1272-byte STRUCT_SELCHAR. Its canonical 140-byte
// Score is copied without narrowing; uint64 EXP remains a presentation field.
func putSelChar(dst []byte, offset int, chars []model.Char) {
	for slot := 0; slot < 4 && slot < len(chars); slot++ {
		ch := chars[slot]
		if ch.Name == "" {
			continue
		}
		putU16(dst, offset+slot*2, ch.X)
		putU16(dst, offset+8+slot*2, ch.Y)
		copy(dst[offset+16+slot*16:offset+32+slot*16], ch.Name)
		score := EncodeClientScore(wireScore(ch))
		copy(dst[offset+80+slot*ClientScoreSize:], score[:])
		for equipSlot, item := range ch.Equip {
			if equipSlot == 0 {
				item = CharacterFaceItem(ch)
			}
			// TMProject keeps 18 source-side equipment entries. The server model
			// has the canonical 16 slots, so the two trailing entries remain zero.
			PutItem(dst, offset+640+(slot*18+equipSlot)*8, item)
		}
		putU16(dst, offset+1216+slot*2, GuildWireID(ch.GuildID))
		putU32(dst, offset+1224+slot*4, ch.Gold)
		putU64(dst, offset+1240+slot*8, uint64(ch.Exp))
	}
}

// CharList builds the exact 2360-byte MSG_CNFAccountLogin expected by
// the source client: Header, alignment padding, SecretCode, 1272-byte SelChar,
// Cargo, cargo coin and account identity. SecretCode stays zero because the Go
// transport authenticates each frame from its own header keyword/checksum.
func CharList(accName string, chars []model.Char, cargo []model.Item, cargoGold uint32) []byte {
	const (
		packetSize = 2360
		selOffset  = 32
		cargoOff   = 1304
	)
	b := Build(OpCharList, SceneCharList, packetSize)
	putSelChar(b, selOffset, chars)
	for i := 0; i < len(cargo) && i < model.MaxCargo; i++ {
		PutItem(b, cargoOff+i*8, cargo[i])
	}
	putU32(b, 2328, cargoGold)
	copy(b[2332:2348], accName)
	return b
}

// CharacterSelectionReturn uses the account list layout with the departing
// character ID. The field can install the snapshot before opening selection.
func CharacterSelectionReturn(id uint16, acc *model.Account) []byte {
	b := CharList(acc.Name, acc.Chars, acc.Cargo[:], acc.CargoGold)
	putU16(b, 6, id)
	return b
}

// putSourceAffects stores the Type/Level/Value/Time representation consumed by
// the 16-slot WYD 7.48 affect ABI. The destination bound also protects packet
// builders with a shorter payload from writing beyond their proven layout.
func putSourceAffects(dst []byte, offset int, affects []model.Affect, now time.Time) {
	for i := 0; i < len(affects) && i < 16 && offset+(i+1)*8 <= len(dst); i++ {
		affect := affects[i]
		units := affectTimeUnits(affect.ExpiresAt, now)
		if affect.Type == 0 || units == 0 {
			continue
		}
		// TMProject names this layout Type/Level/Value/Time, unlike the
		// stock 7.48 Type/Value/Level/Time order. Preserve that source ABI
		// here instead of changing the authoritative Affect model.
		dst[offset+i*8] = clientAffectType(affect)
		dst[offset+i*8+1] = clampByte(affect.Level)
		value := affect.Value
		// STRUCT_AFFECT carries Value as a signed 16-bit field in TMProject;
		// saturating avoids wrapping a valid server-side calculation on wire.
		if value < -32768 {
			value = -32768
		} else if value > 32767 {
			value = 32767
		}
		putU16(dst, offset+i*8+2, uint16(int16(value)))
		putU32(dst, offset+i*8+4, units)
	}
}

// EnterWorld serializes the 2104-byte MSG_CNFCharacterLogin produced by
// the Win32 compiler. Padding and the two source-only equipment slots are
// deliberately zero. This is a projection from Char, never a model copy-back.
func EnterWorld(id, slot uint16, ch model.Char) []byte {
	b := Build(OpEnterWorld, id, 2104)
	// MSG_CNFCharacterLogin places Ext1 immediately after ShortSkill[16].
	// Keeping these offsets named prevents the 32-byte Ext1.Data prefix from
	// being mistaken for padding and shifting every source affect by two bytes.
	const (
		sourceShortSkillOffset = 1246
		// MSVC aligns STRUCT_EXT1 to four bytes after ShortSkill[16].
		// The old serializer incorrectly started it two bytes early.
		sourceExt1Offset       = 1264
		sourceExt1AffectOffset = sourceExt1Offset + 8*4
	)
	putU16(b, 12, ch.X)
	putU16(b, 14, ch.Y)
	const mob = 16
	putPlayerMobName(b[mob:mob+16], ch.Name, ch.CP)
	putU16(b, mob+18, GuildWireID(ch.GuildID))
	b[mob+20] = ch.Class
	putU32(b, mob+24, ch.Gold)
	putU64(b, mob+32, uint64(ch.Exp))
	putU16(b, mob+40, ch.X)
	putU16(b, mob+42, ch.Y)
	baseScore := EncodeClientScore(ch.Score)
	runtimeScore := EncodeClientScore(wireScore(ch))
	copy(b[mob+44:mob+184], baseScore[:])
	copy(b[mob+184:mob+324], runtimeScore[:])
	for i, item := range ch.Equip {
		if i == 0 {
			item = CharacterFaceItem(ch)
		}
		PutItem(b, mob+324+i*8, item)
	}
	for i, item := range ch.Inv {
		PutItem(b, mob+468+i*8, item)
	}
	putU32(b, mob+980, ch.LearnedSkill)
	putU32(b, mob+984, ch.SecondaryLearnedSkill)
	copy(b[mob+988:mob+992], ch.ShortSkill[:4])
	b[mob+992] = ch.GuildRank
	// MSG_CNFCharacterLogin carries the selected account slot separately from
	// ClientID. Sending the spawn marker here made every source client appear to
	// have selected slot two even when the account selected another character.
	putU16(b, 1240, slot)
	putU16(b, 1242, id)
	copy(b[sourceShortSkillOffset:sourceShortSkillOffset+16], ch.ShortSkill[4:])
	putU32(b, sourceExt1Offset, ch.Hold)
	// The first affect is Ext1.Affect[0] at 1296: Ext1.Data is eight DWORDs; the two bytes before Ext1 are MSVC alignment padding.
	putSourceAffects(b, sourceExt1AffectOffset, ch.Affects[:], time.Now())
	return b
}

// enterWorldWeatherOffset is MSG_CNFCharacterLogin.Weather, between ClientID
// (1242) and ShortSkill (1246).
const enterWorldWeatherOffset = 1244

// PutEnterWorldWeather writes the current world weather into an EnterWorld
// packet; the client applies it before the first 0x18B update.
func PutEnterWorldWeather(b []byte, weather uint16) {
	if len(b) >= enterWorldWeatherOffset+2 {
		putU16(b, enterWorldWeatherOffset, weather)
	}
}

// Weather builds the 0x18B world weather update.
func Weather(id uint16, weather uint32) []byte {
	return StandardParm(OpWeather, id, weather)
}

// UpdateScore maps the authoritative runtime score to the coordinated
// 232-byte TMProject748 client structure. Fields absent from that structure continue
// to be synchronized by dedicated packets/extensions rather than trusted back.
func UpdateScore(id uint16, ch model.Char) []byte {
	b := Build(OpUpdateScore, id, 232)
	score := EncodeClientScore(wireScore(ch))
	copy(b[12:152], score[:])
	putAffectWords(b, 152, ch.Affects[:], time.Now())
	putU16(b, 216, GuildWireID(ch.GuildID))
	putU16(b, 218, uint16(ch.GuildRank))
	// ReqHp/ReqMp are pending skill costs, not current resources. A plain score
	// refresh does not charge either resource.
	putU32(b, 220, 0)
	putU32(b, 224, 0)
	// LearnedSkill here is only the one-byte avatar-effect selector.
	b[228] = 0
	return b
}

// MobScore builds the source client's 232-byte score refresh for an NPC
// or monster. The removed stock score packet cannot be broadcast to a mixed client view
// because TMProject reads the canonical STRUCT_SCORE directly at byte 12.
func MobScore(id uint16, scoreState *model.Score, affects []model.Affect) []byte {
	b := Build(OpUpdateScore, id, 232)
	score := EncodeClientScore(scoreState)
	copy(b[12:152], score[:])
	putAffectWords(b, 152, affects, time.Now())
	return b
}

// createMob serializes the coordinated 328-byte TMProject748/WYD-Go snapshot.
// It carries 18 equipment visuals, 32 affect words and the canonical Score.
func createMob(id uint16, name string, x, y uint16, mesh []uint16, anct []byte, ext *model.Score, affects []model.Affect, spawn, guild uint16, guildRank byte, cp *int16) []byte {
	b := Build(OpCreateMob, SceneField, 328)
	putU16(b, 12, x)
	putU16(b, 14, y)
	putU16(b, 16, id)
	if cp != nil {
		putPlayerMobName(b[18:34], name, *cp)
	} else {
		copy(b[18:34], name)
	}
	for i, value := range mesh {
		if i >= 18 {
			break
		}
		putU16(b, 34+i*2, value)
	}
	putAffectWords(b, 70, affects, time.Now())
	putU16(b, 134, GuildWireID(guild))
	b[136] = guildRank
	score := EncodeClientScore(ext)
	copy(b[140:280], score[:])
	putU16(b, 280, spawn)
	copy(b[282:300], anct)
	return b
}

// putPlayerMobName keeps CP at byte 12 and tags an optional thirteenth
// name letter in byte 13. The remaining MOB metadata keeps its offsets.
func putPlayerMobName(dst []byte, name string, cp int16) {
	copy(dst, name)
	dst[12] = CPNameByte(cp)
	dst[13] = 0
	if len(name) == 13 {
		last := name[12]
		if last >= 'A' && last <= 'Z' || last >= 'a' && last <= 'z' {
			dst[13] = last | 0x80
		}
	}
}

// CharacterSelectionUpdate rebuilds the canonical four-character selection
// aggregate after create/delete/evolution.
func CharacterSelectionUpdate(opcode, id uint16, chars []model.Char) []byte {
	b := Build(opcode, id, 1288)
	putSelChar(b, 16, chars)
	return b
}

// SetHpMp publishes the four authoritative uint32 resources in the coordinated
// 28-byte coordinated client/server contract. There is no WORD prefix or legacy fallback.
func SetHpMp(id uint16, score *model.Score) []byte {
	if score == nil {
		score = &model.Score{Version: model.ScoreVersion}
	}
	b := Build(OpSetHpMp, id, 28)
	putU32(b, 12, score.CurHP)
	putU32(b, 16, score.CurMP)
	putU32(b, 20, score.MaxHP)
	putU32(b, 24, score.MaxMP)
	return b
}

func MobHpMp(id uint16, currentHP, maxHP, currentMP, maxMP uint32) []byte {
	return SetHpMp(id, &model.Score{
		Version: model.ScoreVersion,
		CurHP:   currentHP, MaxHP: maxHP,
		CurMP: currentMP, MaxMP: maxMP,
	})
}

func HpMp(id uint16, score *model.Score) []byte { return SetHpMp(id, score) }

// AuraOfLifeRecovery carries authoritative HP and the calculated heal for the
// floating number. The display field is limited to a positive signed WORD.
func AuraOfLifeRecovery(id uint16, hp, displayedHeal uint32) []byte {
	b := Build(OpSetHpDam, id, 20)
	putU32(b, 12, hp)
	putU16(b, 16, uint16(min(displayedHeal, 32767)))
	return b
}

// PeriodicDamage is the loss form of the same packet. The client shows the
// signed value as a damage number without an attacker.
func PeriodicDamage(id uint16, hp, damage uint32) []byte {
	b := Build(OpSetHpDam, id, 20)
	putU32(b, 12, hp)
	putU16(b, 16, uint16(-int16(min(damage, 32767))))
	return b
}

// UpdateAffectsWithGuardsAt extends the private 140-byte snapshot with two
// little-endian uint32 durations in seconds, ordered Asder then Sophia.
// The base layout also clears both guard timers. No timer is persisted.
func UpdateAffectsWithGuardsAt(id uint16, affects []model.Affect, guards [2]time.Time, now time.Time) []byte {
	const baseSize = 140
	var seconds [2]uint32
	for i, expiry := range guards {
		remaining := min(time.Hour, expiry.Sub(now))
		if remaining > 0 {
			seconds[i] = uint32((remaining + time.Second - 1) / time.Second)
		}
	}
	size := baseSize
	if seconds != [2]uint32{} {
		size += 8
	}
	b := Build(OpUpdateAffect, id, size)
	putSourceAffects(b, 12, affects, now)
	if size != baseSize {
		putU32(b, baseSize, seconds[0])
		putU32(b, baseSize+4, seconds[1])
	}
	return b
}

func CreateMobVisual(id uint16, name string, x, y uint16, mesh []uint16, anct []byte,
	score *model.Score, affects []model.Affect, spawn uint16) []byte {
	return createMob(id, name, x, y, mesh, anct, score, affects, spawn, 0, 0, nil)
}

func CreateMobWithGuildRank(id uint16, name string, x, y uint16, mesh []uint16, anct []byte,
	score *model.Score, affects []model.Affect, spawn, guild uint16, guildRank byte, cp int16, capeEmblem byte) []byte {
	b := createMob(id, name, x, y, mesh, anct, score, affects, spawn, guild, guildRank, &cp)
	// MSG_CreateMob.Server@326 selects the existing 0..10 cape texture mapper
	// (TMHuman::SetCitizenMantle, native FUN_00526cf4). The source server now
	// sends cosmetic state here, not the channel used by chat, drops or wars.
	b[326] = capeEmblem
	return b
}

func CreateMobTrade(id uint16, name string, x, y uint16, mesh []uint16, score *model.Score, title string) []byte {
	normal := createMob(id, name, x, y, mesh, nil, score, nil, 2, 0, 0, nil)
	b := Build(OpCreateMobTrade, SceneField, 352)
	copy(b[12:326], normal[12:326])
	copy(b[326:350], title)
	return b
}

// PlayerEntryType is the native 7.48 CreateType of a player that enters the
// world. The client shows a light and a pose for it.
const PlayerEntryType = 2

// mobAppearanceType is the native 7.48 CreateType of an actor that appears in
// the world (client 0x48418F). Type 0 only adds an actor to the view.
const mobAppearanceType = 3

// MarkMobAppearance changes only the CreateType of a mob creation packet.
func MarkMobAppearance(packet []byte) {
	if len(packet) == 328 && ParseHeader(packet).Type == OpCreateMob {
		putU16(packet, 280, mobAppearanceType)
	}
}

// PutCreateMobTab writes the 26-byte nickname and coordinated color v1.
// Byte 327 was padding; zero/unknown colors retain the original gray label.
// Reject trade packets: their title overlaps bytes 326..349.
func PutCreateMobTab(packet []byte, text string, color byte) {
	if len(packet) != 328 || ParseHeader(packet).Type != OpCreateMob {
		return
	}
	clear(packet[300:326])
	copy(packet[300:325], text)
	if color > 8 {
		color = 0
	}
	packet[327] = color
}

func ShopList(items []model.Item, tax, shopType uint32) []byte {
	b := Build(OpShopList, SceneField, 236)
	putU32(b, 12, shopType)
	for i := 0; i < len(items) && i < 27; i++ {
		PutItem(b, 16+i*8, items[i])
	}
	putU32(b, 232, tax)
	return b
}

func MessageChat(id uint16, message string) []byte {
	b := Build(OpMessageChat, id, 108)
	copy(b[12:107], message)
	return b
}

// MessageIndexed and MessageParameterized form a coordinated extension used
// only by the source-built client. Stock 7.48 has no handlers for 0x105/0x106.
// Both packets keep ID=0 so TMScene owns the borrowed payload for this call.
func MessageIndexed(relativeIndex int16) []byte {
	b := Build(OpMessageIndexed, 0, 108)
	putU16(b, 14, uint16(relativeIndex))
	return b
}

func MessageParameterized(relativeIndex int16, params ...string) []byte {
	b := Build(OpMessageParameterized, 0, 108)
	putU16(b, 14, uint16(relativeIndex))

	// String[4:95] has 92 bytes, but the last byte remains NUL. Build the CSV
	// directly into a bounded scratch slice so large caller input cannot grow an
	// intermediate allocation. Commas/NULs would change the field count and are
	// therefore normalized to spaces inside each parameter.
	payload := make([]byte, 0, 91)
	for i := 0; i < len(params) && i < 6 && len(payload) < cap(payload); i++ {
		if i > 0 {
			payload = append(payload, ',')
		}
		for j := 0; j < len(params[i]) && len(payload) < cap(payload); j++ {
			value := params[i][j]
			if value == ',' || value == 0 {
				value = ' '
			}
			payload = append(payload, value)
		}
	}
	copy(b[16:107], payload)
	return b
}

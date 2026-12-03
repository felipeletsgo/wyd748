package wire

import (
	"encoding/binary"
	"testing"
	"time"

	"wydgo/internal/model"
)

func canonicalWireTestChar() model.Char {
	score := &model.Score{
		Version: model.ScoreVersion,
		Level:   7, Attack: 321, MagicAttack: 444, Defense: 123,
		MaxHP: 6000, MaxMP: 2000, CurHP: 5000, CurMP: 1500,
		Critical: 11, SaveMana: 9, MagicAmp: 65,
	}
	ch := model.Char{Name: "ProtocolHero", X: 2100, Y: 2101, Gold: 777, Exp: 998877, Hold: 4321, Score: score}
	ch.Equip[15] = model.Item{Index: 4152}
	ch.Inv[62] = model.Item{Index: 4011}
	ch.Affects[0] = model.Affect{Type: 24, Level: 40, Value: 150, ExpiresAt: time.Now().Add(80 * time.Second)}
	return ch
}

func TestCanonicalSelectionAndEnterWorldUseScore140(t *testing.T) {
	ch := canonicalWireTestChar()
	selection := CharacterSelectionUpdate(OpCNFNewCharacter, 3, []model.Char{ch})
	if len(selection) != 1288 || binary.LittleEndian.Uint16(selection[16:18]) != 2100 {
		t.Fatalf("selection ABI: len=%d", len(selection))
	}
	if got := binary.LittleEndian.Uint32(selection[104:108]); got != 321 {
		t.Fatalf("selection Attack=%d", got)
	}

	enter := EnterWorld(9, 3, ch)
	if len(enter) != 2104 || ParseHeader(enter).Type != OpEnterWorld ||
		binary.LittleEndian.Uint16(enter[1240:1242]) != 3 ||
		binary.LittleEndian.Uint16(enter[1242:1244]) != 9 {
		t.Fatalf("enter-world ABI: len=%d", len(enter))
	}
	if got := binary.LittleEndian.Uint32(enter[68:72]); got != 321 {
		t.Fatalf("base Attack=%d", got)
	}
	if got := binary.LittleEndian.Uint32(enter[208:212]); got != 321 {
		t.Fatalf("runtime Attack=%d", got)
	}
	if got := binary.LittleEndian.Uint16(enter[16+324+15*8 : 16+326+15*8]); got != 4152 {
		t.Fatalf("equip[15]=%d", got)
	}
	if got := binary.LittleEndian.Uint16(enter[16+468+62*8 : 16+470+62*8]); got != 4011 {
		t.Fatalf("inv[62]=%d", got)
	}
	if got := binary.LittleEndian.Uint32(enter[1264:1268]); got != ch.Hold {
		t.Fatalf("Ext1.Data[0]/Hold=%d", got)
	}
}

func TestCanonicalScoreRefreshUsesEmbeddedScore(t *testing.T) {
	ch := canonicalWireTestChar()
	b := UpdateScore(7, ch)
	if len(b) != 232 || ParseHeader(b).Type != OpUpdateScore {
		t.Fatalf("UpdateScore ABI: len=%d", len(b))
	}
	if got := binary.LittleEndian.Uint32(b[20:24]); got != ch.Score.Attack {
		t.Fatalf("Attack=%d", got)
	}
	if got := binary.LittleEndian.Uint32(b[32:36]); got != ch.Score.MaxHP {
		t.Fatalf("MaxHP=%d", got)
	}
	if got := binary.LittleEndian.Uint32(b[40:44]); got != ch.Score.CurHP {
		t.Fatalf("CurHP=%d", got)
	}
	if reqHP, reqMP := binary.LittleEndian.Uint32(b[220:224]), binary.LittleEndian.Uint32(b[224:228]); reqHP != 0 || reqMP != 0 {
		t.Fatalf("pending costs=%d/%d", reqHP, reqMP)
	}
}

func TestCanonicalMobPacketsUseScore140(t *testing.T) {
	score := &model.Score{Version: model.ScoreVersion, Attack: 777, Defense: 333, MaxHP: 12000, CurHP: 11000}
	mesh := make([]uint16, 18)
	anct := make([]byte, 18)
	mesh[0], mesh[17], anct[0], anct[17] = 22, 39, 3, 7
	create := CreateMobWithGuildRank(1001, "Observer", 100, 101, mesh, anct,
		score, nil, 2, 0x1234, model.GuildRankLeader, 55, 3)
	if len(create) != 328 || ParseHeader(create).Type != OpCreateMob || ParseHeader(create).ID != SceneField ||
		binary.LittleEndian.Uint16(create[12:14]) != 100 ||
		binary.LittleEndian.Uint16(create[14:16]) != 101 ||
		binary.LittleEndian.Uint16(create[16:18]) != 1001 ||
		string(create[18:26]) != "Observer" ||
		create[30] != CPNameByte(55) ||
		binary.LittleEndian.Uint16(create[34:36]) != 22 ||
		binary.LittleEndian.Uint16(create[68:70]) != 39 ||
		binary.LittleEndian.Uint16(create[134:136]) != 0x0234 ||
		create[136] != model.GuildRankLeader ||
		binary.LittleEndian.Uint32(create[148:152]) != 777 ||
		binary.LittleEndian.Uint16(create[280:282]) != 2 ||
		create[282] != 3 || create[299] != 7 || create[326] != 3 || create[327] != 0 {
		t.Fatalf("CreateMob ABI: len=%d", len(create))
	}
	refresh := MobScore(1001, score, nil)
	if len(refresh) != 232 || binary.LittleEndian.Uint32(refresh[20:24]) != 777 {
		t.Fatalf("MobScore ABI: len=%d", len(refresh))
	}
}

func TestNPCNameUsesSixteenByteFieldWithoutChangingEquipment(t *testing.T) {
	mesh := make([]uint16, 18)
	mesh[0], mesh[17] = 0x1234, 0x5678
	for _, name := range []string{"ActKerdanChief", "Aranha_Dourada", "Berserker_Titan"} {
		t.Run(name, func(t *testing.T) {
			packet := CreateMobVisual(1000, name, 2100, 2101, mesh, nil, nil, nil, 2)
			if len(packet) != 328 || string(packet[18:18+len(name)]) != name {
				t.Fatalf("NPC label lost bytes: %x", packet[18:34])
			}
			for _, b := range packet[18+len(name) : 34] {
				if b != 0 {
					t.Fatalf("NPC label is not NUL-terminated: %x", packet[18:34])
				}
			}
			if binary.LittleEndian.Uint16(packet[34:36]) != mesh[0] || binary.LittleEndian.Uint16(packet[68:70]) != mesh[17] {
				t.Fatal("NPC label changed equipment offsets")
			}
		})
	}
	playerName := "TwelveLetter"
	player := CreateMobWithGuildRank(1, playerName, 2100, 2101, mesh, nil, nil, nil, 2, 0, 0, 55, 0)
	if string(player[18:30]) != playerName || player[30] != CPNameByte(55) {
		t.Fatal("NPC name policy changed the player name/CP contract")
	}
}

func TestCanonicalHpMpUsesOnlyUint32Resources(t *testing.T) {
	score := &model.Score{Version: model.ScoreVersion, CurHP: 750000, CurMP: 250000, MaxHP: 1000000, MaxMP: 500000}
	b := SetHpMp(1001, score)
	if len(b) != 28 || ParseHeader(b).Type != OpSetHpMp ||
		binary.LittleEndian.Uint32(b[12:16]) != score.CurHP ||
		binary.LittleEndian.Uint32(b[16:20]) != score.CurMP ||
		binary.LittleEndian.Uint32(b[20:24]) != score.MaxHP ||
		binary.LittleEndian.Uint32(b[24:28]) != score.MaxMP {
		t.Fatalf("HpMp ABI: % X", b)
	}
}

func TestPlayerMobNamePreservesDistinctThirteenthLetters(t *testing.T) {
	for _, tc := range []struct {
		name string
		tail byte
	}{
		{"TwelveLetterA", 0xC1},
		{"TwelveLetterb", 0xE2},
		{"TwelveLetter", 0},
		{"Short", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ch := model.Char{Name: tc.name, CP: -75}
			owner := EnterWorld(9, 1, ch)
			observer := CreateMobWithGuildRank(9, ch.Name, 20, 21, nil, nil, nil, nil, 2, 0, 0, ch.CP, 0)
			if len(owner) != 2104 || len(observer) != 328 {
				t.Fatal("player name changed an envelope size")
			}
			var prefix [12]byte
			copy(prefix[:], tc.name)
			for _, name := range [][]byte{owner[16:32], observer[18:34]} {
				if string(name[:12]) != string(prefix[:]) || name[12] != CPNameByte(ch.CP) ||
					name[13] != tc.tail || name[14] != 0 || name[15] != 0 {
					t.Fatalf("unexpected name projection: %x", name)
				}
			}
			selection := CharacterSelectionUpdate(OpCNFNewCharacter, 9, []model.Char{ch})
			if got := string(selection[32 : 32+len(tc.name)]); got != tc.name {
				t.Fatalf("selection name = %q", got)
			}
		})
	}
}

func TestCanonicalCharListAndPresentationPackets(t *testing.T) {
	ch := canonicalWireTestChar()
	var cargo [model.MaxCargo]model.Item
	cargo[3] = model.Item{Index: 4011}
	cargo[125] = model.Item{Index: 4025, Eff: [6]byte{3, 6}}
	b := CharList("account", []model.Char{ch}, cargo[:], 54321)
	if len(b) != 2360 || ParseHeader(b).Type != OpCharList || binary.LittleEndian.Uint32(b[120:124]) != ch.Score.Attack {
		t.Fatalf("CharList ABI: len=%d", len(b))
	}
	const lastCargoCell = 1304 + 125*8
	if binary.LittleEndian.Uint16(b[lastCargoCell:lastCargoCell+2]) != 4025 ||
		b[lastCargoCell+2] != 3 || b[lastCargoCell+3] != 6 ||
		binary.LittleEndian.Uint32(b[2328:2332]) != 54321 {
		t.Fatal("CharList lost the last visible Cargo cell or displaced Cargo gold")
	}
	trade := CreateMobTrade(5, "Shop", 102, 103, nil, ch.Score, "Store")
	if len(trade) != 352 || ParseHeader(trade).Type != OpCreateMobTrade ||
		ParseHeader(trade).ID != SceneField ||
		binary.LittleEndian.Uint16(trade[12:14]) != 102 ||
		binary.LittleEndian.Uint16(trade[14:16]) != 103 ||
		binary.LittleEndian.Uint16(trade[16:18]) != 5 ||
		string(trade[18:22]) != "Shop" || string(trade[326:331]) != "Store" ||
		trade[350] != 0 || trade[351] != 0 {
		t.Fatalf("CreateMobTrade ABI")
	}
	shop := ShopList([]model.Item{{Index: 4011}}, 3, ShopNormal)
	tooManyShopItems := make([]model.Item, 28)
	tooManyShopItems[0] = model.Item{Index: 4011}
	tooManyShopItems[26] = model.Item{Index: 4026}
	tooManyShopItems[27] = model.Item{Index: 0xDEAD}
	boundedShop := ShopList(tooManyShopItems, 3, ShopNormal)
	if len(shop) != 236 || ParseHeader(shop).Type != OpShopList ||
		binary.LittleEndian.Uint16(shop[16:18]) != 4011 || binary.LittleEndian.Uint32(shop[232:236]) != 3 ||
		len(boundedShop) != 236 || binary.LittleEndian.Uint16(boundedShop[16+26*8:18+26*8]) != 4026 ||
		binary.LittleEndian.Uint32(boundedShop[232:236]) != 3 {
		t.Fatalf("ShopList ABI")
	}
	itemSold := ItemSold(0x1234, 0x89ABCDEF)
	if len(itemSold) != 20 || ParseHeader(itemSold).Type != OpItemSold ||
		ParseHeader(itemSold).ID != SceneField ||
		binary.LittleEndian.Uint32(itemSold[12:16]) != 0x1234 ||
		binary.LittleEndian.Uint32(itemSold[16:20]) != 0x89ABCDEF {
		t.Fatalf("ItemSold ABI: % X", itemSold)
	}
	combine := StandardParm(OpCombineComplete, SceneField, 2)
	if len(combine) != 16 || ParseHeader(combine).Type != OpCombineComplete ||
		ParseHeader(combine).ID != SceneField || binary.LittleEndian.Uint32(combine[12:16]) != 2 {
		t.Fatalf("CombineComplete ABI: % X", combine)
	}
	challenge := StandardParm2(OpPlayerChallenge, 0x1234, 0x5678, 3)
	if len(challenge) != 20 || ParseHeader(challenge).Type != OpPlayerChallenge ||
		ParseHeader(challenge).ID != 0x1234 ||
		binary.LittleEndian.Uint32(challenge[12:16]) != 0x5678 ||
		binary.LittleEndian.Uint32(challenge[16:20]) != 3 {
		t.Fatalf("PlayerChallenge ABI: % X", challenge)
	}
	chat := MessageChat(5, "hello")
	if len(chat) != 108 || string(chat[12:17]) != "hello" {
		t.Fatalf("MessageChat ABI")
	}
}

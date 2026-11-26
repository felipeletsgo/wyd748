package wire

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestWireScoreUsesRuntimeScoreWhenPresent(t *testing.T) {
	base := &model.Score{Version: model.ScoreVersion, StatusPts: 2, MasterPts: 3, SkillPts: 4, MagicAmp: 5}
	runtime := &model.Score{Version: model.ScoreVersion, StatusPts: 11, MasterPts: 22, SkillPts: 33, MagicAmp: 44}
	ch := model.Char{Score: base, RuntimeScore: runtime, Hold: 7, Exp: 9, LearnedSkill: 0x12, Gold: 99}

	if got := wireScore(ch); got != runtime {
		t.Fatalf("wireScore returned %p, want RuntimeScore %p", got, runtime)
	}
	pkt := UpdateEtc(101, ch)
	if binary.LittleEndian.Uint16(pkt[24:26]) != 11 ||
		binary.LittleEndian.Uint16(pkt[26:28]) != 22 ||
		binary.LittleEndian.Uint16(pkt[28:30]) != 33 ||
		binary.LittleEndian.Uint16(pkt[30:32]) != 44 {
		t.Fatalf("UpdateEtc did not project RuntimeScore counters: %x", pkt[24:32])
	}
}

func TestPutAffectWordsStopsAtSlotCapAndBufferEnd(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	many := make([]model.Affect, 18)
	for i := range many {
		many[i] = model.Affect{Type: byte(i + 1), ExpiresAt: now.Add(16 * time.Second)}
	}
	buf := make([]byte, 40)
	putAffectWords(buf, 0, many, now)
	if buf[30] != 2 || buf[31] != 16 {
		t.Fatalf("slot 15 affect word = (%d, %d), want (2, 16)", buf[30], buf[31])
	}
	for i := 32; i < len(buf); i++ {
		if buf[i] != 0 {
			t.Fatalf("putAffectWords wrote past 16 slots at byte %d: %d", i, buf[i])
		}
	}

	short := make([]byte, 5)
	putAffectWords(short, 2, many[:3], now)
	if short[2] != 2 || short[3] != 1 || short[4] != 0 {
		t.Fatalf("putAffectWords short buffer = %v, want [0 0 2 1 0]", short)
	}
}

func TestVisualEquipAndMovementSpeedBounds(t *testing.T) {
	mesh := make([]uint16, 18)
	anct := make([]byte, 20)
	for i := range mesh {
		mesh[i] = uint16(100 + i)
	}
	for i := range anct {
		anct[i] = byte(i + 1)
	}
	equipPkt := VisualEquip(12, mesh, anct)
	if len(equipPkt) != 60 || equipPkt[44] != 1 || equipPkt[59] != 16 {
		t.Fatalf("VisualEquip clamped packet = len %d tail %v", len(equipPkt), equipPkt[44:60])
	}

	mobZero := MobMove(1000, 10, 20, 11, 21, 0)
	mobFast := MobMove(1000, 10, 20, 11, 21, 9)
	if ParseHeader(mobZero).Type != OpAction || binary.LittleEndian.Uint32(mobZero[16:20]) != 1 {
		t.Fatalf("MobMove speed=0 produced speed %d", binary.LittleEndian.Uint32(mobZero[16:20]))
	}
	if binary.LittleEndian.Uint32(mobFast[16:20]) != 4 {
		t.Fatalf("MobMove speed=9 produced speed %d, want 4", binary.LittleEndian.Uint32(mobFast[16:20]))
	}

	illusionZero := IllusionMove(55, 100, 200, 104, 204, 0)
	illusionMid := IllusionMove(55, 100, 200, 104, 204, 4)
	illusionFast := IllusionMove(55, 100, 200, 104, 204, 99)
	if ParseHeader(illusionZero).Type != OpIllusion || len(illusionZero) != 52 ||
		binary.LittleEndian.Uint32(illusionZero[16:20]) != 1 ||
		binary.LittleEndian.Uint32(illusionZero[20:24]) != 6 {
		t.Fatalf("IllusionMove speed=0 header/fields invalid: %x", illusionZero[:28])
	}
	if binary.LittleEndian.Uint32(illusionMid[16:20]) != 4 || binary.LittleEndian.Uint32(illusionFast[16:20]) != 6 {
		t.Fatalf("IllusionMove speeds = (%d, %d), want (4, 6)",
			binary.LittleEndian.Uint32(illusionMid[16:20]), binary.LittleEndian.Uint32(illusionFast[16:20]))
	}
}

func TestAttackHitWideFlankZeroAndSkillHitsEdgeCases(t *testing.T) {
	noFlank := AttackHitWideFlankResult(1, 2, 10, 20, 11, 21, 500, 1000, 50, 40, 0x07, 0)
	if len(noFlank) != 52 || ParseHeader(noFlank).Type != OpAttackOne || noFlank[31] != 0x03 ||
		binary.LittleEndian.Uint32(noFlank[48:52]) != 500 {
		t.Fatalf("AttackHitWideFlankResult(flank=0) = len %d op 0x%x dc=0x%x dmg=%d",
			len(noFlank), ParseHeader(noFlank).Type, noFlank[31], binary.LittleEndian.Uint32(noFlank[48:52]))
	}

	targets := []SkillTarget{
		{ID: 1001, Damage: 120},
		{ID: 1002, Damage: 240},
		{ID: 1003, Damage: 360},
	}
	compactCapped := buildSkillHitsPacket(1, 10, 20, 11, 21, 100, 50, 7, 1, 2, 2, targets)
	if ParseHeader(compactCapped).Type != OpAttackTwo || binary.LittleEndian.Uint16(compactCapped[14:16]) != 2 {
		t.Fatalf("buildSkillHitsPacket did not cap targets to capacity 2: count=%d", binary.LittleEndian.Uint16(compactCapped[14:16]))
	}

	emptyWide := SkillHits(1, 10, 20, 11, 21, 100, 50, 7, 1, 2, 3, nil)
	if len(emptyWide) != 96 || ParseHeader(emptyWide).Type != OpAttackMulti || binary.LittleEndian.Uint16(emptyWide[14:16]) != 0 {
		t.Fatalf("SkillHits(empty) = len %d op 0x%x count=%d",
			len(emptyWide), ParseHeader(emptyWide).Type, binary.LittleEndian.Uint16(emptyWide[14:16]))
	}

	twoCapped := SkillHits(1, 10, 20, 11, 21, 100, 50, 7, 1, 2, 2, targets)
	if ParseHeader(twoCapped).Type != OpAttackTwo || binary.LittleEndian.Uint32(twoCapped[56:60]) != 2 {
		t.Fatalf("SkillHits(maxTargets=2) did not cap wide tail count to 2: %d", binary.LittleEndian.Uint32(twoCapped[56:60]))
	}
}

func TestCryptRejectsOutOfBoundsPacketSizes(t *testing.T) {
	tooSmall := []byte{3, 0, 0xAA, 0xBB}
	origSmall := append([]byte(nil), tooSmall...)
	Encrypt(tooSmall, 7)
	if !bytes.Equal(tooSmall, origSmall) {
		t.Fatalf("Encrypt mutated packet with size < 4: %x", tooSmall)
	}
	if Decrypt(tooSmall) {
		t.Fatal("Decrypt accepted packet with size < 4")
	}

	oversized := []byte{16, 0, 0xAA, 0xBB, 1, 2}
	origOver := append([]byte(nil), oversized...)
	Encrypt(oversized, 7)
	if !bytes.Equal(oversized, origOver) {
		t.Fatalf("Encrypt mutated truncated buffer: %x", oversized)
	}
	if Decrypt(oversized) {
		t.Fatal("Decrypt accepted packet whose declared size exceeds slice length")
	}

	exactHeader := []byte{4, 0, 0, 0}
	Encrypt(exactHeader, 9)
	if exactHeader[2] != 9 || !Decrypt(exactHeader) {
		t.Fatalf("4-byte header-only packet failed roundtrip: %x", exactHeader)
	}
}

func TestDropListResultAndPremiumBuyPacketDefaults(t *testing.T) {
	rows := make([]DropListRow, DropListPageSize+3)
	longName := strings.Repeat("Dragon", 10)
	for i := range rows {
		rows[i] = DropListRow{Item: uint16(400 + i), Flags: 1, Base: 10, Current: 20, Monster: longName}
	}
	q := DropListQuery{Version: DropListLegacy, Mode: DropListItems, ID: 9, Offset: 20}
	pkt := DropListResult(q, 50, 15, 0, rows)
	if len(pkt) != DropListResultSize || binary.LittleEndian.Uint16(pkt[32:34]) != DropListPageSize {
		t.Fatalf("DropListResult count = %d, want %d", binary.LittleEndian.Uint16(pkt[32:34]), DropListPageSize)
	}
	firstMonster := pkt[36+20 : 36+68]
	if string(firstMonster[:47]) != longName[:47] || firstMonster[47] != 0 {
		t.Fatalf("DropListResult monster field was not truncated with NUL at 47 bytes: %q", firstMonster)
	}

	buyPkt := PremiumBuyPacket(PremiumBuyRequest{
		ID:             77,
		NPC:            1005,
		ShopSlot:       3,
		CarryHint:      2,
		CatalogVersion: 9,
		Price:          250,
	})
	parsed, err := ParsePremiumBuy(buyPkt)
	if err != nil || parsed.Version != PremiumVersion || parsed.Price != 250 || parsed.ShopSlot != 3 {
		t.Fatalf("PremiumBuyPacket default version roundtrip = (%+v, %v)", parsed, err)
	}
}

func TestPartyManagerRemainingBranchesAndNULTermination(t *testing.T) {
	makePacket := func(action byte, id, offset, group, view uint32, target uint16, pw string) []byte {
		b := Build(OpPartyManagerRequest, 42, PartyManagerReqSize)
		putU16(b, 0, PartyManagerReqSize)
		putU16(b, 12, PartyManagerVersion)
		b[14] = action
		putU32(b, 16, id)
		putU32(b, 20, offset)
		putU32(b, 24, group)
		putU32(b, 28, view)
		putU16(b, 32, target)
		copy(b[36:], pw)
		return b
	}

	for _, action := range []struct {
		name string
		pkt  []byte
	}{
		{"browse", makePacket(PartyBrowse, 1, 0, 0, 0, 0, "")},
		{"create", makePacket(PartyCreate, 2, 0, 0, 0, 0, "Secret!")},
		{"publish", makePacket(PartyPublish, 3, 0, 10, 20, 0, "Pub#1")},
		{"hide", makePacket(PartyHide, 4, 0, 10, 20, 0, "")},
		{"kick", makePacket(PartyKick, 5, 0, 10, 20, 300, "")},
		{"transfer", makePacket(PartyTransfer, 6, 0, 10, 20, 301, "")},
		{"leave", makePacket(PartyLeave, 7, 0, 10, 20, 0, "")},
	} {
		if _, ok := ParsePartyManagerRequest(action.pkt); !ok {
			t.Fatalf("valid %s request was rejected", action.name)
		}
	}

	reservedByte35 := makePacket(PartyBrowse, 1, 0, 0, 0, 0, "")
	reservedByte35[35] = 1
	noNullTerminator := makePacket(PartyCreate, 1, 0, 0, 0, 0, "")
	for i := 36; i < PartyManagerReqSize; i++ {
		noNullTerminator[i] = 'a'
	}

	for _, bad := range []struct {
		name string
		pkt  []byte
	}{
		{"reserved byte 35", reservedByte35},
		{"unterminated password", noNullTerminator},
		{"space in password", makePacket(PartyCreate, 1, 0, 0, 0, 0, "bad pass")},
		{"del in password", makePacket(PartyCreate, 1, 0, 0, 0, 0, "bad\x7f")},
		{"browse with group", makePacket(PartyBrowse, 1, 0, 5, 0, 0, "")},
		{"browse with view", makePacket(PartyBrowse, 1, 0, 0, 5, 0, "")},
		{"browse with password", makePacket(PartyBrowse, 1, 0, 0, 0, 0, "Secret")},
		{"kick without target", makePacket(PartyKick, 1, 0, 5, 6, 0, "")},
		{"kick with password", makePacket(PartyKick, 1, 0, 5, 6, 99, "Secret")},
	} {
		if _, ok := ParsePartyManagerRequest(bad.pkt); ok {
			t.Fatalf("ParsePartyManagerRequest accepted %s", bad.name)
		}
	}

	state := BuildPartyManagerState(PartyManagerState{
		ID:        1,
		Directory: []PartyDirectoryRow{{Group: 1, View: 1, Size: 2, Mode: PartyOpen, Leader: "Alpha\x00Hidden"}},
		Roster:    []PartyRosterRow{{ID: 10, Name: "Beta\x00Secret"}},
	})
	if got := string(state[50:66]); got != "Alpha"+strings.Repeat("\x00", 11) {
		t.Fatalf("directory leader did not stop at NUL: %q", got)
	}
	if got := string(state[322:338]); got != "Beta"+strings.Repeat("\x00", 12) {
		t.Fatalf("roster name did not stop at NUL: %q", got)
	}
}

func TestSourceClientEmptySlotAffectClampingMeshCapAndGuardTimers(t *testing.T) {
	chars := []model.Char{
		{Name: "Hero", X: 2100, Y: 2100, Gold: 500},
		{Name: "", X: 999, Y: 999, Gold: 99999},
		{Name: "Mage", X: 2200, Y: 2200, Gold: 700},
	}
	charList := CharList("acc", chars, nil, 0)
	if binary.LittleEndian.Uint16(charList[32+2:32+4]) != 0 ||
		binary.LittleEndian.Uint32(charList[32+1224+4:32+1224+8]) != 0 {
		t.Fatal("empty character slot wrote coordinates or gold into CharList")
	}

	now := time.Unix(1_700_000_000, 0)
	affects := []model.Affect{
		{Type: 4, Level: 10, Value: -40000, ExpiresAt: now.Add(16 * time.Second)},
		{Type: 5, Level: 20, Value: 40000, ExpiresAt: now.Add(16 * time.Second)},
	}
	guards := [2]time.Time{now.Add(1500 * time.Millisecond), now.Add(2 * time.Hour)}
	affectPkt := UpdateAffectsWithGuardsAt(88, affects, guards, now)
	if len(affectPkt) != 148 || ParseHeader(affectPkt).Type != OpUpdateAffect {
		t.Fatalf("UpdateAffectsWithGuardsAt size=%d op=0x%x, want 148 and 0x%x",
			len(affectPkt), ParseHeader(affectPkt).Type, OpUpdateAffect)
	}
	if int16(binary.LittleEndian.Uint16(affectPkt[14:16])) != -32768 ||
		int16(binary.LittleEndian.Uint16(affectPkt[22:24])) != 32767 {
		t.Fatalf("putSourceAffects did not saturate signed 16-bit values: (%d, %d)",
			int16(binary.LittleEndian.Uint16(affectPkt[14:16])),
			int16(binary.LittleEndian.Uint16(affectPkt[22:24])))
	}
	if binary.LittleEndian.Uint32(affectPkt[140:144]) != 2 ||
		binary.LittleEndian.Uint32(affectPkt[144:148]) != 3600 {
		t.Fatalf("guard timers = (%d, %d), want (2, 3600)",
			binary.LittleEndian.Uint32(affectPkt[140:144]),
			binary.LittleEndian.Uint32(affectPkt[144:148]))
	}

	oversizedMesh := make([]uint16, 20)
	for i := range oversizedMesh {
		oversizedMesh[i] = uint16(500 + i)
	}
	mobPkt := CreateMobVisual(1001, "Guard", 2100, 2100, oversizedMesh, nil, &model.Score{Version: model.ScoreVersion}, nil, 0)
	if binary.LittleEndian.Uint16(mobPkt[34+17*2:34+18*2]) != 517 ||
		binary.LittleEndian.Uint16(mobPkt[70:72]) != 0 {
		t.Fatalf("createMob did not stop at 18 mesh entries: slot17=%d affect0=%d",
			binary.LittleEndian.Uint16(mobPkt[34+17*2:34+18*2]),
			binary.LittleEndian.Uint16(mobPkt[70:72]))
	}
}

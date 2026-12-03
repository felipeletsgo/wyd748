package model

import (
	"fmt"
	"math"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestTerrainRouteStepAllowedWithHeightsAndGroundFixtures(t *testing.T) {
	var unloaded TerrainMap
	if !unloaded.RouteStepAllowedWithHeights(10, 10, 11, 11, map[int]byte{0: 10}) {
		t.Fatal("unloaded terrain with height overrides rejected step")
	}

	m := TerrainMap{
		Height:    make([]byte, TerrainCells),
		Attribute: make([]byte, AttributeCells),
	}
	if !m.RouteStepAllowedWithHeights(10, 10, 11, 10, nil) {
		t.Fatal("empty height map rejected valid orthogonal step")
	}
	if m.Walkable(TerrainWidth, 0) || m.Walkable(0, TerrainHeight) {
		t.Fatal("out-of-bounds tile reported walkable")
	}

	heights := map[int]byte{
		10*TerrainWidth + 10: 5,
		10*TerrainWidth + 11: 9,
	}
	if !m.RouteStepAllowedWithHeights(10, 10, 11, 10, heights) {
		t.Fatal("compatible overridden heights rejected step")
	}
	// Base fallback inside heightWithOverrides + diagonal step
	if !m.RouteStepAllowedWithHeights(10, 10, 11, 11, map[int]byte{10*TerrainWidth + 10: 3}) {
		t.Fatal("diagonal step with base height fallback rejected")
	}
	// Blocked override rejects step
	if m.RouteStepAllowedWithHeights(10, 10, 11, 10, map[int]byte{10*TerrainWidth + 11: TerrainBlockedByte}) {
		t.Fatal("blocked overridden destination accepted")
	}
	// Steep height delta rejects step
	if m.RouteStepAllowedWithHeights(10, 10, 11, 10, map[int]byte{10*TerrainWidth + 10: 0, 10*TerrainWidth + 11: 20}) {
		t.Fatal("steep overridden height delta accepted")
	}
	sideHeights := map[int]byte{10*TerrainWidth + 11: 8, 11*TerrainWidth + 10: 248}
	if m.RouteStepAllowedWithHeights(10, 10, 11, 11, sideHeights) {
		t.Fatal("two unreachable side heights still allowed a diagonal")
	}
	sideHeights[11*TerrainWidth+10] = 249
	if !m.RouteStepAllowedWithHeights(10, 10, 11, 11, sideHeights) {
		t.Fatal("an orthogonal step with a signed height delta of seven should open the diagonal")
	}

	if GroundFixtureMask(0, 0) != 0 || GroundFixtureMask(99, 0) != 0 || GroundFixtureMask(1, 4) != 0 {
		t.Fatal("invalid fixture mask/rotation returned non-zero mask")
	}
	if GroundFixtureMask(1, 0) == 0 {
		t.Fatal("valid fixture mask returned zero")
	}
	visited := 0
	VisitGroundFixtureCells(10, 10, 1, 0, func(index int) {
		visited++
	})
	if visited == 0 {
		t.Fatal("VisitGroundFixtureCells visited zero cells for mask 1")
	}
	// Fixture near (0,0) exercises negative cell clipping
	VisitGroundFixtureCells(0, 0, 5, 0, func(int) {})
}

func TestGuildAndWarModelEdgeValidation(t *testing.T) {
	var nilGuild *Guild
	if err := nilGuild.Validate(); err == nil {
		t.Fatal("nil Guild validated")
	}
	validMember := GuildMember{Character: "Leader", Account: "acct", Rank: GuildRankLeader}
	for _, g := range []Guild{
		{ID: 1, Name: "Alpha", Citizenship: 3, Members: []GuildMember{validMember}},
		{ID: 1, Name: "bad name!", Members: []GuildMember{validMember}},
		{ID: 1, Name: "Alpha", Members: nil},
		{ID: 1, Name: "Alpha", Members: []GuildMember{{Account: "acct", Rank: GuildRankLeader}}},
	} {
		g := g
		if err := g.Validate(); err == nil {
			t.Fatalf("invalid guild accepted: %+v", g)
		}
	}

	var nilReg *GuildRegistry
	if err := nilReg.Validate(); err == nil {
		t.Fatal("nil GuildRegistry validated")
	}
	badCitizenVer := GuildRegistry{Version: GuildRegistryVersion, CitizenshipVersion: 2}
	if err := badCitizenVer.Validate(); err == nil {
		t.Fatal("unsupported citizenship version accepted")
	}

	g1 := Guild{ID: 1, Name: "Alpha", Kingdom: KingdomHekalotia, Members: []GuildMember{validMember}}
	g2 := Guild{ID: 2, Name: "Bravo", Kingdom: KingdomAkelonia, Members: []GuildMember{{Character: "BravoLead", Account: "acct2", Rank: GuildRankLeader}}}

	regBadWars := GuildRegistry{
		Version: GuildRegistryVersion,
		Guilds:  []Guild{g1},
		Wars:    GuildWarState{Tower: TowerWarState{Owner: 999}},
	}
	if err := regBadWars.Validate(); err == nil {
		t.Fatal("invalid Wars owner accepted")
	}

	regZeroChan := GuildRegistry{
		Version:     GuildRegistryVersion,
		Guilds:      []Guild{g1},
		ChannelWars: map[byte]GuildWarState{0: {}},
	}
	if err := regZeroChan.Validate(); err == nil {
		t.Fatal("channel 0 war map accepted")
	}

	regBadChanWar := GuildRegistry{
		Version:     GuildRegistryVersion,
		Guilds:      []Guild{g1},
		ChannelWars: map[byte]GuildWarState{2: {Castle: CastleWarState{Owner: 999}}},
	}
	if err := regBadChanWar.Validate(); err == nil {
		t.Fatal("invalid channel 2 war state accepted")
	}

	// SelectWarChannel no-op when already selected and ChannelWars != nil, plus Clone with ActiveWarChannel != 0 and nil ChannelWars
	selReg := GuildRegistry{Version: GuildRegistryVersion, ActiveWarChannel: 2}
	cloned := selReg.Clone()
	if cloned.ChannelWars == nil {
		t.Fatal("Clone did not initialize ChannelWars when ActiveWarChannel != 0")
	}
	cloned.SelectWarChannel(2)

	// NextGuildID exhaustion
	fullReg := GuildRegistry{Version: GuildRegistryVersion, Guilds: make([]Guild, MaxGuildID)}
	for id := uint16(MinGuildID); id <= MaxGuildID; id++ {
		fullReg.Guilds[id-1] = Guild{ID: id}
	}
	if _, err := fullReg.NextGuildID(); err == nil {
		t.Fatal("NextGuildID succeeded when all 4095 IDs were occupied")
	}

	// GuildWarConfig.Validate invalid hour
	if err := (GuildWarConfig{Timezone: "UTC", TowerHour: 24}).Validate(); err == nil {
		t.Fatal("TowerHour 24 accepted")
	}

	// ResolveCityWars missing winner and fame overflow
	missingWinner := GuildRegistry{Version: GuildRegistryVersion}
	missingWinner.Wars.Cities.Territories[0].Challenger = 77
	if err := missingWinner.ResolveCityWars([4]map[uint16]uint64{{77: 10}}); err == nil {
		t.Fatal("ResolveCityWars accepted missing winner guild")
	}
	overflowWinner := GuildRegistry{
		Version: GuildRegistryVersion,
		Guilds:  []Guild{{ID: 1, Name: "Alpha", Fame: math.MaxUint32}},
	}
	overflowWinner.Wars.Cities.Territories[0].Challenger = 1
	if err := overflowWinner.ResolveCityWars([4]map[uint16]uint64{{1: 10}}); err == nil {
		t.Fatal("ResolveCityWars accepted winner fame overflow")
	}

	// CityWarState.Register legacy unmigrated entries
	legacyCities := CityWarState{
		Phase:   "registration",
		Entries: []CityWarEntry{{Guild: 2, City: 0, Bid: 10}},
	}
	gBid := g1
	if err := legacyCities.Register(&gBid, 0, 20); err == nil {
		t.Fatal("Register accepted bid before legacy entry migration")
	}

	// CancelCityBids fame overflow
	cancelOverflow := GuildRegistry{
		Version: GuildRegistryVersion,
		Guilds:  []Guild{{ID: 1, Name: "Alpha", Fame: math.MaxUint32}},
		Wars: GuildWarState{
			Cities: CityWarState{
				FameBids: true,
				Day:      "2026-11-22",
				Entries:  []CityWarEntry{{Guild: 1, City: 0, Bid: 5}},
			},
		},
	}
	if err := cancelOverflow.CancelCityBids(); err == nil {
		t.Fatal("CancelCityBids accepted fame overflow")
	}

	// ResetWeeklyGuildFame r.FameResetDay > r.Wars.FameResetDay and post-reset registration transition
	resetReg := GuildRegistry{
		Version:      GuildRegistryVersion,
		FameResetDay: "2026-11-15",
		Guilds:       []Guild{g1, g2},
	}
	if resetReg.ResetWeeklyGuildFame(time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)) {
		t.Fatal("ResetWeeklyGuildFame should not reset when FameResetDay already matches boundary")
	}
	cityReg := GuildRegistry{
		Version: GuildRegistryVersion,
		Wars: GuildWarState{
			Cities: CityWarState{Phase: "registration", Day: "2026-11-15"},
		},
	}
	if !cityReg.ResetWeeklyGuildFame(time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)) || cityReg.Wars.Cities.Phase != "waiting" {
		t.Fatalf("ResetWeeklyGuildFame phase=%q", cityReg.Wars.Cities.Phase)
	}

	// Duplicate city war entry in Validate
	dupEntryReg := GuildRegistry{
		Version: GuildRegistryVersion,
		Guilds:  []Guild{g1},
		Wars: GuildWarState{
			Cities: CityWarState{
				Phase:    "registration",
				Day:      "2026-11-15",
				StartsAt: time.Date(2026, 11, 15, 20, 0, 0, 0, time.UTC),
				Entries:  []CityWarEntry{{Guild: 1, City: 0}, {Guild: 1, City: 0}},
			},
		},
	}
	if err := dupEntryReg.Validate(); err == nil {
		t.Fatal("duplicate city entry accepted")
	}

	// AdvanceCastleWar invalid castle state
	badCastle := GuildRegistry{
		Version: GuildRegistryVersion,
		Wars:    GuildWarState{Castle: CastleWarState{Phase: "bogus-phase"}},
	}
	if _, err := badCastle.AdvanceCastleWar(time.Now()); err == nil {
		t.Fatal("AdvanceCastleWar accepted invalid castle phase")
	}

	// CaptureTower counter overflow & ResolveTowerWar fame overflow
	towerOverflow := GuildRegistry{
		Version: GuildRegistryVersion,
		Guilds:  []Guild{g1},
		Wars:    GuildWarState{Tower: TowerWarState{Captures: math.MaxUint64}},
	}
	if err := towerOverflow.CaptureTower(1); err == nil {
		t.Fatal("CaptureTower accepted uint64 overflow")
	}
	towerFameOverflow := GuildRegistry{
		Version: GuildRegistryVersion,
		Guilds:  []Guild{{ID: 1, Name: "Alpha", Kingdom: KingdomHekalotia, Fame: math.MaxUint32}},
		Wars:    GuildWarState{Tower: TowerWarState{Owner: 1, Kingdom: KingdomHekalotia, InitialKingdom: KingdomAkelonia}},
	}
	if err := towerFameOverflow.ResolveTowerWar(); err == nil {
		t.Fatal("ResolveTowerWar accepted winner fame overflow")
	}
}

func TestModelValidationSerializationAndDisplayEdges(t *testing.T) {
	if ClampCP(-999) != MinCP || ClampCP(999) != MaxCP || ClampCP(12) != 12 {
		t.Fatal("ClampCP boundary failure")
	}
	if _, err := NormalizeCharacterUID("zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"); err == nil {
		t.Fatal("NormalizeCharacterUID accepted non-hex string")
	}

	var nilChar *Char
	if !nilChar.IsEmpty() {
		t.Fatal("nil *Char should be empty")
	}
	if (&Char{QuestsDone: []int32{1}}).IsEmpty() {
		t.Fatal("Char with QuestsDone should not be empty")
	}

	var ch Char
	if err := ch.UnmarshalJSON([]byte("{bad")); err == nil {
		t.Fatal("Char.UnmarshalJSON accepted malformed JSON")
	}
	validCharJSON := `{"name":"Hero","score":{"version":2},"equip":{},"inv":[]}`
	if err := ch.UnmarshalJSON([]byte(validCharJSON + " trailing")); err == nil {
		t.Fatal("Char.UnmarshalJSON accepted trailing JSON")
	}

	var acc Account
	validCargo := strings.Repeat(`{"index":0},`, MaxCargo-1) + `{"index":0}`
	validAccJSON := fmt.Sprintf(`{"name":"acct","passwordHash":"h","chars":[],"cargo":[%s]}`, validCargo)
	if err := acc.UnmarshalJSON([]byte(validAccJSON + " trailing")); err == nil {
		t.Fatal("Account.UnmarshalJSON accepted trailing JSON")
	}

	// Account.Validate branches: nameless empty slot skip, equip invalid time, >65535 capsules, empty char skip in seal loop
	charUID, _ := NewCharacterUID()
	namelessSkip := Account{
		Name:         "acct",
		PasswordHash: "hash",
		Chars: []Char{
			{},
			{UID: charUID, Name: "Hero", Score: &Score{Version: ScoreVersion}},
		},
	}
	if err := namelessSkip.Validate(); err != nil {
		t.Fatalf("valid account with empty slot 0 failed Validate: %v", err)
	}
	badEquipTime := namelessSkip
	badEquipTime.Chars = append([]Char(nil), namelessSkip.Chars...)
	badEquipTime.Chars[1].Equip[1] = Item{Index: 100, ActivatedUnix: 10, ExpiresUnix: 5}
	if err := badEquipTime.Validate(); err == nil {
		t.Fatal("Account.Validate accepted invalid equipment item expiry")
	}
	tooManyCapsules := Account{
		Name:              "acct",
		PasswordHash:      "hash",
		CelestialCapsules: make([]CelestialCapsule, 65536),
	}
	if err := tooManyCapsules.Validate(); err == nil {
		t.Fatal("Account.Validate accepted >65535 CelestialCapsules")
	}

	// CelestialCapsule.Validate empty ItemUID / SourceUID
	if err := (CelestialCapsule{ID: 1}).Validate(); err == nil {
		t.Fatal("CelestialCapsule without ItemUID accepted")
	}
	itemUID, _ := NewItemUID()
	if err := (CelestialCapsule{ID: 1, ItemUID: itemUID}).Validate(); err == nil {
		t.Fatal("CelestialCapsule without SourceUID accepted")
	}

	// VisualItemCode > +15 clamp and AncientCode branches
	highSanc := Item{Index: 500, Eff: [6]byte{43, 254}}
	if got := VisualItemCode(highSanc, false); got != uint16(500+15*0x1000) {
		t.Fatalf("VisualItemCode clamp got %#x", got)
	}
	if got := AncientCode(Item{Index: 500, Eff: [6]byte{116, 5}}); got != 116 {
		t.Fatalf("AncientCode ancient <230 got %d", got)
	}
	for _, tc := range []struct {
		raw  byte
		want byte
	}{
		{230, 0x10},
		{231, 0x20},
		{232, 0x30},
		{233, 0x40},
	} {
		if got := AncientCode(Item{Index: 500, Eff: [6]byte{43, tc.raw}}); got != tc.want {
			t.Fatalf("AncientCode(43,%d)=%#x, want %#x", tc.raw, got, tc.want)
		}
	}

	// CitizenDropBonus max uint32 EXP
	if got := CitizenDropBonus(1, 1, math.MaxUint32); got != CitizenChannelDropBonus+int(math.MaxUint32/CitizenExpDropStep) {
		t.Fatalf("CitizenDropBonus=%d", got)
	}

	// Boss message > MaxBossMessageBytes
	boss := BossConfig{
		ID:     "test-boss",
		NPC:    "Dragon",
		Type:   BossTypePhased,
		Spawn:  BossSpawn{X: 2100, Y: 2100, RespawnSeconds: 60},
		Phases: []BossPhase{{HPPercent: 50, Message: strings.Repeat("x", MaxBossMessageBytes+1)}},
	}
	if err := boss.Validate(); err == nil {
		t.Fatal("BossConfig.Validate accepted oversized phase message")
	}

	// ClientIntegrityFile probe size <= 0
	ci := ClientIntegrityFile{
		Version: ClientIntegrityVersion,
		Probes: []ClientIntegrityProbe{{
			Category:      1,
			Asset:         "UI/UIString.txt",
			ByteOffset:    0,
			ExpectedValue: 65,
			Size:          0,
			SHA256:        strings.Repeat("A", 64),
		}},
	}
	if err := ci.Validate(); err == nil {
		t.Fatal("ClientIntegrityFile accepted non-positive probe size")
	}

	// NetworkAdmissionFile remaining branches
	var maxRules []NetworkAdmissionRule
	for i := 0; i <= MaxNetworkAdmissionRules; i++ {
		addr := netip.AddrFrom4([4]byte{10, byte(i >> 16), byte(i >> 8), byte(i)})
		maxRules = append(maxRules, NetworkAdmissionRule{CIDR: netip.PrefixFrom(addr, 32), Action: NetworkAdmissionDeny})
	}
	if err := (NetworkAdmissionFile{Version: NetworkAdmissionVersion, Rules: maxRules}).Validate(); err == nil {
		t.Fatal("NetworkAdmissionFile accepted >MaxNetworkAdmissionRules")
	}
	for _, rule := range []NetworkAdmissionRule{
		{CIDR: netip.MustParsePrefix("::ffff:192.0.2.1/128"), Action: NetworkAdmissionDeny},
		{CIDR: netip.MustParsePrefix("192.0.2.0/24"), Action: NetworkAdmissionAllow, MaxClients: 2},
		{CIDR: netip.MustParsePrefix("192.0.2.0/24"), Action: NetworkAdmissionDeny, Reason: "bad\nreason"},
		{CIDR: netip.MustParsePrefix("192.0.2.0/24"), Action: NetworkAdmissionDeny, Source: "UpperCase"},
	} {
		if err := (NetworkAdmissionFile{Version: NetworkAdmissionVersion, Rules: []NetworkAdmissionRule{rule}}).Validate(); err == nil {
			t.Fatalf("NetworkAdmissionFile accepted invalid rule: %+v", rule)
		}
	}

	// QuestFile invalid inner quest, nil QuestZone / QuestZoneFile, ExpiryDisplayEffects >255 days
	if err := (&QuestFile{Version: QuestFileVersion, Quests: []QuestDef{{}}}).Validate(); err == nil {
		t.Fatal("QuestFile accepted invalid QuestDef")
	}
	var nilZone *QuestZone
	var nilZoneFile *QuestZoneFile
	if nilZone.Validate() == nil || nilZoneFile.Validate() == nil {
		t.Fatal("nil QuestZone / QuestZoneFile accepted")
	}
	now := time.Unix(1_700_000_000, 0)
	fairy := Item{
		Index:         3900,
		ActivatedUnix: now.Unix(),
		ExpiresUnix:   now.Add(300 * 24 * time.Hour).Unix(),
	}
	eff := ExpiryDisplayEffects(fairy, now)
	if eff[1] != 255 {
		t.Fatalf("ExpiryDisplayEffects >255 days = %v, want day byte clamped to 255", eff)
	}
}

func TestAuditReproducerCharEqualsZeroChecksEveryPersistedField(t *testing.T) {
	rt := reflect.TypeFor[Char]()
	var missing []string
	for i := 0; i < rt.NumField(); i++ {
		field := rt.Field(i)
		if field.Tag.Get("json") == "-" {
			continue
		}
		var ch Char
		rv := reflect.ValueOf(&ch).Elem().Field(i)
		switch rv.Kind() {
		case reflect.Bool:
			rv.SetBool(true)
		case reflect.String:
			rv.SetString("x")
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			rv.SetInt(1)
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			rv.SetUint(1)
		case reflect.Slice:
			rv.Set(reflect.MakeSlice(rv.Type(), 1, 1))
		case reflect.Ptr:
			rv.Set(reflect.New(rv.Type().Elem()))
		case reflect.Array:
			elem := rv.Index(0)
			switch elem.Kind() {
			case reflect.Uint8:
				elem.SetUint(1)
			case reflect.Struct:
				elem.Field(0).SetUint(1)
			}
		}
		if ch.IsEmpty() {
			missing = append(missing, field.Name)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("Char.IsEmpty()/equalsZero() ignores persisted fields %v; nameless Char with these flags serializes as null", missing)
	}
}

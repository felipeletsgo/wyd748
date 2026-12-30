package game

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/npccontent"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func TestNPCRevisionBatchFanoutAcrossTemplatesAndScenePressure(t *testing.T) {
	public, _ := networkedTestPlayer(1, "Public", 2100, 2100)
	slow, _ := networkedTestPlayer(2, "Slow", 2100, 2101)
	private, _ := networkedTestPlayer(3, "Private", 2101, 2100)
	w := worldWithNetworkedPlayers(public, slow, private)
	w.channel = 1
	w.itemInstances = map[string]*ItemInstance{
		"revision-room": {RuntimeID: "revision-room", State: "combat", MemberIDs: []uint16{private.ID},
			Config: model.VolatileInstance{X: 2100, Y: 2100, AreaRadius: 10}},
	}
	w.rebuildPlayerInstanceIndex()
	state := &npcDefinitionRuntime{source: make(map[string]json.RawMessage), active: make(map[string]bool), versions: make(map[string]uint32)}
	w.npcDefinitionState = state
	for _, name := range []string{"TemplateA", "TemplateB", "Metadata"} {
		w.npcs = append(w.npcs, model.NPCDef{Name: name, Tipo: model.TipoNPC, Score: testScore(model.Score{MaxHP: 100, CurHP: 100})})
		body, err := json.Marshal(w.npcs[len(w.npcs)-1])
		if err != nil {
			t.Fatal(err)
		}
		state.source[name], state.active[name], state.versions[name] = body, true, 1
	}
	a := &Mob{ID: 1101, Def: &w.npcs[0], X: 2102, Y: 2100, HP: 100}
	b := &Mob{ID: 1102, Def: &w.npcs[1], X: 2103, Y: 2100, HP: 100, InstanceID: "revision-room"}
	metadata := &Mob{ID: 1103, Def: &w.npcs[2], X: 2104, Y: 2100, HP: 100}
	secondA := &Mob{ID: 1104, Def: &w.npcs[0], X: 2105, Y: 2100, HP: 70}
	for _, m := range []*Mob{a, b, metadata, secondA} {
		w.appendMobInstance(m)
		w.registerMobSpatial(m)
	}
	for _, p := range []*Player{public, slow, private} {
		w.refreshPlayerVisibility(p)
		if !p.hasVisible(a.ID) || !p.hasVisible(secondA.ID) || !p.hasVisible(metadata.ID) || p.hasVisible(b.ID) != (p == private) {
			t.Fatal("fixture did not establish public and private scene membership")
		}
		drainPackets(p)
	}
	for slow.Session.QueueFree() > slow.creationReserve() {
		slow.Session.Send(wire.RemoveItem(1))
	}
	entry := func(name string, version uint32, hp uint32, position int64) store.NPCDefinitionRecord {
		t.Helper()
		var def model.NPCDef
		if err := json.Unmarshal(state.source[name], &def); err != nil {
			t.Fatal(err)
		}
		def.Score.MaxHP, def.Score.CurHP = hp, hp
		def.ExpReward++
		body, err := json.Marshal(def)
		if err != nil {
			t.Fatal(err)
		}
		return store.NPCDefinitionRecord{Name: name, Channel: 1, ChangeID: position, Version: version, Definition: body}
	}
	invalid := entry("TemplateA", 4, 70, 8)
	invalid.Name = "TemplateB" // The payload cannot replace a different template identity.
	w.handleNPCDefinitionEvent(&npcDefinitionEvent{poll: true, entries: []store.NPCDefinitionRecord{
		entry("TemplateA", 2, 80, 2), entry("TemplateB", 2, 85, 3), entry("Metadata", 2, 100, 4),
		entry("TemplateA", 3, 120, 5), entry("TemplateB", 3, 130, 6), entry("TemplateA", 2, 10, 7), invalid,
	}})
	if state.lastChange != 8 || state.versions["TemplateA"] != 3 || state.versions["TemplateB"] != 3 || state.versions["Metadata"] != 2 ||
		a.Def != &w.npcs[0] || secondA.Def != a.Def || b.Def != &w.npcs[1] || a.HP != 80 || secondA.HP != 70 || b.HP != 85 ||
		a.Def.Score.MaxHP != 120 || b.Def.Score.MaxHP != 130 || metadata.Def.ExpReward != 1 {
		t.Fatalf("batch cursor=%d versions=%v live HP=%d,%d,%d max HP=%d,%d metadata EXP=%d",
			state.lastChange, state.versions, a.HP, secondA.HP, b.HP, a.Def.Score.MaxHP, b.Def.Score.MaxHP, metadata.Def.ExpReward)
	}
	checkFrames := func(p *Player, removals, creates []*Mob) {
		t.Helper()
		wantRemovals, wantCreates := make(map[uint16]bool), make(map[uint16]*Mob)
		for _, m := range removals {
			wantRemovals[m.ID] = true
		}
		for _, m := range creates {
			wantCreates[m.ID] = m
		}
		for _, packet := range readPvPTestPackets(t, p) {
			header := wire.ParseHeader(packet)
			switch header.Type {
			case wire.OpRemoveMob:
				if !wantRemovals[header.ID] {
					t.Fatalf("unexpected removal for player %d: %d", p.ID, header.ID)
				}
				delete(wantRemovals, header.ID)
			case wire.OpCreateMob:
				id := binary.LittleEndian.Uint16(packet[16:18])
				m := wantCreates[id]
				if m == nil || wantRemovals[id] || !bytes.Equal(packet[12:], w.mobCreationPacket(m, w.now())[12:]) {
					t.Fatalf("unexpected or stale creation for player %d: %d", p.ID, id)
				}
				delete(wantCreates, id)
			}
		}
		if len(wantRemovals) != 0 || len(wantCreates) != 0 || p.Session.IsClosed() {
			t.Fatalf("incomplete scene for player %d: removals=%v creates=%v", p.ID, wantRemovals, wantCreates)
		}
	}
	publicActors := []*Mob{a, secondA}
	privateActors := []*Mob{a, secondA, b}
	checkFrames(public, publicActors, publicActors)
	checkFrames(private, privateActors, privateActors)
	checkFrames(slow, publicActors, nil)
	if !slow.sceneIncomplete {
		t.Fatal("saturated observer did not retain pending scene work")
	}
	w.continueIncompleteScenes()
	checkFrames(slow, nil, publicActors)
	if slow.sceneIncomplete || !slow.hasVisible(a.ID) || !slow.hasVisible(secondA.ID) || slow.hasVisible(b.ID) {
		t.Fatal("retry did not recover the final public scene")
	}
}

func loadTestNPCDefinitions(t *testing.T, w *World, generators []model.NPCGener) {
	t.Helper()
	seeds, err := w.prepareNPCDefinitions(generators)
	settleWrites(w)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.loadStoredNPCDefinitions(seeds); err != nil {
		t.Fatal(err)
	}
}

func TestNPCDefinitionRejectsZeroMaxHPBeforeSaveOrLiveApply(t *testing.T) {
	for _, tc := range []struct {
		name, kind, role string
		editCode         string
		alwaysAwake      bool
	}{
		{"guard", model.TipoNPC, "city_guard", "invalid_definition", true},
		{"monster", model.TipoMonstro, "", "not_editable", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkZeroHPDefinitionRejection(t, tc.kind, tc.role, tc.editCode, tc.alwaysAwake)
		})
	}
}

func checkZeroHPDefinitionRejection(t *testing.T, kind, role, editCode string, alwaysAwake bool) {
	t.Helper()
	w := newZoneTestWorld()
	w.channel = 1
	def := model.NPCDef{Name: "CombatFixture", Tipo: kind, CombatRole: role,
		Score: &model.Score{Version: model.ScoreVersion, MaxHP: 100, CurHP: 100}}
	w.npcs = []model.NPCDef{def}
	source, err := json.Marshal(def)
	if err != nil {
		t.Fatal(err)
	}
	w.npcDefinitionState = &npcDefinitionRuntime{source: map[string]json.RawMessage{def.Name: source},
		active: map[string]bool{def.Name: true}, versions: map[string]uint32{def.Name: 1}}
	g := &generState{def: model.NPCGener{Enabled: true, MaxNumMob: 3,
		Segments: [model.MaxGenerSegments]model.GenerSegment{{X: 2100, Y: 2100}}}}
	active := w.spawnGeneratorMob(g, &w.npcs[0], 0)
	settleWrites(w)
	other := w.spawnGeneratorMob(g, &w.npcs[0], 0)
	settleWrites(w)
	if active == nil || other == nil {
		t.Fatal("could not spawn both combat fixtures")
	}
	active.Awake, active.HP = true, 60
	w.activeMobs[active.ID] = active

	def.Score = &model.Score{Version: model.ScoreVersion}
	edit, err := json.Marshal(def)
	if err != nil {
		t.Fatal(err)
	}
	cmd := control.NPCDefinitionCommand{Name: def.Name, Definition: edit}
	if _, code, err := w.validateNPCDefinition(cmd, 1, source); err != nil || code != editCode {
		t.Errorf("edit validation code=%q, error=%v, want %q", code, err, editCode)
	}
	entry := store.NPCDefinitionRecord{Channel: 1, Name: def.Name, Version: 2, ChangeID: 1, Definition: edit}
	w.handleNPCDefinitionEvent(&npcDefinitionEvent{entries: []store.NPCDefinitionRecord{entry}, poll: true})
	settleWrites(w)
	if w.npcDefinitionState.versions[def.Name] != 1 || active.HP != 60 || !active.Awake || active.Dead ||
		other.HP != 100 || other.Awake != alwaysAwake || other.Dead {
		t.Error("rejected edit changed the revision or existing actor state")
	}
	spawned := w.spawnGeneratorMob(g, &w.npcs[0], 0)
	settleWrites(w)
	if spawned == nil || spawned.HP != 100 || spawned.Dead {
		t.Fatal("new actor did not spawn with the previous definition's HP")
	}
}

func TestNPCDefinitionIndexKeepsFirstNormalizedMatch(t *testing.T) {
	npcs := []model.NPCDef{{Name: "Room_Mob"}, {Name: "Room Mob"}}
	prepared, err := PrepareWorld(npcs, nil, model.Catalog{}, [model.MaxCarry]int{}, model.VolatileCatalog{},
		model.CharacterTemplateFile{}, model.TerrainMap{})
	if err != nil {
		t.Fatal(err)
	}
	w := prepared.world
	if w.npcDefsByName["Room Mob"] != &w.npcs[0] {
		t.Fatal("prepared world did not index the first normalized template")
	}
	for _, name := range []string{"Room_Mob", "Room Mob"} {
		if got := w.npcDefByName(name); got != &w.npcs[0] {
			t.Fatalf("%q resolved to %p, want %p", name, got, &w.npcs[0])
		}
	}
	if w.npcDefByName("room_mob") != nil {
		t.Fatal("template lookup lost case sensitivity")
	}
}

func TestNPCDefinitionUpdateIsolatesChannelsWithEqualEntityIDs(t *testing.T) {
	source, err := data.LoadNPCs("../../data/npcs/Aylin.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := data.LoadCatalog("../../data/catalog/itemlist.csv", "../../data/catalog/Itemname.csv", "../../data/catalog/SkillData.csv")
	if err != nil {
		t.Fatal(err)
	}
	original, err := json.Marshal(source[0])
	if err != nil {
		t.Fatal(err)
	}
	worlds := make([]*World, 2)
	for i := range worlds {
		w := inlineWorld(&World{channel: uint8(i + 1), npcs: data.CloneNPCs(source), items: catalog.Items,
			npcDefinitionState: &npcDefinitionRuntime{
				source: map[string]json.RawMessage{"Aylin": original}, active: map[string]bool{"Aylin": true},
				versions: map[string]uint32{"Aylin": 1},
			},
		})
		w.npcDefsByName = indexNPCDefinitionsByName(w.npcs)
		w.dropListIndex = newDropListData([]dropListRelation{{monster: "cached"}})
		w.mobsByID = map[uint16]*Mob{1300: {ID: 1300, Def: &w.npcs[0], X: 2468, Y: 1996, HP: w.npcs[0].Score.MaxHP, InstanceID: "local-instance"}}
		worlds[i] = w
	}
	changed := data.CloneNPCs(source)[0]
	changed.ExpReward++
	changed.Score.MaxHP--
	changed.Score.CurHP = changed.Score.MaxHP
	raw, err := json.Marshal(changed)
	if err != nil {
		t.Fatal(err)
	}
	entry := store.NPCDefinitionRecord{Channel: 1, Name: "Aylin", Version: 2, ChangeID: 1, Definition: raw}
	for _, w := range worlds {
		w.installNPCDefinitionChanges([]store.NPCDefinitionRecord{entry})
	}
	first, second := worlds[0].mobsByID[1300], worlds[1].mobsByID[1300]
	if worlds[0].npcDefByName("Aylin") != first.Def || worlds[1].npcDefByName("Aylin") != second.Def {
		t.Fatal("indexed lookup missed the channel-local definition")
	}
	if worlds[0].dropListIndex != nil || worlds[1].dropListIndex == nil || len(worlds[1].dropListIndex.relations) != 1 {
		t.Fatal("drop cache invalidation crossed a channel or retained stale data")
	}
	if first.Def != &worlds[0].npcs[0] || first.X != 2468 || first.Y != 1996 || first.InstanceID != "local-instance" ||
		first.HP != changed.Score.MaxHP || first.Def.ExpReward != changed.ExpReward {
		t.Fatalf("live entity was replaced or not updated: %+v", first)
	}
	if second.Def.ExpReward != source[0].ExpReward || second.HP != source[0].Score.MaxHP ||
		second.Def.Score.MaxHP != source[0].Score.MaxHP || worlds[1].npcDefinitionState.versions["Aylin"] != 1 {
		t.Fatal("update crossed channel boundary or mutated the source")
	}
	// Replayed and invalid revisions cannot replace the accepted definition.
	entry.Definition = original
	worlds[0].installNPCDefinitionChanges([]store.NPCDefinitionRecord{entry})
	entry.Version = 3
	changed.Name = "AnotherNPC"
	entry.Definition, _ = json.Marshal(changed)
	worlds[0].installNPCDefinitionChanges([]store.NPCDefinitionRecord{entry})
	if first.Def.Name != "Aylin" || first.Def.ExpReward != source[0].ExpReward+1 || worlds[0].npcDefinitionState.versions["Aylin"] != 2 {
		t.Fatal("stale or identity-changing revision replaced the live definition")
	}
}

func TestDropSpawnIndexIgnoresDisabledColosseum(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("enabled_%t", enabled), func(t *testing.T) {
			generator := model.NPCGener{Index: 0, Label: 1, Enabled: true, Leader: "ArenaMob", Follower: "ArenaMob"}
			w := inlineWorld(&World{npcs: []model.NPCDef{{Name: "ArenaMob"}}, colosseum: &colosseumRuntime{config: model.ColosseumConfig{Enabled: enabled}}})
			w.colosseum.generators[model.ColosseumTierN] = map[int]*generState{1: {def: generator}}
			if _, err := w.prepareNPCDefinitions(nil); err != nil {
				t.Fatal(err)
			}
			if got := w.npcDefinitionState.spawned["ArenaMob"]; got != enabled {
				t.Fatalf("spawn index enabled=%t, want %t", got, enabled)
			}
		})
	}
}

func TestNPCStockEditRejectsOldGridUntilReopen(t *testing.T) {
	w, p, backend := handlerTestWorld(t)
	catalog, err := data.LoadCatalog("../../data/catalog/itemlist.csv", "../../data/catalog/Itemname.csv", "../../data/catalog/SkillData.csv")
	if err != nil {
		t.Fatal(err)
	}
	defs, err := data.LoadNPCs("../../data/npcs/Aki.json")
	if err != nil {
		t.Fatal(err)
	}
	defs[0].Vende = []model.Item{{Index: 411}}
	w.npcs, w.items, w.channel = defs, catalog.Items, 1
	raw, _ := json.Marshal(defs[0])
	w.npcDefinitionState = &npcDefinitionRuntime{source: map[string]json.RawMessage{"Aki": raw}, active: map[string]bool{"Aki": true}, versions: map[string]uint32{"Aki": 1}}
	shop := &Mob{ID: 1100, X: 2101, Y: 2100, Def: &w.npcs[0], HP: w.npcs[0].Score.MaxHP}
	w.registerMobSpatial(shop)
	p.show(shop.ID)
	p.ShopNPC, p.Char.Gold, p.Char.Inv = shop.ID, 2_000_000_000, [64]model.Item{}
	request := make([]byte, 24)
	binary.LittleEndian.PutUint16(request[12:14], shop.ID)
	next := data.CloneNPCs(w.npcs)[0]
	next.Vende = []model.Item{{Index: 412}}
	change, _ := json.Marshal(next)
	w.installNPCDefinitionChanges([]store.NPCDefinitionRecord{{Channel: 1, Name: "Aki", Version: 2, ChangeID: 8, Definition: change}})
	w.onBuyItem(p.Session, request)
	if p.ShopNPC != 0 || p.Char.Inv[0].Index != 0 || p.Char.Gold != 2_000_000_000 || backend.saves != 0 {
		t.Fatal("old grid request bought replacement stock")
	}
	// Only an explicit validated interaction may reopen the merchant.
	reopen := make([]byte, 20)
	binary.LittleEndian.PutUint16(reopen[12:14], shop.ID)
	w.onUseNPC(p.Session, reopen)
	if p.ShopNPC != shop.ID {
		t.Fatal("merchant could not reopen")
	}
	w.onBuyItem(p.Session, request)
	if p.Char.Inv[0].Index != 412 || backend.saves != 1 {
		t.Fatal("reopened shop did not use the new stock")
	}
}

func TestNPCPointNotificationDoesNotSkipPollRevisions(t *testing.T) {
	w := inlineWorld(&World{channel: 1, npcDefinitionState: &npcDefinitionRuntime{lastChange: 3}})
	w.npcDefinitionState.polling.Store(true)
	w.handleNPCDefinitionEvent(&npcDefinitionEvent{entries: []store.NPCDefinitionRecord{{Channel: 1, ChangeID: 9}}})
	if w.npcDefinitionState.lastChange != 3 || !w.npcDefinitionState.polling.Load() {
		t.Fatal("point notification changed the poll checkpoint")
	}
	w.handleNPCDefinitionEvent(&npcDefinitionEvent{poll: true, entries: []store.NPCDefinitionRecord{{Channel: 1, ChangeID: 5}, {Channel: 2, ChangeID: 20}}})
	if w.npcDefinitionState.lastChange != 5 || w.npcDefinitionState.polling.Load() {
		t.Fatal("poll checkpoint did not follow its own channel batch")
	}
	w.npcDefinitionState.polling.Store(true)
	w.handleNPCDefinitionEvent(&npcDefinitionEvent{poll: true})
	if w.npcDefinitionState.polling.Load() {
		t.Fatal("empty poll did not release polling")
	}
}

type npcPollTestStore struct {
	*craftStore
	store.NPCDefinitionStore
	calls   atomic.Int32
	entered chan struct{}
	release <-chan struct{}
	err     error
}

func (s *npcPollTestStore) LoadNPCDefinitionChanges(ctx context.Context, _ uint8, _ int64) ([]store.NPCDefinitionRecord, error) {
	s.calls.Add(1)
	s.entered <- struct{}{}
	select {
	case <-s.release:
		return []store.NPCDefinitionRecord{}, s.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestNPCDefinitionPollingBoundsDatabaseWork(t *testing.T) {
	release := make(chan struct{})
	backend := &npcPollTestStore{craftStore: &craftStore{}, entered: make(chan struct{}, 2), release: release}
	w := inlineWorld(&World{store: backend, channel: 1, commands: make(chan command, 2), npcDefinitionState: &npcDefinitionRuntime{}})
	now := time.Now()
	w.tickNPCDefinitionChanges(now)
	select {
	case <-backend.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("poll did not start")
	}
	for i := 0; i < 100; i++ {
		w.tickNPCDefinitionChanges(now.Add(time.Hour))
	}
	if backend.calls.Load() != 1 {
		t.Fatal("overlapping ticks started concurrent database polls")
	}
	close(release)
	var cmd command
	select {
	case cmd = <-w.commands:
	case <-time.After(10 * time.Second):
		t.Fatal("poll did not return to actor")
	}
	w.handleNPCDefinitionEvent(cmd.npcDefinitions)
	w.tickNPCDefinitionChanges(now.Add(time.Second))
	if backend.calls.Load() != 1 {
		t.Fatal("poll bypassed its interval")
	}
	w.tickNPCDefinitionChanges(now.Add(npcDefinitionPollInterval))
	select {
	case <-backend.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("next due poll did not start")
	}
	select {
	case cmd = <-w.commands:
	case <-time.After(10 * time.Second):
		t.Fatal("next poll did not complete")
	}
	w.handleNPCDefinitionEvent(cmd.npcDefinitions)
	if backend.calls.Load() != 2 || w.npcDefinitionState.polling.Load() {
		t.Fatal("poll lifecycle did not complete")
	}
}

func TestNPCPollFailureAndFullQueueRetainCheckpoint(t *testing.T) {
	for _, mode := range []string{"database failure", "full queue"} {
		t.Run(mode, func(t *testing.T) {
			release := make(chan struct{})
			close(release)
			backend := &npcPollTestStore{craftStore: &craftStore{}, entered: make(chan struct{}, 1), release: release}
			if mode == "database failure" {
				backend.err = errors.New("injected poll failure")
			}
			w := inlineWorld(&World{store: backend, channel: 1, commands: make(chan command), npcDefinitionState: &npcDefinitionRuntime{lastChange: 11}})
			failures, drops := metricNPCDefinitionPollFailures.Value(), metricNPCDefinitionQueueDrops.Value()
			w.tickNPCDefinitionChanges(time.Now())
			deadline := time.Now().Add(10 * time.Second)
			for w.npcDefinitionState.polling.Load() && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			if w.npcDefinitionState.polling.Load() || w.npcDefinitionState.lastChange != 11 {
				t.Fatal("failure advanced or stranded checkpoint")
			}
			if mode == "database failure" && metricNPCDefinitionPollFailures.Value() != failures+1 {
				t.Fatal("poll failure metric missing")
			}
			if mode == "full queue" && metricNPCDefinitionQueueDrops.Value() != drops+1 {
				t.Fatal("queue drop metric missing")
			}
		})
	}
}

type npcSaveTestStore struct {
	*craftStore
	store.NPCDefinitionStore
	record    store.NPCDefinitionRecord
	afterSave func()
}

type npcBootTestStore struct {
	*craftStore
	store.NPCDefinitionStore
	record         store.NPCDefinitionRecord
	checkpointRead bool
}

func (s *npcBootTestStore) SyncNPCDefinitions(context.Context, uint8, []store.NPCDefinitionSeed) error {
	return nil
}
func (s *npcBootTestStore) NPCDefinitionChangeCursor(context.Context, uint8) (int64, error) {
	s.checkpointRead = true
	return 3, nil
}
func (s *npcBootTestStore) LoadNPCDefinitions(context.Context, uint8) ([]store.NPCDefinitionRecord, error) {
	if !s.checkpointRead {
		return nil, fmt.Errorf("snapshot read before checkpoint")
	}
	return []store.NPCDefinitionRecord{s.record}, nil
}

func TestNPCBootReadsCheckpointBeforeSnapshot(t *testing.T) {
	w, _, base := handlerTestWorld(t)
	defs, err := data.LoadNPCs("../../data/npcs/Aki.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := data.LoadCatalog("../../data/catalog/itemlist.csv", "../../data/catalog/Itemname.csv", "../../data/catalog/SkillData.csv")
	if err != nil {
		t.Fatal(err)
	}
	w.npcs, w.items, w.channel = defs, catalog.Items, 1
	raw, _ := json.Marshal(defs[0])
	w.store = &npcBootTestStore{craftStore: base, record: store.NPCDefinitionRecord{Channel: 1, Name: "Aki", Version: 2, ChangeID: 4, Definition: raw}}
	loadTestNPCDefinitions(t, w, []model.NPCGener{{Enabled: true, Leader: "Aki"}})
	if w.npcDefinitionState.lastChange != 3 || w.npcDefinitionState.versions["Aki"] != 2 {
		t.Fatal("concurrent snapshot revision was not replayable")
	}
}

func (s *npcSaveTestStore) SaveNPCDefinition(_ context.Context, channel uint8, name string, expected uint32, raw json.RawMessage, _ bool, _, _ string) (store.NPCDefinitionRecord, error) {
	s.record = store.NPCDefinitionRecord{Channel: channel, Name: name, Version: expected + 1, Definition: raw}
	if s.afterSave != nil {
		s.afterSave()
	}
	return s.record, nil
}

func TestNPCSaveReportsActorAcknowledgement(t *testing.T) {
	for _, mode := range []string{"applied", "cancelled", "busy"} {
		t.Run(mode, func(t *testing.T) {
			pending := mode != "applied"
			w, _, base := handlerTestWorld(t)
			defs, err := data.LoadNPCs("../../data/npcs/Aki.json")
			if err != nil {
				t.Fatal(err)
			}
			catalog, err := data.LoadCatalog("../../data/catalog/itemlist.csv", "../../data/catalog/Itemname.csv", "../../data/catalog/SkillData.csv")
			if err != nil {
				t.Fatal(err)
			}
			w.npcs, w.items, w.channel = defs, catalog.Items, 1
			w.commands = make(chan command, 8)
			raw, _ := json.Marshal(defs[0])
			w.npcDefinitionState = &npcDefinitionRuntime{source: map[string]json.RawMessage{"Aki": raw}, active: map[string]bool{"Aki": true}, versions: map[string]uint32{"Aki": 1}}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second*5)
			defer cancel()
			backend := &npcSaveTestStore{craftStore: base}
			w.store = backend
			if mode == "cancelled" {
				backend.afterSave = cancel
			}
			if mode == "busy" {
				backend.afterSave = func() { w.staffOps.pending.Store(maxStaffInFlight) }
			}
			stop, stopped := make(chan struct{}), make(chan struct{})
			go func() { defer close(stopped); runStaffQueue(w, stop); settleWrites(w) }()
			result, err := w.SaveNPCDefinition(ctx, "editor", control.NPCDefinitionCommand{Version: 1, Channel: 1, ExpectedVersion: 1, Name: "Aki", Reason: "Update shop", Definition: raw}, func() bool { return true })
			close(stop)
			<-stopped
			if err != nil {
				t.Fatal(err)
			}
			want := "ok"
			if pending {
				want = "saved_pending"
			}
			if result.Code != want || (!pending && result.NPC.AppliedVersion != 2) || (pending && result.NPC.AppliedVersion != 0) {
				t.Fatalf("unexpected save acknowledgement: code=%s applied=%d", result.Code, result.NPC.AppliedVersion)
			}
		})
	}
}

func TestNPCStockEditDuringPurchasePreservesCommittedItem(t *testing.T) {
	w, p, _, shop, backend, queue, release := criticalShopFixture(t, "buy")
	w.handle(command{s: p.Session, pkt: criticalShopRequest("buy", p, shop.ID)})
	awaitCriticalWrite(t, backend.entered)
	w.invalidateNPCShopWindows(shop.Def.Name)
	shop.Def.Vende = []model.Item{{Index: 4147}}
	// A reopen packet stays behind the pending transaction.
	reopen := inboundPacket(wire.OpUseNPC, 20)
	binary.LittleEndian.PutUint16(reopen[12:14], shop.ID)
	if !w.deferCriticalCommand(command{s: p.Session, pkt: reopen}) {
		t.Fatal("shop interaction bypassed purchase reservation")
	}
	release()
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if p.Char.Inv[1].Index != 400 || p.Char.Gold != 9000 {
		t.Fatal("live edit changed the admitted purchase")
	}
	nextPacket(t, p) // Original buy confirmation.
	packet := nextPacket(t, p)
	want := wire.SendItem(p.ID, placeInv, 1, p.Char.Inv[1])
	if string(packet[12:]) != string(want[12:]) || wire.ParseHeader(packet).Type != wire.ParseHeader(want).Type {
		t.Fatal("committed item was not reconciled after shop invalidation")
	}
	packet = nextPacket(t, p)
	want = wire.UpdateEtc(p.ID, *p.Char)
	if string(packet[12:]) != string(want[12:]) || wire.ParseHeader(packet).Type != wire.ParseHeader(want).Type {
		t.Fatal("committed gold was not reconciled")
	}
}

func TestNPCDefinitionReferencesUseExactTemplateNames(t *testing.T) {
	npcs := []model.NPCDef{{Name: "Shop"}, {Name: "shop"}, {Name: "BlackOracle", ServiceIdentity: "Black_Oracle"}}
	used, err := npccontent.RequiredNames(npcs, npccontent.Sources{Generators: []model.NPCGener{{Enabled: true, Leader: "shop", Follower: "shop"}}, Quests: model.QuestFile{Quests: []model.QuestDef{{NPC: "BlackOracle"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if used["Shop"] || !used["shop"] || !used["BlackOracle"] || len(used) != 2 {
		t.Fatalf("reference discovery changed template identity: %v", used)
	}
}

func TestL6MasterGridBeforeActivation(t *testing.T) {
	npcs, err := data.LoadNPCs("../../data/npcs")
	if err != nil {
		t.Fatal(err)
	}
	catalog, _ := fairyDustCatalog(t)
	checked := 0
	for _, master := range npcs {
		if master.Score == nil || master.Score.Merchant != 19 {
			continue
		}
		checked++
		source, err := json.Marshal(master)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := npccontent.ValidateEditable(source, master, catalog.Items); err != nil {
			t.Fatalf("%s: %v", master.Name, err)
		}
		for slot := 0; slot < 27; slot++ {
			changed := master
			changed.Vende = append([]model.Item(nil), master.Vende...)
			if slot%9 == 8 {
				changed.Vende[slot] = master.Vende[0]
			} else {
				changed.Vende[slot] = model.Item{}
			}
			raw, _ := json.Marshal(changed)
			if _, err := npccontent.ValidateEditable(raw, master, catalog.Items); err != npccontent.SkillSlotError(slot+1) {
				t.Fatalf("slot %d: %v", slot+1, err)
			}
		}
		if master.InteractionName() != "Foema_Ancian" {
			continue
		}
		for _, pos := range []int{5, 6, 7} {
			changed := master
			changed.Vende = append([]model.Item(nil), master.Vende...)
			changed.Vende[pos], changed.Vende[1] = changed.Vende[1], changed.Vende[pos]
			raw, _ := json.Marshal(changed)
			if pos == 5 {
				if _, err := npccontent.ValidateEditable(raw, master, catalog.Items); err != nil {
					t.Fatal(err)
				}
				continue
			}
			for _, channel := range []uint8{1, 2} {
				w := newZoneTestWorld()
				w.channel = channel
				w.items = catalog.Items
				w.npcs = []model.NPCDef{master}
				w.npcDefinitionState = &npcDefinitionRuntime{source: map[string]json.RawMessage{master.Name: source}, active: map[string]bool{master.Name: true}, versions: map[string]uint32{master.Name: 3}}
				cmd := control.NPCDefinitionCommand{Name: master.Name, Definition: raw}
				if _, code, err := w.validateNPCDefinition(cmd, 3, source); code != "invalid_definition" || err != npccontent.SkillSlotError(pos+1) {
					t.Fatalf("slot %d code %s %v", pos+1, code, err)
				}
				entry := store.NPCDefinitionRecord{Channel: channel, Name: master.Name, Version: 4, ChangeID: 1, Definition: raw}
				w.handleNPCDefinitionEvent(&npcDefinitionEvent{entries: []store.NPCDefinitionRecord{entry}, poll: true})
				if w.npcDefinitionState.versions[master.Name] != 3 || w.npcs[0].Vende[1].Index != 5027 {
					t.Fatal("changed invalid override")
				}
			}
		}
	}
	if checked != 4 {
		t.Fatalf("masters %d", checked)
	}
}

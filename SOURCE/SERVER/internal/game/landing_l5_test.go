package game

import (
	"reflect"
	"strconv"
	"testing"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

func TestL5LandingPendingDefeat(t *testing.T) {
	w := newZoneTestWorld()
	m := &Mob{ID: 2100, X: 2200, Y: 2200, Dead: true, pendingDefeat: true}
	w.registerMobSpatial(m)
	p := addZonePlayer(w, 1, 2201, 2200, 300)
	p.show(m.ID)
	w.hideStaleSceneMobs(p)
	if !p.hasVisible(m.ID) || !w.positionOccupied(2200, 2200, nil) {
		t.Fatal("premature release")
	}
	p.X = 2300
	w.hideStaleSceneMobs(p)
	if p.hasVisible(m.ID) {
		t.Fatal("stale observer")
	}
	w.resurrectPendingKillMobs([]*killRewardPlan{{mob: m, mobHPBeforeDeath: 31}})
	if m.Dead || m.pendingDefeat || m.HP != 31 || !w.positionOccupied(2200, 2200, nil) {
		t.Fatal("rollback lost occupant")
	}
}

func TestL5LandingQuestReservation(t *testing.T) {
	w, p, _, _, base, q, release := criticalTreasuryFixture(t, 0)
	p.Char.UID = "l5-quest"
	w.playersByCharacterUID = map[string]*Player{p.Char.UID: p}
	p.Char.Gold = 80
	x, y := p.X, p.Y
	quest := simpleQuest(77, "Keeper")
	quest.Requires.Gold = 20
	quest.Rewards.Teleport = &model.QuestTeleport{X: 2086, Y: 2093}
	w.executeQuest(p.Session, p, &Mob{}, &quest)
	key := criticalTile(2086, 2093, "")
	if w.criticalTeleportTiles[key] != p || p.Char.Gold != 80 || p.X != x || p.Y != y {
		t.Fatalf("admission lost reservation or charged early: %v %d", w.criticalTeleportTiles[key] != nil, p.Char.Gold)
	}
	proposal := awaitCriticalWrite(t, base.entered)
	if proposal.character == nil || proposal.accounts[0].Chars[p.CharSlot].Gold != 60 {
		t.Fatal("incomplete snapshot")
	}
	release()
	w.applyCriticalCompletion(awaitCriticalResult(t, q))
	if w.criticalTeleportTiles[key] != nil || p.Char.Gold != 60 || p.X != 2086 || p.Y != 2093 || w.shuttingDown {
		t.Fatal("settlement mismatch")
	}
}

func TestL5LandingQuestFullRing(t *testing.T) {
	w := newZoneTestWorld()
	p := addZonePlayer(w, 1, 2200, 2200, 300)
	p.Char.Gold = 40
	st := &atomicCharStateMemoryStore{}
	w.store = st
	quest := simpleQuest(77, "Keeper")
	quest.Requires.Gold = 10
	quest.Rewards.Teleport = &model.QuestTeleport{X: 2086, Y: 2093}
	w.criticalTeleportTiles = map[criticalTeleportTile]*Player{}
	for x := 2083; x <= 2089; x++ {
		for y := 2090; y <= 2096; y++ {
			w.criticalTeleportTiles[criticalTile(uint16(x), uint16(y), "")] = &Player{}
		}
	}
	w.executeQuest(p.Session, p, &Mob{}, &quest)
	if p.Char.Gold != 40 || st.atomicSaves != 0 || p.X != 2200 {
		t.Fatal("occupied quest charged")
	}
}

func TestInstalledQuestRoutesReserveDistinctLandings(t *testing.T) {
	quests, err := data.LoadQuests("../../data/content/quests.json")
	if err != nil {
		t.Fatal(err)
	}
	zones, err := data.LoadQuestZones("../../data/content/quest_zones.json")
	if err != nil {
		t.Fatal(err)
	}
	terrain := loadFollowerBoundaryTerrain(t)
	routes := 0
	for _, quest := range quests.Quests {
		if quest.Rewards.Teleport == nil {
			continue
		}
		routes++
		t.Run(quest.NPC, func(t *testing.T) {
			for free := range 3 {
				t.Run(strconv.Itoa(free)+"-tiles", func(t *testing.T) {
					verifyQuestTravelCapacity(t, terrain, zones.Zones, &quest, free)
				})
			}
		})
	}
	if routes == 0 {
		t.Fatal("no installed quest travel routes found")
	}
	t.Logf("checked %d installed routes at three landing capacities", routes)
}

func verifyQuestTravelCapacity(t *testing.T, terrain model.TerrainMap, zones []model.QuestZone, quest *model.QuestDef, free int) {
	t.Helper()
	travelers := make([]*Player, 3)
	for i := range travelers {
		p, _ := networkedTestPlayer(uint16(i+1), "Traveler"+strconv.Itoa(i+1), uint16(2090+i), 2090)
		p.Char.Score.Level = quest.Requires.MinLevel
		applyScore(p.Char)
		p.Char.Gold = 1000 + quest.Requires.Gold
		for i, item := range quest.Consumes {
			p.Char.Inv[i] = model.Item{Index: item.Index, UID: p.Char.UID + "-fee",
				Eff: [6]byte{effectAmount, byte(item.Quantity())}}
		}
		if recharge := quest.Recharge; recharge != nil {
			p.Char.Inv[len(quest.Consumes)] = model.Item{Index: recharge.Item, UID: p.Char.UID + "-recharge"}
		}
		travelers[i] = p
	}
	target := quest.Rewards.Teleport
	observer, _ := networkedTestPlayer(4, "Observer", target.X, target.Y+4)
	w := worldWithNetworkedPlayers(append(travelers, observer)...)
	w.terrain, w.questZones = terrain, zones
	claimCriticalTestPlayers(t, w, travelers...)
	settleWrites(w)
	gate, release := criticalGate(t)
	backend := &criticalTestStore{entered: make(chan criticalWrite, len(travelers)), release: gate}
	queue := newCriticalTestQueue(t, &criticalStateTestStore{&criticalBatchTestStore{backend}}, 2, len(travelers))
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(queue)

	w.criticalTeleportTiles = make(map[criticalTeleportTile]*Player)
	blocker := &Player{}
	for x := target.X - 3; x <= target.X+3; x++ {
		for y := target.Y - 3; y <= target.Y+3; y++ {
			w.criticalTeleportTiles[criticalTile(x, y, "")] = blocker
		}
	}
	opened := make(map[criticalTeleportTile]struct{}, free)
	for x := target.X - 3; x <= target.X+3 && len(opened) < free; x++ {
		for y := target.Y - 3; y <= target.Y+3 && len(opened) < free; y++ {
			p := travelers[0]
			if !terrain.Walkable(x, y) || !w.guildCityAreaAllowed(p.Char, x, y) ||
				!w.oxDestinationAllowed(p, x, y) || !w.newbieZoneDestinationAllowed(p, x, y) ||
				!hiddenValleyDestinationAllowed(p, x, y, w.now()) {
				continue
			}
			tile := criticalTile(x, y, "")
			opened[tile] = struct{}{}
			delete(w.criticalTeleportTiles, tile)
		}
	}
	if len(opened) != free {
		t.Fatalf("installed map yielded %d legal test tiles, want %d", len(opened), free)
	}
	before := make(map[*Player]model.Char, len(travelers))
	for i, p := range travelers {
		before[p] = cloneCharacterState(p.Char)
		if reason, ok := w.questRequirementsMet(p, quest); !ok {
			t.Fatalf("quest fixture is ineligible: %s", reason)
		}
		w.executeQuest(p.Session, p, nil, quest)
		settleWrites(w)
		if w.criticalPlayerReserved(p) != (i < free) || !reflect.DeepEqual(*p.Char, before[p]) ||
			len(p.SpecialCoins) != 0 || p.QuestZoneEntry != "" {
			t.Fatalf("traveler %d was admitted incorrectly or changed state before acknowledgement", i+1)
		}
		packets := readPvPTestPackets(t, p)
		if i < free && len(packets) != 0 || i >= free && (len(packets) != 1 || wire.ParseHeader(packets[0]).Type != wire.OpMessagePanel) {
			t.Fatalf("traveler %d received incorrect packets before acknowledgement", i+1)
		}
	}
	if observer.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("observer saw arrivals before acknowledgement")
	}
	for i := range free {
		write := awaitCriticalWrite(t, backend.entered)
		if len(write.accounts) != 1 || write.character == nil {
			t.Fatalf("arrival %d did not send an atomic account and sidecar proposal", i+1)
		}
	}
	for tile := range opened {
		if owner := w.criticalTeleportTiles[tile]; owner == nil || owner.ID == 0 || int(owner.ID) > free {
			t.Fatalf("free tile %v was not reserved by an admitted traveler", tile)
		}
	}
	release()
	completions := make([]criticalPersistenceResult, free)
	for i := range completions {
		completions[i] = awaitCriticalResult(t, queue)
	}
	// Deliver the later admission first when two writes completed.
	if len(completions) == 2 && completions[0].id < completions[1].id {
		completions[0], completions[1] = completions[1], completions[0]
	}
	for _, completion := range completions {
		w.applyCriticalCompletion(completion)
		settleWrites(w)
	}
	seen := make(map[uint16]int)
	for _, pkt := range readPvPTestPackets(t, observer) {
		if header := wire.ParseHeader(pkt); header.Type == wire.OpAction {
			seen[header.ID]++
		}
	}
	for i, p := range travelers {
		previous := before[p]
		if i >= free {
			if !reflect.DeepEqual(*p.Char, previous) || p.X != previous.X || p.Y != previous.Y ||
				len(p.SpecialCoins) != 0 || observer.hasVisible(p.ID) || seen[p.ID] != 0 {
				t.Fatalf("rejected traveler %d was debited or published", p.ID)
			}
			continue
		}
		tile := criticalTile(p.X, p.Y, "")
		if _, ok := opened[tile]; !ok || w.criticalTeleportTiles[tile] != nil || !observer.hasVisible(p.ID) || seen[p.ID] != 1 ||
			p.Char.Gold != previous.Gold-quest.Requires.Gold || w.criticalPlayerReserved(p) {
			t.Fatalf("traveler %d did not use and release a distinct tile or publish exactly one warp", p.ID)
		}
		delete(opened, tile)
		for _, item := range quest.Consumes {
			if countInventoryItem(p.Char, item.Index) != 0 {
				t.Fatalf("traveler %d did not pay the configured entry item", p.ID)
			}
		}
		if recharge := quest.Recharge; recharge != nil {
			if countInventoryItem(p.Char, recharge.Item) != 0 ||
				counterBalance(p, recharge.Counter) != recharge.Amount-quest.ConsumeCounters[recharge.Counter] {
				t.Fatalf("traveler %d did not redeem and spend the configured entry allowance", p.ID)
			}
		}
		if zone := w.questZoneAt(p.X, p.Y); zone != nil && (p.QuestZoneEntry != zone.Name || w.questZoneViolation(p, zone) != "") {
			t.Fatalf("traveler %d lacked zone admission after settlement", p.ID)
		}
	}
	if len(queue.pending) != 0 || len(backend.entered) != 0 || w.shuttingDown {
		t.Fatal("quest capacity check left an unexpected write or containment")
	}
}

func TestL5LandingRepairSnapshot(t *testing.T) {
	w := newZoneTestWorld()
	p := partyTestPlayer(1, 2200, 2200)
	other := partyTestPlayer(2, 2201, 2200)
	p.Session = net.NewTestSession(1, 5)
	p.show(other.ID)
	p.requestSceneRepair(other.ID)
	for i := 0; i < 3; i++ {
		p.Session.Send(wire.RemoveItem(12))
	}
	w.showPlayerTo(p, other)
	if !p.sceneIncomplete || !p.hasVisible(other.ID) || p.Session.QueuedPacketsForTest() != 3 {
		t.Fatal("partial repair")
	}
	p.Session.DequeuePacketForTest()
	w.showPlayerTo(p, other)
	if p.sceneRepairs[other.ID] || p.Session.QueuedPacketsForTest() != 4 || p.Session.IsClosed() {
		t.Fatal("retry failed")
	}
}

func TestL5ClockQuestRejection(t *testing.T) {
	w, p, _, _, base, q, release := criticalTreasuryFixture(t, 0)
	p.Char.UID = "l5-rejected"
	w.playersByCharacterUID = map[string]*Player{p.Char.UID: p}
	base.failure = criticalCertifiedRejection(t)
	p.Char.Gold = 90
	x, y := p.X, p.Y
	quest := simpleQuest(78, "Keeper")
	quest.Requires.Gold = 30
	quest.Rewards.Teleport = &model.QuestTeleport{X: 2086, Y: 2093}
	w.executeQuest(p.Session, p, &Mob{}, &quest)
	key := criticalTile(2086, 2093, "")
	if w.criticalTeleportTiles[key] != p {
		t.Fatal("unreserved proposal")
	}
	awaitCriticalWrite(t, base.entered)
	release()
	w.applyCriticalCompletion(awaitCriticalResult(t, q))
	if w.shuttingDown || w.criticalTeleportTiles[key] != nil || p.Char.Gold != 90 || p.X != x || p.Y != y {
		t.Fatal("rejection leaked state")
	}
}
func TestL5ClockChatPairReserve(t *testing.T) {
	s := net.NewTestSession(1, 8)
	for i := 0; i < 5; i++ {
		s.Send(wire.RemoveItem(3))
	}
	if queueChat(s, wire.MessagePanel("one"), wire.MessagePanel("two")) || s.QueuedPacketsForTest() != 5 || s.IsClosed() {
		t.Fatal("pair displaced required traffic")
	}
	if !queueChat(s, wire.MessagePanel("three")) || s.QueueFree() != 2 {
		t.Fatal("single frame admission")
	}
}

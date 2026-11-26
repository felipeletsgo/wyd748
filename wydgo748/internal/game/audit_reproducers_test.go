package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

// 1. Guild Leadership Hijack on Character Deletion (0x211) & Celestial Sealing (3443).
func TestReproGuildLeadershipHijackOnDeleteAndCelestialSeal(t *testing.T) {
	t.Run("character_deletion_0x211", func(t *testing.T) {
		uidA, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}
		uidB, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}
		w, leaderA, sessionA := newDeleteWorld(t, model.Char{
			UID:       uidA,
			Name:      "LeaderName",
			GuildID:   1,
			GuildRank: model.GuildRankLeader,
		})
		w.guilds = &model.GuildRegistry{
			Version: model.GuildRegistryVersion,
			Guilds: []model.Guild{{
				ID:   1,
				Name: "Alpha",
				Members: []model.GuildMember{{
					Character: "LeaderName",
					Account:   leaderA.Account.Name,
					Rank:      model.GuildRankLeader,
				}},
			}},
		}
		w.charNames = map[string]struct{}{"leadername": {}}

		w.onDeleteCharacter(sessionA, deleteCharacterPacket(0, "LeaderName", deleteTestPassword))
		if leaderA.Account.Chars[0].Name != "LeaderName" {
			t.Fatal("guild leader character deletion should have been rejected until leaving/dissolving guild")
		}
		if _, exists := w.charNames["leadername"]; !exists {
			t.Fatal("rejected guild leader deletion should preserve charNames reservation")
		}

		accB := &model.Account{
			Name:         "intruder",
			PasswordHash: "hash",
			Chars: []model.Char{{
				UID:       uidB,
				Name:      "LeaderName",
				GuildID:   1,
				GuildRank: model.GuildRankLeader,
				Score:     &model.Score{Version: model.ScoreVersion, Level: 0, MaxHP: 100, CurHP: 100},
			}},
		}
		w.repairGuildState(&accB.Chars[0], accB.Name)

		if accB.Chars[0].GuildID != 0 || accB.Chars[0].GuildRank != 0 {
			t.Fatalf("foreign account inherited guild leadership via repairGuildState: GuildID=%d GuildRank=%d",
				accB.Chars[0].GuildID, accB.Chars[0].GuildRank)
		}
	})

	t.Run("celestial_sealing_3443", func(t *testing.T) {
		uidA, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}
		uidB, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}
		w, p, _ := handlerTestWorld(t)
		p.Account.Name = "celowner"
		p.Char.UID = uidA
		p.Char.Name = "CelLeader"
		p.Char.Evolution = "celestial"
		p.Char.GuildID = 2
		p.Char.GuildRank = model.GuildRankLeader
		p.Char.Inv[0] = model.Item{Index: model.CelestialSealItem}
		w.items = map[uint16]model.ItemDef{model.CelestialSealItem: {Index: model.CelestialSealItem}}
		w.charNames = map[string]struct{}{"celleader": {}}
		w.guilds = &model.GuildRegistry{
			Version: model.GuildRegistryVersion,
			Guilds: []model.Guild{{
				ID:   2,
				Name: "CelGuild",
				Members: []model.GuildMember{{
					Character: "CelLeader",
					Account:   p.Account.Name,
					Rank:      model.GuildRankLeader,
				}},
			}},
		}

		w.useCelestialCapsule(p.Session, p, &p.Char.Inv[0], 0)
		if len(p.Account.CelestialCapsules) != 0 || p.Account.Chars[p.CharSlot].Name != "CelLeader" {
			t.Fatal("guild leader Celestial sealing should have been rejected until leaving/dissolving guild")
		}
		if _, exists := w.charNames["celleader"]; !exists {
			t.Fatal("rejected Celestial sealing should preserve charNames reservation")
		}

		accB := &model.Account{
			Name:         "intruder2",
			PasswordHash: "hash",
			Chars: []model.Char{{
				UID:       uidB,
				Name:      "CelLeader",
				GuildID:   2,
				GuildRank: model.GuildRankLeader,
				Score:     &model.Score{Version: model.ScoreVersion, Level: 0, MaxHP: 100, CurHP: 100},
			}},
		}
		w.repairGuildState(&accB.Chars[0], accB.Name)

		if accB.Chars[0].GuildID != 0 || accB.Chars[0].GuildRank != 0 {
			t.Fatalf("foreign account inherited guild leadership via repairGuildState: GuildID=%d GuildRank=%d",
				accB.Chars[0].GuildID, accB.Chars[0].GuildRank)
		}
	})
}

// 2. S2 Global Combat Freeze on Quarantined Guild / Instance.
func TestReproGlobalCombatFreezeOnQuarantinedGuildOrInstance(t *testing.T) {
	t.Run("quarantined_water_room_freezes_unrelated_open_world_kills", func(t *testing.T) {
		w, held, bystander, queue, _, _, _ := containedCriticalWorld(t, errors.New("water room commit lost"))
		base := &criticalTestStore{entered: make(chan criticalWrite, 4), failure: errors.New("water room commit lost")}
		rowsBackend := &criticalInstanceRowsTestStore{&criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}}
		queue.store = rowsBackend

		_, err := w.submitCriticalWrite(criticalWrite{
			accounts:     []*model.Account{accountStateSnapshot(held.Account)},
			instances:    &model.InstanceStateSnapshot{Version: model.InstanceStateVersion},
			instanceKeys: []store.InstanceParticipant{{Channel: 1, RuntimeID: "water-room-0"}},
		}, []*Player{held}, func(criticalPersistenceResult) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		awaitCriticalWrite(t, base.entered)
		awaitReadyCriticalResults(t, queue, 1)
		w.processCriticalCompletions(1)

		if w.criticalPlayerReserved(bystander) {
			t.Fatal("unrelated open-world player should not be personally fenced")
		}
		if w.criticalKillParticipantsReserved(bystander) {
			t.Fatalf("quarantined single instance runtime blocked unrelated open-world PvE kills: failedInstanceKeys=%v", queue.failedInstanceKeys)
		}
		if !w.criticalKillParticipantsReserved(bystander, &Mob{ID: 901, InstanceID: "water-room-0"}) {
			t.Fatal("mob inside the quarantined instance runtime must remain fenced")
		}
	})

	t.Run("quarantined_single_guild_freezes_unrelated_open_world_kills", func(t *testing.T) {
		w, held, bystander, queue, _, _, _ := containedCriticalWorld(t, errors.New("guild row commit lost"))
		// Directly install a per-guild quarantine fence on guild 7 while bystander is guildless.
		queue.failedGuildKeys = map[string]uint64{guildRowKey(store.GuildParticipant{GuildID: 7}): 99}
		_ = held

		if bystander.Char.GuildID != 0 {
			t.Fatal("bystander must be guildless")
		}
		if w.criticalKillParticipantsReserved(bystander) {
			t.Fatalf("quarantined single guild row blocked unrelated open-world PvE kills: failedGuildKeys=%v", queue.failedGuildKeys)
		}
		if !w.criticalKillParticipantsReserved(bystander, &Mob{ID: 902, GuildWarTower: true}) {
			t.Fatal("guild war tower must remain fenced while any guild row is quarantined")
		}
	})
}

// 3. S2 Full-World Maintenance Shutdown / Whole-Aggregate Quarantine on Empty Non-Nil instanceKeys.
func TestReproEmptyNonNilInstanceKeysTriggersWholeAggregateQuarantineAndShutdown(t *testing.T) {
	t.Run("settleOXRound_empty_non_nil_instanceKeys", func(t *testing.T) {
		w, clock := colosseumWorld(t, time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC))
		w.criticalAccountContainment = true
		runOXEvent(w, "start", true)
		winner := oxTestPlayer(w, 1, 1340, 1460)
		loser := oxTestPlayer(w, 2, 1338, 1460)
		enterOXTest(t, w, winner)
		enterOXTest(t, w, loser)
		placeOXTest(w, winner, 1366, 1500)
		placeOXTest(w, loser, 1315, 1500)

		clock.Advance(time.Minute)
		w.tickOXEvent(clock.Now())

		gate, release := criticalGate(t)
		t.Cleanup(release)
		base := &criticalTestStore{
			entered: make(chan criticalWrite, 4),
			release: gate,
			failure: errors.New("indeterminate OX DB error"),
		}
		q := newCriticalTestQueue(t, &criticalInstanceRowsTestStore{&criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}}, 1, 4)
		w.criticalWrites = newCriticalPersistenceOwner(q)

		clock.Advance(10 * time.Second)
		w.tickOXEvent(clock.Now())
		proposal := awaitCriticalWrite(t, base.entered)
		if proposal.instanceKeys == nil || len(proposal.instanceKeys) != 0 {
			t.Fatalf("expected non-nil empty instanceKeys slice, got nil=%v len=%d", proposal.instanceKeys == nil, len(proposal.instanceKeys))
		}

		release()
		awaitReadyCriticalResults(t, q, 1)
		w.processCriticalCompletions(1)

		id := q.failedAccounts[accountSessionKey(winner.Account.Name)]
		releasedAfterVerify := w.releaseVerifiedQuarantine(id, "aborted")
		if w.criticalInstanceWholeReserved() || !releasedAfterVerify {
			t.Fatalf("settleOXRound empty instanceKeys locked whole aggregate or blocked release: failedInstances=%d wholeReserved=%v releaseVerified=%v shuttingDown=%v",
				q.failedInstances, w.criticalInstanceWholeReserved(), releasedAfterVerify, w.shuttingDown)
		}
	})

	t.Run("queueCriticalInstanceExit_empty_non_nil_instanceKeys", func(t *testing.T) {
		w, p, _ := handlerTestWorld(t)
		w.criticalAccountContainment = true
		claimCriticalTestPlayers(t, w, p)

		inst := &ItemInstance{
			RuntimeID: "expired-room",
			Config:    model.VolatileInstance{ID: "expired-room", ExitX: 2100, ExitY: 2100},
			MemberIDs: []uint16{p.ID},
		}
		w.itemInstances = map[string]*ItemInstance{"expired-room": inst}
		w.rebuildPlayerInstanceIndex()

		gate, release := criticalGate(t)
		t.Cleanup(release)
		base := &criticalTestStore{
			entered: make(chan criticalWrite, 4),
			release: gate,
			failure: errors.New("indeterminate exit DB error"),
		}
		q := newCriticalTestQueue(t, &criticalInstanceRowsTestStore{&criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}}, 1, 4)
		w.criticalWrites = newCriticalPersistenceOwner(q)

		w.queueCriticalInstanceExit("expired-room", inst)
		proposal := awaitCriticalWrite(t, base.entered)
		if len(proposal.instanceKeys) != 1 || proposal.instanceKeys[0].RuntimeID != "expired-room" {
			t.Fatalf("expected keyed exit for expired-room, got %+v", proposal.instanceKeys)
		}

		release()
		awaitReadyCriticalResults(t, q, 1)
		w.processCriticalCompletions(1)

		if w.criticalInstanceWholeReserved() || !w.criticalInstanceRuntimeReserved("expired-room") {
			t.Fatalf("queueCriticalInstanceExit failed to scope quarantine to expired-room: failedInstances=%d failedInstanceKeys=%v",
				q.failedInstances, q.failedInstanceKeys)
		}
	})
}

// 4. S2 Verified Quarantine Leaks Actor Side-Locks & Queue-Full Check Omitting - q.quarantined.
func TestReproVerifiedQuarantineLeaksSideLocksAndOmitsQuarantinedFromCapacity(t *testing.T) {
	t.Run("releaseVerifiedQuarantine_leaks_teleport_tiles_and_quiz_criticalRewards", func(t *testing.T) {
		// Part A: Teleport destination tile reservation leak.
		w, held, _, queue, backend, _, release := containedCriticalWorld(t, errors.New("teleport commit lost"))
		proposed := accountStateSnapshot(held.Account)
		if err := w.queuePlayerTeleport(held, proposed, 2115, 2115, "teleport", nil, nil, nil); err != nil {
			t.Fatalf("queuePlayerTeleport failed: %v", err)
		}
		awaitCriticalWrite(t, backend.entered)
		release()
		awaitReadyCriticalResults(t, queue, 1)
		w.processCriticalCompletions(1)

		id := queue.failedAccounts[accountSessionKey(held.Account.Name)]
		if !w.releaseVerifiedQuarantine(id, "aborted") {
			t.Fatal("expected account-only teleport quarantine to release on verified abort")
		}
		leakedTiles := len(w.criticalTeleportTiles)

		// Part B: Quiz criticalRewards counter leak.
		qw, qp, qBackend, qQueue := criticalQuizWorld(t, errors.New("quiz commit lost"), nil, 2)
		qw.criticalAccountContainment = true
		startTestQuiz(t, qw)
		participant := qw.quiz.participants[qp.Session]
		qw.onQuizAnswer(qp.Session, quizResponse(qp, participant))
		awaitCriticalWrite(t, qBackend.entered)
		res := awaitCriticalResult(t, qQueue)
		qw.applyCriticalCompletion(res)

		qid := qQueue.failedAccounts[accountSessionKey(qp.Account.Name)]
		if !qw.releaseVerifiedQuarantine(qid, "aborted") {
			t.Fatal("expected account-only quiz quarantine to release on verified abort")
		}
		leakedQuizRewards := qw.quiz.criticalRewards

		if leakedTiles != 0 || leakedQuizRewards != 0 {
			t.Fatalf("releaseVerifiedQuarantine leaked actor side-locks after verified abort: criticalTeleportTiles=%d quiz.criticalRewards=%d",
				leakedTiles, leakedQuizRewards)
		}
	})

	t.Run("gamble_and_guild_admission_omit_quarantined_from_capacity", func(t *testing.T) {
		stops := findGambleStops(t, func(r [5]byte) bool { return gamblePrize(1000, r) == 0 })
		w, p, _, base, q, _, release := criticalGambleFixture(t, stops)
		w.criticalAccountContainment = true
		q.capacity = 1
		release()

		// Quarantine one unrelated account so len(q.pending)==1 and q.quarantined==1 (0 live slots used).
		otherAcc := newShutdownAccount("quarantinedpeer")
		otherAcc.Chars[0].UID = "quarantined-peer-uid"
		other := addShutdownPlayer(w, 77, otherAcc)
		claimCriticalTestPlayers(t, w, other)
		base.failure = errors.New("indeterminate account write")
		if _, err := w.submitCriticalWrite(criticalWrite{accounts: []*model.Account{accountStateSnapshot(other.Account)}},
			[]*Player{other}, func(criticalPersistenceResult) error { return nil }); err != nil {
			t.Fatal(err)
		}
		awaitCriticalWrite(t, base.entered)
		awaitReadyCriticalResults(t, q, 1)
		w.processCriticalCompletions(1)
		base.failure = nil

		if len(q.pending) != 1 || q.quarantined != 1 {
			t.Fatalf("expected 1 quarantined entry in capacity-1 queue, got pending=%d quarantined=%d", len(q.pending), q.quarantined)
		}

		gambleErr := w.queueGamble(p, 1, gambleMinBet)
		if errors.Is(gambleErr, errCriticalPersistenceFull) {
			t.Fatalf("queueGamble rejected on quarantined slot: %v", gambleErr)
		}
		awaitCriticalWrite(t, base.entered)
		awaitReadyCriticalResults(t, q, 1)
		w.processCriticalCompletions(1)

		w.guilds = &model.GuildRegistry{Version: model.GuildRegistryVersion}
		guildErr := w.queueGuildCreate(p, "NewGuild")
		if errors.Is(guildErr, errCriticalPersistenceFull) {
			t.Fatalf("queueGuildCreate rejected on quarantined slot: %v", guildErr)
		}
	})
}

// 5. Hell Gate External Party False-Positive Quarantine.
func TestReproHellGateExternalPartyMovementQuarantinesParticipantsAndRuntime(t *testing.T) {
	w, clock := colosseumWorld(t, time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC))
	w.criticalAccountContainment = true
	w.terrain = model.TerrainMap{
		Height:    make([]byte, model.TerrainCells),
		Attribute: make([]byte, model.AttributeCells),
	}
	leader := oxTestPlayer(w, 1, 3500, 3500)
	outside := oxTestPlayer(w, 2, 2100, 2100)
	outside.Char.Class = 3
	outside.Char.LearnedSkill = 1 << 1 // Huntress Illusion
	outside.Char.Score.MaxMP = 500
	setPlayerCurMP(outside.Char, 500)
	if w.skills == nil {
		w.skills = make(map[int]model.SkillDef)
	}
	w.skills[73] = model.SkillDef{Index: 73, ManaSpent: 10, Delay: 1, Range: 8}

	party := &Party{Members: []*Player{leader, outside}}
	leader.Party, outside.Party = party, party
	claimCriticalTestPlayers(t, w, leader, outside)

	inst := hellGateRewardTestInstance(w, leader, outside, clock.Now())
	// Remove outside from the Hell Gate runtime so outside is a pure open-world party member.
	inst.MemberIDs = []uint16{leader.ID}
	inst.MemberCharacterUIDs = []string{leader.Char.UID}
	w.rebuildPlayerInstanceIndex()
	if w.playerRuntimeInstanceID(outside.ID) != "" {
		t.Fatal("outside party member must be in the open world")
	}

	gate, release := criticalGate(t)
	t.Cleanup(release)
	base := &criticalTestStore{entered: make(chan criticalWrite, 4), release: gate}
	q := newCriticalTestQueue(t, &criticalInstanceRowsTestStore{&criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}}, 1, 4)
	w.criticalWrites = newCriticalPersistenceOwner(q)

	plan := &criticalInstanceDeparture{
		at:        clock.Now(),
		before:    cloneCriticalInstanceMembership(w),
		proposed:  cloneCriticalInstanceMembership(w),
		originals: map[string]*ItemInstance{inst.RuntimeID: inst},
	}
	proposedInst := plan.proposed.itemInstances[inst.RuntimeID]
	proposedInst.RewardGranted = true
	proposedInst.ExitAt = clock.Now().Add(10 * time.Second)
	proposedInst.ExitDeadline = proposedInst.ExitAt

	if err := w.queueCriticalHellGateExperience(inst, plan, clock.Now()); err != nil {
		t.Fatalf("queueCriticalHellGateExperience failed: %v", err)
	}
	awaitCriticalWrite(t, base.entered)

	// External party member moves 1 tile in the open world while DB commit is in flight.
	movePkt := make([]byte, 52)
	binary.LittleEndian.PutUint32(movePkt[20:24], 6)
	binary.LittleEndian.PutUint16(movePkt[24:26], outside.X+1)
	binary.LittleEndian.PutUint16(movePkt[26:28], outside.Y)
	w.onMove(outside.Session, movePkt)
	if outside.X != 2101 {
		t.Fatalf("expected external party member to move 1 tile to X=2101, got (%d,%d)", outside.X, outside.Y)
	}

	release()
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)

	if leader.PersistencePoisoned || outside.PersistencePoisoned || w.criticalInstanceRuntimeReserved(inst.RuntimeID) || !inst.RewardGranted {
		t.Fatalf("external open-world party member moving 1 tile during Hell Gate reward commit quarantined party or dropped reward: leaderPoisoned=%v outsidePoisoned=%v runtimeReserved=%v rewardGranted=%v",
			leader.PersistencePoisoned, outside.PersistencePoisoned, w.criticalInstanceRuntimeReserved(inst.RuntimeID), inst.RewardGranted)
	}

	// Verify OX enrollment enforces criticalPersistenceMaxAccounts (64) so settleOXRound never exceeds max accounts.
	oxWorld, _ := colosseumWorld(t, time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC))
	runOXEvent(oxWorld, "start", true)
	for i := 1; i <= criticalPersistenceMaxAccounts; i++ {
		member := oxTestPlayer(oxWorld, uint16(i), 1340, 1460)
		oxWorld.admitOXMember(member)
	}
	extra := oxTestPlayer(oxWorld, 99, 1340, 1460)
	if msg := oxWorld.oxEntryRejection(extra, model.Item{Index: 1737}); msg == "" {
		t.Fatal("oxEntryRejection admitted a 65th participant beyond criticalPersistenceMaxAccounts")
	}
}

// 6. Rune Track "entry" Permanent Room Deadlock.
func TestReproRuneTrackEntryPermanentDeadlockWhenPartyLeavesBeforeStart(t *testing.T) {
	w, leader, member, _, clock := runeTrackTestWorld(t)
	_ = member
	leader.Char.Inv[0] = model.Item{Index: 5134}
	if !setItemSanc(&leader.Char.Inv[0], 0) {
		t.Fatal("failed to set ticket refinement")
	}

	w.startUxmal(leader.Session, leader)
	inst := w.itemInstances["uxmal:0"]
	if inst == nil || inst.State != "entry" {
		t.Fatalf("expected uxmal:0 in entry state, got %+v", inst)
	}

	// Registered party disbands before the 20-minute cycle starts.
	leader.Party = nil

	// Advance past Start and past the 15-minute run window into the next cycle (:36).
	clock.Advance(20 * time.Minute)
	w.tickItemInstances(clock.Now())

	if inst.State == "entry" || !inst.RuneTrack.Settled || w.itemInstances["uxmal:0"] != nil {
		t.Fatalf("Rune Track room remained stuck in entry state when registered party disbanded before Start: state=%q settled=%v registered=%v",
			inst.State, inst.RuneTrack.Settled, w.itemInstances["uxmal:0"] != nil)
	}
}

// 7. Cross-Process Guild Split-Brain on Reused guild_id.
func TestReproInstallGuildRowDropsRecreatedGuildAfterHigherDissolvedVersion(t *testing.T) {
	w := &World{
		guilds: &model.GuildRegistry{
			Version: model.GuildRegistryVersion,
			Guilds:  []model.Guild{{ID: 1, Name: "OldDissolved"}},
		},
		guildVersions: map[uint16]int64{0: 4, 1: 5},
	}

	recreated := model.Guild{ID: 1, Name: "NewReusedID"}
	if !w.installGuildRow(store.GuildRowState{
		GuildID: 1,
		Present: true,
		Version: 1, // freshly INSERTed guild row after dissolution starts at version 1
		Guild:   recreated,
	}) {
		t.Fatal("installGuildRow unexpectedly deferred unreserved guild")
	}

	got := w.guilds.FindByID(1)
	if got == nil || got.Name != "NewReusedID" || w.guildVersions[1] != 1 {
		t.Fatalf("installGuildRow dropped recreated guild at Version=1 when prior dissolved guild held local Version=5: gotGuild=%+v localVersion=%d",
			got, w.guildVersions[1])
	}
}

// 8. TransKnight Divine Fury (Skill 6) Pulling Guild Towers / Bosses & Explosion Bash Draining 100% MP.
func TestReproTransKnightDivineFuryPullsImmobileTargetsAndExplosionBashDrainsAllMP(t *testing.T) {
	fixture := newPvPCatalogFixture(t)

	// Part A: Divine Fury (Skill 6) pulls a GuildWarTower and a Corrupted Crystal mob.
	w, knight, _, _ := fixture.duel(0, 1)
	knight.X, knight.Y = 2100, 2100
	knight.Char.X, knight.Char.Y = 2100, 2100
	knight.Char.LearnedSkill |= (1 << 6) | (1 << 22)
	w.updatePlayerSpatial(knight)

	tower := &Mob{
		ID:            1500,
		Def:           &model.NPCDef{Name: "GuildTower", Tipo: model.TipoMonstro, Score: &model.Score{Version: model.ScoreVersion, Level: 100, MaxHP: 50000, CurHP: 50000}},
		X:             2104,
		Y:             2100,
		HP:            50000,
		GuildWarTower: true,
		GenerIndex:    -1,
	}
	crystal := &Mob{
		ID:          1501,
		Def:         &model.NPCDef{Name: "CorruptedCrystal", Tipo: model.TipoMonstro, Score: &model.Score{Version: model.ScoreVersion, Level: 100, MaxHP: 50000, CurHP: 50000}},
		X:           2100,
		Y:           2104,
		HP:          50000,
		crystalRole: crystalLarge,
		GenerIndex:  -1,
	}
	w.mobsByID[tower.ID] = tower
	w.mobsByID[crystal.ID] = crystal
	w.registerMobSpatial(tower)
	w.registerMobSpatial(crystal)

	knight.SkillReady = map[int]time.Time{}
	setPlayerCurMP(knight.Char, 5000)
	w.onSkillAttack(knight, skillCastRequest{Skill: 6, TargetID: tower.ID, TargetX: tower.X, TargetY: tower.Y, Motion: 5})
	towerMoved := tower.X != 2104 || tower.Y != 2100

	knight.SkillReady = map[int]time.Time{}
	setPlayerCurMP(knight.Char, 5000)
	w.onSkillAttack(knight, skillCastRequest{Skill: 6, TargetID: crystal.ID, TargetX: crystal.X, TargetY: crystal.Y, Motion: 5})
	crystalMoved := crystal.X != 2100 || crystal.Y != 2104

	// Part B: Explosion Bash (Skill 22) drains 100% MP instead of retaining 20%.
	mob := &Mob{
		ID:         1502,
		Def:        &model.NPCDef{Name: "Dummy", Tipo: model.TipoMonstro, Score: &model.Score{Version: model.ScoreVersion, Level: 10, MaxHP: 50000, CurHP: 50000}},
		X:          2102,
		Y:          2100,
		HP:         50000,
		GenerIndex: -1,
	}
	w.mobsByID[mob.ID] = mob
	w.registerMobSpatial(mob)
	knight.SkillReady = map[int]time.Time{}
	setPlayerCurMP(knight.Char, 1000)
	w.onSkillAttack(knight, skillCastRequest{Skill: 22, TargetID: mob.ID, TargetX: mob.X, TargetY: mob.Y, Motion: 5})
	mpAfterBash := playerCurMP(knight.Char)

	if towerMoved || crystalMoved || mpAfterBash == 0 {
		t.Fatalf("TransKnight Divine Fury pulled immobile tower/crystal mobs or Explosion Bash drained 100%% MP: towerMoved=%v (%d,%d) crystalMoved=%v (%d,%d) mpAfterExplosionBash=%d",
			towerMoved, tower.X, tower.Y, crystalMoved, crystal.X, crystal.Y, mpAfterBash)
	}
}

// 9. Huntress Illusion Bypassing Walls / Closed Gates & Freeze Spiral Summon AoE Centered on Caster.
func TestReproHuntressIllusionBypassesWallsAndFreezeSpiralCentersSummonScanOnCaster(t *testing.T) {
	// Part A: Illusion teleports straight through an unwalkable closed gate / wall line.
	huntress, _ := networkedTestPlayer(1, "Huntress", 2100, 2100)
	huntress.Char.Class = 3
	huntress.Char.LearnedSkill = 1 << 1
	setPlayerCurMP(huntress.Char, 1000)
	w := worldWithNetworkedPlayers(huntress)
	w.terrain = model.TerrainMap{
		Height:    make([]byte, model.TerrainCells),
		Attribute: make([]byte, model.AttributeCells),
	}
	// Solid wall / closed gate across X=2102 separating X=2100 from X=2104.
	for y := 2090; y <= 2110; y++ {
		w.terrain.Height[y*model.TerrainWidth+2102] = clientGateHeight
	}
	w.skills = map[int]model.SkillDef{
		73: {Index: 73, ManaSpent: 10, Delay: 1, Range: 8},
	}
	pkt := make([]byte, 28)
	binary.LittleEndian.PutUint16(pkt[24:26], 2104)
	binary.LittleEndian.PutUint16(pkt[26:28], 2100)
	w.onIllusionMove(huntress, pkt)
	bypassedWall := huntress.X == 2104 && huntress.Y == 2100

	// Part B: Freeze Spiral (Skill 23) scans summons around caster (p.X, p.Y) instead of primary target.
	fixture := newPvPCatalogFixture(t)
	fw, caster, enemy, _ := fixture.duel(0, 2)
	caster.Char.LearnedSkill |= 1 << 23
	fw.updatePlayerSpatial(caster)

	enemy.X, enemy.Y = caster.X+4, caster.Y
	enemy.Char.X, enemy.Char.Y = enemy.X, enemy.Y
	fw.updatePlayerSpatial(enemy)

	summon := &Mob{
		ID:         1600,
		SummonerID: enemy.ID,
		SummonKind: summonKindBM,
		Def:        &model.NPCDef{Name: "Condor", Tipo: model.TipoMonstro, Score: &model.Score{Version: model.ScoreVersion, Level: 50, MaxHP: 5000, CurHP: 5000}},
		X:          enemy.X + 1, // 1 tile from primary target, 5 tiles from caster
		Y:          enemy.Y,
		HP:         5000,
		GenerIndex: -1,
	}
	fw.mobsByID[summon.ID] = summon
	fw.summons[summon.ID] = summon
	fw.registerMobSpatial(summon)

	caster.SkillReady = map[int]time.Time{}
	setPlayerCurMP(caster.Char, 5000)
	fw.onSkillAttack(caster, skillCastRequest{Skill: 23, TargetID: enemy.ID, TargetX: enemy.X, TargetY: enemy.Y, Motion: 5})
	summonMissed := summon.HP == 5000

	if bypassedWall || summonMissed {
		t.Fatalf("Huntress Illusion bypassed walls/closed gates or Freeze Spiral missed summon next to primary target: bypassedWall=%v pos=(%d,%d) summonMissed=%v summonHP=%d",
			bypassedWall, huntress.X, huntress.Y, summonMissed, summon.HP)
	}
}

// 10. Huntress Coin Armor (Skill 86) Charging Gold + MP + Cooldown When setAffectAt Rejects Buff + Active Trade Not Cancelled.
func TestReproHuntressCoinArmorChargesGoldWhenBlockedAndKeepsTradeOpen(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	w, huntress, peer, _ := fixture.duel(3, 0)
	huntress.Char.LearnedSkill = 1 << 14 // global skill 86 (Coin Armor)
	huntress.Char.Score.Mastery[1] = 50
	huntress.Char.Gold = 100_000
	setPlayerCurMP(huntress.Char, 1000)
	// Stronger existing Coin Armor prevents setAffectAt replacement at mastery=50.
	huntress.Char.Affects[0] = model.Affect{
		Type:       31,
		ClientType: 31,
		Level:      200,
		Value:      100,
		ExpiresAt:  w.now().Add(10 * time.Minute),
	}
	huntress.Trade = &TradeState{OpponentID: peer.ID, Gold: 100_000, ExpiresAt: w.now().Add(time.Minute)}
	peer.Trade = &TradeState{OpponentID: huntress.ID, ExpiresAt: w.now().Add(time.Minute)}

	beforeGold := huntress.Char.Gold
	beforeMP := playerCurMP(huntress.Char)
	w.onSkillAttack(huntress, skillCastRequest{Skill: 86, TargetID: huntress.ID, TargetX: huntress.X, TargetY: huntress.Y, Motion: 5})

	goldCharged := huntress.Char.Gold < beforeGold
	mpSpent := playerCurMP(huntress.Char) < beforeMP
	cooldownStarted := !huntress.SkillReady[86].IsZero()
	tradeStillOpen := huntress.Trade != nil

	if goldCharged || mpSpent || cooldownStarted || tradeStillOpen {
		t.Fatalf("Huntress Coin Armor deducted gold/MP/cooldown when stronger affect blocked buff or left active trade open: gold=%d->%d mp=%d->%d cooldownSet=%v tradeOpen=%v",
			beforeGold, huntress.Char.Gold, beforeMP, playerCurMP(huntress.Char), cooldownStarted, tradeStillOpen)
	}
}

// 11. Mount Essence Reviving Dead / 0-Longevity Mounts & Lowering 30000 HP Mount to 20000 HP.
func TestReproMountEssenceRevivesDeadZeroLongevityMountsAndLowersHigherHP(t *testing.T) {
	deadMount := model.Item{Index: model.MountAdultBase}
	deadMount.SetMountHP(0)
	deadMount.SetMountLongev(0)
	deadMount.SetMountLevel(10)
	_, pDead, _ := applyMountItemForTest(t, "essence", 2390, deadMount, fixedRNG{value: 0})
	revivedDead := pDead.Char.Equip[mountSlot].MountHP() > 0

	healthyMount := model.Item{Index: model.MountAdultBase}
	healthyMount.SetMountHP(30_000)
	healthyMount.SetMountLongev(25)
	healthyMount.SetMountLevel(10)
	_, pHealthy, _ := applyMountItemForTest(t, "essence", 2390, healthyMount, fixedRNG{value: 0})
	loweredHP := pHealthy.Char.Equip[mountSlot].MountHP() < 30_000

	if revivedDead || loweredHP || feedMatchesMount(2419, model.MountBabyBase) {
		t.Fatalf("Mount Essence revived dead/0-longevity mount, lowered 30000 HP mount, or feedMatchesMount underflowed: deadAfterHP=%d healthyAfterHP=%d",
			pDead.Char.Equip[mountSlot].MountHP(), pHealthy.Char.Equip[mountSlot].MountHP())
	}
}

// 12. Ehre Mysterious Stone Deducts Exactly 10 Lac Powders (413) From Larger Stacks (Inline + S2) & Lindy Preserves Trailing Slot 7.
func TestReproEhreMysteriousStoneWipesFullPowderStackAndTinyWipesTrailingSlots(t *testing.T) {
	// Part A: Ehre Mysterious Stone (inline) with a stack of 120 Lac Powders (413).
	powderStack := model.Item{Index: 413, UID: "lac-stack-120"}
	setItemAmount(&powderStack, 120)
	var ehreItems [combineSlots]model.Item
	ehreItems[0] = model.Item{Index: 5110, UID: "rune-a"}
	ehreItems[1] = model.Item{Index: 5111, UID: "rune-b"}
	ehreItems[2] = powderStack
	var ehrePos [combineSlots]int8
	ehrePos[0], ehrePos[1], ehrePos[2] = 0, 1, 2

	ehreDefs := map[uint16]model.ItemDef{
		5110:                {Index: 5110},
		5111:                {Index: 5111},
		413:                 {Index: 413},
		mysteriousStoneItem: {Index: mysteriousStoneItem},
	}
	wEhre, pEhre, sEhre, _ := newCraftWorld(t, "Ehre", ehreDefs, 0)
	placeItems(pEhre.Char, ehreItems, ehrePos)
	wEhre.onCombineEhre(sEhre, buildCombinePacket(ehreItems, ehrePos))
	remainingPowderInline := countInventoryItem(pEhre.Char, 413)
	if remainingPowderInline != 110 || pEhre.Char.Inv[0].Index != mysteriousStoneItem || pEhre.Char.Inv[2].UID != "lac-stack-120" {
		t.Fatalf("Ehre Mysterious Stone (inline) failed to deduct 10 from 120 Lac Powder stack: remaining=%d slot0=%+v slot2=%+v",
			remainingPowderInline, pEhre.Char.Inv[0], pEhre.Char.Inv[2])
	}

	// Part B: Ehre Mysterious Stone (S2 critical persistence) with a stack of 120 Lac Powders (413).
	wCrit, pCrit, _ := handlerTestWorld(t)
	wCrit.items = ehreDefs
	ehreMob := &Mob{
		ID: 2000, X: pCrit.X + 1, Y: pCrit.Y,
		Def: &model.NPCDef{Name: "Ehre", Tipo: model.TipoNPC, Score: &model.Score{Merchant: craftingMerchant}},
	}
	wCrit.registerMobSpatial(ehreMob)
	pCrit.show(ehreMob.ID)
	pCrit.CraftNPC = ehreMob.ID
	if !wCrit.claimAccountSession(pCrit.Session, pCrit.Account.Name) {
		t.Fatal("Ehre S2 claimAccountSession failed")
	}
	backend := &criticalTestStore{entered: make(chan criticalWrite, 4)}
	queue := newCriticalTestQueue(t, &criticalStateTestStore{&criticalBatchTestStore{backend}}, 1, 4)
	wCrit.criticalWrites = newCriticalPersistenceOwner(queue)
	placeItems(pCrit.Char, ehreItems, ehrePos)
	wCrit.onCombineEhre(pCrit.Session, buildCombinePacket(ehreItems, ehrePos))
	awaitReadyCriticalResults(t, queue, 1)
	wCrit.processCriticalCompletions(4)
	remainingPowderCrit := countInventoryItem(pCrit.Char, 413)
	if remainingPowderCrit != 110 || pCrit.Char.Inv[0].Index != mysteriousStoneItem || pCrit.Char.Inv[2].UID != "lac-stack-120" {
		t.Fatalf("Ehre Mysterious Stone (S2) failed to deduct 10 from 120 Lac Powder stack: remaining=%d slot0=%+v slot2=%+v",
			remainingPowderCrit, pCrit.Char.Inv[0], pCrit.Char.Inv[2])
	}
}

// 13. Carbuncle Master Allowing Dead Players (HP == 0) & Rejecting Evolution == "mortal" + Kibita Hero Cape Unmaterialized UID == "".
func TestReproCarbMasterDeadPlayerAndExplicitMortalPlusKibitaCapeMissingUID(t *testing.T) {
	// Part A: Carbuncle Master rejects explicit Evolution == "mortal" and buffs dead (CurHP == 0) players.
	wCarb := newZoneTestWorld()
	wCarb.skills = map[int]model.SkillDef{
		41: {Index: 41, AffectType: 3, AffectValue: 10, AffectTime: 60},
		43: {Index: 43, AffectType: 11, AffectValue: 10, AffectTime: 60},
		44: {Index: 44, AffectType: 4, AffectValue: 10, AffectTime: 60},
		45: {Index: 45, AffectType: 5, AffectValue: 10, AffectTime: 60},
	}
	npc := &Mob{Def: &model.NPCDef{Name: "Carb_Mstr1", Tipo: model.TipoNPC}}

	explicitMortal := addZonePlayer(wCarb, 1, 2100, 2100, 500)
	explicitMortal.Char.Evolution = "mortal"
	explicitMortal.Char.Score.Level = 10
	wCarb.handleCarbMasterNPC(explicitMortal.Session, explicitMortal, npc)
	mortalRejected := explicitMortal.Char.Affects[0].Type == 0

	deadPlayer := addZonePlayer(wCarb, 2, 2101, 2100, 0)
	deadPlayer.Char.Score.Level = 10
	wCarb.handleCarbMasterNPC(deadPlayer.Session, deadPlayer, npc)
	deadBuffed := deadPlayer.Char.Affects[0].Type != 0

	// Part B: Kibita permanent Soul Hero cape preserves or materializes a non-empty Equip[CapeSlot].UID in live RAM.
	wKib, pKib, mKib, qKib := kibitaTestWorld(370)
	pKib.Char.Equip[model.CapeSlot] = model.Item{Index: 3191, UID: "prior-cape-uid"}
	wKib.handleKibitaSoul(pKib.Session, pKib, mKib, qKib)
	capeMissingUID := pKib.Char.Equip[model.CapeSlot].Index != 3194 || pKib.Char.Equip[model.CapeSlot].UID != "prior-cape-uid"

	wKibFresh, pKibFresh, mKibFresh, qKibFresh := kibitaTestWorld(370)
	pKibFresh.Char.Equip[model.CapeSlot] = model.Item{Index: 3191}
	wKibFresh.handleKibitaSoul(pKibFresh.Session, pKibFresh, mKibFresh, qKibFresh)
	freshMissingUID := pKibFresh.Char.Equip[model.CapeSlot].Index != 3194 || pKibFresh.Char.Equip[model.CapeSlot].UID == ""

	// Part C: Server-side PartyRemove(0) mitigation clears stale m_nState == 1 pending-invite slot on 7.48.113 clients.
	wParty := newZoneTestWorld()
	staleInviter := addZonePlayer(wParty, 10, 2100, 2100, 500)
	newLeader := addZonePlayer(wParty, 11, 2101, 2100, 500)
	joiner := addZonePlayer(wParty, 12, 2102, 2100, 500)
	joiner.InviteFrom = staleInviter.ID
	joiner.InviteUntil = wParty.now().Add(time.Minute)
	party := &Party{Members: []*Player{newLeader}}
	newLeader.Party = party
	wParty.addPartyPlayer(party, joiner)
	firstPkt, okPkt := joiner.Session.DequeuePacketForTest()
	clearedStaleInvite := okPkt && wire.Decrypt(firstPkt) && len(firstPkt) == 16 &&
		wire.ParseHeader(firstPkt).Type == wire.OpPartyRemove && binary.LittleEndian.Uint32(firstPkt[12:16]) == 0

	if mortalRejected || deadBuffed || capeMissingUID || freshMissingUID || !clearedStaleInvite {
		t.Fatalf("Carbuncle Master / Kibita / PartyRemove(0) regression: mortalRejected=%v deadBuffed=%v capeMissingUID=%v freshMissingUID=%v clearedStaleInvite=%v",
			mortalRejected, deadBuffed, capeMissingUID, freshMissingUID, clearedStaleInvite)
	}
}

// 14. Staff Control Receipt Map Permanent "operation_capacity" Lockout After 1,024 Operations.
func TestReproKickControlReceiptsPermanentCapacityLockoutAfter25Hours(t *testing.T) {
	w, _, _, baseCmd := kickFixture(t)
	clock := newFakeClock(time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC))
	w.clock = clock

	for i := 0; i < 1024; i++ {
		cmd := baseCmd
		cmd.OperationID = fmt.Sprintf("operation-%07d", i+1)
		cmd.ExpectedSessionID = 999999
		if got := executeKick(w, cmd, true).Code; got == "operation_capacity" {
			t.Fatalf("unexpected capacity lockout at operation %d", i)
		}
	}

	// Advance clock by 25 hours; receipts in the epoch are still never evicted.
	clock.Advance(25 * time.Hour)
	afterCmd := baseCmd
	afterCmd.OperationID = "operation-9999999"
	res := executeKick(w, afterCmd, true)

	if res.Code == "operation_capacity" {
		t.Fatalf("kickReceipts returned operation_capacity 25h later: len=%d", len(w.kickReceipts))
	}
}


func TestAuditP112CombatAffectsScoreBossShieldAndVisibilityBackpressure(t *testing.T) {
	// 1. restorePlayerHP / restorePlayerMP prevent uint32 addition wrap.
	ch := &model.Char{Score: &model.Score{Version: model.ScoreVersion, MaxHP: 1000, CurHP: 900, MaxMP: 800, CurMP: 700}}
	if got := restorePlayerHP(ch, ^uint32(0)-10); got != 100 || playerCurHP(ch) != 1000 {
		t.Fatalf("restorePlayerHP wrapped on large uint32 delta: got=%d curHP=%d", got, playerCurHP(ch))
	}
	if got := restorePlayerMP(ch, ^uint32(0)-10); got != 100 || playerCurMP(ch) != 800 {
		t.Fatalf("restorePlayerMP wrapped on large uint32 delta: got=%d curMP=%d", got, playerCurMP(ch))
	}

	// 2. couragePvEMobTarget excludes GuildWarTowers and player-owned summons while allowing real PvE monsters.
	monsterDef := &model.NPCDef{Tipo: model.TipoMonstro}
	if !couragePvEMobTarget(&Mob{Def: monsterDef}) {
		t.Fatal("couragePvEMobTarget rejected ordinary monster")
	}
	if couragePvEMobTarget(&Mob{Def: monsterDef, GuildWarTower: true}) {
		t.Fatal("couragePvEMobTarget allowed GuildWarTower")
	}
	if couragePvEMobTarget(&Mob{Def: monsterDef, SummonerID: 7}) {
		t.Fatal("couragePvEMobTarget allowed player-owned summon")
	}

	// 3. Boss ShieldUntilAddsDead spawns multiple summon groups and persists past 240s while adds remain alive.
	cfg := model.BossConfig{
		ID: "multi-add-boss", NPC: "BossNPC", Type: model.BossTypePhased,
		Spawn: model.BossSpawn{X: 2100, Y: 2100},
		Summons: []model.BossSummon{
			{NPC: "Skeleton", Count: 2},
			{NPC: "Skeleton", Count: 3},
		},
		Phases: []model.BossPhase{{HPPercent: 60, ShieldPercent: 100, ShieldUntilAddsDead: true}},
	}
	profile, err := compileBossProfile(cfg)
	if err != nil {
		t.Fatalf("compileBossProfile: %v", err)
	}
	wBoss, mobBoss, bossRT, clockBoss := newBossTestWorld(t, profile, 1000)
	damageBoss(wBoss, mobBoss, 450, 1)
	clockBoss.Advance(time.Second)
	wBoss.tickBossActions(clockBoss.Now())
	if bossRT.addsAlive() != 5 {
		t.Fatalf("ShieldUntilAddsDead spawned %d adds across 2 summon groups, want 5", bossRT.addsAlive())
	}
	clockBoss.Advance(5 * time.Minute) // > 240s old fixed 30-tick shield duration
	if activeMobAffectAt(mobBoss, bossShieldAffect, clockBoss.Now()) == nil {
		t.Fatal("ShieldUntilAddsDead expired prematurely at 5m while 5 adds were still alive")
	}
}

package game

import (
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func hellGateRewardTestInstance(w *World, leader, member *Player, now time.Time) *ItemInstance {
	cfg := *instanceTestRule().Instance
	cfg.ID = "hell-gate-reward"
	cfg.Name = "Hell Gate Reward Test"
	cfg.StateMachine = "hell_gate"
	cfg.RewardItem = 0
	cfg.HellGate = &model.VolatileHellGate{Version: 2, RewardEXP: 100}
	inst := &ItemInstance{
		Config:              cfg,
		RuntimeID:           cfg.ID,
		LeaderID:            leader.ID,
		LeaderCharacterUID:  leader.Char.UID,
		MemberIDs:           []uint16{leader.ID, member.ID},
		MemberCharacterUIDs: []string{leader.Char.UID, member.Char.UID},
		State:               "protection",
		HardDeadline:        now,
		HellGateDionysHP:    1,
		NPCIDs:              map[uint16]struct{}{900: {}},
	}
	w.itemInstances = map[string]*ItemInstance{inst.RuntimeID: inst}
	w.rebuildPlayerInstanceIndex()
	settleWrites(w)
	return inst
}

func TestRestoreHellGateKeepsPendingDefenseWithoutRebuildingCombat(t *testing.T) {
	w, leader, member, backend, clock := instanceTestWorld()
	delete(w.playersByCharacterUID, leader.Char.UID)
	leader.Char.UID = "hell-gate-recipient" // offline in the new process
	claimCriticalTestPlayers(t, w, leader, member)
	inst := hellGateRewardTestInstance(w, leader, member, clock.Now())
	w.mobsByID[900] = &Mob{ID: 900, HP: 1, InstanceID: inst.RuntimeID}
	member.InWorld = false
	backend.err = errors.New("injected reward write rejection")
	startExp := leader.Char.Exp
	if !settled(w, w.tickHellGate(inst, clock.Now())) || inst.RewardGranted || leader.Char.Exp != startExp {
		t.Fatal("rejected settlement did not retain the defense for retry")
	}
	snapshot := w.instanceStateSnapshot()
	if len(snapshot.Instances) != 1 || len(snapshot.Instances[0].HellGatePendingRewards) != 1 ||
		snapshot.Instances[0].HellGatePendingRewards[0].CharacterUID != leader.Char.UID {
		t.Fatalf("snapshot did not preserve only the online recipient: %+v", snapshot.Instances)
	}
	// An ordinary expired protection snapshot cannot prove survival.
	legacyState := snapshot.Clone()
	legacyState.Instances[0].State = "protection"
	legacy, _ := coverageRestoreWorld(legacyState, inst.Config)
	if err := legacy.restoreInstanceState(); err != nil || len(legacy.itemInstances) != 0 {
		t.Fatalf("unproven legacy defense restored: %v", err)
	}
	// A persisted result survives even when the old room template is absent.
	restart, _ := coverageRestoreWorld(snapshot)
	if err := restart.restoreInstanceState(); err != nil {
		t.Fatal(err)
	}
	restored := restart.itemInstances[inst.RuntimeID]
	if restored == nil || restored.RewardGranted || len(restart.mobsByID) != 0 {
		t.Fatalf("restart lost the pending defense or respawned combat actors: %+v", restored)
	}
	tickHellGateNow(restart, restored, clock.Now())
	restored = restart.itemInstances[inst.RuntimeID]
	if !restored.RewardGranted ||
		len(restored.HellGatePendingRewards) != 0 || len(restart.hellGateRewards) != 1 ||
		restart.hellGateRewards[0].CharacterUID != leader.Char.UID {
		t.Fatal("template-free settlement changed the eligible recipient")
	}
}

func TestPrepareHellGateExperienceRejectsInvalidIdentityAndZeroReward(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*World, *Player) (*World, *Player, uint32)
	}{
		{name: "nil world", mutate: func(w *World, p *Player) (*World, *Player, uint32) { return nil, p, 100 }},
		{name: "nil player", mutate: func(w *World, p *Player) (*World, *Player, uint32) { return w, nil, 100 }},
		{name: "missing account", mutate: func(w *World, p *Player) (*World, *Player, uint32) {
			p.Account = nil
			return w, p, 100
		}},
		{name: "missing character", mutate: func(w *World, p *Player) (*World, *Player, uint32) { p.Char = nil; claimPlayers(w); return w, p, 100 }},
		{name: "negative character slot", mutate: func(w *World, p *Player) (*World, *Player, uint32) { p.CharSlot = -1; return w, p, 100 }},
		{name: "character slot out of range", mutate: func(w *World, p *Player) (*World, *Player, uint32) {
			p.CharSlot = len(p.Account.Chars)
			return w, p, 100
		}},
		{name: "character does not match selected account slot", mutate: func(w *World, p *Player) (*World, *Player, uint32) {
			p.Char = &model.Char{}
			claimPlayers(w)
			return w, p, 100
		}},
		{name: "zero reward", mutate: func(w *World, p *Player) (*World, *Player, uint32) { return w, p, 0 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			w, player, _, _, _ := instanceTestWorld()
			w, player, reward := test.mutate(w, player)
			if _, err := prepareHellGateExperience(w, player, reward); err == nil {
				t.Fatal("invalid Hell Gate experience proposal was accepted")
			}
		})
	}
}

func TestHellGateRewardMembersRejectsMissingContextAndDeduplicates(t *testing.T) {
	if members := hellGateRewardMembers(nil, nil); members != nil {
		t.Fatalf("nil reward context returned members: %+v", members)
	}
	w, leader, member, _, clock := instanceTestWorld()
	inst := hellGateRewardTestInstance(w, leader, member, clock.Now())
	claimCriticalTestPlayers(t, w, leader, member)
	inst.MemberIDs = []uint16{leader.ID, leader.ID, member.ID, 999}

	members := hellGateRewardMembers(w, inst)
	if len(members) != 2 || members[0] != leader || members[1] != member {
		t.Fatalf("reward members = %v, want each current online member once", members)
	}

	inst.RuntimeID, inst.Config.ID = "", ""
	if members := hellGateRewardMembers(w, inst); members != nil {
		t.Fatalf("instance without a gameplay-space ID returned members: %+v", members)
	}
}

func TestPrepareHellGateExperienceBuildsDetachedAccountProposal(t *testing.T) {
	w, leader, _, _, _ := instanceTestWorld()
	setPlayerCurHP(leader.Char, 0)
	setPlayerCurMP(leader.Char, 0)
	before := accountStateSnapshot(leader.Account)

	change, err := prepareHellGateExperience(w, leader, 100)
	if err != nil {
		t.Fatal(err)
	}
	if change.player != leader || change.account == leader.Account || change.account.Chars[leader.CharSlot].Exp <= before.Chars[leader.CharSlot].Exp {
		t.Fatalf("experience proposal was not detached or applied: change=%+v", change)
	}
	if playerCurHP(&change.account.Chars[leader.CharSlot]) != 0 || playerCurMP(&change.account.Chars[leader.CharSlot]) != 0 {
		t.Fatal("experience proposal resurrected or refilled a character")
	}
	if leader.Char.Exp != before.Chars[leader.CharSlot].Exp {
		t.Fatal("experience proposal mutated the live account before persistence")
	}
}

func TestGrantHellGateExperienceIsAtomicAndExactlyOnce(t *testing.T) {
	w, leader, member, st, clock := instanceTestWorld()
	inst := hellGateRewardTestInstance(w, leader, member, clock.Now())
	claimCriticalTestPlayers(t, w, leader, member)

	leaderBefore, memberBefore := leader.Char.Exp, member.Char.Exp
	now := clock.Now()
	if !completeRoom(w, inst, now) {
		t.Fatal("Hell Gate EXP reward was not committed")
	}
	if leader.Char.Exp != leaderBefore+100 || member.Char.Exp != memberBefore+100 {
		t.Fatalf("wrong EXP grant: leader=%d/%d member=%d/%d",
			leader.Char.Exp, leaderBefore+100, member.Char.Exp, memberBefore+100)
	}
	if !inst.RewardGranted || !inst.ExitAt.Equal(now.Add(10*time.Second)) {
		t.Fatalf("missing reward marker or exit grace: granted=%v exit=%v", inst.RewardGranted, inst.ExitAt)
	}
	if st.saves != 1 {
		t.Fatalf("expected one atomic reward save, got %d", st.saves)
	}

	if completeRoom(w, inst, now) {
		t.Fatal("a repeated Hell Gate reward was accepted")
	}
	if leader.Char.Exp != leaderBefore+100 || member.Char.Exp != memberBefore+100 {
		t.Fatal("repeated Hell Gate reward changed EXP")
	}
	if st.saves != 1 {
		t.Fatalf("repeated Hell Gate reward wrote again: %d saves", st.saves)
	}
}

func TestPublishHellGateExperienceSkipsInvalidEntriesAndPublishesLevelAndAppearance(t *testing.T) {
	w := newZoneTestWorld()
	p := addZonePlayer(w, 1, 2100, 2100, 500)
	before := p.Session.QueuedPacketsForTest()

	publishHellGateExperience(w, []hellGateExperienceChange{
		{},
		{player: p, levels: 1, cytheraChanged: true},
	})

	if got := p.Session.QueuedPacketsForTest() - before; got != 6 {
		t.Fatalf("level and appearance publication sent %d packets, want 6", got)
	}
	var packets [][]byte
	for p.Session.QueuedPacketsForTest() > 0 {
		packet, ok := p.Session.DequeuePacketForTest()
		if !ok || !wire.Decrypt(packet) {
			t.Fatal("invalid outbound packet")
		}
		packets = append(packets, packet)
	}
	wantTypes := map[uint16]int{
		wire.OpSetHpMp:     1,
		wire.OpUpdateScore: 1,
		wire.OpCreateMob:   1,
		wire.OpSendItem:    1,
		wire.OpUpdateEquip: 1,
		wire.OpUpdateEtc:   1,
	}
	for _, packet := range packets {
		header := wire.ParseHeader(packet)
		wantTypes[header.Type]--
	}
	for typ, remaining := range wantTypes {
		if remaining != 0 {
			t.Errorf("packet type %#x count mismatch: remaining=%d", typ, remaining)
		}
	}
}

func TestHellGateDeadlineRewardsSurvivingProtectorOnlyOnce(t *testing.T) {
	w, leader, member, _, clock := instanceTestWorld()
	inst := hellGateRewardTestInstance(w, leader, member, clock.Now())
	claimCriticalTestPlayers(t, w, leader, member)
	w.mobsByID[900] = &Mob{ID: 900, HP: 1, InstanceID: inst.RuntimeID}
	inst.HardDeadline = clock.Now().Add(time.Second)
	before := leader.Char.Exp
	if !w.tickHellGate(inst, clock.Now()) || inst.RewardGranted {
		t.Fatal("survival reward was granted before the deadline")
	}
	clock.Advance(time.Second)
	tickHellGateNow(w, inst, clock.Now())
	if !inst.RewardGranted || leader.Char.Exp != before+100 {
		t.Fatal("a surviving protector did not commit the reward at the deadline")
	}
	snapshot := w.instanceStateSnapshot()
	if len(snapshot.Instances) != 1 || !snapshot.Instances[0].RewardGranted {
		t.Fatal("the post-deadline snapshot lost the committed reward marker")
	}
	if !w.tickHellGate(inst, clock.Now()) || leader.Char.Exp != before+100 {
		t.Fatal("the exit grace granted the reward again")
	}
	clock.Advance(10 * time.Second)
	if w.tickHellGate(inst, clock.Now()) {
		t.Fatal("the expired exit grace did not release normal cleanup")
	}
}

func TestGrantHellGateExperiencePreservesEmptyVitals(t *testing.T) {
	w, leader, member, _, clock := instanceTestWorld()
	inst := hellGateRewardTestInstance(w, leader, member, clock.Now())
	claimCriticalTestPlayers(t, w, leader, member)
	setPlayerCurHP(leader.Char, 0)
	setPlayerCurMP(leader.Char, 0)
	if !completeRoom(w, inst, clock.Now()) {
		t.Fatal("Hell Gate EXP reward failed")
	}
	if playerCurHP(leader.Char) != 0 || playerCurMP(leader.Char) != 0 {
		t.Fatal("completion EXP resurrected a character or refilled empty mana")
	}
}

func TestGrantHellGateExperienceExcludesDisconnectedMember(t *testing.T) {
	w, leader, member, st, clock := instanceTestWorld()
	inst := hellGateRewardTestInstance(w, leader, member, clock.Now())
	claimCriticalTestPlayers(t, w, leader, member)
	member.InWorld = false
	member.Session.Close()

	leaderBefore, memberBefore := leader.Char.Exp, member.Char.Exp
	if !completeRoom(w, inst, clock.Now()) {
		t.Fatal("Hell Gate EXP reward with a disconnected member was not committed")
	}
	if leader.Char.Exp != leaderBefore+100 || member.Char.Exp != memberBefore {
		t.Fatalf("wrong online/disconnected EXP result: leader=%d/%d member=%d/%d",
			leader.Char.Exp, leaderBefore+100, member.Char.Exp, memberBefore)
	}
	if !inst.RewardGranted || st.saves != 1 {
		t.Fatalf("disconnected-member reward was not persisted: granted=%v saves=%d",
			inst.RewardGranted, st.saves)
	}
}

func TestGrantHellGateExperienceHonorsCappedParticipant(t *testing.T) {
	w, leader, member, _, clock := instanceTestWorld()
	inst := hellGateRewardTestInstance(w, leader, member, clock.Now())
	claimCriticalTestPlayers(t, w, leader, member)

	leader.Char.Score.Level = maxMortalLevel
	leader.Char.Exp = mortalNextLevel[len(mortalNextLevel)-1]
	syncProgression(leader.Char)
	applyScore(leader.Char)
	leaderBefore, memberBefore := leader.Char.Exp, member.Char.Exp
	if _, applied := grantExp(leader.Char, inst.Config.HellGate.RewardEXP); applied != 0 {
		t.Fatalf("fixture participant was not capped: applied=%d", applied)
	}

	if !completeRoom(w, inst, clock.Now()) {
		t.Fatal("capped participant blocked the Hell Gate reward")
	}
	if leader.Char.Exp != leaderBefore {
		t.Fatalf("capped participant EXP changed: got %d want %d", leader.Char.Exp, leaderBefore)
	}
	if member.Char.Exp != memberBefore+inst.Config.HellGate.RewardEXP {
		t.Fatalf("uncapped participant missed reward: got %d want %d",
			member.Char.Exp, memberBefore+inst.Config.HellGate.RewardEXP)
	}
	if !inst.RewardGranted {
		t.Fatal("capped-participant reward did not commit its instance marker")
	}
}

func TestGrantHellGateExperienceRollsBackOnPersistenceFailure(t *testing.T) {
	w, leader, member, st, clock := instanceTestWorld()
	inst := hellGateRewardTestInstance(w, leader, member, clock.Now())
	claimCriticalTestPlayers(t, w, leader, member)
	st.err = errors.New("injected Hell Gate reward failure")

	leaderBefore, memberBefore := leader.Char.Exp, member.Char.Exp
	if completeRoom(w, inst, clock.Now()) {
		t.Fatal("failed Hell Gate reward reported success")
	}
	if leader.Char.Exp != leaderBefore || member.Char.Exp != memberBefore {
		t.Fatal("failed Hell Gate reward did not roll back account EXP")
	}
	if inst.RewardGranted || !inst.ExitAt.IsZero() {
		t.Fatalf("failed Hell Gate reward left instance marker: granted=%v exit=%v",
			inst.RewardGranted, inst.ExitAt)
	}
}

func TestQueueCriticalHellGateExperienceCommitsAccountsAndInstanceOnce(t *testing.T) {
	w, leader, member, _, clock := instanceTestWorld()
	inst := hellGateRewardTestInstance(w, leader, member, clock.Now())
	claimCriticalTestPlayers(t, w, leader, member)

	gate, release := criticalGate(t)
	base := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate}
	backend := &criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}
	queue := newCriticalTestQueue(t, backend, 1, 2)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	leaderBefore, memberBefore := leader.Char.Exp, member.Char.Exp
	now := clock.Now()
	if err := w.queueCriticalInstanceReward(inst, now); err != nil {
		t.Fatalf("critical Hell Gate reward admission failed: %v", err)
	}

	write := awaitCriticalWrite(t, base.entered)
	if len(write.accounts) != 2 {
		t.Fatalf("critical reward wrote %d accounts, want 2", len(write.accounts))
	}
	for _, account := range write.accounts {
		switch account.Name {
		case leader.Account.Name:
			if account.Chars[0].Exp != leaderBefore+100 {
				t.Fatalf("detached leader EXP=%d, want %d", account.Chars[0].Exp, leaderBefore+100)
			}
		case member.Account.Name:
			if account.Chars[0].Exp != memberBefore+100 {
				t.Fatalf("detached member EXP=%d, want %d", account.Chars[0].Exp, memberBefore+100)
			}
		default:
			t.Fatalf("unexpected critical reward account %q", account.Name)
		}
	}
	if len(write.instances.Instances) != 1 {
		t.Fatalf("critical reward snapshot contains %d instances, want 1", len(write.instances.Instances))
	}
	saved := write.instances.Instances[0]
	if !saved.RewardGranted || !saved.ExitAt.Equal(now.Add(10*time.Second)) {
		t.Fatalf("critical reward snapshot lost marker/grace: granted=%v exit=%v", saved.RewardGranted, saved.ExitAt)
	}
	if leader.Char.Exp != leaderBefore || member.Char.Exp != memberBefore || inst.RewardGranted {
		t.Fatal("critical reward became visible before acknowledgement")
	}

	release()
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if leader.Char.Exp != leaderBefore+100 || member.Char.Exp != memberBefore+100 ||
		!inst.RewardGranted || !inst.ExitAt.Equal(now.Add(10*time.Second)) {
		t.Fatal("critical Hell Gate reward did not install after acknowledgement")
	}
	if err := w.queueCriticalInstanceReward(inst, now); !errors.Is(err, errCriticalPersistenceIdentity) {
		t.Fatalf("duplicate critical Hell Gate reward returned %v", err)
	}
}

func TestQueueCriticalHellGateRewardPersistsExitWithoutOfflineAccountWrites(t *testing.T) {
	w, leader, member, _, clock := instanceTestWorld()
	inst := hellGateRewardTestInstance(w, leader, member, clock.Now())
	claimCriticalTestPlayers(t, w, leader, member)
	leader.InWorld, member.InWorld = false, false
	leader.Session.Close()
	member.Session.Close()

	gate, release := criticalGate(t)
	defer release()
	base := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate}
	backend := &criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}
	queue := newCriticalTestQueue(t, backend, 1, 2)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	leaderBefore, memberBefore := leader.Char.Exp, member.Char.Exp
	now := clock.Now()
	if err := w.queueCriticalInstanceReward(inst, now); err != nil {
		t.Fatalf("offline Hell Gate reward admission failed: %v", err)
	}
	write := awaitCriticalWrite(t, base.entered)
	if len(write.accounts) != 0 || len(write.instances.Instances) != 1 || !write.instances.Instances[0].RewardGranted ||
		!write.instances.Instances[0].ExitAt.Equal(now.Add(10*time.Second)) || inst.RewardGranted {
		t.Fatalf("offline reward proposal wrote accounts or lost the exit marker: %+v", write)
	}

	release()
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if !inst.RewardGranted || !inst.ExitAt.Equal(now.Add(10*time.Second)) ||
		leader.Char.Exp != leaderBefore || member.Char.Exp != memberBefore {
		t.Fatal("offline Hell Gate completion granted EXP or failed to install the exit marker")
	}
}

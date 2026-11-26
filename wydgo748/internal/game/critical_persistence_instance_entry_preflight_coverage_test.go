package game

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestCriticalInstanceTicketRejectsStalePlayerIdentities(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*World, *Player) (*Player, byte)
	}{
		{name: "nil player", setup: func(_ *World, _ *Player) (*Player, byte) { return nil, 0 }},
		{name: "missing account", setup: func(_ *World, p *Player) (*Player, byte) { p.Account = nil; return p, 0 }},
		{name: "missing character", setup: func(_ *World, p *Player) (*Player, byte) { p.Char = nil; return p, 0 }},
		{name: "missing session", setup: func(_ *World, p *Player) (*Player, byte) { p.Session = nil; return p, 0 }},
		{name: "outside world", setup: func(_ *World, p *Player) (*Player, byte) { p.InWorld = false; return p, 0 }},
		{name: "dead character", setup: func(_ *World, p *Player) (*Player, byte) { setPlayerCurHP(p.Char, 0); return p, 0 }},
		{name: "slot outside visible inventory", setup: func(_ *World, p *Player) (*Player, byte) { return p, byte(model.PlayerCarrySlots) }},
		{name: "account claim released", setup: func(w *World, p *Player) (*Player, byte) {
			w.releaseAccountSession(p.Session, p.Account)
			return p, 0
		}},
		{name: "closed session", setup: func(_ *World, p *Player) (*Player, byte) { p.Session.Close(); return p, 0 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			w, leader, _, _, _, backend, queue, rule, _ := criticalInstanceEntryFixture(t, "water", "commit")
			player, slot := test.setup(w, leader)
			err := w.queueCriticalInstanceTicket(player, slot, rule, "")
			if !errors.Is(err, errCriticalPersistenceIdentity) {
				t.Fatalf("identity rejection=%v", err)
			}
			if len(queue.pending) != 0 || len(backend.entered) != 0 || len(w.criticalTeleportTiles) != 0 || len(w.criticalSummonIDs) != 0 {
				t.Fatal("stale participant reserved state or started persistence")
			}
		})
	}
}

func TestCriticalInstanceTicketRejectsExitGraceOccupiedRoomAndInvalidPartyCapacity(t *testing.T) {
	tests := []struct {
		name          string
		kind          string
		prepare       func(*World, *Player, *Player, *model.VolatileRule)
		wantErrorText string
	}{
		{name: "water exit grace without matching receipt", prepare: func(w *World, p *Player, _ *Player, rule *model.VolatileRule) {
			inst := &ItemInstance{Config: cfgCopy(*rule.Instance), RuntimeID: rule.Instance.ID,
				MemberIDs: []uint16{p.ID}, RewardGranted: true,
				ExitAt: w.now().Add(time.Minute), ExitDeadline: w.now().Add(time.Minute), Remaining: 1,
				HardDeadline: w.now().Add(time.Hour)}
			w.itemInstances[inst.RuntimeID] = inst
		}, wantErrorText: "Only the next Water Scroll"},
		{name: "occupied private room", prepare: func(w *World, _ *Player, _ *Player, rule *model.VolatileRule) {
			rule.Instance.ID = "occupied-private-entry"
			w.itemInstances[rule.Instance.ID] = &ItemInstance{Config: cfgCopy(*rule.Instance), RuntimeID: rule.Instance.ID,
				Remaining: 1, HardDeadline: w.now().Add(time.Hour)}
		}, wantErrorText: "already occupied"},
		{name: "party exceeds room capacity", kind: "shared", prepare: func(_ *World, _ *Player, _ *Player, rule *model.VolatileRule) {
			rule.PartyMode = "party"
			rule.Instance.MaxPlayers = 1
		}, wantErrorText: "at most 1 players"},
		{name: "nightmare run limit reached", prepare: func(w *World, _ *Player, _ *Player, rule *model.VolatileRule) {
			rule.PartyMode = "party"
			rule.Instance.NightmareTier = "easy"
			rule.Instance.PartyRunLimit = 1
			w.nightmarePartyRuns = make(map[string]int)
			key, _ := w.nightmarePartyRunAllowed(rule.Instance, rule.PartyMode, w.now())
			w.nightmarePartyRuns[key] = 1
		}, wantErrorText: "party limit for this Nightmare tier"},
		{name: "member evolution is not allowed", prepare: func(_ *World, p *Player, _ *Player, _ *model.VolatileRule) {
			p.Char.Evolution = "arch"
		}, wantErrorText: "party member cannot enter"},
		{name: "party member already in another room", prepare: func(w *World, p *Player, _ *Player, rule *model.VolatileRule) {
			rule.Instance.ID = "private-entry-test"
			graceConfig := cfgCopy(*instanceTestRule().Instance)
			graceConfig.ChainNextItem = 100
			grace := &ItemInstance{Config: graceConfig, RuntimeID: "water-exit-grace",
				MemberIDs: []uint16{p.ID}, RewardGranted: true, ExitAt: w.now().Add(time.Minute), Remaining: 1}
			w.itemInstances[grace.RuntimeID] = grace
			w.itemInstances["another-room"] = &ItemInstance{Config: model.VolatileInstance{ID: "another-room"},
				RuntimeID: "another-room", MemberIDs: []uint16{p.ID}, Remaining: 1,
				HardDeadline: w.now().Add(time.Hour)}
			_ = rule
		}, wantErrorText: "already inside another instance"},
		{name: "room has no configured content", prepare: func(_ *World, _ *Player, _ *Player, rule *model.VolatileRule) {
			rule.Instance.Spawns = nil
			rule.Instance.Stages = nil
		}, wantErrorText: "no configured content"},
		{name: "instance monster is missing", prepare: func(w *World, _ *Player, _ *Player, _ *model.VolatileRule) {
			w.npcs = nil
		}, wantErrorText: "instance monster is not configured"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			kind := test.kind
			if kind == "" {
				kind = "water"
			}
			w, leader, _, _, _, backend, queue, rule, _ := criticalInstanceEntryFixture(t, kind, "commit")
			if test.prepare != nil {
				test.prepare(w, leader, nil, &rule)
			}
			before := accountStateSnapshot(leader.Account)
			err := w.queueCriticalInstanceTicket(leader, 0, rule, "")
			if err == nil || !strings.Contains(err.Error(), test.wantErrorText) {
				t.Fatalf("preflight error=%v, want text %q", err, test.wantErrorText)
			}
			if len(queue.pending) != 0 || len(backend.entered) != 0 || len(w.criticalTeleportTiles) != 0 || len(w.criticalSummonIDs) != 0 {
				t.Fatal("rejected entry reserved state or started persistence")
			}
			if !reflect.DeepEqual(accountStateSnapshot(leader.Account), before) {
				t.Fatal("rejected entry changed the account")
			}
		})
	}
}

func TestCriticalSharedInstanceEntryExtendsExistingSchedule(t *testing.T) {
	w, leader, _, _, _, backend, queue, rule, release := criticalInstanceEntryFixture(t, "shared-join", "commit")
	inst := w.itemInstances[rule.Instance.ID]
	oldEnd := inst.ScheduleEnd
	rule.Instance.Schedule = []model.VolatileInstanceWindow{{StartMinute: w.now().Minute(), DurationSeconds: 3600}}
	oldEnd = w.now().Add(time.Second)
	inst.ScheduleEnd = oldEnd
	if err := w.queueCriticalInstanceTicket(leader, 0, rule, ""); err != nil {
		t.Fatalf("queue shared instance participant: %v", err)
	}
	proposal := awaitCriticalWrite(t, backend.entered)
	if len(proposal.instances.Instances) != 1 || !proposal.instances.Instances[0].ScheduleEnd.After(oldEnd) {
		t.Fatal("shared instance proposal did not extend its scheduled end")
	}
	release()
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if got := w.itemInstances[rule.Instance.ID].ScheduleEnd; !got.After(oldEnd) {
		t.Fatalf("committed schedule end=%v, old end=%v", got, oldEnd)
	}
}

func TestCriticalInstanceTicketRejectsInvalidRulesAndTicketIdentity(t *testing.T) {
	tests := []struct {
		name          string
		prepare       func(*World, *Player, *model.VolatileRule)
		wantIdentity  bool
		expectedError string
	}{
		{name: "blank instance identifier", prepare: func(_ *World, _ *Player, rule *model.VolatileRule) {
			rule.Instance.ID = "  "
		}, expectedError: "not configured"},
		{name: "empty ticket slot", prepare: func(_ *World, p *Player, _ *model.VolatileRule) {
			p.Char.Inv[0] = model.Item{}
		}, wantIdentity: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			w, leader, _, _, _, backend, queue, rule, _ := criticalInstanceEntryFixture(t, "water", "commit")
			if test.prepare != nil {
				test.prepare(w, leader, &rule)
			}
			err := w.queueCriticalInstanceTicket(leader, 0, rule, "")
			if err == nil || (test.wantIdentity && !errors.Is(err, errCriticalPersistenceIdentity)) ||
				(test.expectedError != "" && !strings.Contains(err.Error(), test.expectedError)) {
				t.Fatalf("ticket admission error=%v, want identity=%t error=%q", err, test.wantIdentity, test.expectedError)
			}
			if len(queue.pending) != 0 || len(backend.entered) != 0 || len(w.criticalTeleportTiles) != 0 || len(w.criticalSummonIDs) != 0 {
				t.Fatal("rejected ticket reserved world state or started persistence")
			}
		})
	}
}

func TestCriticalWaterTicketRequiresCompletedChainBossAtMarkedEntry(t *testing.T) {
	w, leader, _, _, _, backend, queue, rule, _ := criticalInstanceEntryFixture(t, "water", "commit")
	rule.Instance.EntryAreas = []model.VolatileInstanceEntryArea{{
		MinX: leader.X - 1, MinY: leader.Y - 1, MaxX: leader.X + 1, MaxY: leader.Y + 1,
		RequiresChain: true,
	}}
	if err := w.queueCriticalInstanceTicket(leader, 0, rule, ""); err == nil || !strings.Contains(err.Error(), "completed Water boss") {
		t.Fatalf("chain-root admission error=%v", err)
	}
	if len(queue.pending) != 0 || len(backend.entered) != 0 {
		t.Fatal("chain-root rejection started persistence")
	}
}

func TestCriticalSharedInstanceTicketRejectsUnsupportedModeAndMissingStage(t *testing.T) {
	for _, test := range []struct {
		name  string
		stage int
		want  string
	}{
		{name: "missing active room", stage: 2, want: "no active room"},
	} {
		t.Run(test.name, func(t *testing.T) {
			w, leader, _, _, _, backend, queue, rule, _ := criticalInstanceEntryFixture(t, "shared-join", "commit")
			if test.stage != 0 {
				w.itemInstances[rule.Instance.ID].CurrentStage = test.stage
			}
			if err := w.queueCriticalInstanceTicket(leader, 0, rule, ""); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("shared admission error=%v, want %q", err, test.want)
			}
			if len(queue.pending) != 0 || len(backend.entered) != 0 {
				t.Fatal("rejected shared ticket started persistence")
			}
		})
	}
}

func TestCriticalWaterTicketAdvancesFromExitGraceToNewRuntime(t *testing.T) {
	w, leader, _, _, _, backend, queue, rule, release := criticalInstanceEntryFixture(t, "water", "commit")
	rule.Instance.ChainNextItem = 100
	rule.Instance.AllowChainDuringExitGrace = true
	leader.Party = nil
	leader.Trade = nil
	oldRuntime := rule.Instance.ID
	w.itemInstances[oldRuntime] = &ItemInstance{
		Config: cfgCopy(*rule.Instance), RuntimeID: oldRuntime, MemberIDs: []uint16{leader.ID},
		MemberCharacterUIDs: []string{leader.Char.UID}, LeaderID: leader.ID, LeaderCharacterUID: leader.Char.UID,
		RewardGranted: true, ExitAt: w.now().Add(time.Minute), ExitDeadline: w.now().Add(time.Minute), Remaining: 0,
	}
	w.setPlayerInstanceIndex(leader.ID, oldRuntime)
	if err := w.queueCriticalInstanceTicket(leader, 0, rule, "entry-ticket"); err != nil {
		t.Fatalf("queue next Water room from exit grace: %v", err)
	}
	proposal := awaitCriticalWrite(t, backend.entered)
	if proposal.instances == nil || len(proposal.instances.Instances) != 1 ||
		proposal.instances.Instances[0].RuntimeID == oldRuntime ||
		len(proposal.instances.Instances[0].MemberCharacterUIDs) != 1 ||
		proposal.instances.Instances[0].MemberCharacterUIDs[0] != leader.Char.UID {
		t.Fatalf("Water chain proposal did not persist only the successor runtime: %+v", proposal.instances)
	}
	if w.itemInstances[oldRuntime] == nil {
		t.Fatal("old exit-grace runtime changed before persistence acknowledgement")
	}
	release()
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if len(w.itemInstances) != 2 {
		t.Fatalf("committed Water chain kept %d runtimes, want the old grace and new room", len(w.itemInstances))
	}
	for runtimeID, inst := range w.itemInstances {
		if runtimeID == oldRuntime && itemInstanceHasMember(inst, leader.ID) {
			t.Fatal("exit-grace runtime retained the transferred player")
		}
		if runtimeID != oldRuntime && (inst == nil || !itemInstanceHasMember(inst, leader.ID)) {
			t.Fatalf("player was not transferred to a new Water runtime: %s %+v", runtimeID, inst)
		}
	}
}

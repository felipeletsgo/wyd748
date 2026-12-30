package game

import (
	"encoding/binary"
	"errors"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestPublicThornWallStaysThroughCriticalRoomAdmission(t *testing.T) {
	for _, outcome := range []string{"commit", "rejection"} {
		t.Run(outcome, func(t *testing.T) {
			w, owner, _, observer, _, backend, queue, rule, release := criticalInstanceEntryFixture(t, "water", outcome)
			w.npcRoles.ThornWall = w.npcs[0].Name
			x, y := owner.X+3, owner.Y
			skill := model.SkillDef{Index: 98, Range: 6}
			wall := w.prepareThornWall(owner, skillCastRequest{TargetX: x, TargetY: y}, skill)
			if wall == nil {
				t.Fatal("fixture could not create the public wall")
			}
			w.publishThornWall(owner, wall, skill, 40, 1)
			if !observer.hasVisible(wall.ID) || !w.thornWallAt(x, y, "") {
				t.Fatal("public observer did not receive the wall before entry")
			}
			deadline := wall.ExpiresAt
			drainPlayerPackets(observer)

			w.onUseItem(owner.Session, useItemPacket(0, 0))
			awaitCriticalWrite(t, backend.entered)
			w.tickSummonCombat(w.now())
			if w.playerRuntimeInstanceID(owner.ID) != "" || !w.thornWallAt(x, y, "") || !observer.hasVisible(wall.ID) {
				t.Fatal("pending entry changed wall visibility or membership")
			}
			release()
			awaitReadyCriticalResults(t, queue, 1)
			w.processCriticalCompletions(1)
			w.tickSummonCombat(w.now())
			room := w.playerRuntimeInstanceID(owner.ID)
			if outcome == "commit" {
				if room != rule.Instance.ID || owner.hasVisible(wall.ID) || w.thornWallAt(x, y, room) {
					t.Fatal("the private room received the public wall after entry")
				}
			} else if room != "" || !owner.hasVisible(wall.ID) {
				t.Fatal("rejected entry changed the owner's wall visibility or membership")
			}
			if w.mobsByID[wall.ID] != wall || wall.ExpiresAt != deadline || !w.thornWallAt(x, y, "") || !observer.hasVisible(wall.ID) {
				t.Fatal("entry changed the public wall identity, expiry, collision or visibility")
			}
			for _, packet := range readPvPTestPackets(t, observer) {
				if header := wire.ParseHeader(packet); header.Type == wire.OpRemoveMob && header.ID == wall.ID {
					t.Fatal("public observer received an early wall removal")
				}
			}
			w.tickSephiraObjects(deadline)
			if !wall.Dead || w.mobsByID[wall.ID] != nil || w.thornWallAt(x, y, "") || observer.hasVisible(wall.ID) {
				t.Fatal("expiry did not clear the public wall")
			}
			assertCriticalPickupPacket(t, observer, wire.RemoveMob(wall.ID, 0))
			if observer.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("wall expiry sent an extra packet")
			}
		})
	}
}

func TestPrivateThornWallWaitsForWaterRoomExit(t *testing.T) {
	for _, outcome := range []string{"commit", "rejection"} {
		t.Run(outcome, func(t *testing.T) {
			w, owner, member, outsider, _, entry, entryQueue, rule, releaseEntry := criticalInstanceEntryFixture(t, "water", "commit")
			w.onUseItem(owner.Session, useItemPacket(0, 0))
			awaitCriticalWrite(t, entry.entered)
			releaseEntry()
			awaitReadyCriticalResults(t, entryQueue, 1)
			w.processCriticalCompletions(1)

			room := w.itemInstances[rule.Instance.ID]
			if room == nil || w.playerRuntimeInstanceID(owner.ID) != room.RuntimeID ||
				w.playerRuntimeInstanceID(member.ID) != room.RuntimeID {
				t.Fatal("ticket did not admit both members")
			}
			outsider.X, outsider.Y = owner.X, owner.Y
			w.updatePlayerSpatial(outsider)
			w.npcRoles.ThornWall = w.npcs[0].Name
			x, y := owner.X+3, owner.Y
			skill := model.SkillDef{Index: 98, Range: 6}
			wall := w.prepareThornWall(owner, skillCastRequest{TargetX: x, TargetY: y}, skill)
			if wall == nil {
				t.Fatal("fixture could not place a wall inside the private room")
			}
			w.publishThornWall(owner, wall, skill, 40, 1)
			for _, player := range []*Player{owner, member, outsider} {
				drainPlayerPackets(player)
			}
			assertRetained := func() {
				t.Helper()
				if w.itemInstances[room.RuntimeID] != room || w.mobsByID[wall.ID] != wall ||
					!w.thornWallAt(x, y, room.RuntimeID) || w.thornWallAt(x, y, "") ||
					!owner.hasVisible(wall.ID) || !member.hasVisible(wall.ID) || outsider.hasVisible(wall.ID) {
					t.Fatal("private wall lost collision or visibility before a committed exit")
				}
			}
			assertRetained()

			gate, releaseExit := criticalGate(t)
			exit := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate}
			if outcome == "rejection" {
				exit.failure = criticalCertifiedRejection(t)
			}
			exitQueue := newCriticalTestQueue(t, &criticalInstanceAtomicTestStore{&criticalInstanceTestStore{exit}}, 1, 4)
			t.Cleanup(releaseExit)
			w.criticalWrites = newCriticalPersistenceOwner(exitQueue)
			room.CombatDeadline = w.now()
			w.tickItemInstances(w.now())
			awaitCriticalWrite(t, exit.entered)
			assertRetained()
			releaseExit()
			awaitReadyCriticalResults(t, exitQueue, 1)
			assertRetained()
			w.processCriticalCompletions(1)

			if outcome == "rejection" {
				assertRetained()
			} else if w.itemInstances[room.RuntimeID] != nil || w.mobsByID[wall.ID] != nil ||
				w.thornWallAt(x, y, room.RuntimeID) || !wall.Dead ||
				w.playerRuntimeInstanceID(owner.ID) != "" || w.playerRuntimeInstanceID(member.ID) != "" {
				t.Fatal("committed exit retained the private room, its members or wall")
			}
			for _, player := range []*Player{owner, member, outsider} {
				removals := 0
				for _, packet := range readPvPTestPackets(t, player) {
					if header := wire.ParseHeader(packet); header.Type == wire.OpRemoveMob && header.ID == wall.ID {
						removals++
					}
				}
				wantRemovals := 0
				if outcome == "commit" && player != outsider {
					wantRemovals = 1
					if player.hasVisible(wall.ID) {
						t.Fatalf("player %d retained the retired wall in view", player.ID)
					}
				}
				if removals != wantRemovals {
					t.Fatalf("player %d received %d wall removals, want %d", player.ID, removals, wantRemovals)
				}
			}
		})
	}
}

func TestPrivateThornWallDoesNotSurviveRuntimeReusePostgres(t *testing.T) {
	db := newIsolatedAccountStore(t)
	w, owner, member, _, clock := instanceTestWorld()
	w.store = db
	w.npcRoles.ThornWall = w.npcs[0].Name
	for slot := range 2 {
		ticket, err := materializeItem(model.Item{Index: 100})
		if err != nil {
			t.Fatal(err)
		}
		owner.Char.Inv[slot] = ticket
	}
	for _, participant := range []*Player{owner, member} {
		participant.Account.PasswordHash = "room-reuse-test-only"
		if err := db.CreateAccount(participant.Account); err != nil {
			t.Fatal(err)
		}
	}
	claimCriticalTestPlayers(t, w, owner, member)
	queue := newCriticalTestQueue(t, db, 1, 4)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	settle := func(operation string) {
		t.Helper()
		result := awaitCriticalResult(t, queue)
		if result.err != nil {
			t.Fatalf("%s: %v", operation, result.err)
		}
		w.applyCriticalCompletion(result)
		if w.shutdownErr != nil {
			t.Fatalf("%s acknowledgement: %v", operation, w.shutdownErr)
		}
	}

	w.onUseItem(owner.Session, useItemPacket(0, 0))
	settle("first admission")
	room := w.itemInstanceForPlayer(owner.ID)
	if room == nil || len(room.MobIDs) != 1 {
		t.Fatal("first room did not enter combat")
	}
	x, y := owner.X+3, owner.Y
	req := skillCastRequest{TargetX: x, TargetY: y}
	skill := model.SkillDef{Index: 98, Range: 6}
	wall := w.prepareThornWall(owner, req, skill)
	if wall == nil {
		t.Fatal("fixture could not place the first wall")
	}
	w.publishThornWall(owner, wall, skill, 40, 1)

	for id := range room.MobIDs {
		mob := w.mobsByID[id]
		w.killMobState(owner, mob, mob.HP, mob.HP)
	}
	settle("room clear")
	if room.ExitAt.IsZero() {
		w.tickItemInstances(clock.Now())
		settle("room reward")
	}
	if room.ExitAt.IsZero() || !room.ExitAt.Before(wall.ExpiresAt) || !member.hasVisible(wall.ID) {
		t.Fatal("room clear did not leave a live wall through exit grace")
	}
	clock.Advance(room.ExitAt.Sub(clock.Now()))
	w.tickItemInstances(clock.Now())
	settle("rewarded room exit")
	stored, err := db.LoadInstanceState()
	if err != nil || stored == nil || len(stored.Instances) != 0 {
		t.Fatalf("closed room retained a durable row: state=%+v err=%v", stored, err)
	}
	drainPlayerPackets(member)

	w.onUseItem(owner.Session, useItemPacket(1, 0))
	settle("reused room admission")
	next := w.itemInstanceForPlayer(owner.ID)
	if next == nil || next == room || next.RuntimeID != room.RuntimeID || w.itemInstanceForPlayer(member.ID) != next {
		t.Fatal("second ticket did not reuse the closed runtime for a new party run")
	}
	if w.mobsByID[wall.ID] != nil || w.sephiraObjects[wall.ID] != nil ||
		w.thornWallAt(x, y, next.RuntimeID) || member.hasVisible(wall.ID) {
		t.Fatal("previous wall leaked into the new run")
	}
	for _, packet := range readPvPTestPackets(t, member) {
		if wire.ParseHeader(packet).Type == wire.OpCreateMob && binary.LittleEndian.Uint16(packet[16:18]) == wall.ID {
			t.Fatal("observer received the previous wall during re-entry")
		}
	}
	stored, err = db.LoadInstanceState()
	if err != nil || stored == nil || len(stored.Instances) != 1 || stored.Instances[0].RuntimeID != next.RuntimeID ||
		stored.Instances[0].RewardGranted || !stored.Instances[0].ClearedAt.IsZero() {
		t.Fatalf("reused row carried the old clear or reward: state=%+v err=%v", stored, err)
	}
	replacement := w.prepareThornWall(owner, req, skill)
	if replacement == nil || !replacement.ExpiresAt.After(wall.ExpiresAt) {
		t.Fatal("old wall reservation prevented a fresh cast in the reused room")
	}
	w.publishThornWall(owner, replacement, skill, 40, 1)
	w.tickSephiraObjects(wall.ExpiresAt)
	if !member.hasVisible(replacement.ID) || !w.thornWallAt(x, y, next.RuntimeID) {
		t.Fatal("the previous wall deadline affected the new cast")
	}
}

func TestInstanceEntryRetainsOutgoingInvitationUntilSettlement(t *testing.T) {
	for _, outcome := range []string{"commit", "rejection", "unknown"} {
		t.Run(outcome, func(t *testing.T) {
			w, leader, _, peer, _, backend, q, _, release := criticalInstanceEntryFixture(t, "water", outcome)
			invite := &TradeState{OpponentID: peer.ID, id: 710, ExpiresAt: w.now().Add(time.Minute),
				invitation: tradeInviteRecipient{session: peer.Session, character: peer.Char, characterUID: peer.Char.UID}}
			leader.Trade, peer.Trade, peer.incomingTrade = invite, nil, invite
			w.onUseItem(leader.Session, useItemPacket(0, 0))
			if len(q.pending) != 1 {
				t.Fatal("outgoing invitation blocked entry")
			}
			write := awaitCriticalWrite(t, backend.entered)
			if len(write.accounts) != 2 || w.criticalPlayerReserved(peer) || leader.Trade != invite || peer.incomingTrade != invite {
				t.Fatal("unexpected invitee reservation or premature cancellation")
			}
			release()
			awaitReadyCriticalResults(t, q, 1)
			w.processCriticalCompletions(1)
			if outcome == "commit" {
				if leader.Trade != nil || peer.incomingTrade != nil || leader.Char.Inv[0].Index != 0 {
					t.Fatal("committed ticket did not close the invitation")
				}
			} else if leader.Trade != invite || peer.incomingTrade != invite || leader.Char.Inv[0].Index == 0 {
				t.Fatal("unconfirmed ticket changed the invitation or inventory")
			}
			for peer.Session.QueuedPacketsForTest() > 0 {
				if wire.ParseHeader(nextPacket(t, peer)).Type == wire.OpCloseTrade {
					t.Fatal("invitee received an unrelated trade close")
				}
			}
		})
	}
}

func TestExpiredCriticalInstanceEntryChecksEachDeadline(t *testing.T) {
	now := time.Unix(500, 0)
	tests := []struct {
		name string
		inst *ItemInstance
		want bool
	}{
		{name: "no deadlines", inst: &ItemInstance{}, want: false},
		{name: "combat deadline future", inst: &ItemInstance{CombatDeadline: now.Add(time.Second)}, want: false},
		{name: "combat deadline elapsed", inst: &ItemInstance{CombatDeadline: now}, want: true},
		{name: "hard deadline reached", inst: &ItemInstance{HardDeadline: now}, want: true},
		{name: "schedule end reached", inst: &ItemInstance{ScheduleEnd: now}, want: true},
		{name: "all deadlines future", inst: &ItemInstance{CombatDeadline: now.Add(time.Second), HardDeadline: now.Add(2 * time.Second), ScheduleEnd: now.Add(3 * time.Second)}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := expiredCriticalInstanceEntry(tt.inst, now); got != tt.want {
				t.Fatalf("expiredCriticalInstanceEntry() = %v, want %v", got, tt.want)
			}
		})
	}
}

func criticalInstanceEntryFixture(t *testing.T, kind, outcome string) (*World, *Player, *Player,
	*Player, *guildFlowStore, *criticalTestStore, *criticalPersistence, model.VolatileRule, func()) {
	t.Helper()
	w, leader, member, fallback, _ := instanceTestWorld()
	peer, _ := networkedTestPlayer(3, "TradePeer", leader.X+2, leader.Y)
	w.players[peer.Session], w.playersByID[peer.ID] = peer, peer
	w.indexPlayerCharacter(peer)
	settleWrites(w)
	w.updatePlayerSpatial(peer)
	settleWrites(w)
	for _, p := range []*Player{leader, member, peer} {
		w.indexPlayerCharacter(p)
		settleWrites(w)
		if !w.claimAccountSession(p.Session, p.Account.Name) {
			t.Fatal("instance fixture account admission failed")
		}
	}
	leader.Trade = &TradeState{OpponentID: peer.ID, Gold: 12, Checked: true}
	peer.Trade = &TradeState{OpponentID: leader.ID, Gold: 34, Checked: true}
	leader.Char.Inv[0].UID = "entry-ticket"
	rule := instanceTestRule()
	if kind == "shared" || kind == "shared-join" {
		rule.Instance.ID, rule.Instance.Mode = "shared-entry", "shared_timed_zone"
		rule.Instance.MaxPlayers = 13
	} else if kind == "big-cube" {
		rule.Instance.ID, rule.Instance.StateMachine = "big-entry", "big_cube"
		rule.Instance.Spawns = nil
		rule.Instance.Stages = []model.VolatileInstanceStage{{Name: "Question", X: 2200, Y: 2200,
			SpawnX: 2202, SpawnY: 2202, Quiz: &model.VolatileInstanceQuiz{Question: "Test_question",
				DurationSeconds: 10, TrueX: 2204, TrueY: 2204, FalseX: 2205, FalseY: 2205}}}
	}
	if kind == "shared-join" {
		inst := &ItemInstance{Config: cfgCopy(*rule.Instance), RuntimeID: rule.Instance.ID,
			MobIDs: map[uint16]struct{}{3200: {}}, Remaining: 1,
			ScheduleEnd: w.now().Add(time.Minute), HardDeadline: w.now().Add(time.Hour)}
		settleWrites(w)
		// A shared encounter can still admit participants after its combat clock.
		inst.CombatDeadline = w.now().Add(-time.Second)
		settleWrites(w)
		w.itemInstances[inst.RuntimeID] = inst
		mob := &Mob{ID: 3200, Def: &w.npcs[0], X: 2208, Y: 2208, HP: 100, InstanceID: inst.RuntimeID}
		w.appendMobInstance(mob)
		settleWrites(w)
		w.mobsByID[mob.ID] = mob
		w.registerMobSpatial(mob)
		settleWrites(w)
	}
	w.volatiles.Items[100] = rule
	gate, release := criticalGate(t)
	base := &criticalTestStore{entered: make(chan criticalWrite, 4), release: gate}
	if outcome == "rejection" {
		base.failure = criticalCertifiedRejection(t)
	} else if outcome == "unknown" {
		base.failure = errors.New("instance entry commit acknowledgement lost")
	}
	q := newCriticalTestQueue(t, &criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}, 1, 4)
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	return w, leader, member, peer, fallback, base, q, rule, release
}

func TestCriticalInstanceEntryDetachedBatchAndSettlement(t *testing.T) {
	for _, kind := range []string{"water", "shared", "shared-join", "big-cube"} {
		for _, outcome := range []string{"commit", "rejection", "unknown", "stale-party", "closed"} {
			t.Run(kind+"/"+outcome, func(t *testing.T) {
				w, leader, member, peer, fallback, base, q, rule, release := criticalInstanceEntryFixture(t, kind, outcome)
				people := []*Player{leader, member, peer}
				before := make(map[*Player]*model.Account)
				for _, p := range people {
					before[p] = accountStateSnapshot(p.Account)
				}
				membership := cloneCriticalInstanceMembership(w)
				oldMobs := maps.Clone(w.mobsByID)
				trade, peerTrade := leader.Trade, peer.Trade
				party := leader.Party
				w.onUseItem(leader.Session, useItemPacket(0, 0))
				proposal := awaitCriticalWrite(t, base.entered)
				if len(proposal.accounts) != 3 || proposal.instances == nil || proposal.character != nil ||
					proposal.guilds != nil || proposal.accounts[0].Chars[0].Inv[0].Index != 0 {
					t.Fatal("entry omitted atomic participants, ticket consumption or aggregate")
				}
				for _, phase := range []string{"held", "completed-unacknowledged"} {
					if phase == "completed-unacknowledged" {
						release()
						awaitReadyCriticalResults(t, q, 1)
					}
					if !errors.Is(w.queueCriticalInstanceTicket(leader, 0, rule, ""), errCriticalPersistenceBusy) {
						t.Fatal("repeated entry was admitted while reserved")
					}
					if phase == "held" {
						// Exercise the production fence without consuming the completed result.
						w.tick()
					}
					remove := make([]byte, 16)
					binary.LittleEndian.PutUint32(remove[12:16], uint32(member.ID))
					w.onPartyRemove(leader.Session, remove)
					assertCriticalPickupPacket(t, leader, wire.MessagePanel(w.msgFor(leader, "_WG_Party_Busy")))
					w.cancelTrade(peer, "competing cancellation")
					for _, p := range people {
						if !reflect.DeepEqual(accountStateSnapshot(p.Account), before[p]) || !w.criticalPlayerReserved(p) {
							t.Fatalf("%s changed or released retained participant %d", phase, p.ID)
						}
						if p.Session.QueuedPacketsForTest() != 0 {
							t.Fatalf("%s published opcode %#x to retained participant %d", phase, wire.ParseHeader(nextPacket(t, p)).Type, p.ID)
						}
					}
					if !reflect.DeepEqual(w.itemInstances, membership.itemInstances) ||
						!maps.Equal(w.playerInstance, membership.playerInstance) || !maps.Equal(w.mobsByID, oldMobs) ||
						leader.Party != party || member.Party != party || party.indexOf(member) < 0 ||
						leader.Trade != trade || peer.Trade != peerTrade || len(base.entered) != 0 {
						t.Fatalf("%s changed membership, monsters or trade", phase)
					}
				}
				if outcome == "stale-party" {
					leader.Party = &Party{Members: []*Player{leader, member}}
				} else if outcome == "closed" {
					leader.Session.Close()
				}
				w.processCriticalCompletions(1)
				if outcome == "commit" || outcome == "closed" {
					if contained(w) || len(q.pending) != 0 || leader.Trade != nil || peer.Trade != nil ||
						len(w.criticalTeleportTiles) != 0 || len(w.criticalSummonIDs) != 0 {
						t.Fatal("acknowledged entry did not settle resources")
					}
					for i, p := range people {
						if !reflect.DeepEqual(accountPersistenceSnapshot(p.Account), proposal.accounts[i]) {
							t.Fatal("installed account differs from its durable proposal")
						}
					}
					inst := w.itemInstances[rule.Instance.ID]
					if inst == nil || !itemInstanceHasMember(inst, leader.ID) || !itemInstanceHasMember(inst, member.ID) ||
						itemInstanceHasMember(inst, peer.ID) || leader.X == before[leader].Chars[0].X {
						t.Fatal("entry did not install its detached membership")
					}
					want := *proposal.instances
					if kind == "water" {
						if len(want.Instances) != 1 || !want.Instances[0].PrivateClock.StartedAt.IsZero() {
							t.Fatal("durable Water entry must stage an unstarted clock")
						}
						row := want.Instances[0]
						row.PrivateClock.StartedAt = w.now()
						row.CombatDeadline = w.now().Add(time.Duration(row.PrivateClock.Seconds) * time.Second)
						if row.PrivateClock.HardSeconds > 0 {
							row.HardDeadline = w.now().Add(time.Duration(row.PrivateClock.HardSeconds) * time.Second)
						}
						if !row.HardDeadline.IsZero() && row.HardDeadline.Before(row.CombatDeadline) {
							row.CombatDeadline = row.HardDeadline
						}
						want.Instances = []model.InstanceRuntimeState{row}
					}
					if !reflect.DeepEqual(w.instanceStateSnapshot(), &want) {
						t.Fatalf("installed runtime differs from the durable proposal after acknowledgement: got %+v want %+v", w.instanceStateSnapshot().Instances, want.Instances)
					}
					if kind == "big-cube" {
						if inst.State != "big_cube_waiting" || !inst.QuizAt.IsZero() || len(inst.MobIDs) != 0 {
							t.Fatal("prepared entry started the question before acknowledgement")
						}
					} else if len(inst.MobIDs) != 1 || inst.Remaining != 1 {
						t.Fatal("entry did not install the prepared wave")
					}
					if member.Session.QueuedPacketsForTest() == 0 {
						t.Fatal("acknowledged entry was not published to the open member")
					}
				} else {
					for _, p := range people {
						if !reflect.DeepEqual(accountStateSnapshot(p.Account), before[p]) {
							t.Fatal("unverified entry installed account state")
						}
					}
					if !reflect.DeepEqual(w.itemInstances, membership.itemInstances) || !maps.Equal(w.mobsByID, oldMobs) ||
						leader.Trade != trade || peer.Trade != peerTrade {
						t.Fatal("unverified entry installed membership, mobs or cancellation")
					}
					if outcome == "rejection" {
						if contained(w) || len(q.pending) != 0 || len(w.criticalTeleportTiles) != 0 ||
							len(w.criticalSummonIDs) != 0 || w.criticalInstanceReserved() {
							t.Fatal("certified entry rejection did not release reservations")
						}
					} else if !contained(w) || len(q.pending) != 1 || !w.criticalInstanceReserved() {
						t.Fatal("unknown or stale entry lost containment")
					}
				}
				if fallback.saves != 0 || fallback.gameSaves != 0 {
					t.Fatal("entry saved synchronously on World")
				}
			})
		}
	}
}

func TestCriticalInstanceTicketPreflightFailuresReserveNoState(t *testing.T) {
	for _, tc := range []struct {
		name          string
		kind          string
		expectedUID   string
		prepare       func(*World, *Player, *Player, *model.VolatileRule)
		wantErrorText string
	}{
		{name: "invalid player identity", wantErrorText: "participant identity changed"},
		{name: "missing instance configuration", wantErrorText: "not configured"},
		{name: "wrong action", wantErrorText: "not configured", prepare: func(_ *World, _ *Player, _ *Player, rule *model.VolatileRule) { rule.Action = "generic" }},
		{name: "stale ticket identity", expectedUID: "stale-uid", wantErrorText: "participant identity changed"},
		{name: "missing catalog item", wantErrorText: "not in the server catalog", prepare: func(w *World, _ *Player, _ *Player, _ *model.VolatileRule) { delete(w.items, 100) }},
		{name: "exclusive group occupied", wantErrorText: "already active", prepare: func(w *World, _ *Player, _ *Player, rule *model.VolatileRule) {
			rule.Instance.ExclusiveGroup = "magic-chamber"
			w.itemInstances = map[string]*ItemInstance{"occupied": {Config: model.VolatileInstance{ExclusiveGroup: "magic-chamber"}}}
		}},
		{name: "outside configured entry area", wantErrorText: "cannot be used from here", prepare: func(_ *World, p *Player, _ *Player, rule *model.VolatileRule) {
			rule.Instance.EntryAreas = []model.VolatileInstanceEntryArea{{
				MinX: p.X + 1, MaxX: p.X + 2, MinY: p.Y + 1, MaxY: p.Y + 2,
			}}
		}},
		{name: "closed shared schedule", kind: "shared-join", wantErrorText: "not open right now", prepare: func(w *World, _ *Player, _ *Player, rule *model.VolatileRule) {
			w.itemInstances[rule.Instance.ID].ScheduleEnd = w.now().Add(-time.Second)
		}},
		{name: "invalid shared entry mode", kind: "shared-join", wantErrorText: "entry mode is not configured", prepare: func(_ *World, _ *Player, _ *Player, rule *model.VolatileRule) {
			rule.PartyMode = "unsupported"
		}},
		{name: "nonleader party entry", wantErrorText: "eligible party leader", prepare: func(_ *World, p *Player, _ *Player, rule *model.VolatileRule) {
			rule.PartyMode = "party"
			p.Party = nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kind := tc.kind
			if kind == "" {
				kind = "water"
			}
			w, leader, _, _, _, backend, queue, rule, _ := criticalInstanceEntryFixture(t, kind, "commit")
			if tc.name == "invalid player identity" {
				leader.InWorld = false
			}
			if tc.name == "missing instance configuration" {
				rule.Instance = nil
			}
			if tc.prepare != nil {
				tc.prepare(w, leader, nil, &rule)
			}
			before := accountStateSnapshot(leader.Account)
			beforeItemInstances := maps.Clone(w.itemInstances)
			err := w.queueCriticalInstanceTicket(leader, 0, rule, tc.expectedUID)
			if err == nil || !strings.Contains(err.Error(), tc.wantErrorText) {
				t.Fatalf("preflight error=%v, want text %q", err, tc.wantErrorText)
			}
			if !reflect.DeepEqual(accountStateSnapshot(leader.Account), before) ||
				!reflect.DeepEqual(w.itemInstances, beforeItemInstances) || len(queue.pending) != 0 ||
				len(backend.entered) != 0 || len(w.criticalTeleportTiles) != 0 || len(w.criticalSummonIDs) != 0 {
				t.Fatal("rejected ticket preflight changed account, membership, reservations or persistence")
			}
		})
	}
}

func TestCriticalBigCubeWindowStartsAfterDelayedEntryAcknowledgement(t *testing.T) {
	w, leader, member, _, _, base, q, rule, release := criticalInstanceEntryFixture(t, "big-cube", "commit")
	clock := newFakeClock(w.now())
	w.clock = clock
	w.onUseItem(leader.Session, useItemPacket(0, 0))
	awaitCriticalWrite(t, base.entered)
	clock.Advance(20 * time.Second)
	w.tickItemInstances(clock.Now())
	if leader.Session.QueuedPacketsForTest() != 0 || member.Session.QueuedPacketsForTest() != 0 || len(w.itemInstances) != 0 {
		t.Fatal("pending entry published a question or installed the instance")
	}
	release()
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	inst := w.itemInstances[rule.Instance.ID]
	if inst == nil || !inst.QuizAt.IsZero() {
		t.Fatal("acknowledgement did not install a waiting question")
	}
	drainPlayerPackets(leader)
	drainPlayerPackets(member)
	w.tickItemInstances(clock.Now())
	if !inst.QuizAt.Equal(clock.Now().Add(10*time.Second)) || leader.Session.QueuedPacketsForTest() != 2 ||
		member.Session.QueuedPacketsForTest() != 2 {
		t.Fatal("persistence latency shortened the answer window or omitted a member")
	}
}

func TestCriticalWaterEntryChecksAutomaticReceiptIdentity(t *testing.T) {
	w, leader, _, _, _, base, q, rule, release := criticalInstanceEntryFixture(t, "water", "commit")
	item := &leader.Char.Inv[0]
	req := useItemRequest{srcType: placeInv}
	if w.useWaterScroll(leader.Session, leader, item, 0, rule, req, "another-item") || len(base.entered) != 0 {
		t.Fatal("automatic entry accepted a replaced reward item")
	}
	if !w.useWaterScroll(leader.Session, leader, item, 0, rule, req, item.UID) {
		t.Fatal("automatic entry did not admit the exact reward item")
	}
	awaitCriticalWrite(t, base.entered)
	if len(w.itemInstances) != 0 || item.Index == 0 {
		t.Fatal("automatic admission was reported as durable entry")
	}
	release()
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	if w.itemInstances[rule.Instance.ID] == nil || item.Index != 0 {
		t.Fatal("automatic entry did not settle after durable acknowledgement")
	}
}

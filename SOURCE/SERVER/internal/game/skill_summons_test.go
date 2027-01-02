package game

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestGroupExitPublishesHatchlingsAfterPlayerWarps(t *testing.T) {
	for _, route := range []string{"instance expiry", "Big Cube", "Cube quiz", "OX"} {
		t.Run(route, func(t *testing.T) {
			w, first, second, st, clock := instanceTestWorld()
			members := []*Player{first, second}
			inst := privateTestInstance("mount-exit", first.ID)
			inst.MemberIDs = []uint16{first.ID, second.ID}
			inst.Config = bigCubeTestConfig()
			inst.HardDeadline = clock.Now()
			for i, p := range members {
				placeOXTest(w, p, 1366+uint16(i), 1500)
			}
			if route == "OX" {
				w.ox = &oxRuntime{phase: "question", deadline: clock.Now(),
					questions: []model.VolatileInstanceQuiz{{Answer: true}}, members: make(map[*Player]oxMember)}
				w.oxQuizMode = true
				for _, p := range members {
					w.ox.members[p] = oxMember{session: p.Session, char: p.Char, uid: p.Char.UID, slot: p.CharSlot}
				}
			} else {
				stage := &inst.Config.Stages[0]
				stage.X, stage.Y = 1366, 1500
				stage.SpawnX, stage.SpawnY = stage.X, stage.Y
				w.itemInstances[inst.RuntimeID] = inst
				w.rebuildPlayerInstanceIndex()
			}
			hatchlings := make(map[uint16]*Mob)
			for _, p := range members {
				p.Char.Equip[mountSlot] = model.Item{Index: 2330}
				p.Char.Equip[mountSlot].SetMountHP(81)
				w.syncCriaPet(p)
				hatchling := w.findCriaPet(p.ID)
				if hatchling == nil {
					t.Fatal("fixture did not spawn the hatchling")
				}
				hatchlings[hatchling.ID] = hatchling
			}
			for _, p := range members {
				drainPlayerPackets(p)
			}
			switch route {
			case "instance expiry":
				st.err = errors.New("database unavailable")
				w.tickItemInstances(clock.Now())
				settleWrites(w)
				for _, p := range members {
					if p.Y != 1500 || w.findCriaPet(p.ID).InstanceID != inst.RuntimeID || p.Session.QueuedPacketsForTest() != 0 {
						t.Fatal("rejected exit moved a member or published a follower")
					}
				}
				if len(w.criticalTeleportTiles) != 0 {
					t.Fatal("rejected exit retained destination reservations")
				}
				st.err = nil
				w.tickItemInstances(clock.Now())
				settleWrites(w)
				if len(w.criticalTeleportTiles) != 0 || (first.X == second.X && first.Y == second.Y) {
					t.Fatal("committed exit must use distinct destinations and release the reservations")
				}
			case "Big Cube", "Cube quiz":
				inst.QuizAt = clock.Now().Add(-instanceQuestionDuration)
				inst.QuizAt = clock.Now()
				if route == "Big Cube" {
					if !w.resolveBigCubeQuestion(inst, clock.Now()) {
						t.Fatal("failed to resolve Big Cube question")
					}
				} else if !w.resolveItemInstanceQuiz(inst, clock.Now()) {
					t.Fatal("failed to resolve Cube quiz")
				}
			case "OX":
				if !w.settleOXRound(true) {
					t.Fatal("failed to resolve OX question")
				}
			}
			for _, p := range members {
				hatchling := w.findCriaPet(p.ID)
				settleWrites(w)
				if p.Y == 1500 || hatchling == nil || hatchlings[hatchling.ID] != hatchling || hatchling.HP != 81 ||
					hatchling.InstanceID != "" || chebyshev(p.X, p.Y, hatchling.X, hatchling.Y) > summonFollowDistance {
					t.Fatalf("%s did not bring the same hatchling to the public destination", p.Char.Name)
				}
				warped, created := false, make(map[uint16]bool)
				for _, packet := range readPvPTestPackets(t, p) {
					header := wire.ParseHeader(packet)
					if header.Type == wire.OpAction && header.ID == p.ID {
						warped = true
					}
					if header.Type != wire.OpCreateMob {
						continue
					}
					id := binary.LittleEndian.Uint16(packet[16:18])
					if follower := hatchlings[id]; follower != nil {
						if !warped || created[id] || binary.LittleEndian.Uint16(packet[12:14]) != follower.X ||
							binary.LittleEndian.Uint16(packet[14:16]) != follower.Y {
							t.Fatalf("%s received an early, duplicate, or stale hatchling snapshot for %d", p.Char.Name, id)
						}
						created[id] = true
					}
				}
				if len(created) != len(hatchlings) {
					t.Fatalf("%s received %d of %d hatchlings", p.Char.Name, len(created), len(hatchlings))
				}
			}
		})
	}
}

func TestBMSummonAnyLearnedSkillCreatesAllTypesWithOneManaCharge(t *testing.T) {
	for _, mastery := range []int{0, 320} {
		for index := 56; index <= 63; index++ {
			t.Run(fmt.Sprintf("skill-%d/mastery-%d", index, mastery), func(t *testing.T) {
				w, owner, _ := handlerTestWorld(t)
				owner.Char.Class, owner.Char.LearnedSkill = 2, 0xff<<8
				owner.Char.Score.Int, owner.Char.Score.Con = 1000, 500
				owner.Char.Score.MaxMP, owner.Char.Score.CurMP = 10_000, 10_000
				owner.Char.Score.Mastery[2] = uint32(mastery)
				applyScore(owner.Char)
				skill := model.SkillDef{Index: index, InstanceType: 11, InstanceValue: index - 55,
					ManaSpent: 30, MaxTarget: 1, Delay: 5}
				w.skills = map[int]model.SkillDef{index: skill}
				beforeMP := playerCurMP(owner.Char)
				w.onSkillAttack(owner, skillCastRequest{Skill: index, Motion: 5})
				if len(w.summons) != 8 {
					t.Fatalf("summons=%d, want 8", len(w.summons))
				}
				wantMP := beforeMP - uint32(skillManaCost(skill, mastery, 0))
				if playerCurMP(owner.Char) != wantMP || !owner.SkillReady[index].After(w.now()) {
					t.Fatalf("MP=%d, want %d; cooldown=%v", playerCurMP(owner.Char), wantMP, owner.SkillReady[index])
				}
				faces := make(map[uint16]bool)
				for _, summon := range w.summons {
					face := summon.Def.Equip.Rosto.Index
					if faces[face] || !owner.hasVisible(summon.ID) {
						t.Fatal("summon type is duplicated or invisible to its owner")
					}
					faces[face] = true
					if face == 206 {
						if want := uint32(70 + 1500*40/60 + mastery*150/60); summon.Def.Score.Attack != want {
							t.Fatalf("Condor attack=%d, want %d", summon.Def.Score.Attack, want)
						}
					}
				}
				w.onSkillAttack(owner, skillCastRequest{Skill: index, Motion: 5})
				if len(w.summons) != 8 || playerCurMP(owner.Char) != wantMP {
					t.Fatal("cooldown replay changed summons or spent MP")
				}
			})
		}
	}
}

func TestBMSummonRecastReplacesOnlyMissingLearnedTypes(t *testing.T) {
	owner, _ := networkedTestPlayer(1, "Owner", 2100, 2100)
	observer, _ := networkedTestPlayer(2, "Observer", 2101, 2100)
	w := worldWithNetworkedPlayers(owner, observer)
	if !w.showPlayerTo(observer, owner) {
		t.Fatal("fixture did not publish the owner before its summons")
	}
	owner.Char.Class, owner.Char.LearnedSkill = 2, 1<<8|1<<12|1<<15
	skill := model.SkillDef{Index: 60, InstanceValue: 5}
	if !w.castSummon(owner, skill, 100) || len(w.summons) != 3 {
		t.Fatal("cast did not create the three learned types")
	}
	first := make(map[uint16]*Mob)
	for _, summon := range w.summons {
		face := summon.Def.Equip.Rosto.Index
		if face != 206 && face != 244 && face != 396 {
			t.Fatalf("unlearned type created: face=%d", face)
		}
		first[face] = summon
		if !owner.hasVisible(summon.ID) || !observer.hasVisible(summon.ID) {
			t.Fatal("learned summon was not published to its owner and observer")
		}
	}
	first[206].HP--
	hp := first[206].HP
	first[206].Affects[0] = model.Affect{Type: 20, ExpiresAt: w.now().Add(time.Minute)}
	w.destroyPlayerSummon(first[244], owner.ID)
	if owner.hasVisible(first[244].ID) || observer.hasVisible(first[244].ID) {
		t.Fatal("dead summon remained visible")
	}
	if !w.castSummon(owner, model.SkillDef{Index: 56, InstanceValue: 1}, 100) || len(w.summons) != 3 {
		t.Fatal("another learned skill did not replace the missing type")
	}
	for _, summon := range w.summons {
		face := summon.Def.Equip.Rosto.Index
		if face == 244 {
			if summon.ID == first[244].ID {
				t.Fatal("dead summon was reused")
			}
		} else if summon != first[face] {
			t.Fatal("recast replaced a living summon")
		}
		if !observer.hasVisible(summon.ID) {
			t.Fatal("observer did not receive the replacement")
		}
	}
	if first[206].HP != hp || first[206].Affects[0].Type != 20 {
		t.Fatal("recast healed a living summon or cleared its affect")
	}
}

func TestBMSummonRecastRefreshesAttributes(t *testing.T) {
	owner, _ := networkedTestPlayer(1, "Owner", 2100, 2100)
	observer, _ := networkedTestPlayer(2, "Observer", 2101, 2100)
	w := worldWithNetworkedPlayers(owner, observer)
	if !w.showPlayerTo(observer, owner) {
		t.Fatal("fixture did not publish the owner before its summons")
	}
	owner.Char.Class, owner.Char.LearnedSkill = 2, 0xff00
	skill := model.SkillDef{Index: 56, InstanceValue: 1}
	setAttributes := func(intelligence, constitution uint32) {
		score := effectiveScore(owner.Char)
		score.Int, score.Con = intelligence, constitution
	}
	setAttributes(100, 100)
	if !w.castSummon(owner, skill, 50) || len(w.summons) != len(summonTemplates) {
		t.Fatal("cast did not create the learned types")
	}
	before := make(map[uint16]model.Score)
	for id, m := range w.summons {
		m.HP /= 2
		before[id] = *m.Def.Score
	}
	if w.castSummon(owner, skill, 50) {
		t.Fatal("a recast without a change kept the MP charge")
	}
	for _, step := range []struct {
		name                       string
		intelligence, constitution uint32
		mastery                    int
	}{{"int", 1000, 100, 50}, {"con", 1000, 1000, 50}, {"mastery", 1000, 1000, 200}} {
		setAttributes(step.intelligence, step.constitution)
		if !w.castSummon(owner, skill, step.mastery) || len(w.summons) != len(before) {
			t.Fatalf("%s: recast did not refresh the same creatures", step.name)
		}
		for id, m := range w.summons {
			old, known := before[id]
			score := *m.Def.Score
			if !known || score.Attack <= old.Attack || score.Defense <= old.Defense || score.MaxHP <= old.MaxHP {
				t.Fatalf("%s: summon %d kept its old attributes: %+v", step.name, id, score)
			}
			if share := uint64(m.HP) * 1000 / uint64(score.MaxHP); share < 480 || share > 500 {
				t.Fatalf("%s: the share of HP changed to %d/1000", step.name, share)
			}
			before[id] = score
		}
	}
	setAttributes(100, 100)
	if !w.castSummon(owner, skill, 0) {
		t.Fatal("recast did not lower the attributes")
	}
	for _, m := range w.summons {
		if m.HP == 0 || m.HP > m.Def.Score.MaxHP || m.Def.Score.Attack >= before[m.ID].Attack {
			t.Fatalf("lower attributes left an invalid summon: hp=%d score=%+v", m.HP, *m.Def.Score)
		}
	}
	// The refreshed attributes are equal to those of a new creature.
	refreshed := make(map[uint16]model.Score)
	for _, m := range w.summons {
		refreshed[m.Def.Equip.Rosto.Index] = *m.Def.Score
	}
	w.dismissBMSummons(owner)
	w.castSummon(owner, skill, 0)
	for _, m := range w.summons {
		if refreshed[m.Def.Equip.Rosto.Index] != *m.Def.Score {
			t.Fatal("a refreshed summon differs from a new summon")
		}
	}
}

func TestBMSummonRejectsInvalidOrUnlearnedSkills(t *testing.T) {
	for _, scenario := range []string{"class", "unlearned", "index-low", "index-high", "type", "nil-owner", "nil-character"} {
		t.Run(scenario, func(t *testing.T) {
			w, owner, _ := handlerTestWorld(t)
			owner.Char.Class, owner.Char.LearnedSkill = 2, 1<<8
			skill := model.SkillDef{Index: 56, InstanceValue: 1}
			switch scenario {
			case "class":
				owner.Char.Class = 1
			case "unlearned":
				owner.Char.LearnedSkill = 1 << 12
			case "index-low":
				skill.Index = 55
			case "index-high":
				skill.Index = 64
			case "type":
				skill.InstanceValue = 2
			case "nil-owner":
				owner = nil
			case "nil-character":
				owner.Char = nil
			}
			nextID := w.nextMobID
			if w.castSummon(owner, skill, 320) || len(w.summons) != 0 || w.nextMobID != nextID {
				t.Fatal("invalid cast created a summon or consumed an entity ID")
			}
		})
	}
}

func TestBMSummonRecastRemovesOwnedDuplicatesOnly(t *testing.T) {
	w, owner, _ := handlerTestWorld(t)
	owner.Char.Class, owner.Char.LearnedSkill = 2, 1<<8
	skill := model.SkillDef{Index: 56, InstanceValue: 1}
	if !w.castSummon(owner, skill, 100) {
		t.Fatal("initial summon failed")
	}
	var original *Mob
	for _, m := range w.summons {
		original = m
	}
	var duplicate *Mob
	var preserved []*Mob
	for _, kind := range []byte{summonKindBM, summonKindContract, summonKindMount, summonKindThornWall, summonKindBM} {
		m := *original
		m.ID, m.SummonKind = w.allocMobID(), kind
		if len(preserved) == 3 {
			m.SummonerID++
		}
		w.appendMobInstance(&m)
		w.publishMobSpawn(&m)
		if duplicate == nil {
			duplicate = &m
		} else {
			preserved = append(preserved, &m)
		}
	}
	if w.castSummon(owner, skill, 100) || !duplicate.Dead || w.mobsByID[duplicate.ID] != nil ||
		w.summons[duplicate.ID] != nil || owner.hasVisible(duplicate.ID) {
		t.Fatal("recast did not remove the duplicate from authoritative and visible state")
	}
	if w.summons[original.ID] != original {
		t.Fatal("recast replaced the original creature")
	}
	for _, m := range preserved {
		if m.Dead || w.summons[m.ID] != m {
			t.Fatal("recast removed another owner or another summon kind")
		}
	}
}

// A teleported owner finds its summons beside it instead of walking back.
func TestTeleportBringsSummonsBesideOwner(t *testing.T) {
	w, owner, _ := handlerTestWorld(t)
	summon := &Mob{ID: 1450, X: owner.X + 1, Y: owner.Y, HP: 100, SummonerID: owner.ID,
		Def: testNPCDef(model.Score{MaxHP: 100})}
	w.mobs = append(w.mobs, summon)
	w.registerMobSpatial(summon)
	w.summons[summon.ID] = summon
	destX, destY := owner.X+60, owner.Y
	if !teleportNow(w, owner, destX, destY) {
		t.Skip("fixture terrain rejects the destination")
	}
	if chebyshev(summon.X, summon.Y, owner.X, owner.Y) > summonFollowDistance {
		t.Fatalf("summon left behind at (%d,%d), owner at (%d,%d)", summon.X, summon.Y, owner.X, owner.Y)
	}
}

func TestTeleportPublishesMountedRiderAtDestination(t *testing.T) {
	const originX, originY, destX = 2000, 2000, 2100
	rider, _ := networkedTestPlayer(1, "Rider", originX, originY)
	viewer, _ := networkedTestPlayer(2, "Viewer", destX+1, originY)
	w, _ := guildFlowWorld(rider, viewer)
	mount := model.Item{Index: model.MountAdultBase}
	mount.SetMountHP(81)
	rider.Char.Equip[mountSlot] = mount
	if viewer.hasVisible(rider.ID) || !teleportNow(w, rider, destX, originY) {
		t.Fatal("fixture must teleport a mounted rider into the viewer's range")
	}
	if rider.Char.Equip[mountSlot] != mount || len(w.summons) != 0 {
		t.Fatal("teleport changed the equipped mount or spawned a separate actor")
	}
	for _, packet := range readPvPTestPackets(t, viewer) {
		if wire.ParseHeader(packet).Type != wire.OpCreateMob || binary.LittleEndian.Uint16(packet[16:18]) != rider.ID {
			continue
		}
		const mountOffset = 34 + 2*mountSlot
		if binary.LittleEndian.Uint16(packet[12:14]) != destX || binary.LittleEndian.Uint16(packet[14:16]) != originY ||
			binary.LittleEndian.Uint16(packet[mountOffset:mountOffset+2]) != model.VisualItemCode(mount, true) {
			t.Fatal("the destination snapshot did not carry the mount on the rider")
		}
		return
	}
	t.Fatal("the viewer did not receive the mounted rider at the destination")
}

func TestGravediggerTeleportPublishesFollowersAtDestination(t *testing.T) {
	for _, equipment := range []struct {
		name      string
		index     uint16
		followers int
	}{
		{"hatchling", model.MountBabyBase, 2},
		{"ridden_mount", model.MountAdultBase, 1},
	} {
		t.Run(equipment.name, func(t *testing.T) {
			for _, settlement := range []string{"synchronous", "committed", "rejected"} {
				t.Run(settlement, func(t *testing.T) {
					testGravediggerTeleportFollowers(t, settlement, equipment.index, equipment.followers)
				})
			}
		})
	}
}

func testGravediggerTeleportFollowers(t *testing.T, settlement string, mountIndex uint16, followerCount int) {
	t.Helper()
	const originX, originY, destX, destY = 2375, 2104, 2398, 2105
	owner, _ := networkedTestPlayer(1, "BM", originX, originY)
	oldViewer, _ := networkedTestPlayer(2, "OldView", originX-20, originY)
	newViewer, _ := networkedTestPlayer(3, "NewView", destX+20, destY)
	w := worldWithNetworkedPlayers(owner, oldViewer, newViewer)
	w.store = &craftStore{}
	w.questZones = newZoneTestWorld().questZones
	owner.Char.Class, owner.Char.Score.Level = 2, 53
	owner.Char.LearnedSkill = 1 << 8
	owner.Char.Inv[0] = model.Item{Index: 4038}
	mount := model.Item{Index: mountIndex}
	mount.SetMountHP(81)
	owner.Char.Equip[mountSlot] = mount
	if !w.showPlayerTo(oldViewer, owner) {
		t.Fatal("fixture did not publish the owner to the origin observer")
	}
	if !w.castSummon(owner, model.SkillDef{Index: 56, InstanceValue: 1}, 100) {
		t.Fatal("could not summon the condor")
	}
	w.syncCriaPet(owner)
	settleWrites(w)
	if len(w.summons) != followerCount {
		t.Fatalf("got %d follower actors, want %d", len(w.summons), followerCount)
	}
	type followerState struct {
		actor *Mob
		x, y  uint16
		hp    uint32
	}
	followers := make(map[uint16]followerState, len(w.summons))
	for _, follower := range w.summons {
		if !owner.hasVisible(follower.ID) || !oldViewer.hasVisible(follower.ID) || newViewer.hasVisible(follower.ID) {
			t.Fatal("fixture did not establish the overlapping view")
		}
		followers[follower.ID] = followerState{follower, follower.X, follower.Y, follower.HP}
	}
	for _, viewer := range []*Player{owner, oldViewer, newViewer} {
		drainPlayerPackets(viewer)
	}

	quest := simpleQuest(1, "Gravedigger")
	quest.Repeatable = true
	quest.Consumes = []model.QuestItem{{Index: 4038, Amount: 1}}
	quest.Rewards.Teleport = &model.QuestTeleport{X: destX, Y: destY}
	if settlement == "synchronous" {
		w.executeQuest(owner.Session, owner, &Mob{}, &quest)
		settleWrites(w)
	} else {
		if !w.claimAccountSession(owner.Session, owner.Account.Name) {
			t.Fatal("could not admit the quest owner")
		}
		gate, release := criticalGate(t)
		backend := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate}
		if settlement == "rejected" {
			backend.failure = criticalCertifiedRejection(t)
		}
		store := &criticalPlayerBatchTestStore{&criticalStateTestStore{&criticalBatchTestStore{backend}}}
		queue := newCriticalTestQueue(t, store, 1, 2)
		t.Cleanup(release)
		w.criticalWrites = newCriticalPersistenceOwner(queue)
		assertOrigin := func() {
			t.Helper()
			if owner.X != originX || owner.Y != originY || owner.QuestZoneEntry != "" || owner.Char.Inv[0].Index != 4038 ||
				owner.Char.Equip[mountSlot] != mount || !oldViewer.hasVisible(owner.ID) || newViewer.hasVisible(owner.ID) {
				t.Fatal("quest changed the owner before commit")
			}
			for id, before := range followers {
				follower := w.summons[id]
				if follower != before.actor || follower.X != before.x || follower.Y != before.y || follower.HP != before.hp ||
					!owner.hasVisible(id) || !oldViewer.hasVisible(id) || newViewer.hasVisible(id) {
					t.Fatalf("quest changed follower %d before commit", id)
				}
			}
		}
		w.executeQuest(owner.Session, owner, &Mob{}, &quest)
		settleWrites(w)
		proposal := awaitCriticalWrite(t, backend.entered)
		prepared := proposal.accounts[0].Chars[owner.CharSlot]
		if prepared.Inv[0].Index != 0 || prepared.Equip[mountSlot] != mount || proposal.character == nil || proposal.character.uid != owner.Char.UID {
			t.Fatal("quest did not persist the consumed ticket and unchanged equipment with the player state")
		}
		assertOrigin()
		if owner.Session.QueuedPacketsForTest() != 0 || oldViewer.Session.QueuedPacketsForTest() != 0 || newViewer.Session.QueuedPacketsForTest() != 0 {
			t.Fatal("quest published state before the persistence acknowledgement")
		}
		release()
		result := awaitCriticalResult(t, queue)
		assertOrigin()
		w.applyCriticalCompletion(result)
		settleWrites(w)
		if w.shuttingDown || w.criticalPlayerReserved(owner) {
			t.Fatal("quest did not settle the persistence reservation")
		}
		if settlement == "rejected" {
			assertOrigin()
			corrections := 0
			want := wire.ActionRouteCorrection(owner.ID, originX, originY)
			for _, viewer := range []*Player{owner, oldViewer, newViewer} {
				for _, packet := range readPvPTestPackets(t, viewer) {
					header := wire.ParseHeader(packet)
					switch header.Type {
					case wire.OpAction:
						if viewer != owner || header.ID != owner.ID || !bytes.Equal(packet[12:], want[12:]) {
							t.Fatalf("rejected quest sent action %#x instead of an origin correction to %s",
								binary.LittleEndian.Uint32(packet[20:24]), viewer.Char.Name)
						}
						corrections++
					case wire.OpCreateMob, wire.OpRemoveMob:
						t.Fatalf("rejected quest sent a scene update to %s", viewer.Char.Name)
					}
				}
			}
			if corrections != 1 {
				t.Fatalf("rejected quest sent %d origin corrections, want 1", corrections)
			}
			return
		}
	}
	if owner.X != destX || owner.Y != destY || owner.QuestZoneEntry != "Gravedigger" || owner.Char.Inv[0].Index != 0 {
		t.Fatal("quest entry failed")
	}
	if owner.Char.Equip[mountSlot] != mount || len(w.summons) != followerCount || oldViewer.hasVisible(owner.ID) || !newViewer.hasVisible(owner.ID) {
		t.Fatal("quest entry changed the mount or left the rider in the wrong view")
	}
	for id, before := range followers {
		follower := w.summons[id]
		if follower != before.actor || follower.Dead || follower.HP != before.hp ||
			chebyshev(owner.X, owner.Y, follower.X, follower.Y) > summonFollowDistance ||
			oldViewer.hasVisible(follower.ID) || !owner.hasVisible(follower.ID) || !newViewer.hasVisible(follower.ID) {
			t.Fatalf("wrong follower state after entry: id=%d", id)
		}
	}
	for _, viewer := range []*Player{owner, oldViewer, newViewer} {
		removed, created := make(map[uint16]bool), make(map[uint16]bool)
		warped, sawRider := false, false
		for _, packet := range readPvPTestPackets(t, viewer) {
			header := wire.ParseHeader(packet)
			switch header.Type {
			case wire.OpRemoveMob:
				if w.summons[header.ID] != nil {
					if viewer == newViewer || removed[header.ID] || created[header.ID] {
						t.Fatalf("unexpected follower removal for %s", viewer.Char.Name)
					}
					removed[header.ID] = true
				}
			case wire.OpCreateMob:
				id := binary.LittleEndian.Uint16(packet[16:18])
				if id == owner.ID {
					const mountOffset = 34 + 2*mountSlot
					if viewer != newViewer || sawRider || warped ||
						binary.LittleEndian.Uint16(packet[12:14]) != destX || binary.LittleEndian.Uint16(packet[14:16]) != destY ||
						binary.LittleEndian.Uint16(packet[mountOffset:mountOffset+2]) != model.VisualItemCode(mount, true) {
						t.Fatalf("unexpected rider snapshot for %s", viewer.Char.Name)
					}
					sawRider = true
				}
				if follower := w.summons[id]; follower != nil {
					if viewer == oldViewer || !warped || created[id] || (viewer == owner && !removed[id]) ||
						follower.X != binary.LittleEndian.Uint16(packet[12:14]) || follower.Y != binary.LittleEndian.Uint16(packet[14:16]) {
						t.Fatalf("unexpected follower creation for %s", viewer.Char.Name)
					}
					created[id] = true
				}
			case wire.OpAction:
				if header.ID == owner.ID && len(packet) == 52 && binary.LittleEndian.Uint16(packet[12:14]) == destX &&
					binary.LittleEndian.Uint16(packet[14:16]) == destY && binary.LittleEndian.Uint32(packet[16:20]) == 2 {
					warped = true
				}
				if w.summons[header.ID] != nil {
					t.Fatalf("viewer %s received a walking route for teleported follower %d", viewer.Char.Name, header.ID)
				}
			}
		}
		if sawRider != (viewer == newViewer) {
			t.Fatalf("wrong rider projection for %s: created=%t", viewer.Char.Name, sawRider)
		}
		for id := range w.summons {
			if removed[id] != (viewer != newViewer) || created[id] != (viewer != oldViewer) {
				t.Fatalf("wrong follower projection for %s: id=%d removed=%t created=%t", viewer.Char.Name, id, removed[id], created[id])
			}
		}
	}
}

func TestInstanceTeleportBringsHatchlingIntoMemberView(t *testing.T) {
	owner, _ := networkedTestPlayer(1, "Owner", 2177, 2200)
	member, _ := networkedTestPlayer(2, "Member", 2178, 2200)
	outsider, _ := networkedTestPlayer(3, "Outsider", 2202, 2200)
	w := worldWithNetworkedPlayers(owner, member, outsider)
	if !w.showPlayerTo(outsider, owner) {
		t.Fatal("fixture did not publish the owner in the public world")
	}
	owner.Char.Equip[mountSlot] = model.Item{Index: 2330}
	owner.Char.Equip[mountSlot].SetMountHP(100)
	w.syncCriaPet(owner)
	hatchling := w.findCriaPet(owner.ID)
	if hatchling == nil || !outsider.hasVisible(hatchling.ID) {
		t.Fatal("fixture did not publish the hatchling in the public world")
	}
	inst := privateTestInstance("mount-transfer", owner.ID)
	inst.MemberIDs = append(inst.MemberIDs, member.ID)
	w.itemInstances = map[string]*ItemInstance{inst.RuntimeID: inst}
	w.rebuildPlayerInstanceIndex()
	owner.X, owner.Char.X = 2200, 2200
	member.X, member.Char.X = 2201, 2201
	drainPlayerPackets(owner)
	drainPlayerPackets(member)
	w.publishInstanceMemberRelocation([]*Player{owner, member})
	if hatchling.InstanceID != inst.RuntimeID || chebyshev(hatchling.X, hatchling.Y, owner.X, owner.Y) > summonFollowDistance ||
		!owner.hasVisible(hatchling.ID) || !member.hasVisible(hatchling.ID) || outsider.hasVisible(hatchling.ID) {
		t.Fatalf("hatchling did not transfer to the instance immediately: runtime=%q position=(%d,%d)",
			hatchling.InstanceID, hatchling.X, hatchling.Y)
	}
	for _, viewer := range []*Player{owner, member} {
		warped, created := false, false
		for _, packet := range readPvPTestPackets(t, viewer) {
			header := wire.ParseHeader(packet)
			if header.Type == wire.OpAction && header.ID == viewer.ID {
				warped = true
			}
			if header.Type == wire.OpCreateMob && binary.LittleEndian.Uint16(packet[16:18]) == hatchling.ID {
				if !warped || created {
					t.Fatalf("%s must receive one hatchling snapshot after their own warp", viewer.Char.Name)
				}
				created = true
			}
		}
		if !created {
			t.Fatalf("%s did not receive a hatchling snapshot", viewer.Char.Name)
		}
	}
}

func TestTeleportPublishesDistantHatchlingOnlyAtDestination(t *testing.T) {
	owner, _ := networkedTestPlayer(1, "Owner", 2000, 2000)
	w, _ := guildFlowWorld(owner)
	owner.Char.Equip[mountSlot] = model.Item{Index: 2330}
	owner.Char.Equip[mountSlot].SetMountHP(81)
	w.syncCriaPet(owner)
	hatchling := w.findCriaPet(owner.ID)
	if hatchling == nil {
		t.Fatal("fixture did not spawn the hatchling")
	}
	oldX, oldY := hatchling.X, hatchling.Y
	hatchling.X, hatchling.Y = 2001+viewHalfX, 2000
	w.publishMobMove(hatchling, oldX, oldY, 4)
	if owner.hasVisible(hatchling.ID) {
		t.Fatal("fixture left the distant hatchling in the owner's view")
	}
	drainPlayerPackets(owner)

	if !teleportNow(w, owner, 2050, 2000) {
		t.Fatal("teleport failed")
	}
	warpSent, hatchlingCreated := false, false
	for _, packet := range readPvPTestPackets(t, owner) {
		header := wire.ParseHeader(packet)
		if header.Type == wire.OpAction && header.ID == owner.ID {
			warpSent = true
		}
		if header.Type == wire.OpCreateMob && binary.LittleEndian.Uint16(packet[16:18]) == hatchling.ID {
			if !warpSent || hatchlingCreated || binary.LittleEndian.Uint16(packet[12:14]) != hatchling.X ||
				binary.LittleEndian.Uint16(packet[14:16]) != hatchling.Y {
				t.Fatal("hatchling must be created once, at the destination after the owner warp")
			}
			hatchlingCreated = true
		}
	}
	if !hatchlingCreated || hatchling.HP != 81 ||
		chebyshev(owner.X, owner.Y, hatchling.X, hatchling.Y) > summonFollowDistance {
		t.Fatal("hatchling did not arrive beside the owner with its original state")
	}
}

func TestRecallMovesHatchlingWithOwnerOutOfPrivateRoom(t *testing.T) {
	owner, _ := networkedTestPlayer(1, "Owner", 2200, 2200)
	roomViewer, _ := networkedTestPlayer(2, "RoomViewer", 2201, 2200)
	cityViewer, _ := networkedTestPlayer(3, "CityViewer", 2093, 2100)
	w, _ := guildFlowWorld(owner, roomViewer, cityViewer)
	inst := privateTestInstance("mount-recall", owner.ID)
	inst.MemberIDs = append(inst.MemberIDs, roomViewer.ID)
	w.itemInstances = map[string]*ItemInstance{inst.RuntimeID: inst}
	w.rebuildPlayerInstanceIndex()
	if !w.showPlayerTo(roomViewer, owner) {
		t.Fatal("fixture did not publish the owner inside the room")
	}
	owner.Char.Equip[mountSlot] = model.Item{Index: 2330}
	owner.Char.Equip[mountSlot].SetMountHP(81)
	w.syncCriaPet(owner)
	hatchling := w.findCriaPet(owner.ID)
	if hatchling == nil || hatchling.InstanceID != inst.RuntimeID ||
		!roomViewer.hasVisible(hatchling.ID) || cityViewer.hasVisible(hatchling.ID) {
		t.Fatal("fixture did not publish the hatchling inside the room")
	}
	drainPlayerPackets(owner)
	if !settled(w, w.recallPlayer(owner, "test recall")) || !recallArea(0).contains(owner.X, owner.Y) {
		t.Fatal("owner did not return to the bound city")
	}
	if w.findCriaPet(owner.ID) != hatchling || hatchling.HP != 81 || hatchling.InstanceID != "" ||
		chebyshev(hatchling.X, hatchling.Y, owner.X, owner.Y) > summonFollowDistance ||
		roomViewer.hasVisible(hatchling.ID) || !owner.hasVisible(hatchling.ID) || !cityViewer.hasVisible(hatchling.ID) {
		t.Fatalf("recall did not move the hatchling into the city view: runtime=%q position=(%d,%d)",
			hatchling.InstanceID, hatchling.X, hatchling.Y)
	}
	warped, created := false, false
	for _, packet := range readPvPTestPackets(t, owner) {
		header := wire.ParseHeader(packet)
		if header.Type == wire.OpAction && header.ID == owner.ID {
			warped = binary.LittleEndian.Uint16(packet[24:26]) == owner.X &&
				binary.LittleEndian.Uint16(packet[26:28]) == owner.Y
		}
		if header.Type == wire.OpCreateMob && binary.LittleEndian.Uint16(packet[16:18]) == hatchling.ID {
			if !warped || created || binary.LittleEndian.Uint16(packet[12:14]) != hatchling.X ||
				binary.LittleEndian.Uint16(packet[14:16]) != hatchling.Y {
				t.Fatal("hatchling must be created once at the destination after the owner warp")
			}
			created = true
		}
	}
	if !created {
		t.Fatal("owner did not receive the hatchling at the destination")
	}
}

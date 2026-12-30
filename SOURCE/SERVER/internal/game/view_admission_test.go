package game

import (
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestSceneAdmissionWithTwoSlots(t *testing.T) {
	for _, state := range []string{"moving", "ended", "unpublished"} {
		t.Run(state, func(t *testing.T) {
			p, s := networkedTestPlayer(1, "Receiver", 2100, 2100)
			subject, _ := networkedTestPlayer(2, "Moving", 2101, 2100)
			w := worldWithNetworkedPlayers(p, subject)
			subject.MovePublished = state != "unpublished"
			subject.MoveAuthorityRoute = []byte{1, 1}
			subject.MoveAuthorityStep = 1
			if state == "ended" {
				subject.MoveAuthorityStep = 2
			}
			subject.MovePublishedTargetX, subject.MovePublishedTargetY = 2102, 2100
			for s.QueueFree() > p.creationReserve()+2 {
				s.Send(wire.MessagePanel("held"))
			}
			held := s.QueuedPacketsForTest()
			if state == "moving" {
				allocations := testing.AllocsPerRun(32, func() { w.showPlayerTo(p, subject); settleWrites(w) })
				if allocations != 0 || s.QueuedPacketsForTest() != held || !p.sceneIncomplete || p.hasVisible(subject.ID) {
					t.Fatalf("preflight allocations %.2f", allocations)
				}
				readPvPTestPackets(t, p)
				held = 0
			}
			w.showPlayerTo(p, subject)
			frames := readPvPTestPackets(t, p)[held:]
			want := []uint16{wire.OpCreateMob, wire.OpSetHpMp}
			if state == "moving" {
				want = append(want, wire.OpAction)
			}
			if !p.hasVisible(subject.ID) || len(frames) != len(want) {
				t.Fatalf("frames %d", len(frames))
			}
			for n, op := range want {
				if wire.ParseHeader(frames[n]).Type != op {
					t.Fatalf("frame %d", n)
				}
			}
		})
	}
}

func TestKingdomPublishOnlyChangedActiveCapes(t *testing.T) {
	for _, outcome := range []string{"changed", "inactive", "rejected"} {
		t.Run(outcome, func(t *testing.T) {
			w, leader, _, _, backend, q, release := criticalTreasuryFixture(t, 100)
			follower := criticalGuildJoinRegister(t, w, 2, "Follower", leader)
			configureGuildKingdom(w, leader, follower)
			observer := criticalGuildJoinRegister(t, w, 3, "Watcher", leader)
			observer.show(follower.ID)
			inactive := cloneCharacterState(follower.Char)
			inactive.Name = "Other"
			inactive.UID = "other-character"
			inactive.Equip[model.CapeSlot].UID = "other-cape"
			inactive.Inv[0] = model.Item{}
			follower.Account.Chars = append(follower.Account.Chars, inactive)
			follower.Char = &follower.Account.Chars[0]
			guild := &w.guilds.Guilds[0]
			guild.Members = append(guild.Members, member(inactive.Name, follower.Account.Name, model.GuildRankMember))
			if outcome == "inactive" {
				follower.Char.Equip[model.CapeSlot].Index = 3193
			}
			if outcome == "rejected" {
				backend.failure = criticalCertifiedRejection(t)
			}
			w.leaveKingdom(leader.Session, leader, w.now())
			awaitCriticalWrite(t, backend.entered)
			if follower.Session.QueuedPacketsForTest() != 0 || observer.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("early publication")
			}
			release()
			w.applyCriticalCompletion(awaitCriticalResult(t, q))
			owner := readPvPTestPackets(t, follower)
			others := readPvPTestPackets(t, observer)
			if outcome == "changed" {
				if len(owner) == 0 || len(others) != 2 {
					t.Fatalf("changed owner %d observer %d", len(owner), len(others))
				}
			} else if len(owner) != 0 || len(others) != 0 {
				t.Fatalf("redundant owner %d observer %d", len(owner), len(others))
			}
			if outcome == "rejected" {
				if follower.Account.Chars[1].Equip[model.CapeSlot].Index != 3192 || sapphireCount(leader.Char) != 40 {
					t.Fatal("rejected state")
				}
			} else if follower.Account.Chars[1].Equip[model.CapeSlot].Index != 3193 || sapphireCount(leader.Char) != 24 || leader.Session.QueuedPacketsForTest() == 0 {
				t.Fatal("inactive cape or leader settlement")
			}
		})
	}
}

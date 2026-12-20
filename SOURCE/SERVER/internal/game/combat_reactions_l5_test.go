package game

import (
	"encoding/binary"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func TestL5ReactionPoison(t *testing.T) {
	w, m, _, _ := newBossTestWorld(t, testBossProfile(t), 1000)
	p := addZonePlayer(w, 1, 2099, 2100, 1000)
	p.Char.UID = "poison-owner"
	w.indexPlayerCharacter(p)
	p.show(m.ID)
	w.rng = fixedRNG{value: 0}
	m.HP = 610
	hit, _ := bossIndirectHit(t, w, p, m, "poison")
	drainPackets(p)
	hit()
	first, ok := p.Session.DequeuePacketForTest()
	if !ok || !wire.Decrypt(first) || wire.ParseHeader(first).Type != wire.OpAttackOne {
		t.Fatalf("first frame %x", first)
	}
	if p.Session.QueuedPacketsForTest() == 0 || w.reactionOutput != nil {
		t.Fatal("missing follow-up or leaked capture")
	}
}

func TestL5ReactionRecipients(t *testing.T) {
	w, m, _, _ := newBossTestWorld(t, testBossProfile(t), 1000)
	p := addZonePlayer(w, 1, 2099, 2100, 1000)
	q := addZonePlayer(w, 2, 2101, 2100, 1000)
	p.show(m.ID)
	q.show(m.ID)
	q.show(p.ID)
	p.Char.Exp = 23
	q.Char.Exp = 47
	drainPackets(p)
	drainPackets(q)
	var out combatReactions
	w.reactionOutput = &out
	setPlayerCurHP(p.Char, 0)
	w.syncPlayerVitals(p)
	w.publishPlayerDeath(p, m.ID)
	w.reactionOutput = nil
	for _, v := range []*Player{p, q} {
		if v.Session.QueuedPacketsForTest() != 0 {
			t.Fatal("premature death")
		}
		v.Session.Send(wire.MessagePanel("hit"))
		v.Char.Exp = 90
	}
	out.publish()
	for i, v := range []*Player{p, q} {
		for _, op := range []uint16{wire.OpMessagePanel, wire.OpSetHpMp, wire.OpCNFMobKill} {
			b, ok := v.Session.DequeuePacketForTest()
			if !ok || !wire.Decrypt(b) || wire.ParseHeader(b).Type != op {
				t.Fatalf("recipient %d expected %x", i, op)
			}
			if op == wire.OpCNFMobKill && binary.LittleEndian.Uint32(b[20:]) != []uint32{23, 47}[i] {
				t.Fatal("recipient state changed")
			}
		}
	}
}

func TestMixedSkillPublishesBossReactionBeforeKillSettlement(t *testing.T) {
	for _, outcome := range []string{"commit", "reject"} {
		t.Run(outcome, func(t *testing.T) {
			w, caster, victim, _ := killRewardTestWorld(t, nil)
			victim.HP = 1
			nearby := addZonePlayer(w, 2, 2102, 2100, 1000)
			far := addZonePlayer(w, 3, 2200, 2100, 1000)
			bossMob := &Mob{ID: victim.ID + 1, X: 2100, Y: 2101, HP: 6001, GenerIndex: -1,
				Def: bossTestNPC("ReactionBoss", 10000)}
			w.appendMobInstance(bossMob)
			w.registerMobSpatial(bossMob)
			for _, viewer := range []*Player{caster, nearby, far} {
				viewer.show(victim.ID)
				viewer.show(bossMob.ID)
				viewer.show(caster.ID)
			}
			profile := testBossProfile(t)
			if err := w.RegisterBoss(bossMob.ID, profile); err != nil {
				t.Fatal(err)
			}
			caster.Char.Class, caster.Char.LearnedSkill = 1, 1
			w.skills = map[int]model.SkillDef{
				24: {Index: 24, InstanceType: 2, InstanceValue: 100, Range: 6, MaxTarget: 2, Aggressive: 1},
				26: {Index: 26, InstanceType: 2, InstanceValue: 100},
			}
			gate, release := criticalGate(t)
			backend := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate}
			if outcome == "reject" {
				backend.failure = criticalCertifiedRejection(t)
			}
			queue := newCriticalTestQueue(t, &criticalBatchTestStore{backend}, 1, 2)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(queue)
			w.criticalAccountContainment = true
			claimCriticalTestPlayers(t, w, caster)
			beforeHP, beforeGold := playerCurHP(caster.Char), caster.Char.Gold
			w.onSkillAttack(caster, skillCastRequest{Skill: 24, TargetID: bossMob.ID, SecondaryTargetID: victim.ID})
			write := awaitCriticalWrite(t, backend.entered)
			if len(write.accounts) != 1 || write.accounts[0].Chars[0].Gold <= beforeGold ||
				caster.Char.Gold != beforeGold || !victim.Dead || bossMob.HP == 0 || bossMob.HP >= 6001 ||
				playerCurHP(caster.Char) >= beforeHP || w.reactionOutput != nil {
				t.Fatal("mixed cast did not stage only the lethal reward after applying the live reaction")
			}
			for _, viewer := range []*Player{caster, nearby} {
				var attack, reaction, vitals, phase, bossHP int
				for index, packet := range readPvPTestPackets(t, viewer) {
					h := wire.ParseHeader(packet)
					switch h.Type {
					case wire.OpAttackTwo:
						if binary.LittleEndian.Uint16(packet[12:]) != caster.ID ||
							binary.LittleEndian.Uint16(packet[44:]) != bossMob.ID || binary.LittleEndian.Uint16(packet[48:]) != victim.ID {
							t.Fatalf("viewer %d received incorrect mixed-cast targets", viewer.ID)
						}
						attack = index + 1
					case wire.OpAttackOne:
						if binary.LittleEndian.Uint16(packet[12:]) == bossMob.ID {
							reaction = index + 1
						}
					case wire.OpSetHpMp:
						if h.ID == caster.ID && binary.LittleEndian.Uint32(packet[12:]) == playerCurHP(caster.Char) && vitals == 0 {
							vitals = index + 1
						}
						if h.ID == bossMob.ID && binary.LittleEndian.Uint32(packet[12:]) == bossMob.HP {
							bossHP = index + 1
						}
					case wire.OpMessagePanel:
						phase = index + 1
					case wire.OpCNFMobKill:
						t.Fatal("death published before kill settlement")
					}
				}
				if !(0 < attack && attack < reaction && reaction < vitals && vitals < phase && phase < bossHP) {
					t.Fatalf("viewer %d order cast=%d reaction=%d vitals=%d phase=%d boss HP=%d", viewer.ID, attack, reaction, vitals, phase, bossHP)
				}
			}
			release()
			result := awaitCriticalResult(t, queue)
			if (outcome == "reject" && !store.IsWriteRejected(result.err)) || (outcome == "commit" && result.err != nil) {
				t.Fatalf("settlement: %v", result.err)
			}
			w.applyCriticalCompletion(result)
			for _, viewer := range []*Player{caster, nearby} {
				var deaths, restored int
				for _, packet := range readPvPTestPackets(t, viewer) {
					h := wire.ParseHeader(packet)
					if h.Type == wire.OpCNFMobKill && binary.LittleEndian.Uint16(packet[16:]) == victim.ID {
						deaths++
					}
					if h.Type == wire.OpSetHpMp && h.ID == victim.ID && binary.LittleEndian.Uint32(packet[12:]) == 1 {
						restored++
					}
					if h.Type == wire.OpAttackOne || h.Type == wire.OpAttackTwo {
						t.Fatal("settlement replayed the combat action")
					}
				}
				if outcome == "commit" && (deaths != 1 || restored != 0 || caster.Char.Gold <= beforeGold) ||
					outcome == "reject" && (deaths != 0 || restored != 1 || caster.Char.Gold != beforeGold) {
					t.Fatalf("viewer %d received %d defeats and %d restorations", viewer.ID, deaths, restored)
				}
			}
			if far.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("mixed combat reached a player outside the scene")
			}
		})
	}
}

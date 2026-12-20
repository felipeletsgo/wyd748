package game

import (
	"bytes"
	"encoding/binary"
	"testing"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func checkL11Rows(t *testing.T, receiver *Player, party *Party, start int) [][]byte {
	t.Helper()
	packets := readPvPTestPackets(t, receiver)
	slot := start
	for _, pkt := range packets {
		if wire.ParseHeader(pkt).Type != wire.OpPartyAdd {
			continue
		}
		if slot >= len(party.Members) {
			t.Fatal("extra roster row", receiver.ID, slot)
		}
		p := party.Members[slot]
		want := wire.PartyMember(p.ID, p.Char.Name, p.Char.Class, byte(slot), playerLevel(p.Char), playerCurHP(p.Char), playerMaxHP(p.Char))
		if len(pkt) != len(want) || !bytes.Equal(pkt[4:8], want[4:8]) || !bytes.Equal(pkt[12:], want[12:]) {
			t.Fatalf("receiver %d slot %d got %x want %x", receiver.ID, slot, pkt, want)
		}
		slot++
	}
	if slot != len(party.Members) || receiver.Session.IsClosed() {
		t.Fatal("incomplete roster", receiver.ID, slot)
	}
	return packets
}

func TestL11JoinLeaderExitAndNestedDissolution(t *testing.T) {
	a, _ := networkedTestPlayer(1, "First", 2100, 2100)
	b, _ := networkedTestPlayer(2, "Next", 2101, 2100)
	c, _ := networkedTestPlayer(3, "Remote", 2900, 2900)
	party := &Party{Members: []*Player{a, b}}
	a.Party, b.Party = party, party
	w := worldWithNetworkedPlayers(a, b, c)
	finish := w.batchRoster()
	w.updatePartyMember(b)
	w.addPartyPlayer(party, c)
	w.removePartyPlayer(a)
	setPlayerCurHP(c.Char, 1)
	w.updatePartyMember(c)
	finish()
	for _, p := range []*Player{b, c} {
		packets := checkL11Rows(t, p, party, 0)
		if len(packets) != 3 || wire.ParseHeader(packets[0]).Type != wire.OpPartyRemove || binary.LittleEndian.Uint32(packets[0][12:]) != 0 {
			t.Fatal("lost leader reset")
		}
	}
	finish = w.batchRoster()
	w.updatePartyMember(b)
	inner := w.batchRoster()
	w.removePartyPlayer(c)
	inner()
	finish()
	for _, p := range []*Player{a, b, c} {
		packets := readPvPTestPackets(t, p)
		if p.Party != nil || len(packets) != 1 || wire.ParseHeader(packets[0]).Type != wire.OpPartyRemove {
			t.Fatal("stale party after clear", p.ID, len(packets))
		}
	}
}

func TestL11WideDamageAndRemoteBlessRevival(t *testing.T) {
	caster, _ := networkedTestPlayer(1, "Healer", 2100, 2100)
	victim, _ := networkedTestPlayer(2, "Fallen", 2102, 2100)
	alive, _ := networkedTestPlayer(3, "Living", 2103, 2100)
	far, _ := networkedTestPlayer(4, "Distant", 2900, 2900)
	party := &Party{Members: []*Player{caster, victim, alive, far}}
	w := worldWithNetworkedPlayers(party.Members...)
	w.rng = fixedRNG{value: 0}
	caster.Char.Class = 1
	caster.Char.LearnedSkill = 1 << 7
	caster.Char.Score.Mastery[1] = 90
	caster.Char.Score.MaxMP, caster.Char.Score.CurMP = 1000, 1000
	applyScore(caster.Char)
	w.skills = map[int]model.SkillDef{31: {Index: 31, Name: "Bless Revival", ManaSpent: 10, Range: 6, MaxTarget: 1}}
	for _, p := range party.Members {
		p.Party = party
		if p != far {
			for _, q := range party.Members[:3] {
				if p != q {
					p.show(q.ID)
				}
			}
		}
	}
	for i, target := range []*Player{alive, victim, alive, alive, alive} {
		target.Char.Score.MaxHP, target.Char.Score.CurHP = 120000, 120000
		applyScore(target.Char)
		if target == victim {
			setPlayerCurHP(target.Char, 1)
		}
		m := &Mob{ID: uint16(1100 + i), Def: &model.NPCDef{Name: "Patrol", Tipo: model.TipoMonstro, Score: &model.Score{Version: model.ScoreVersion, Attack: 200, MaxHP: 400, CurHP: 400}}, HP: 400, Awake: true, X: target.X, Y: target.Y + 1, TargetID: target.ID}
		w.registerMobSpatial(m)
		w.activeMobs[m.ID] = m
		for _, p := range party.Members[:3] {
			p.show(m.ID)
		}
	}
	before := playerCurHP(alive.Char)
	w.tickActiveMobActions(w.now())
	if playerCurHP(victim.Char) != 0 || victim.DeadAt.IsZero() || playerCurHP(alive.Char) == 0 || playerCurHP(alive.Char) >= before {
		t.Fatal("mixed damage", playerCurHP(victim.Char), playerCurHP(alive.Char), before)
	}
	for _, p := range party.Members {
		packets := checkL11Rows(t, p, party, 1)
		hits, deaths := 0, 0
		for _, pkt := range packets {
			switch wire.ParseHeader(pkt).Type {
			case wire.OpAttackOne:
				hits++
			case wire.OpCNFMobKill:
				deaths++
			case wire.OpPartyAdd:
				if p != far && (hits != 5 || deaths != 1) {
					t.Fatal("early row", p.ID, hits, deaths)
				}
			}
		}
		if p == far && len(packets) != 3 {
			t.Fatal("remote combat leak")
		}
	}
	w.onSkillAttack(caster, skillCastRequest{Skill: 31, TargetID: victim.ID, Motion: 5})
	if playerCurHP(victim.Char) == 0 || !victim.DeadAt.IsZero() {
		t.Fatal("revival failed")
	}
	for _, p := range party.Members {
		packets := checkL11Rows(t, p, party, 1)
		if p == far && len(packets) != 3 {
			t.Fatal("remote revival leak")
		}
		if p != caster && p != alive {
			continue
		}
		removed, created := 0, 0
		for _, pkt := range packets {
			h := wire.ParseHeader(pkt)
			if h.ID == victim.ID && h.Type == wire.OpRemoveMob {
				removed++
			}
			if h.Type == wire.OpCreateMob && binary.LittleEndian.Uint16(pkt[16:]) == victim.ID && removed == 1 {
				created++
			}
			if h.Type == wire.OpPartyAdd && (removed != 1 || created != 1) {
				t.Fatal("roster before recreation", p.ID, removed, created)
			}
		}
	}
}

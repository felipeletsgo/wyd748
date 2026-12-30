package game

import (
	"encoding/binary"
	"testing"
	"wydgo/internal/model"
)

func TestL5RoomJointLanding(t *testing.T) {
	w, a, b, _, clock := instanceTestWorld()
	inst, _ := cubeQuestionTestInstance(w, a, b, clock.Now())
	w.rebuildPlayerInstanceIndex()
	pet := criticalSummonFixture(w, a)
	stage := model.VolatileInstanceStage{X: 2250, Y: 2250, SpawnX: 2250, SpawnY: 2250, AreaRadius: 1, DurationSeconds: 50, Spawns: []model.VolatileInstanceSpawn{{NPC: "RoomMob", Count: 6}}}
	inst.Config.Stages[1] = stage
	if ok, _ := w.spawnItemInstanceStage(inst, 1, clock.Now(), true, true); !ok {
		t.Fatal("room transfer failed")
	}
	settleWrites(w)
	seen := map[[2]uint16]bool{}
	check := func(x, y uint16) {
		pos := [2]uint16{x, y}
		if seen[pos] || !instanceStageContains(stage, x, y) {
			t.Fatalf("invalid destination %v", pos)
		}
		seen[pos] = true
	}
	check(a.X, a.Y)
	check(b.X, b.Y)
	check(pet.X, pet.Y)
	for id := range inst.MobIDs {
		m := w.mobsByID[id]
		check(m.X, m.Y)
	}
	if len(seen) != 9 || len(w.criticalTeleportTiles) > 0 || len(w.criticalSummonIDs) > 0 {
		t.Fatal("incomplete wave or leaked reservation")
	}
}

func TestL5RoomFreyjaUnits(t *testing.T) {
	w, p, _, st, clock := runeTrackTestWorld(t)
	inst := enterRuneTrack(t, w, p, clock, 6)
	npc := runeMob(t, w, inst, 5775)
	p.X, p.Y = npc.X+1, npc.Y
	p.Char.X, p.Char.Y, p.Char.Gold = p.X, p.Y, 60000000
	w.updatePlayerSpatial(p)
	p.MovePublished = true
	before := st.gameSaves
	packet := make([]byte, 16)
	for _, gold := range []uint32{1, 999999, 1000001, 49999999} {
		binary.LittleEndian.PutUint32(packet[12:], gold)
		w.donateRuneTrackGold(p, packet)
		if p.Char.Gold != 60000000 || st.gameSaves != before {
			t.Fatal("fractional charge")
		}
	}
	binary.LittleEndian.PutUint32(packet[12:], 3000000)
	w.donateRuneTrackGold(p, packet)
	settleWrites(w)
	if !p.MovePublished || p.Char.Gold != 57000000 || inst.RuneTrack.Targets[0] != 97 {
		t.Fatal("donation moved player or debit mismatched")
	}
}

func TestL5RoomBossLanding(t *testing.T) {
	w, p, _, _, clock := runeTrackTestWorld(t)
	inst := enterRuneTrack(t, w, p, clock, 2)
	if !w.spawnRuneGenerator(inst, 5798) {
		t.Fatal("boss not spawned")
	}
	m := runeMob(t, w, inst, 5798)
	x, y := m.X, m.Y
	m.X, m.Y = 3383, 1437
	w.moveMobSpatial(m, x, y)
	w.criticalTeleportTiles = map[criticalTeleportTile]*Player{criticalTile(3389, 1437, inst.RuntimeID): p}
	w.restrictRuneBossAccess(inst)
	if !runeInside(m.X, m.Y, [4]uint16{3384, 1428, 3392, 1464}) || m.X == 3389 && m.Y == 1437 {
		t.Fatal("reserved boss anchor")
	}
}

func TestL5RoomMinimumAtAdmission(t *testing.T) {
	w, p, q, _, clock := runeTrackTestWorld(t)
	p.Char.Inv[0] = model.Item{Index: 5134}
	setItemSanc(&p.Char.Inv[0], 2)
	w.startUxmal(p.Session, p)
	settleWrites(w)
	inst := w.itemInstances["uxmal:2"]
	if inst == nil {
		t.Fatal("registration")
	}
	q.InWorld = false
	clock.Advance(4 * 60 * 1000000000)
	if w.beginRuneTrack(inst) || len(inst.MemberIDs) != 0 {
		t.Fatal("solo admission")
	}
}

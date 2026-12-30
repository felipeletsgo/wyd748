package game

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestKefraLaunchCombat(t *testing.T) {
	defs, err := data.LoadNPCs("../../data/npcs/Kefra.json")
	if err != nil {
		t.Fatal(err)
	}
	def := &defs[0]
	if def.Name != kefraBossName || def.Score.MaxHP != 1_000_000 || def.Score.CurHP != 1_000_000 || def.Score.Attack != 0 {
		t.Fatalf("wrong Kefra launch score: %+v", def.Score)
	}
	player, session := networkedTestPlayer(1, "Beginner", 101, 100)
	w := worldWithNetworkedPlayers(player)
	w.rng = fixedRNG{value: 0}
	g := &generState{def: model.NPCGener{MaxNumMob: 1,
		Segments: [model.MaxGenerSegments]model.GenerSegment{{X: 100, Y: 100}}},
		leader: def, follower: def}
	w.spawnGroup(g)
	if len(w.mobs) != 1 || w.mobs[0].HP != 1_000_000 {
		t.Fatal("the launch Kefra did not spawn at full HP")
	}
	boss := w.mobs[0]
	player.show(boss.ID)
	drainPlayerPackets(player)
	beforeHP := playerCurHP(player.Char)
	now := time.Unix(1_800_000_000, 0)
	// The physical formula still adds level and attributes to the base attack.
	if hit := mobPhysicalHitPlayerAt(boss, player.Char, w.intn, now); !hit.Hit || hit.Damage == 0 {
		t.Fatal("fixture must exercise the damage boundary after a successful hit")
	}
	w.mobAttackPlayer(boss, player, now)
	if playerCurHP(player.Char) != beforeHP || player.LastAttackerID != 0 || !player.DeadAt.IsZero() {
		t.Fatal("Kefra's hit changed player vitals or death state")
	}
	packet, ok := session.DequeuePacketForTest()
	if !ok || !wire.Decrypt(packet) || len(packet) != 52 || wire.ParseHeader(packet).Type != wire.OpAttackOne ||
		binary.LittleEndian.Uint16(packet[46:48]) != 0 || binary.LittleEndian.Uint32(packet[48:52]) != 0 ||
		session.QueuedPacketsForTest() != 0 {
		t.Fatal("Kefra must publish only the zero-damage attack animation")
	}
}

func TestKefraOneHPFixtureDiesInOneSuccessfulAttack(t *testing.T) {
	defs, err := data.LoadNPCs("../../data/npcs/Kefra.json")
	if err != nil {
		t.Fatal(err)
	}
	def := &defs[0]
	if def.Name != kefraBossName || def.Score == nil {
		t.Fatal("missing native Kefra template")
	}
	def.Score.MaxHP, def.Score.CurHP = 1, 1

	w, _, killer, _, _, _ := kefraTestWorld(t)
	w.rng = fixedRNG{value: 0} // A successful hit, not an evasion.
	killer.Char.Score.Attack = 100_000
	killer.Char.Score.Accuracy = 1000
	applyScore(killer.Char)
	g := &generState{def: model.NPCGener{Index: 3856, MaxNumMob: 1,
		Segments: [model.MaxGenerSegments]model.GenerSegment{{X: killer.X + 1, Y: killer.Y}}},
		leader: def, follower: def}
	w.spawnGroup(g)
	var boss *Mob
	for _, mob := range w.mobs {
		if mob.generator == g {
			boss = mob
		}
	}
	if boss == nil || boss.HP != 1 {
		t.Fatal("generator did not spawn the one-HP fixture")
	}
	killer.show(boss.ID)
	w.onAttack(killer.Session, physicalAttackPacket(1000, boss.ID, boss.X, boss.Y))
	settleWrites(w)
	if !boss.Dead || boss.HP != 0 || !w.kefraDefeated() {
		t.Fatalf("one successful attack did not commit the defeat: HP=%d dead=%v", boss.HP, boss.Dead)
	}
}

func TestKefraExperienceBonusFollowsDurableDefeatAndWeeklyReset(t *testing.T) {
	w, st, killer, outsider, clock, boss := kefraTestWorld(t)
	outsider.X, outsider.Y = 100, 100 // No proximity, party or winning-guild requirement.
	w.items = make(map[uint16]model.ItemDef)
	st.durable = cloneGuildRegistry(w.guilds)
	check := func(want uint32) {
		t.Helper()
		for _, receiver := range []*Player{killer, outsider} {
			if got := w.mobKillExperienceForReceiver(receiver.Char, receiver.Char, 1000); got != want {
				t.Fatalf("%s EXP=%d, want %d", receiver.Char.Name, got, want)
			}
		}
	}
	check(1000)
	st.err = errors.New("injected defeat save failure")
	killKefra(w, killer, boss)
	check(1000)
	restartGuilds(t, w, st)
	st.err = nil
	killKefra(w, killer, boss)
	check(2000)
	killKefra(w, killer, boss)
	settleWrites(w) // Duplicate notification must not stack the bonus.
	check(2000)
	restartGuilds(t, w, st)
	check(2000)
	clock.Advance(14*time.Hour + 59*time.Minute)
	w.tickKefra(clock.Now())
	check(2000)
	clock.Advance(time.Minute)
	st.err = errors.New("injected weekly reset save failure")
	w.tickKefra(clock.Now())
	settleWrites(w)
	check(2000)
	st.err = nil
	w.tickKefra(clock.Now())
	settleWrites(w)
	check(1000)
	restartGuilds(t, w, st)
	check(1000)
}

func TestKefraExperienceBonusStacksWithItemsAndReachesEveryPartyReceiver(t *testing.T) {
	w, killer, member := experiencePartyKillWorld(t)
	equipCombatExperienceBonuses(t, w, killer)
	w.guilds = &model.GuildRegistry{Wars: model.GuildWarState{
		Kefra: model.KefraState{Defeated: true, DefeatedAt: w.now()},
	}}
	killExperienceTestMob(t, w, killer, 1100)
	const want = uint32(12_272) // 2,600 party share * 1.18 items * 2 box * 2 Kefra.
	if killer.Char.Exp != want || member.Char.Exp != want {
		t.Fatalf("killer=%d member=%d, want %d each", killer.Char.Exp, member.Char.Exp, want)
	}
}

func TestKefraExperienceBonusSaturatesAndPreservesEvolutionReduction(t *testing.T) {
	w, _, killer, member, clock, _ := kefraTestWorld(t)
	w.items = make(map[uint16]model.ItemDef)
	w.guilds.Wars.Kefra = model.KefraState{Defeated: true, DefeatedAt: clock.Now()}
	for _, reward := range []uint32{0, 1, math.MaxUint32 / 2, math.MaxUint32/2 + 1, math.MaxUint32} {
		want := uint64(reward) * 2
		if want > math.MaxUint32 {
			want = math.MaxUint32
		}
		if got := w.mobKillExperienceForReceiver(killer.Char, killer.Char, reward); got != uint32(want) {
			t.Fatalf("reward=%d got=%d want=%d", reward, got, want)
		}
	}
	member.Char.Evolution, member.Char.Score.Level = "arch", 300
	if got := w.mobKillExperienceForReceiver(killer.Char, member.Char, 8000); got != 2000 {
		t.Fatalf("Arch reduction lost: got %d, want 2000", got)
	}
}

func TestKefraDefeatNoticeNamesWinningGuildForDistantPlayer(t *testing.T) {
	w, _, killer, outsider, _, boss := kefraTestWorld(t)
	outsider.X, outsider.Y = 100, 100
	drainPlayerPackets(outsider)
	killKefra(w, killer, boss)
	want := []byte("Guild " + w.guilds.FindByID(1).Name + " has defeated Kefra.")
	found := false
	for {
		packet, ok := outsider.Session.DequeuePacketForTest()
		if !ok {
			break
		}
		if !wire.Decrypt(packet) {
			t.Fatal("invalid encrypted notice")
		}
		if wire.ParseHeader(packet).Type == wire.OpMessagePanel && bytes.Contains(packet[12:], want) {
			found = true
		}
	}
	if !found {
		t.Fatalf("distant player did not receive guild notice %q", want)
	}
}

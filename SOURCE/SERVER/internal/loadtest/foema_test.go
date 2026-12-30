package loadtest

import (
	"encoding/binary"
	"net"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestFoemaProfileSendsSelfBuffsHealAndOffensiveRotation(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	b := &bot{conn: client, counters: &loadCounters{},
		targets: map[uint16]targetPosition{1001: {1127, 1670}}}
	b.id.Store(42)
	b.predictedX.Store(1125)
	b.predictedY.Store(1670)
	b.spawnAnchor.Store(loadtestMoveKey(1125, 1670))
	b.currentHP.Store(900)
	b.maxHP.Store(1000)
	b.currentMP.Store(foemaManaBudget)

	start := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	for i, want := range []struct {
		skill     uint16
		target    uint16
		offensive bool
	}{
		{41, 42, false}, {43, 42, false}, {45, 42, false}, {37, 42, false},
		{27, 42, false}, {24, 1001, true}, {32, 1001, true}, {33, 1001, true},
		{34, 1001, true}, {35, 1001, true},
	} {
		type actionResult struct {
			offensive bool
			err       error
		}
		result := make(chan actionResult, 1)
		now := start.Add(time.Duration(i) * time.Second)
		go func() {
			offensive, err := b.foemaAction(now)
			result <- actionResult{offensive, err}
		}()
		if err := server.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
			t.Fatal(err)
		}
		packet, checksum, err := wire.ReadPacket(server)
		if err != nil || !checksum || len(packet) != 48 {
			t.Fatalf("action %d: packet=%x checksum=%v err=%v", i, packet, checksum, err)
		}
		got := <-result
		if got.err != nil || got.offensive != want.offensive ||
			binary.LittleEndian.Uint16(packet[24:26]) != want.skill ||
			binary.LittleEndian.Uint16(packet[44:46]) != want.target {
			t.Fatalf("action %d: result=%+v packet=%x, want %+v", i, got, packet, want)
		}
	}
	report := b.counters.combatReport(CombatProfileFoema)
	if report.BuffRequests != 4 || report.HealingRequests != 1 || report.OffensiveSpells != 5 {
		t.Fatalf("unexpected combat report: %+v", report)
	}
}

func TestFoemaProvisioningLearnsActionSkillsAndKeepsLowDamage(t *testing.T) {
	source := &model.Char{Class: 1, Score: &model.Score{Attack: 800, MagicAttack: 800}}
	account, err := cloneForLoadtest(source, "bot0001", "BotAAAAA", "hash")
	if err != nil {
		t.Fatal(err)
	}
	bot := &account.Chars[0]
	prepareFoema(bot)
	for _, id := range []int{24, 27, 32, 33, 34, 35, 37, 41, 43, 45} {
		if bot.LearnedSkill&(1<<(id-24)) == 0 {
			t.Errorf("skill %d not learned", id)
		}
	}
	if bot.Score.Level != 1 || bot.Score.Attack != 0 || bot.Score.MagicAttack != 0 ||
		bot.Score.MaxHP != loadtestBotMaxHP || bot.Score.Defense != loadtestBotDefense || bot.Score.CurMP != foemaManaBudget {
		t.Fatalf("unexpected synthetic attributes: %+v", bot.Score)
	}
}

func TestGroupedLocationReportKeepsObservedBounds(t *testing.T) {
	var counters loadCounters
	counters.recordLocation(1, "127.0.0.1:18282", 321, 100)
	counters.recordLocation(0, "127.0.0.1:18281", 221, 125)
	counters.recordLocation(0, "127.0.0.1:18281", 217, 129)
	got := counters.locationReports()
	if len(got) != 2 || got[0] != (LocationReport{1, "127.0.0.1:18281", 2, 217, 125, 221, 129}) {
		t.Fatalf("locations: %+v", got)
	}
}

package game

import (
	"context"
	"encoding/binary"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

func TestChannelClusterRunExecutesActorLoopAndStopsTickerCleanly(t *testing.T) {
	_, _, _, kickCmd := kickFixture(t)
	w1, _, _ := handlerTestWorld(t)
	w1.channel = 1
	w1.commands = make(chan command, 16)
	kickCmd.Epoch = w1.moderationEpoch()
	w2 := newZoneTestWorld()
	w2.store, w2.channel = w1.store, 2
	w2.commands = make(chan command, 16)

	cluster, err := NewChannelCluster(w1.store)
	if err != nil {
		t.Fatal(err)
	}
	if err := cluster.attach(w1); err != nil {
		t.Fatal(err)
	}
	if err := cluster.attach(w2); err != nil {
		t.Fatal(err)
	}

	var ranCommand atomic.Bool
	w1.commands <- command{
		queuedAt: time.Now(),
		kick: &kickRequest{
			ctx:     context.Background(),
			actor:   "operator",
			command: kickCmd,
			reply:   make(chan control.KickResult, 1),
			authorize: func() bool {
				ranCommand.Store(true)
				runtime.Goexit()
				return false
			},
		},
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		cluster.Run()
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("ChannelCluster.Run did not process queued command in time")
	}
	if !ranCommand.Load() {
		t.Fatal("ChannelCluster.Run exited before executing queued command")
	}
}

func TestWorldRunExecutesActorLoopAndStopsOnCancel(t *testing.T) {
	t.Run("World.Run processes command and stops ticker on unwind", func(t *testing.T) {
		w, _, _, kickCmd := kickFixture(t)
		w.commands = make(chan command, 16)
		var executed atomic.Bool
		w.commands <- command{
			queuedAt: time.Now(),
			kick: &kickRequest{
				ctx:     context.Background(),
				actor:   "operator",
				command: kickCmd,
				reply:   make(chan control.KickResult, 1),
				authorize: func() bool {
					executed.Store(true)
					runtime.Goexit()
					return false
				},
			},
		}

		done := make(chan struct{})
		go func() {
			defer close(done)
			w.Run()
		}()

		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("World.Run did not process queued command in time")
		}
		if !executed.Load() {
			t.Fatal("World.Run exited before executing queued command")
		}
	})

	t.Run("World.run stops immediately when stop channel is already closed or closed while idle", func(t *testing.T) {
		w, _, _ := handlerTestWorld(t)
		w.commands = make(chan command, 4)

		alreadyClosed := make(chan struct{})
		close(alreadyClosed)
		w.run(nil, alreadyClosed)

		idleStop := make(chan struct{})
		exited := make(chan struct{})
		go func() {
			w.run(nil, idleStop)
			close(exited)
		}()
		close(idleStop)
		select {
		case <-exited:
		case <-time.After(10 * time.Second):
			t.Fatal("World.run did not exit when idle stop closed")
		}
	})
}

func TestOnPingKeepaliveIsNoOp(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	before := p.Session.QueuedPacketsForTest()

	pkt := make([]byte, 12)
	binary.LittleEndian.PutUint16(pkt[0:2], 12)
	binary.LittleEndian.PutUint16(pkt[4:6], wire.OpPing)
	binary.LittleEndian.PutUint16(pkt[6:8], p.ID)

	w.onPing(p.Session, pkt)
	settleWrites(w)
	w.handle(command{s: p.Session, pkt: pkt})

	if got := p.Session.QueuedPacketsForTest(); got != before {
		t.Fatalf("onPing enqueued packets: got %d, want %d", got, before)
	}
}

func TestWithLoadtestSpawnGroupSizeAndLoadtestSpawnForAccountEdges(t *testing.T) {
	w := newZoneTestWorld()
	WithLoadtestSpawn(model.CharacterSpawn{X: 2100, Y: 2100}, " BOT ")(w)
	WithLoadtestSpawnGroupSize(5)(w)
	if w.loadtestSpawnGroupSize != 5 || w.loadtestAccountPrefix != "bot" {
		t.Fatalf("loadtest options not applied: groupSize=%d prefix=%q", w.loadtestSpawnGroupSize, w.loadtestAccountPrefix)
	}

	// Populate two valid public monster sectors so grouped accounts select deterministic sectors.
	w.mobs = []*Mob{
		{Def: &model.NPCDef{Tipo: model.TipoMonstro}, X: 2100, Y: 2100, HP: 500},
		{Def: &model.NPCDef{Tipo: model.TipoMonstro}, X: 2300, Y: 2100, HP: 500},
	}
	p := addZonePlayer(w, 10, 2050, 2050, 500)
	p.Char.Score.Level = 50 // eligible outside newbie-only restrictions

	x1, y1 := w.loadtestSpawnForAccount("bot0001", p)
	x5, y5 := w.loadtestSpawnForAccount("bot0005", p)
	x6, y6 := w.loadtestSpawnForAccount("bot0006", p)
	if x1 != x5 || y1 != y5 || (x1 == x6 && y1 == y6) {
		t.Fatalf("grouped spawn distribution mismatch: bot1=(%d,%d) bot5=(%d,%d) bot6=(%d,%d)", x1, y1, x5, y5, x6, y6)
	}

	// Fallback when no public monster sectors exist and loadtestSpawn is inside Hidden Valley (forbidden without pass).
	wHidden := newZoneTestWorld()
	WithLoadtestSpawn(model.CharacterSpawn{X: 2221, Y: 3666}, "bot")(wHidden)
	pHidden := addZonePlayer(wHidden, 11, 2050, 2050, 500)
	fx, fy := wHidden.loadtestSpawnForAccount("bot-invalid", pHidden)
	if inHiddenValley(fx, fy) {
		t.Fatalf("fallback placed unpermitted player inside Hidden Valley at (%d,%d)", fx, fy)
	}

	if got := loadtestGroupedSpawnPointIndex("bot0000", "bot", 1, 0); got != 0 {
		t.Fatalf("single-point grouped spawn index = %d, want 0", got)
	}
}

func TestPartyAdvanceViewAndGroupIDWrapAround(t *testing.T) {
	party := &Party{view: ^uint32(0)}
	party.advanceView()
	if party.view != 1 {
		t.Fatalf("Party.advanceView wrap-around = %d, want 1", party.view)
	}

	w := inlineWorld(&World{nextPartyGroup: ^uint32(0)})
	fresh := &Party{}
	w.identifyParty(fresh)
	if fresh.group != 1 || fresh.view != 1 {
		t.Fatalf("identifyParty wrap-around: group=%d view=%d, want 1/1", fresh.group, fresh.view)
	}
}

func TestCStrAndMatchesEvolutionEdges(t *testing.T) {
	if got := cstr([]byte{'A', 'l', 'i', 'c', 'e', 0, 'X'}); got != "Alice" {
		t.Fatalf("cstr with NUL = %q, want Alice", got)
	}
	if got := cstr([]byte{'F', 'u', 'l', 'l'}); got != "Full" {
		t.Fatalf("cstr without NUL = %q, want Full", got)
	}

	if matchesEvolution(nil, "mortal") {
		t.Fatal("nil char must not match mortal")
	}
	cases := []struct {
		evolution string
		required  string
		want      bool
	}{
		{"", "mortal", true},
		{"Mortal", "mortal", true},
		{"arch", "mortal", false},
		{"Arch", "arch", true},
		{"celestial", "celestial", true},
		{"SubCelestial", "celestial", true},
		{"mortal", "celestial", false},
		{"mortal", "unknown", false},
	}
	for _, tc := range cases {
		ch := &model.Char{Evolution: tc.evolution}
		if got := matchesEvolution(ch, tc.required); got != tc.want {
			t.Fatalf("matchesEvolution(%q, %q) = %v, want %v", tc.evolution, tc.required, got, tc.want)
		}
	}
	_ = net.NewTestSession
}

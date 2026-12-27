package game

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
)

func snapshotPlayer(n int, now time.Time) *Player {
	p := &Player{Char: &model.Char{}, SpecialCoins: map[string]uint32{"token": 9, "unused": 0}}
	for j := range n {
		p.Char.Affects[j] = model.Affect{Type: byte(j + 1), ExpiresAt: now.Add(time.Duration(j+1) * time.Second), FinalTickAtExpiry: true, NextTick: now.Add(time.Second)}
	}
	return p
}

func BenchmarkEffectSnapshot(b *testing.B) {
	now := time.Unix(1777777777, 123456789)
	for _, n := range []int{0, 1, 2, 10, 16} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			p := snapshotPlayer(n, now)
			b.ReportAllocs()
			for b.Loop() {
				buildCharState(p, now)
			}
		})
	}
}

func TestSnapshotWorkerEffectCounts(t *testing.T) {
	now := time.Unix(1777777777, 123456789)
	base := &criticalTestStore{entered: make(chan criticalWrite, 1)}
	q := newCriticalTestQueue(t, &criticalStateTestStore{&criticalBatchTestStore{base}}, 1, 1)
	for n := 0; n <= 16; n++ {
		p := snapshotPlayer(n, now)
		if n < 16 {
			p.Char.Affects[n] = model.Affect{Type: 42, ExpiresAt: now}
		}
		if n < 15 {
			p.Char.Affects[15] = model.Affect{Type: 43, ExpiresAt: now.Add(time.Hour), ChallengeID: 1}
		}
		state := buildCharState(p, now)
		if len(state.Affects) != n || cap(state.Affects) != n || (n == 0 && state.Affects != nil) {
			t.Fatalf("count %d, slice %d/%d", n, len(state.Affects), cap(state.Affects))
		}
		want := &model.CharState{Version: model.CharStateVersion, SpecialCoins: map[string]uint32{"token": 9}}
		if n > 0 {
			want.SavedUnixNano = now.UnixNano()
		}
		for i := range n {
			want.Affects = append(want.Affects, model.PersistedAffect{Type: byte(i + 1), ExpiresUnix: now.Unix() + int64(i+1), ExpiresNanos: 123456789, FinalTickAtExpiry: true, NextTickUnix: now.Unix() + 1, NextTickNanos: 123456789})
		}
		p.SpecialCoins["token"] = 0
		id, err := q.submitBackground(criticalWrite{accounts: []*model.Account{{Name: "snapshot"}}, character: &criticalCharacterState{uid: "snapshot-char", state: state}})
		if err != nil {
			t.Fatal(err)
		}
		state.SpecialCoins["token"] = 3
		clear(state.Affects)
		got := awaitCriticalWrite(t, base.entered)
		if got.character == nil || !reflect.DeepEqual(got.character.state, want) {
			t.Fatalf("worker snapshot mismatch with %d active effects", n)
		}
		if result := awaitCriticalResult(t, q); result.err != nil {
			t.Fatal(result.err)
		}
		if err := q.acknowledge(id); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDirectGoldAfterCoinItem(t *testing.T) {
	for _, space := range []uint32{0, 3, 500, 10000} {
		for _, reject := range []bool{false, true} {
			t.Run(fmt.Sprintf("remaining%d/reject%t", space, reject), func(t *testing.T) {
				var failure error
				if reject {
					failure = errors.New("reject kill")
				}
				w, p, mob, _ := killRewardTestWorld(t, failure)
				w.items[500] = model.ItemDef{Index: 500, Price: 4}
				w.volatiles = model.VolatileCatalog{Items: map[uint16]model.VolatileRule{500: {Action: "ground_gold", ValueSource: "price"}}, ItemCodes: map[uint16]int{500: 2}}
				sink := &slowLogSink{}
				captureLog(t, sink)
				w.gameplayLogMode = gameplayLogVerbose
				before := maxCharacterGold - space - 4
				p.Char.Gold = before
				w.killMobState(p, mob, 500, 37)
				credit := min(space, uint32(500))
				want := before + 4 + credit
				if reject {
					want = before
					credit = 0
				}
				line := sink.buf.String()
				if p.Char.Gold != want || strings.Count(line, "DROP gold +") != int(min(credit, 1)) || (credit > 0 && !strings.Contains(line, fmt.Sprintf("DROP gold +%d (total=%d)", credit, want))) {
					t.Fatalf("got %d, want %d, log %q", p.Char.Gold, want, line)
				}
			})
		}
	}
}

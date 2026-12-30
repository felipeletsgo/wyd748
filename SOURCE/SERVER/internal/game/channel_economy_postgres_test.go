package game

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// A blocked gift on one channel must not stall an independent cargo owner.
// Both channels use the same player ID and separate critical write queues.
func TestTwoChannelsWithBlockedSealGift(t *testing.T) {
	st := final3Database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := pgx.Connect(ctx, os.Getenv("WYD_TEST_POSTGRES_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	a, _ := networkedTestPlayer(1, "Gift87", 2100, 2100)
	b, _ := networkedTestPlayer(2, "Peer87", 2101, 2100)
	one, _ := economyWorld(a, b)
	two, p, _ := cargoGoldContractWorld(t)
	one.channel, two.channel = 1, 2
	one.store, two.store = st, st
	if a.ID != p.ID {
		t.Fatal("fixture must reuse a channel-local ID")
	}
	one.items[model.CelestialSealItem] = model.ItemDef{Index: model.CelestialSealItem}
	seal := tradeCapsuleFixture(t, a, 7, 5)
	source := a.Account.CelestialCapsules[0].SourceUID
	a.Char.Gold, b.Char.Gold = 730, 120
	p.Char.Inv[3] = model.Item{Index: 4011, Eff: [6]byte{3, 7}}
	p.Char.Inv[4] = model.Item{Index: 4012, Eff: [6]byte{3, 9}}
	p.Account.Name = "cargo87"
	p.Char.Name = "Bank87"
	for _, actor := range []*Player{a, b, p} {
		w := one
		if actor == p {
			w = two
		}
		w.unindexPlayerCharacter(actor)
		actor.Char.UID = ""
		if err = st.CreateAccount(actor.Account); err != nil {
			t.Fatal(err)
		}
		key := strings.ToLower(actor.Account.Name)
		defer db.Exec(ctx, "DELETE FROM accounts WHERE name_key=$1", key)
		claimCriticalTestPlayers(t, w, actor)
	}
	for _, w := range []*World{one, two} {
		w.criticalWrites = newCriticalPersistenceOwner(newCriticalTestQueue(t, st, 1, 6))
	}
	finish := func(w *World) {
		t.Helper()
		q := w.criticalWrites.queue
		if len(q.pending) != 1 {
			t.Fatalf("channel %d jobs %d", w.channel, len(q.pending))
		}
		res := awaitCriticalResult(t, q)
		if res.err != nil {
			t.Fatal(res.err)
		}
		w.applyCriticalCompletion(res)
		if len(q.pending) != 0 {
			t.Fatal("residual jobs")
		}
	}
	lock, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(ctx)
	if _, err = lock.Exec(ctx, "SELECT 1 FROM accounts WHERE name_key=lower($1) FOR UPDATE", a.Account.Name); err != nil {
		t.Fatal(err)
	}
	confirmedCapsuleTrade(a, b, seal, 5)
	one.commitTrade(a, b)
	if len(one.criticalWrites.queue.pending) != 1 {
		t.Fatal("gift skipped durable write")
	}
	for {
		var waiting bool
		err = lock.QueryRow(ctx, "SELECT EXISTS(SELECT FROM pg_stat_activity WHERE pg_backend_pid()=ANY(pg_blocking_pids(pid)))").Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		time.Sleep(time.Millisecond)
	}
	stored := p.Char.Inv[3]
	request := criticalCargoSwapRequest(p, placeStorage, 73, placeInv, 3)
	two.onSwapItem(p.Session, request)
	finish(two)
	assertCriticalCargoSwapPublication(t, p, request)
	two.onMessageWhisper(p.Session, whisperPacket("clearinv", "confirm"))
	finish(two)
	if p.Char.Inv != ([model.MaxCarry]model.Item{}) || p.Account.Cargo[73] != stored {
		t.Fatal("clear changed cargo")
	}
	for _, op := range []uint16{wire.OpUpdateCarry, wire.OpMessagePanel} {
		pkt, ok := p.Session.DequeuePacketForTest()
		if !ok || !wire.Decrypt(pkt) || wire.ParseHeader(pkt).Type != op {
			t.Fatal("clear publication order")
		}
	}
	now := time.Now().UTC()
	for _, slot := range []int{1, 4, 9, 14} {
		p.Char.Affects[slot] = model.Affect{Type: byte(slot + 1), ExpiresAt: now.Add(time.Hour + time.Duration(slot)), FinalTickAtExpiry: true, NextTick: now.Add(time.Second + time.Duration(slot))}
	}
	p.SpecialCoins = map[string]uint32{"token": 29}
	want := buildAutosaveCharState(p, now)
	if err = two.queueAccountAutoSave(p, now); err != nil {
		t.Fatal(err)
	}
	p.SpecialCoins["token"] = 55
	p.Char.Affects[4] = model.Affect{}
	finish(two)
	if p.SpecialCoins["token"] != 55 || p.Char.Affects[4].Type != 0 {
		t.Fatal("autosave replaced live changes")
	}
	if a.Session.QueuedPacketsForTest()+b.Session.QueuedPacketsForTest() != 0 || a.Char.Inv[5] != seal || !one.criticalPlayerReserved(b) {
		t.Fatal("gift published while blocked")
	}
	if err = lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	finish(one)
	assertCriticalTradePublication(t, a)
	assertCriticalTradePublication(t, b)
	fresh := final3Database(t)
	read := func(actor *Player) *model.Account {
		acc, e := fresh.LoadAccount(actor.Account.Name)
		if e != nil || acc == nil {
			t.Fatalf("readback %v", e)
		}
		return acc
	}
	donor, receiver, bank := read(a), read(b), read(p)
	if donor.Chars[0].Gold != 730 || receiver.Chars[0].Gold != 120 || len(donor.CelestialCapsules) != 0 || len(receiver.CelestialCapsules) != 1 || receiver.CelestialCapsules[0].SourceUID != source || receiver.CelestialCapsules[0].ItemUID != seal.UID || receiver.Chars[0].Inv[0] != seal || donor.Chars[0].Inv[5].Index != 0 {
		t.Fatal("gift ownership mismatch")
	}
	if bank.Cargo[73] != stored || bank.Chars[0].Inv != ([model.MaxCarry]model.Item{}) {
		t.Fatal("cargo or inventory changed after reopening")
	}
	state, err := fresh.LoadCharState(p.Char.UID)
	if err != nil || !reflect.DeepEqual(state, want) {
		t.Fatalf("autosave mismatch: %v got %+v want %+v", err, state, want)
	}
}

func TestClusterAsymmetricPartyReaders(t *testing.T) {
	st := final3Database(t)
	cluster, err := NewChannelCluster(st)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := pgx.Connect(ctx, os.Getenv("WYD_TEST_POSTGRES_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	var parties [2][]*Player
	for i := range parties {
		w, players, _, _ := partyPacketWorld(t, 2)
		parties[i] = players
		w.store, w.channel = st, byte(i+1)
		if err = cluster.attach(w); err != nil {
			t.Fatal(err)
		}
		w.criticalWrites = newCriticalPersistenceOwner(newCriticalTestQueue(t, st, 1, 6))
		for j, p := range players {
			w.unindexPlayerCharacter(p)
			name := fmt.Sprintf("Actor87%d%d", i, j)
			p.Account.Name, p.Char.Name, p.Char.UID = name, name, ""
			if err = st.CreateAccount(p.Account); err != nil {
				t.Fatal(err)
			}
			defer db.Exec(ctx, "DELETE FROM accounts WHERE name_key=lower($1)", name)
			claimCriticalTestPlayers(t, w, p)
		}
	}
	lock, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(ctx)
	leader := parties[0][0]
	if _, err = lock.Exec(ctx, "SELECT 1 FROM accounts WHERE name_key=lower($1) FOR UPDATE", leader.Account.Name); err != nil {
		t.Fatal(err)
	}
	first := cluster.worlds[0]
	cluster.inWorld(first, func() { err = first.queueAccountAutoSave(leader, time.Now()); settleWrites(first) })
	if err != nil {
		t.Fatal(err)
	}
	for {
		var blocked bool
		if err = lock.QueryRow(ctx, "SELECT EXISTS(SELECT FROM pg_stat_activity WHERE pg_backend_pid()=ANY(pg_blocking_pids(pid)))").Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		time.Sleep(time.Millisecond)
	}
	drain := func(p *Player, frames [][]byte) {
		t.Helper()
		for i, want := range frames {
			got, ok := p.Session.DequeuePacketForTest()
			if !ok || !wire.Decrypt(got) || wire.ParseHeader(got).Type != wire.ParseHeader(want).Type || !bytes.Equal(got[12:], want[12:]) {
				t.Fatalf("%s frame %d", p.Char.Name, i)
			}
		}
		if p.Session.IsClosed() || p.Session.QueuedPacketsForTest() != 0 {
			t.Fatalf("%s queue", p.Char.Name)
		}
	}
	var late [][]byte
	for step := 1; step <= 20; step++ {
		for i, w := range cluster.worlds {
			cluster.inWorld(w, func() {
				players := parties[i]
				member := players[1]
				before := currentPartyVitals(member)
				setPlayerCurHP(member.Char, uint32(20+i*25+step))
				if currentPartyVitals(member) == before {
					t.Fatal("unchanged fixture")
				}
				w.publishPartyChange(member, before)
				var roster [][]byte
				for slot := 1; slot <= 2; slot++ {
					p := players[slot]
					v := currentPartyVitals(p)
					roster = append(roster, wire.PartyMember(p.ID, p.Char.Name, p.Char.Class, byte(slot), v.level, v.hp, v.maxHP))
				}
				drain(players[0], roster)
				drain(member, roster)
				reader := players[2]
				reader.Char.Gold = uint32(step + i*100)
				carry := wire.UpdateCarry(reader.ID, reader.Char.Inv[:], reader.Char.Gold)
				reader.Session.Send(bytes.Clone(carry))
				frames := append(roster, carry)
				if i == 0 {
					late = append(late, frames...)
				} else {
					drain(reader, frames)
				}
			})
		}
	}
	drain(parties[0][2], late)
	if err = lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	res := awaitCriticalResult(t, first.criticalWrites.queue)
	if res.err != nil {
		t.Fatal(res.err)
	}
	cluster.inWorld(first, func() { first.applyCriticalCompletion(res); settleWrites(first) })
	if len(first.criticalWrites.queue.pending) != 0 {
		t.Fatal("autosave still pending")
	}
}

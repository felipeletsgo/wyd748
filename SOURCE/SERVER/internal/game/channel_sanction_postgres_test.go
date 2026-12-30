package game

import (
	"context"
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/model"
)

// A punishment that the staff applies on channel 1 must reach a player who is
// connected to channel 2, through the shared database and the message table.
func TestSanctionReachesThePlayerOnTheOtherChannelPostgres(t *testing.T) {
	pg := newIsolatedAccountStore(t)
	for _, name := range []string{"target", "bystander"} {
		if err := pg.CreateAccount(&model.Account{Name: name, PasswordHash: "test-hash"}); err != nil {
			t.Fatal(err)
		}
	}
	world := func(channel byte) *World {
		w := newZoneTestWorld()
		w.channel, w.store = channel, pg
		w.commands = make(chan command, 64)
		w.outbox = NewChannelOutbox(pg, map[byte]string{1: "a14/one", 2: "a14/two"}[channel], channel)
		WithRemoteChannels(3 - channel)(w)
		return w
	}
	one, two := world(1), world(2)
	player := func(id uint16, name string) *Player {
		p := addZonePlayer(two, id, 2100, 2100, 1000)
		p.Account.Name, p.Char.Name = name, name
		two.claimAccountSession(p.Session, name)
		return p
	}
	target, bystander := player(2, "target"), player(3, "bystander")

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go one.outbox.Run(ctx, one)
	go two.outbox.Run(ctx, two)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case cmd := <-one.commands:
				one.handle(cmd)
			}
		}
	}()
	time.Sleep(300 * time.Millisecond) // readers take their start time

	muted := func() bool {
		_, active := activeUntil(two.staffOps.mutes, "target", time.Now())
		return active
	}
	serveUntil := func(what string, done func() bool) {
		t.Helper()
		deadline := time.After(10 * time.Second)
		for !done() {
			select {
			case cmd := <-two.commands:
				two.handle(cmd)
			case <-deadline:
				t.Fatal("channel 2 did not receive: ", what)
			}
		}
	}
	apply := func(kind, request string) int64 {
		t.Helper()
		result, err := one.ApplySanction(ctx, "staff", control.SanctionCommand{Version: 1, RequestID: request,
			Account: "target", Kind: kind, DurationMinutes: 60, Reason: "cross-channel test"}, func() bool { return true })
		if err != nil || result.Code != "ok" || result.Live != "offline" {
			t.Fatalf("%s: %+v, %v", kind, result, err)
		}
		return result.Sanction.ID
	}

	mute := apply(control.SanctionMute, "0123456789abcdef0123456789abcdef")
	serveUntil("the mute", muted)
	if target.Session.IsClosed() {
		t.Fatal("a mute closed the connection")
	}
	if result, err := one.RevokeSanction(ctx, "staff", mute, control.SanctionRevokeCommand{Version: 1,
		Account: "target", Kind: control.SanctionMute, Reason: "cross-channel test"}, func() bool { return true }); err != nil || result.Code != "ok" {
		t.Fatalf("revoke: %+v, %v", result, err)
	}
	serveUntil("the end of the mute", func() bool { return !muted() })

	apply(control.SanctionBan, "fedcba9876543210fedcba9876543210")
	serveUntil("the ban", target.Session.IsClosed)
	if bystander.Session.IsClosed() {
		t.Fatal("the ban disconnected another account")
	}
}

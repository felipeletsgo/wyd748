package game

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"wydgo/internal/control"
)

func TestCriticalStaffTeleportRetainsPendingAndTerminalReceipts(t *testing.T) {
	for _, outcome := range []string{"commit", "rejection", "unknown", "stale-uid", "closed", "timeout"} {
		t.Run(outcome, func(t *testing.T) {
			w, p, _, fallback, base, q, release := criticalTreasuryFixture(t, 100)
			w.warConfig.Enabled = false
			// Staff commands accept 1..12 lowercase account characters.
			w.releaseAccountSession(p.Session, p.Account)
			p.Account.Name = "staffacct"
			claimPlayers(w)
			if !w.claimAccountSession(p.Session, p.Account.Name) {
				t.Fatal("staff fixture account admission failed")
			}
			p.ShopNPC, p.CargoNPC = 77, 88
			p.MoveAuthorityRoute = []byte{'1'}
			before := accountStateSnapshot(p.Account)
			if outcome == "rejection" {
				base.failure = criticalCertifiedRejection(t)
			} else if outcome == "unknown" {
				base.failure = errors.New("staff teleport acknowledgement lost")
			}
			c := control.TeleportCommand{Version: 1, OperationID: "critical-teleport-0001", Epoch: w.moderationEpoch(),
				UID: p.Char.UID, Account: accountSessionKey(p.Account.Name), ExpectedSessionID: p.Session.ID,
				Reason: "Recover a stuck character", Destination: "azran"}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			request := func() *teleportRequest {
				return &teleportRequest{ctx: context.Background(), actor: "operator", command: c,
					authorize: func() bool { return true }, reply: make(chan control.TeleportResult, 1)}
			}
			req := request()
			req.ctx = ctx
			w.handleTeleport(req)
			proposal := awaitCriticalWrite(t, base.entered)
			if outcome == "timeout" {
				cancel()
			}
			for _, phase := range []string{"held", "completed-unacknowledged"} {
				if phase == "completed-unacknowledged" {
					release()
					awaitReadyCriticalResults(t, q, 1)
				}
				retry := request()
				w.handleTeleport(retry)
				result := <-retry.reply
				if result.Code != "operation_pending" || !result.Replayed || len(req.reply) != 0 ||
					!reflect.DeepEqual(accountStateSnapshot(p.Account), before) || p.ShopNPC != 77 || p.CargoNPC != 88 ||
					len(p.MoveAuthorityRoute) == 0 || p.Session.QueuedPacketsForTest() != 0 || len(base.entered) != 0 {
					t.Fatalf("%s staff teleport published or replayed the write", phase)
				}
			}
			if outcome == "closed" {
				p.Session.Close()
			} else if outcome == "stale-uid" {
				p.Char.UID = "replacement-staff-target"
				claimPlayers(w)
				before = accountStateSnapshot(p.Account)
			}
			w.processCriticalCompletions(1)
			retry := request()
			w.handleTeleport(retry)
			result := <-retry.reply
			switch outcome {
			case "commit", "closed", "timeout":
				if result.Code != "ok" || !result.Replayed || len(req.reply) != 1 || result.X != p.X || result.Y != p.Y ||
					!reflect.DeepEqual(accountPersistenceSnapshot(p.Account), proposal.accounts[0]) ||
					p.ShopNPC != 0 || p.CargoNPC != 0 || len(p.MoveAuthorityRoute) != 0 {
					t.Fatal("staff teleport did not settle the committed receipt")
				}
			case "rejection":
				if result.Code != "persistence_failed" || !result.Replayed || len(req.reply) != 1 || contained(w) ||
					!reflect.DeepEqual(accountStateSnapshot(p.Account), before) || w.criticalPlayerReserved(p) {
					t.Fatal("staff teleport did not retain its certified rejection receipt")
				}
			default:
				if result.Code != "operation_pending" || !result.Replayed || len(req.reply) != 0 || !failedClosed(w, outcome != "stale-uid", p) ||
					!reflect.DeepEqual(accountStateSnapshot(p.Account), before) {
					t.Fatal("unverified staff teleport reported a terminal outcome")
				}
			}
			if len(base.entered) != 0 || fallback.saves != 0 || fallback.gameSaves != 0 {
				t.Fatal("staff receipt replay submitted a write or used actor storage")
			}
		})
	}
}

func TestCriticalPlayerTeleportSettlement(t *testing.T) {
	for _, outcome := range []string{"commit", "rejection", "unknown"} {
		t.Run(outcome, func(t *testing.T) {
			w, p, _, _, base, q, release := criticalTreasuryFixture(t, 100)
			w.warConfig.Enabled = false
			before, x, y := accountStateSnapshot(p.Account), p.X, p.Y
			if outcome == "rejection" {
				base.failure = criticalCertifiedRejection(t)
			} else if outcome == "unknown" {
				base.failure = errors.New("teleport acknowledgement lost")
			}
			arrived, rejected := 0, 0
			request := func() bool {
				return w.requestPlayerTeleport(p, x+20, y+20, func() { arrived++ }, func() { rejected++ })
			}
			if !request() {
				t.Fatal("teleport was not admitted")
			}
			proposal := awaitCriticalWrite(t, base.entered)
			if !reflect.DeepEqual(proposal.accounts[0], accountPersistenceSnapshot(before)) {
				t.Fatal("teleport changed more than the live position")
			}
			if request() || len(base.entered) != 0 {
				t.Fatal("a second teleport was admitted before the acknowledgement")
			}
			if p.X != x || p.Y != y || arrived != 0 || rejected != 0 || p.Session.QueuedPacketsForTest() != 0 ||
				!reflect.DeepEqual(accountStateSnapshot(p.Account), before) {
				t.Fatal("teleport changed the player before the acknowledgement")
			}
			release()
			awaitReadyCriticalResults(t, q, 1)
			w.processCriticalCompletions(1)
			switch outcome {
			case "commit":
				if arrived != 1 || rejected != 0 || chebyshev(p.X, p.Y, x+20, y+20) > 1 || w.criticalPlayerReserved(p) {
					t.Fatalf("commit: arrived=%d rejected=%d position=%d,%d", arrived, rejected, p.X, p.Y)
				}
			case "rejection":
				if arrived != 0 || rejected != 1 || p.X != x || p.Y != y || w.criticalPlayerReserved(p) ||
					!reflect.DeepEqual(accountStateSnapshot(p.Account), before) {
					t.Fatalf("rejection: arrived=%d rejected=%d position=%d,%d", arrived, rejected, p.X, p.Y)
				}
			case "unknown":
				if arrived != 0 || p.X != x || p.Y != y || !w.criticalPlayerReserved(p) {
					t.Fatalf("unknown: arrived=%d position=%d,%d", arrived, p.X, p.Y)
				}
			}
		})
	}
}

package game

import (
	"testing"

	gameNet "wydgo/internal/net"
)

// The alert of the operator needs one count for each disconnected account and
// none for a port scanner (DOCS/server/operations.md, "Alert messages").
func TestSecurityDisconnectCountsEachAccountOnce(t *testing.T) {
	w := inlineWorld(&World{})
	player, _ := networkedTestPlayer(1, "Tamper", 2100, 2100)
	scanner, _ := networkedTestPlayer(2, "Scanner", 2100, 2100)
	w.players = map[*gameNet.Session]*Player{player.Session: player}
	claimPlayers(w)
	before := metricSecurityDisconnects.Value()
	for range securityViolationLimit - 1 {
		w.recordSecurityViolation(player.Session, 0x333, "test")
		w.recordSecurityViolation(scanner.Session, 0x333, "test")
	}
	if metricSecurityDisconnects.Value() != before || player.Session.IsClosed() {
		t.Fatal("the server disconnected the client before the limit")
	}
	for range 3 {
		w.recordSecurityViolation(player.Session, 0x333, "test")
		w.recordSecurityViolation(scanner.Session, 0x333, "test")
	}
	if got := metricSecurityDisconnects.Value() - before; got != 1 || !player.Session.IsClosed() || !scanner.Session.IsClosed() {
		t.Fatalf("%d disconnects counted, want only the account", got)
	}
}

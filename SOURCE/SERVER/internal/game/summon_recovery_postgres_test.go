package game

import (
	"context"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestContractSummonAbortedCommitReleasesDetachedResourcesPostgres(t *testing.T) {
	w, original, database, proxy, conn := commitLossWorld(t)
	const contractID = 900
	w.unindexPlayerCharacter(original)
	stored, err := database.LoadAccount(original.Account.Name)
	if err != nil || stored == nil {
		t.Fatalf("load original fixture account: %v", err)
	}
	*original.Account = *stored
	original.Char = &original.Account.Chars[original.CharSlot]
	original.Char.Inv[0] = model.Item{Index: contractID}
	if err := database.SaveAccount(original.Account); err != nil {
		t.Fatal(err)
	}
	contract := original.Char.Inv[0]
	if contract.UID == "" {
		t.Fatal("the stored contract has no item identity")
	}
	w.indexPlayerCharacter(original)
	account := original.Account.Name
	peer, _ := networkedTestPlayer(2, "NewSummoner", original.X, original.Y)
	peer.Account.Name = "alt" + account[len("cutpg"):]
	peer.Char.UID = ""
	peer.Char.Inv[0] = model.Item{Index: contractID}
	if err := database.CreateAccount(peer.Account); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = conn.Exec(context.Background(), `DELETE FROM accounts WHERE name_key=$1`, strings.ToLower(peer.Account.Name))
	})
	w.players[peer.Session], w.playersByID[peer.ID] = peer, peer
	w.updatePlayerSpatial(peer)
	claimCriticalTestPlayers(t, w, peer)
	rule := model.VolatileRule{Consume: true,
		Summon: &model.VolatileSummon{Name: "Test Guardian", Face: 206, HP: 400}}
	proxy.arm(cutBeforeAndIsolateDB, account)
	if err := w.queueContractSummon(original, 0, rule); err != nil {
		t.Fatal(err)
	}
	var detached *Mob
	for _, mob := range w.criticalSummonIDs {
		detached = mob
	}
	if detached == nil {
		t.Fatal("the detached summon did not reserve an ID")
	}
	tile := criticalTile(detached.X, detached.Y, detached.InstanceID)
	settleCritical(t, w)
	var id uint64
	var xid string
	for id, xid = range w.criticalQuarantineXID {
		break
	}
	if len(w.criticalQuarantineXID) != 1 || !original.PersistencePoisoned || !original.Session.IsClosed() ||
		!w.criticalAccountReserved(account) || w.criticalSummonIDs[detached.ID] != detached ||
		w.criticalSummonTiles[tile] != detached || w.mobsByID[detached.ID] != nil || proxy.cuts.Load() != 1 {
		t.Fatal("unknown commit exposed a detached summon or released its reservations")
	}
	var final string
	if err := conn.QueryRow(t.Context(), `SELECT pg_xact_status($1::text::xid8)`, xid).Scan(&final); err != nil || final != "aborted" {
		t.Fatalf("expected an aborted fixture transaction: %q, %v", final, err)
	}
	proxy.refuse.Store(false)
	w.onDisconnect(original.Session)
	w.checkQuarantinedCommits(w.now())
	var report command
	select {
	case report = <-w.commands:
		w.handle(report)
	case <-time.After(10 * time.Second):
		t.Fatal("the World did not receive the final status")
	}
	if w.criticalAccountReserved(account) || w.criticalSummonIDs[detached.ID] != nil ||
		w.criticalSummonTiles[tile] != nil || w.mobsByID[detached.ID] != nil {
		t.Fatal("verified abort left reservations or published the detached actor")
	}
	stored, err = database.LoadAccount(account)
	if err != nil || stored == nil || stored.Chars[0].Inv[0] != contract {
		t.Fatalf("verified abort changed the original contract item: %v", err)
	}
	w.nextMobID = detached.ID
	if err := w.queueContractSummon(peer, 0, rule); err != nil {
		t.Fatal(err)
	}
	successor := w.criticalSummonIDs[detached.ID]
	w.handle(report)
	if successor == nil || successor == detached || w.criticalSummonIDs[detached.ID] != successor ||
		w.criticalSummonTiles[tile] != successor || w.mobsByID[detached.ID] != nil {
		t.Fatal("a repeated status disturbed the successor holding the original ID and tile")
	}
	settleCritical(t, w)
	peerStored, err := database.LoadAccount(peer.Account.Name)
	if err != nil || peerStored == nil || peerStored.Chars[0].Inv[0].Index != 0 || peer.Char.Inv[0].Index != 0 ||
		w.mobsByID[successor.ID] != successor || w.summons[successor.ID] != successor || successor.SummonerID != peer.ID ||
		len(w.criticalSummonIDs) != 0 || len(w.criticalSummonTiles) != 0 || w.criticalQuarantineXID[id] != "" {
		t.Fatalf("the next contract did not settle exactly once: %v", err)
	}
}

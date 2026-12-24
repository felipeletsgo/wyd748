package game

import (
	"slices"
	"testing"
	"time"

	"wydgo/internal/store"
)

type expiryHistoryStore struct {
	store.Store
	uids []string
}

func (s *expiryHistoryStore) RecordGroundExpiry(_ byte, uids []string) error {
	s.uids = append(s.uids, uids...)
	return nil
}

// A closed room releases its drops. The history must also receive a player
// drop whose time ended before that release.
func TestClosedRoomRecordsExpiredPlayerDrop(t *testing.T) {
	w, _, _, _, _, release := criticalDropFixture(t, placeInv, 0)
	release()
	history := &expiryHistoryStore{Store: w.store}
	w.store = history
	now := w.now()
	for id, end := range map[uint16]time.Time{9001: now, 9002: now, 9003: now.Add(time.Minute)} {
		g := &GroundItem{ID: id, InstanceID: "closed-room", X: 2100 + id - 9001, Y: 2100, Expire: end}
		g.Item.Index, g.Item.UID = 400, map[uint16]string{9001: "dropped", 9002: "loot", 9003: "valid"}[id]
		w.registerGroundItem(g)
	}
	w.noteGroundDrop("dropped")
	w.noteGroundDrop("valid")

	w.releaseClosedInstanceGroundItems("closed-room")

	if !slices.Equal(history.uids, []string{"dropped"}) {
		t.Fatalf("recorded expiry = %v, want only the expired player drop", history.uids)
	}
	if w.groundItems[9001] != nil || w.groundItems[9002] != nil || w.groundItems[9003] == nil {
		t.Fatal("the release kept an expired object or removed a valid one")
	}
}

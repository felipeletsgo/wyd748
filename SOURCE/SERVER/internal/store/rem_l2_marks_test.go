package store

import "testing"

func TestRemL2MarkLease(t *testing.T) {
	var s PostgresStore
	const stateKey = "0123456789abcdef0123456789abcdef"
	const otherKey = "fedcba9876543210fedcba9876543210"
	payload := []byte("char-state")

	snapA1 := &accountSnapshot{
		key:          "acct-a",
		payload:      []byte("a"),
		characters:   []postgresCharacter{{uid: stateKey}},
		leaseSession: 1,
	}
	snapB1 := &accountSnapshot{
		key:          "acct-b",
		payload:      []byte("b"),
		leaseSession: 1,
	}
	s.rememberUnchanged([]*accountSnapshot{snapA1, snapB1}, stateKey, payload)
	if !s.unchangedBatch([]*accountSnapshot{snapA1, snapB1}, stateKey, payload) {
		t.Fatal("expected skip for matching owner and lease")
	}

	// Simulate an updated account mark after lease switch while state mark stays stale.
	snapA2 := &accountSnapshot{
		key:          "acct-a",
		payload:      []byte("a"),
		characters:   []postgresCharacter{{uid: stateKey}},
		leaseSession: 2,
	}
	s.rememberUnchanged([]*accountSnapshot{snapA2}, otherKey, payload)
	if s.unchangedBatch([]*accountSnapshot{snapA2, snapB1}, stateKey, payload) {
		t.Fatal("expected miss when state mark lease is stale")
	}
	s.rememberUnchanged([]*accountSnapshot{snapA2, snapB1}, stateKey, payload)
	if !s.unchangedBatch([]*accountSnapshot{snapA2, snapB1}, stateKey, payload) {
		t.Fatal("expected skip after re-remembering state mark on new lease")
	}

	// Simulate owner transfer under same lease with updated account marks and stale state owner.
	snapA2NoChar := &accountSnapshot{key: "acct-a", payload: []byte("a"), leaseSession: 2}
	snapB2Owned := &accountSnapshot{
		key:          "acct-b",
		payload:      []byte("b"),
		characters:   []postgresCharacter{{uid: stateKey}},
		leaseSession: 2,
	}
	s.rememberUnchanged([]*accountSnapshot{snapA2NoChar, snapB2Owned}, otherKey, payload)
	if s.unchangedBatch([]*accountSnapshot{snapA2NoChar, snapB2Owned}, stateKey, payload) {
		t.Fatal("expected miss when state mark owner is stale")
	}
	s.rememberUnchanged([]*accountSnapshot{snapA2NoChar, snapB2Owned}, stateKey, payload)
	if !s.unchangedBatch([]*accountSnapshot{snapA2NoChar, snapB2Owned}, stateKey, payload) {
		t.Fatal("expected skip after re-remembering state mark for new owner")
	}

	// Refuse duplicate owners across snapshots and delete stale state mark when cannot remember.
	s.rememberUnchanged([]*accountSnapshot{snapA2, snapB2Owned}, otherKey, payload)
	if s.unchangedBatch([]*accountSnapshot{snapA2, snapB2Owned}, stateKey, payload) {
		t.Fatal("expected miss when two snapshots claim the same character")
	}
	s.rememberUnchanged([]*accountSnapshot{snapA2, snapB2Owned}, stateKey, payload)
	if _, ok := s.unchanged.states[stateKey]; ok {
		t.Fatal("expected stale state mark to be deleted on duplicate owner")
	}
	if s.unchangedBatch([]*accountSnapshot{snapB2Owned}, stateKey, payload) {
		t.Fatal("expected miss after stale state mark deletion")
	}
}

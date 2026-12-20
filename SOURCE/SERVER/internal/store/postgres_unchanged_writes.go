package store

import (
	"encoding/hex"
	"expvar"
	"hash/fnv"
	"strconv"
	"sync"
)

// Unchanged periodic writes (DOCS/server/server-correction-plan.md, W7/P2). A
// player-state batch equal to what this process last committed for the same
// accounts and sidecar skips its transaction. The worker already encodes the
// snapshot, so the game actor pays nothing. A mark is set only after a
// confirmed COMMIT and is removed when any other write of that account or
// sidecar starts. A skipped account is still written after unchangedMaxSkips
// skips. A new lease session must confirm its own commit before it can skip.

const (
	unchangedMaxSkips = 19
	unchangedMaxMarks = 8192
)

var metricPostgresUnchangedSkipped = expvar.NewInt("postgres_unchanged_writes_skipped_total")

type unchangedMark struct {
	hash         uint64
	skips        uint8
	ownerKey     string
	leaseSession int64
}

type unchangedMarks struct {
	mu       sync.Mutex
	accounts map[string]unchangedMark
	states   map[string]unchangedMark
}

func accountSnapshotMark(snapshot *accountSnapshot) uint64 {
	hash := fnv.New64a()
	// Preserve the original byte stream, including the side-table rows.
	var buffer [256]byte
	identity := append(buffer[:0], snapshot.key...)
	identity = append(identity, 0)
	identity = append(identity, snapshot.display...)
	identity = append(identity, 0)
	_, _ = hash.Write(identity)
	_, _ = hash.Write(snapshot.payload)
	for _, c := range snapshot.characters {
		row := append(buffer[:0], "\x00c"...)
		row = append(row, c.uid...)
		row = strconv.AppendInt(append(row, '|'), int64(c.slot), 10)
		row = append(append(row, '|'), c.nameKey...)
		row = append(append(row, '|'), c.evolution...)
		row = append(row, '|')
		if c.mortalUID != nil {
			row = hex.AppendEncode(row, c.mortalUID.Bytes[:])
		}
		_, _ = hash.Write(row)
	}
	for _, item := range snapshot.items {
		row := append(buffer[:0], "\x00i"...)
		row = append(row, item.uid...)
		row = append(append(row, '|'), item.location...)
		row = strconv.AppendUint(append(row, '|'), uint64(item.index), 10)
		row = hex.AppendEncode(append(row, '|'), item.effects[:])
		row = strconv.AppendInt(append(row, '|'), item.activatedUnix, 10)
		row = strconv.AppendInt(append(row, '|'), item.expiresUnix, 10)
		_, _ = hash.Write(row)
	}
	return hash.Sum64()
}

func stateMark(key string, payload []byte) uint64 {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(key))
	if payload == nil {
		_, _ = hash.Write([]byte("\x00true\x00"))
	} else {
		_, _ = hash.Write([]byte("\x00false\x00"))
	}
	_, _ = hash.Write(payload)
	return hash.Sum64()
}

func accountSnapshotMarks(snapshots []*accountSnapshot, marks []uint64) []uint64 {
	for _, snapshot := range snapshots {
		marks = append(marks, accountSnapshotMark(snapshot))
	}
	return marks
}

// forgetUnchanged removes the marks of accounts and sidecars a write touches.
func (s *PostgresStore) forgetUnchanged(accountKeys, stateKeys []string) {
	s.unchanged.mu.Lock()
	defer s.unchanged.mu.Unlock()
	for _, key := range accountKeys {
		delete(s.unchanged.accounts, key)
	}
	for _, key := range stateKeys {
		delete(s.unchanged.states, key)
	}
}

func stateOwnerLease(snapshots []*accountSnapshot, stateKey string) (string, int64, bool) {
	if stateKey == "" {
		return "", 0, false
	}
	var owner string
	var lease int64
	found := false
	for _, snapshot := range snapshots {
		if snapshot == nil {
			continue
		}
		matched := false
		for _, ch := range snapshot.characters {
			if ch.uid == stateKey {
				if matched {
					return "", 0, false
				}
				matched = true
			}
		}
		if !matched {
			continue
		}
		if found || snapshot.key == "" || snapshot.leaseSession <= 0 {
			return "", 0, false
		}
		owner = snapshot.key
		lease = snapshot.leaseSession
		found = true
	}
	return owner, lease, found
}

// unchangedBatch reports whether every account and the sidecar equal their
// last committed marks, and counts the skip. The caller holds their fences.
func (s *PostgresStore) unchangedBatch(snapshots []*accountSnapshot, stateKey string, statePayload []byte) bool {
	ownerKey, ownerLease, ok := stateOwnerLease(snapshots, stateKey)
	if !ok {
		return false
	}
	stateHash := stateMark(stateKey, statePayload)
	var localMarks [8]uint64
	marks := accountSnapshotMarks(snapshots, localMarks[:0])

	s.unchanged.mu.Lock()
	defer s.unchanged.mu.Unlock()
	state, ok := s.unchanged.states[stateKey]
	if !ok || state.hash != stateHash || state.ownerKey == "" || state.ownerKey != ownerKey ||
		state.leaseSession <= 0 || state.leaseSession != ownerLease || state.skips >= unchangedMaxSkips {
		return false
	}
	for i, snapshot := range snapshots {
		mark, ok := s.unchanged.accounts[snapshot.key]
		if !ok || mark.hash != marks[i] || mark.leaseSession != snapshot.leaseSession || mark.skips >= unchangedMaxSkips {
			return false
		}
	}
	state.skips++
	s.unchanged.states[stateKey] = state
	for _, snapshot := range snapshots {
		mark := s.unchanged.accounts[snapshot.key]
		mark.skips++
		s.unchanged.accounts[snapshot.key] = mark
	}
	return true
}

// rememberUnchanged records what a confirmed COMMIT wrote.
func (s *PostgresStore) rememberUnchanged(snapshots []*accountSnapshot, stateKey string, statePayload []byte) {
	stateHash := stateMark(stateKey, statePayload)
	ownerKey, ownerLease, hasOwner := stateOwnerLease(snapshots, stateKey)
	var localMarks [8]uint64
	marks := accountSnapshotMarks(snapshots, localMarks[:0])

	s.unchanged.mu.Lock()
	defer s.unchanged.mu.Unlock()
	if s.unchanged.accounts == nil || len(s.unchanged.accounts) > unchangedMaxMarks {
		s.unchanged.accounts = make(map[string]unchangedMark)
		s.unchanged.states = make(map[string]unchangedMark)
	}
	for i, snapshot := range snapshots {
		s.unchanged.accounts[snapshot.key] = unchangedMark{hash: marks[i], leaseSession: snapshot.leaseSession}
	}
	if !hasOwner {
		delete(s.unchanged.states, stateKey)
		return
	}
	if s.unchanged.states == nil {
		s.unchanged.states = make(map[string]unchangedMark)
	}
	s.unchanged.states[stateKey] = unchangedMark{
		hash:         stateHash,
		ownerKey:     ownerKey,
		leaseSession: ownerLease,
	}
}

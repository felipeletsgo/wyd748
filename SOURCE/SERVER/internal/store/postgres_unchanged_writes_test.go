package store

import (
	"context"
	"fmt"
	"hash/fnv"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"wydgo/internal/model"
)

func TestSnapshotMarksMatchOriginalEncoding(t *testing.T) {
	snapshot, err := snapshotAccount(buildLoadedBenchmarkAccount("mark", 1))
	if err != nil {
		t.Fatal(err)
	}
	linked := *snapshot
	linked.characters = append([]postgresCharacter(nil), snapshot.characters...)
	linked.characters[0].mortalUID = &pgtype.UUID{Bytes: [16]byte{0, 0xff, 0xa2, 0x70}, Valid: true}
	linked.items = append([]postgresItem(nil), snapshot.items...)
	linked.items[0].activatedUnix = -1
	linked.items[0].expiresUnix = 1<<63 - 1
	linked.items[0].effects = [6]byte{0, 1, 7, 43, 0x80, 0xff}

	for _, input := range []*accountSnapshot{{}, snapshot, &linked} {
		original := fnv.New64a()
		fmt.Fprintf(original, "%s\x00%s\x00", input.key, input.display)
		_, _ = original.Write(input.payload)
		for _, c := range input.characters {
			mortal := ""
			if c.mortalUID != nil {
				mortal = fmt.Sprintf("%x", c.mortalUID.Bytes)
			}
			fmt.Fprintf(original, "\x00c%s|%d|%s|%s|%s", c.uid, c.slot, c.nameKey, c.evolution, mortal)
		}
		for _, item := range input.items {
			fmt.Fprintf(original, "\x00i%s|%s|%d|%x|%d|%d", item.uid, item.location, item.index, item.effects,
				item.activatedUnix, item.expiresUnix)
		}
		if got := accountSnapshotMark(input); got != original.Sum64() {
			t.Fatalf("account mark for %q = %x, want %x", input.key, got, original.Sum64())
		}
	}
	for _, state := range [][]byte{nil, {}, []byte(`{"version":1,"affects":[]}`)} {
		original := fnv.New64a()
		fmt.Fprintf(original, "%s\x00%t\x00", "character", state == nil)
		_, _ = original.Write(state)
		if got := stateMark("character", state); got != original.Sum64() {
			t.Fatalf("state mark for %#v = %x, want %x", state, got, original.Sum64())
		}
	}
}

func TestUnchangedMarkDoesNotCrossLeaseSessions(t *testing.T) {
	st := &PostgresStore{}
	account := &accountSnapshot{key: "account", leaseSession: 1, characters: []postgresCharacter{{uid: "character"}}}
	snapshots := []*accountSnapshot{account}
	st.rememberUnchanged(snapshots, "character", nil)
	if !st.unchangedBatch(snapshots, "character", nil) {
		t.Fatal("the same lease lost its confirmed mark")
	}
	account.leaseSession = 2
	if st.unchangedBatch(snapshots, "character", nil) {
		t.Fatal("the new lease reused another session's mark")
	}
	st.rememberUnchanged(snapshots, "character", nil)
	if !st.unchangedBatch(snapshots, "character", nil) {
		t.Fatal("the new lease did not use its own confirmed mark")
	}
}

func storedGold(t *testing.T, st *PostgresStore, name string) uint32 {
	t.Helper()
	acc, err := st.LoadAccount(name)
	if err != nil {
		t.Fatal(err)
	}
	return acc.Chars[0].Gold
}

// W7/P2: an unchanged player-state batch skips its transaction, but never
// after another write of the same account and never more than 19 times.
func TestUnchangedPlayerStateBatchSkipsOnlyKnownDurableContent(t *testing.T) {
	st, accounts := criticalAccountsPostgresFixture(t)
	owner := accounts[0]
	owner.PersistenceLeaseSession = 1
	uid := owner.Chars[0].UID
	if uid == "" {
		t.Fatal("fixture character has no UID")
	}
	state := &model.CharState{Version: model.CharStateVersion, SpecialCoins: map[string]uint32{"fame": 3}}
	skipped := func(save func() error) bool {
		t.Helper()
		before := metricPostgresUnchangedSkipped.Value()
		if err := save(); err != nil {
			t.Fatal(err)
		}
		return metricPostgresUnchangedSkipped.Value() > before
	}
	batch := func(gold uint32) func() error {
		return func() error {
			owner.Chars[0].Gold = gold
			return st.SavePlayerStateBatch(nil, uid, state, owner)
		}
	}
	if skipped(batch(10)) {
		t.Fatal("the first write was skipped")
	}
	if !skipped(batch(10)) {
		t.Fatal("an identical batch was written again")
	}
	if skipped(batch(11)) || storedGold(t, st, owner.Name) != 11 {
		t.Fatal("a changed batch was skipped")
	}
	// Another write changes the durable row; the next batch must be written
	// even though it equals the last batch mark.
	owner.Chars[0].Gold = 99
	if err := st.SaveCriticalAccounts(owner); err != nil {
		t.Fatal(err)
	}
	if skipped(batch(11)) || storedGold(t, st, owner.Name) != 11 {
		t.Fatal("a batch after another committed write was skipped")
	}
	for range unchangedMaxSkips {
		if !skipped(batch(11)) {
			t.Fatal("an unchanged batch was written before the skip bound")
		}
	}
	if skipped(batch(11)) {
		t.Fatal("the skip bound did not force a write")
	}
	var payload []byte
	key, _ := postgresUUID(uid)
	if err := st.pool.QueryRow(context.Background(), `SELECT payload FROM character_states WHERE character_uid=$1`, key).Scan(&payload); err != nil || len(payload) == 0 {
		t.Fatalf("sidecar not durable: %v", err)
	}
}

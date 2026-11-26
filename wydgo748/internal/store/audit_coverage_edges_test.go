package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"wydgo/internal/model"
)

func newClosedPoolForTest(t *testing.T) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig("postgres://test:test@127.0.0.1:5432/wyd")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	pool.Close()
	return pool
}

func TestPrepareAccountCharacterUIDsCoversNormalizationAndErrors(t *testing.T) {
	if _, err := prepareAccountCharacterUIDs(nil); err == nil {
		t.Fatal("expected error for nil account")
	}

	uid1, err := model.NewCharacterUID()
	if err != nil {
		t.Fatal(err)
	}
	mortalUID, err := model.NewCharacterUID()
	if err != nil {
		t.Fatal(err)
	}

	acc := &model.Account{
		Name: "archowner",
		Chars: []model.Char{
			{}, // empty slot skipped
			{
				Name:          "HeroArch",
				UID:           strings.ToUpper(uid1),
				ArchMortalUID: strings.ToUpper(mortalUID),
			},
			{
				Name: "FreshMortal",
				UID:  "",
			},
		},
	}
	changed, err := prepareAccountCharacterUIDs(acc)
	if err != nil {
		t.Fatalf("prepareAccountCharacterUIDs failed: %v", err)
	}
	if changed != 3 || acc.Chars[1].UID != uid1 || acc.Chars[1].ArchMortalUID != mortalUID || acc.Chars[2].UID == "" {
		t.Fatalf("unexpected normalization result: changed=%d char1=%+v char2=%+v", changed, acc.Chars[1], acc.Chars[2])
	}

	dupAcc := &model.Account{
		Name: "dupowner",
		Chars: []model.Char{
			{Name: "One", UID: uid1},
			{Name: "Two", UID: uid1},
		},
	}
	if _, err := prepareAccountCharacterUIDs(dupAcc); err == nil || !strings.Contains(err.Error(), "duplicado") {
		t.Fatalf("expected duplicate character UID error, got %v", err)
	}

	badUIDAcc := &model.Account{
		Name:  "baduid",
		Chars: []model.Char{{Name: "Bad", UID: "not-a-uuid"}},
	}
	if _, err := prepareAccountCharacterUIDs(badUIDAcc); err == nil {
		t.Fatal("expected invalid character UID error")
	}

	badOriginAcc := &model.Account{
		Name:  "badorigin",
		Chars: []model.Char{{Name: "BadArch", UID: uid1, ArchMortalUID: "not-a-uuid"}},
	}
	if _, err := prepareAccountCharacterUIDs(badOriginAcc); err == nil {
		t.Fatal("expected invalid ArchMortalUID error")
	}
}

func TestCharStateAndJSONStoreEdgePaths(t *testing.T) {
	t.Run("visitAccountItemRefs nil and early yield termination", func(t *testing.T) {
		visitAccountItemRefs(nil, func(accountItemRef) bool {
			t.Fatal("nil account must not yield items")
			return false
		})

		acc := &model.Account{
			Name: "yieldstop",
			Chars: []model.Char{{
				Name:  "StopChar",
				Equip: [16]model.Item{{Index: 10}, {Index: 11}},
				Inv:   [64]model.Item{{Index: 20}, {Index: 21}},
			}},
		}
		acc.Cargo[0] = model.Item{Index: 30}
		acc.Cargo[1] = model.Item{Index: 31}

		count := 0
		visitAccountItemRefs(acc, func(accountItemRef) bool {
			count++
			return false // stop on first equip item
		})
		if count != 1 {
			t.Fatalf("expected early stop on equip at 1 item, got %d", count)
		}

		count = 0
		visitAccountItemRefs(acc, func(accountItemRef) bool {
			count++
			return count < 3 // stop on first inv item
		})
		if count != 3 {
			t.Fatalf("expected early stop on inv at 3 items, got %d", count)
		}

		count = 0
		visitAccountItemRefs(acc, func(accountItemRef) bool {
			count++
			return count < 5 // stop on first cargo item
		})
		if count != 5 {
			t.Fatalf("expected early stop on cargo at 5 items, got %d", count)
		}
	})

	t.Run("migrateNamedCharStates and charstate error edges", func(t *testing.T) {
		base := t.TempDir()
		s := &JSONStore{dir: filepath.Join(base, "accounts"), charStateDir: ""}
		if err := s.migrateNamedCharStates(nil); err != nil {
			t.Fatalf("nil account migration failed: %v", err)
		}
		if err := s.SaveCharState("uid1", nil); err == nil {
			t.Fatal("expected error when charStateDir is empty")
		}
		if _, err := s.LoadCharState("uid1"); err == nil {
			t.Fatal("expected error when charStateDir is empty")
		}

		// Point charStateDir at an existing regular file so MkdirAll fails during migration.
		blockerFile := filepath.Join(base, "blocker-file")
		if err := os.WriteFile(blockerFile, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		uid, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}

		stateDir := filepath.Join(base, "charstate")
		if err := os.MkdirAll(stateDir, 0o755); err != nil {
			t.Fatal(err)
		}
		s.charStateDir = stateDir
		if err := os.WriteFile(filepath.Join(stateDir, "LegacyHero.json"), []byte(`{"version":1}`), 0o644); err != nil {
			t.Fatal(err)
		}
		// Force Rename failure by making destination a non-empty directory.
		destPath := filepath.Join(stateDir, uid+".json")
		if err := os.MkdirAll(filepath.Join(destPath, "nested"), 0o755); err != nil {
			t.Fatal(err)
		}
		// Note: os.Stat(destPath) == nil skips migration when current already exists; remove it to test MkdirAll/Rename.
		if err := os.RemoveAll(destPath); err != nil {
			t.Fatal(err)
		}
		if err := s.migrateNamedCharStates(&model.Account{
			Name:  "acc",
			Chars: []model.Char{{Name: "LegacyHero", UID: uid}, {Name: "../bad", UID: uid}},
		}); err != nil {
			t.Fatalf("valid migration failed: %v", err)
		}
		if _, err := os.Stat(destPath); err != nil {
			t.Fatalf("expected migrated charstate at %s: %v", destPath, err)
		}

		if err := s.SaveCharState("../bad", nil); err == nil {
			t.Fatal("expected unsafe UID error")
		}
		if err := s.SaveCharStateAsync("../bad", nil); err == nil {
			t.Fatal("expected unsafe UID error on async save")
		}
		if _, err := s.LoadCharState("../bad"); err == nil {
			t.Fatal("expected unsafe UID error on load")
		}

		// Trailing JSON and invalid version on LoadCharState.
		if err := os.WriteFile(filepath.Join(stateDir, "trailing.json"), []byte(`{"version":1}{}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := s.LoadCharState("trailing"); err == nil || !strings.Contains(err.Error(), "conteudo JSON adicional") {
			t.Fatalf("expected trailing JSON error, got %v", err)
		}
		if err := os.WriteFile(filepath.Join(stateDir, "badver.json"), []byte(`{"version":999}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := s.LoadCharState("badver"); err == nil || !strings.Contains(err.Error(), "versao") {
			t.Fatalf("expected version mismatch error, got %v", err)
		}
	})

	t.Run("JSONStore missing directory, initErr propagation, and queue closure", func(t *testing.T) {
		missingDir := filepath.Join(t.TempDir(), "does-not-exist")
		s := NewJSONStore(missingDir)
		t.Cleanup(s.Flush)

		loopStore := &JSONStore{writeQueue: make(chan writeJob)}
		close(loopStore.writeQueue)
		loopStore.persistLoop() // exercises persistLoop clean return on closed channel

		names, err := s.CharacterNames()
		if err != nil || len(names) != 0 {
			t.Fatalf("CharacterNames on missing dir = (%v, %v)", names, err)
		}
		exists, err := s.AccountNameExists("nobody")
		if err != nil || exists {
			t.Fatalf("AccountNameExists on missing dir = (%v, %v)", exists, err)
		}
		state, err := s.LoadInstanceState()
		if err != nil || state.Version != model.InstanceStateVersion {
			t.Fatalf("LoadInstanceState on missing file = (%+v, %v)", state, err)
		}

		// Synchronous fallback when writeQueue == nil.
		nilQueueStore := &JSONStore{dir: missingDir}
		ran := false
		nilQueueStore.enqueueAsyncWrite("k", func() { ran = true })
		done := make(chan struct{})
		nilQueueStore.enqueueWrite(writeJob{done: done})
		<-done
		if !ran {
			t.Fatal("expected immediate execution when writeQueue is nil")
		}

		// Trailing JSON in decodeAccountJSON.
		validRaw, err := json.Marshal(&model.Account{Name: "a", PasswordHash: "h"})
		if err != nil {
			t.Fatal(err)
		}
		var decoded model.Account
		if err := decodeAccountJSON(append(append([]byte(nil), validRaw...), []byte(" {}")...), &decoded); err == nil || !strings.Contains(err.Error(), "adicional") {
			t.Fatalf("expected trailing JSON error, got %v", err)
		}
		if err := decodeAccountJSON(append(append([]byte(nil), validRaw...), []byte(" bad")...), &decoded); err == nil {
			t.Fatal("expected syntax error on trailing garbage")
		}

		// Propagate initErr across public store methods.
		boom := errors.New("boot recovery failed")
		poisoned := &JSONStore{dir: missingDir, initErr: boom}
		if _, err := poisoned.LoadAccount("a"); !errors.Is(err, boom) {
			t.Fatalf("LoadAccount initErr = %v", err)
		}
		if err := poisoned.SaveAccount(&model.Account{Name: "a", PasswordHash: "h"}); !errors.Is(err, boom) {
			t.Fatalf("SaveAccount initErr = %v", err)
		}
		if err := poisoned.SaveAccountAsync(&model.Account{Name: "a", PasswordHash: "h"}); !errors.Is(err, boom) {
			t.Fatalf("SaveAccountAsync initErr = %v", err)
		}
		if err := poisoned.SaveAccounts(&model.Account{Name: "a", PasswordHash: "h"}); !errors.Is(err, boom) {
			t.Fatalf("SaveAccounts initErr = %v", err)
		}
		if _, err := poisoned.LoadGuilds(); !errors.Is(err, boom) {
			t.Fatalf("LoadGuilds initErr = %v", err)
		}
		if _, err := poisoned.LoadInstanceState(); !errors.Is(err, boom) {
			t.Fatalf("LoadInstanceState initErr = %v", err)
		}
		if err := poisoned.SaveInstanceState(nil); !errors.Is(err, boom) {
			t.Fatalf("SaveInstanceState initErr = %v", err)
		}
	})
}

func TestValidatePremiumEntriesAndLoadtestValidation(t *testing.T) {
	tooMany := make([]PremiumCatalogEntry, PremiumCatalogSlots+1)
	if err := ValidatePremiumEntries(tooMany); err == nil || !strings.Contains(err.Error(), "maximum") {
		t.Fatalf("expected maximum entries error, got %v", err)
	}

	roStore := &PostgresStore{readOnly: true}
	if _, err := roStore.ResetLoadtestAccounts(context.Background(), "bot"); err == nil {
		t.Fatal("expected read-only error from ResetLoadtestAccounts")
	}
	closedStore := &PostgresStore{pool: newClosedPoolForTest(t)}
	for _, badPrefix := range []string{"", "a", "admin", "bot1", "botabcdef"} {
		if _, err := closedStore.ResetLoadtestAccounts(context.Background(), badPrefix); err == nil {
			t.Fatalf("expected invalid prefix error for %q", badPrefix)
		}
	}
	if _, err := closedStore.ResetLoadtestAccounts(nil, "bot"); err == nil {
		t.Fatal("expected pool error on nil ctx with closed pool")
	}
}

func TestPostgresHelpersFencesAndAggregateNormalizers(t *testing.T) {
	t.Run("accountSnapshotMark includes mortalUID and unchanged fences", func(t *testing.T) {
		mortalCharUID, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}
		archCharUID, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}
		acc := &model.Account{
			Name:         "markarch",
			PasswordHash: "hash",
			Chars: []model.Char{{
				UID:           archCharUID,
				Name:          "ArchHero",
				Evolution:     "arch",
				ArchMortalUID: mortalCharUID,
				Score:         &model.Score{Version: model.ScoreVersion},
				Inv:           [64]model.Item{{Index: 412}},
			}},
		}
		snap, err := snapshotAccount(acc)
		if err != nil {
			t.Fatal(err)
		}
		markA := accountSnapshotMark(snap)
		snap.characters[0].mortalUID = nil
		markB := accountSnapshotMark(snap)
		if markA == markB {
			t.Fatal("expected mortalUID presence to alter accountSnapshotMark")
		}

		ps := &PostgresStore{}
		ps.orderCharStates(0, archCharUID)
		ps.orderCharStates(1)
		if ps.latestStateSeq != nil {
			t.Fatal("expected no state sequence allocation on zero seq or empty uids")
		}
		ps.orderCharStates(5, "", archCharUID)
		if ps.latestStateSeq[archCharUID] != 5 {
			t.Fatalf("expected latestStateSeq=5, got %d", ps.latestStateSeq[archCharUID])
		}
		if _, err := postgresStateFenceKey(""); err == nil {
			t.Fatal("expected error on empty charstate UID")
		}
		if _, err := postgresStateFenceKey("invalid-uid"); err == nil {
			t.Fatal("expected error on malformed charstate UID")
		}
		gotKey, err := postgresStateFenceKey(strings.ToUpper(archCharUID))
		if err != nil || gotKey != archCharUID {
			t.Fatalf("postgresStateFenceKey = (%q, %v), want %q", gotKey, err, archCharUID)
		}
	})

	t.Run("equalGuildRegistries and normalizeInstanceState / equalInstanceStates", func(t *testing.T) {
		regA := &model.GuildRegistry{
			Version: model.GuildRegistryVersion,
			Guilds: []model.Guild{
				{ID: 2, Name: "Two"},
				{ID: 1, Name: "One"},
			},
		}
		regB := &model.GuildRegistry{
			Version: model.GuildRegistryVersion,
			Guilds: []model.Guild{
				{ID: 1, Name: "One"},
				{ID: 2, Name: "Two"},
			},
		}
		if !equalGuildRegistries(regA, regB) {
			t.Fatal("expected guild registries with reordered IDs to compare equal")
		}
		if !equalGuildRegistries(&model.GuildRegistry{Version: model.GuildRegistryVersion}, &model.GuildRegistry{Version: model.GuildRegistryVersion, Guilds: []model.Guild{}}) {
			t.Fatal("expected nil and empty Guilds slices to compare equal")
		}

		nilNorm := normalizeInstanceState(nil)
		if nilNorm == nil || nilNorm.Version != model.InstanceStateVersion {
			t.Fatalf("normalizeInstanceState(nil) = %+v", nilNorm)
		}

		t1 := time.Now().UTC().Truncate(time.Second)
		t2 := time.Unix(t1.Unix(), 0).UTC()
		stateA := &model.InstanceStateSnapshot{
			Version:            model.InstanceStateVersion,
			NightmarePartyRuns: map[string]int{"p1": 2},
			Instances: []model.InstanceRuntimeState{
				{RuntimeID: "b", HardDeadline: t1},
				{RuntimeID: "a", HardDeadline: t1},
			},
			Channels: map[byte]*model.InstanceStateSnapshot{
				1: {Version: model.InstanceStateVersion, GamblePool: 999}, // channel 1 ignored in Channels map
				2: nil,                                                    // nil ignored
				3: {Version: model.InstanceStateVersion},                  // empty ignored
				4: {
					Version:    model.InstanceStateVersion,
					GamblePool: 50,
					Instances: []model.InstanceRuntimeState{
						{RuntimeID: "z"},
						{RuntimeID: "m"},
					},
				},
			},
		}
		stateB := &model.InstanceStateSnapshot{
			Version:            model.InstanceStateVersion,
			NightmarePartyRuns: map[string]int{"p1": 2},
			Instances: []model.InstanceRuntimeState{
				{RuntimeID: "a", HardDeadline: t2},
				{RuntimeID: "b", HardDeadline: t2},
			},
			Channels: map[byte]*model.InstanceStateSnapshot{
				4: {
					Version:    model.InstanceStateVersion,
					GamblePool: 50,
					Instances: []model.InstanceRuntimeState{
						{RuntimeID: "m"},
						{RuntimeID: "z"},
					},
				},
			},
		}
		if !equalInstanceStates(stateA, stateB) {
			t.Fatal("expected equivalent multi-channel instance snapshots to compare equal")
		}
	})
}

type leaseFenceRowsStub struct {
	pgx.Rows
	entries []struct {
		owner string
		alive bool
	}
	idx     int
	scanErr error
	rowsErr error
}

func (r *leaseFenceRowsStub) Close()     {}
func (r *leaseFenceRowsStub) Err() error { return r.rowsErr }
func (r *leaseFenceRowsStub) Next() bool {
	if r.idx >= len(r.entries) {
		return false
	}
	r.idx++
	return true
}
func (r *leaseFenceRowsStub) Scan(dest ...any) error {
	if r.scanErr != nil {
		return r.scanErr
	}
	e := r.entries[r.idx-1]
	*dest[0].(*string) = e.owner
	*dest[1].(*bool) = e.alive
	return nil
}

func TestPersistAccountSnapshotsDonateAndNPCDefinitionValidationEdges(t *testing.T) {
	t.Run("persistAccountSnapshots lease fence errors and fencing", func(t *testing.T) {
		acc := postgresTestAccount("fencedacc", "FencedHero", model.Item{Index: 412})
		snap, err := snapshotAccount(acc)
		if err != nil {
			t.Fatal(err)
		}
		st := &PostgresStore{}
		proc := "game/p1"
		st.leaseProcess.Store(&proc)

		// 1. Query error.
		txQueryErr := &accountSnapshotWriterTx{
			queryFunc: func(string, ...any) (pgx.Rows, error) {
				return nil, errors.New("lease share query failed")
			},
		}
		if err := st.persistAccountSnapshots(context.Background(), txQueryErr, []*accountSnapshot{snap}, false); err == nil || !strings.Contains(err.Error(), "lease share query failed") {
			t.Fatalf("expected query error, got %v", err)
		}

		// 2. Scan error.
		txScanErr := &accountSnapshotWriterTx{
			queryFunc: func(string, ...any) (pgx.Rows, error) {
				return &leaseFenceRowsStub{
					entries: []struct {
						owner string
						alive bool
					}{{owner: "game/p2", alive: true}},
					scanErr: errors.New("lease scan failed"),
				}, nil
			},
		}
		if err := st.persistAccountSnapshots(context.Background(), txScanErr, []*accountSnapshot{snap}, false); err == nil || !strings.Contains(err.Error(), "lease scan failed") {
			t.Fatalf("expected scan error, got %v", err)
		}

		// 3. Rows.Err() failure.
		txRowsErr := &accountSnapshotWriterTx{
			queryFunc: func(string, ...any) (pgx.Rows, error) {
				return &leaseFenceRowsStub{rowsErr: errors.New("lease rows iteration failed")}, nil
			},
		}
		if err := st.persistAccountSnapshots(context.Background(), txRowsErr, []*accountSnapshot{snap}, false); err == nil || !strings.Contains(err.Error(), "lease rows iteration failed") {
			t.Fatalf("expected rows.Err failure, got %v", err)
		}

		// 4. Live foreign owner fences the write with ErrAccountLeaseFenced.
		txFenced := &accountSnapshotWriterTx{
			queryFunc: func(string, ...any) (pgx.Rows, error) {
				return &leaseFenceRowsStub{
					entries: []struct {
						owner string
						alive bool
					}{{owner: "game/p2", alive: true}},
				}, nil
			},
		}
		if err := st.persistAccountSnapshots(context.Background(), txFenced, []*accountSnapshot{snap}, false); !errors.Is(err, ErrAccountLeaseFenced) {
			t.Fatalf("expected ErrAccountLeaseFenced, got %v", err)
		}
	})

	t.Run("PendingDonateCredits, SaveDonateAccount, and SaveNPCDefinitions guards", func(t *testing.T) {
		closed := &PostgresStore{pool: newClosedPoolForTest(t)}
		if credits, err := closed.PendingDonateCredits(context.Background(), nil, 10); err != nil || credits != nil {
			t.Fatalf("empty accounts PendingDonateCredits = (%v, %v)", credits, err)
		}
		if credits, err := closed.PendingDonateCredits(context.Background(), []string{"acc"}, 0); err != nil || credits != nil {
			t.Fatalf("zero limit PendingDonateCredits = (%v, %v)", credits, err)
		}
		if _, err := closed.PendingDonateCredits(context.Background(), []string{"acc"}, 5); err == nil {
			t.Fatal("expected closed pool error from PendingDonateCredits")
		}

		ro := &PostgresStore{readOnly: true}
		if err := ro.SaveDonateAccount(&model.Account{Name: "acc", PasswordHash: "h"}, nil, nil); err == nil || !IsWriteRejected(err) {
			t.Fatalf("expected certified read-only rejection from SaveDonateAccount, got %v", err)
		}
		if err := closed.SaveDonateAccount(nil, nil, nil); err == nil || !IsWriteRejected(err) {
			t.Fatalf("expected certified nil-account rejection from SaveDonateAccount, got %v", err)
		}

		if _, err := ro.SaveNPCDefinitions(context.Background(), []NPCDefinitionUpdate{{Channel: 1, Name: "Shop", ExpectedVersion: 1, RestoreSource: true}}, "admin", "valid reason"); err == nil || !strings.Contains(err.Error(), "read-only") {
			t.Fatalf("expected read-only error from SaveNPCDefinitions, got %v", err)
		}
		if _, err := closed.SaveNPCDefinitions(context.Background(), nil, "admin", "valid reason"); err == nil {
			t.Fatal("expected empty batch rejection")
		}
		if _, err := closed.SaveNPCDefinitions(context.Background(), []NPCDefinitionUpdate{{
			Channel:         1,
			Name:            "Shop",
			ExpectedVersion: 1,
			RestoreSource:   true,
			Definition:      json.RawMessage(`{"name":"Shop"}`),
		}}, "admin", "valid reason"); err == nil || !strings.Contains(err.Error(), "restore cannot include a definition") {
			t.Fatalf("expected restore+definition error, got %v", err)
		}
		if _, err := closed.SaveNPCDefinitions(context.Background(), []NPCDefinitionUpdate{
			{Channel: 2, Name: "Shop", ExpectedVersion: 1, Definition: json.RawMessage(`{"name":"Shop"}`)},
			{Channel: 1, Name: "Other", ExpectedVersion: 1, Definition: json.RawMessage(`{"name":"Mismatch"}`)},
		}, "admin", "valid reason"); err == nil || !strings.Contains(err.Error(), "does not match") {
			t.Fatalf("expected mismatched NPC name error, got %v", err)
		}
		if _, err := closed.LoadNPCDefinitions(context.Background(), 1); err == nil {
			t.Fatal("expected closed pool error from LoadNPCDefinitions")
		}
	})
}

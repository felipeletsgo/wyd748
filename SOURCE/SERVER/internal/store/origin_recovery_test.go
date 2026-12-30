package store

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"wydgo/internal/model"
)

func legacyOriginAccount() *model.Account {
	const origin = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const source = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const seal = "cccccccccccccccccccccccccccccccc"
	a := postgresTestAccount("origin85", "Mortal85", model.NewCelestialSeal(seal, 7))
	a.Chars[0].UID = origin
	a.Chars[0].Score.Level = 345
	arch := validStoredChar("Arch85", 920)
	arch.UID = "dddddddddddddddddddddddddddddddd"
	arch.Evolution = "arch"
	arch.ArchMortalUID = origin
	arch.ArchMortalLevel = 345
	a.Chars = append(a.Chars, arch)
	ch := validStoredChar("Stored85", 0)
	ch.UID, ch.Evolution, ch.ArchMortalLevel = source, "celestial", 321
	a.CelestialCapsules = []model.CelestialCapsule{{ID: 7, ItemUID: seal, SourceUID: source, Character: ch}}
	return a
}

func TestSnapshotRepairsOnlyTheStaleOrigin(t *testing.T) {
	a := legacyOriginAccount()
	clean, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	a.CelestialCapsules[0].Character.ArchMortalUID = a.Chars[0].UID
	if got := reloadedAccount(t, a); got.CelestialCapsules[0].Character.ArchMortalUID != "" {
		t.Fatal("the save kept a stale origin")
	}
	if encoded, err := json.Marshal(a); err != nil || string(encoded) != string(clean) {
		t.Fatal("the origin repair changed other account data")
	}
	a.Chars[1].ArchMortalUID = "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	a.CelestialCapsules[0].Character.ArchMortalUID = a.Chars[1].UID
	got := reloadedAccount(t, a)
	if got.NormalizeArchOrigins() || got.Chars[1].ArchMortalLevel != 345 || got.CelestialCapsules[0].Character.ArchMortalLevel != 321 {
		t.Fatal("the repair is not durable")
	}
}

func TestStoredOriginRepairAfterRejectedBatch(t *testing.T) {
	st, others := criticalAccountsPostgresFixture(t)
	a := legacyOriginAccount()
	if err := st.CreateAccount(a); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	defer st.pool.Exec(ctx, "DELETE FROM accounts WHERE name_key=$1", a.Name)
	foreign := others[0].Chars[0].UID
	arch := &a.Chars[1]
	original := arch.ArchMortalUID
	// Recreate an older payload and a cross-account SQL link independently.
	arch.ArchMortalUID = strings.ToUpper(original)
	arch.ArchMortalLevel = 10
	a.CelestialCapsules[0].Character.ArchMortalUID = foreign
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.pool.Exec(ctx, "UPDATE accounts SET payload=$1 WHERE name_key=$2", raw, a.Name); err != nil {
		t.Fatal(err)
	}
	if _, err = st.pool.Exec(ctx, "UPDATE characters SET mortal_uid=$1::text::uuid WHERE account_key=$2 AND slot=1", foreign, a.Name); err != nil {
		t.Fatal(err)
	}
	check := func(origin string, level uint32, capsule, sqlUID string) *model.Account {
		t.Helper()
		got, e := st.LoadAccount(a.Name)
		if e != nil || got == nil {
			t.Fatalf("readback %v", e)
		}
		var id string
		e = st.pool.QueryRow(ctx, "SELECT replace(mortal_uid::text,'-','') FROM characters WHERE account_key=$1 AND slot=1", a.Name).Scan(&id)
		stored := got.CelestialCapsules[0]
		if e != nil || id != sqlUID || got.Chars[1].ArchMortalUID != origin || got.Chars[1].ArchMortalLevel != level || got.Chars[1].Gold != 920 || stored.Character.ArchMortalUID != capsule || stored.Character.ArchMortalLevel != 321 || stored.ItemUID != a.Chars[0].Inv[0].UID || got.Chars[0].Inv[0] != a.Chars[0].Inv[0] {
			t.Fatalf("inconsistent repair %v", e)
		}
		return got
	}
	stale := check(strings.ToUpper(original), 10, foreign, foreign)
	stale.Cargo[0] = others[2].Chars[0].Inv[0]
	if err = st.SaveCriticalAccounts(stale, others[1]); !IsWriteRejected(err) {
		t.Fatalf("expected certified rollback: %v", err)
	}
	stale = check(strings.ToUpper(original), 10, foreign, foreign)
	if err = st.SaveCriticalAccounts(stale, others[1]); err != nil {
		t.Fatal(err)
	}
	check(original, 345, "", original)
}

func TestIndependentOriginRepairsDuringSave(t *testing.T) {
	st, group := criticalAccountsPostgresFixture(t)
	a, b := group[0], group[1]
	for _, owner := range group[:2] {
		owner.Chars[0].Evolution = "arch"
		owner.Chars[0].ArchMortalLevel = 338
	}
	a.Chars[0].ArchMortalUID = b.Chars[0].UID
	b.Chars[0].ArchMortalUID = a.Chars[0].UID
	a.CargoGold, b.CargoGold = 175, 325
	start, done := make(chan struct{}), make(chan error, 2)
	for _, owner := range group[:2] {
		go func(p *model.Account) { <-start; done <- st.SaveCriticalAccounts(p) }(owner)
	}
	close(start)
	x, y := <-done, <-done
	if x != nil || y != nil {
		t.Fatalf("independent writes: %v %v", x, y)
	}
	for _, owner := range group[:2] {
		p, e := st.LoadAccount(owner.Name)
		if e != nil || p == nil || p.CargoGold != owner.CargoGold || p.Chars[0].ArchMortalLevel != 338 || p.Chars[0].ArchMortalUID != "" {
			t.Fatalf("invalid detached state %v", e)
		}
		var detached bool
		if e = st.pool.QueryRow(context.Background(), "SELECT mortal_uid IS NULL FROM characters WHERE account_key=lower($1) AND slot=0", owner.Name).Scan(&detached); e != nil || !detached {
			t.Fatalf("retained foreign origin %v", e)
		}
	}
}

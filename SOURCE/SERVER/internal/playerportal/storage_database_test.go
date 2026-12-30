package playerportal

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"wydgo/internal/disposabledb/dbtest"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestStorageDatabaseReadsIsolatedAccountSnapshots(t *testing.T) {
	address := dbtest.Schema(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tables, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: address, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	tables.Close()
	pool := dbtest.Pool(t, address, 2)
	db := &Database{pool: pool}
	created := &model.Account{Name: "PortalCreated", PasswordHash: "opaque-test-hash", Chars: []model.Char{}}
	if err := db.CreateAccount(nil); err == nil {
		t.Fatal("nil registration was persisted")
	}
	if err := db.CreateAccount(&model.Account{Name: "PortalCreated", PasswordHash: "opaque-test-hash", Chars: []model.Char{{Name: "Knight"}}}); err == nil {
		t.Fatal("non-empty registration was persisted")
	}
	if err := db.CreateAccount(created); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateAccount(created); !errors.Is(err, store.ErrAccountExists) {
		t.Fatalf("duplicate registration error=%v", err)
	}
	profile, err := db.Profile(ctx, "PORTALCREATED")
	if err != nil || profile.Username != created.Name || profile.Donate != 0 || profile.Characters == nil || len(profile.Characters) != 0 || profile.CreatedAt.IsZero() || profile.AsOf.Before(profile.CreatedAt) {
		t.Fatalf("new-account profile=%+v err=%v", profile, err)
	}
	if _, err := db.Profile(ctx, "Missing"); err == nil {
		t.Fatal("missing account produced a profile")
	}
	asOf := time.Date(2026, 11, 11, 12, 30, 0, 123000, time.UTC)
	payload := `{"name":"PortalStorage","cargoGold":4000000000,"cargo":[{"index":413,"eff":[43,9,61,8,0,0]},{"index":0}],"chars":[{"name":"Knight","score":{},"inv":[{"index":412,"eff":[61,7,0,0,0,0]},{"index":0}]}]}`
	if _, err := pool.Exec(ctx, "INSERT INTO accounts(name_key,payload,updated_at) VALUES('portalstorage',$1::jsonb,$2)", payload, asOf); err != nil {
		t.Fatal(err)
	}

	inventory, err := db.Inventory(ctx, "PORTALSTORAGE", 0)
	if err != nil {
		t.Fatal(err)
	}
	if inventory.Capacity != model.PlayerCarrySlots || inventory.CharacterSlot == nil || *inventory.CharacterSlot != 0 ||
		!inventory.AsOf.Equal(asOf) || len(inventory.Items) != 1 || inventory.Items[0] != (StoredItem{Slot: 0, ItemID: 412, Effects: [6]byte{61, 7}}) {
		t.Fatalf("inventory projection=%+v", inventory)
	}

	cargo, err := db.Cargo(ctx, "PortalStorage")
	if err != nil {
		t.Fatal(err)
	}
	if cargo.Capacity != model.PlayerCargoSlots || cargo.Gold == nil || *cargo.Gold != 4000000000 ||
		!cargo.AsOf.Equal(asOf) || len(cargo.Items) != 1 || cargo.Items[0] != (StoredItem{Slot: 0, ItemID: 413, Effects: [6]byte{43, 9, 61, 8}}) {
		t.Fatalf("cargo projection=%+v", cargo)
	}
	if _, err := db.Inventory(ctx, "PortalStorage", -1); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("negative slot error=%v", err)
	}
	if _, err := db.Inventory(ctx, "Missing", 0); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing inventory error=%v", err)
	}
	if _, err := db.Cargo(ctx, "Missing"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing cargo error=%v", err)
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if _, err := db.Cargo(cancelled, "PortalStorage"); err == nil {
		t.Fatal("cancelled storage read succeeded")
	}
}

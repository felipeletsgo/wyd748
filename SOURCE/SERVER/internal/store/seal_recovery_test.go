package store

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"wydgo/internal/model"
)

func TestOfflineLegacySealRecovery(t *testing.T) {
	dsn := os.Getenv("WYD_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated test database")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	schema := fmt.Sprintf("seal_recovery_%x", time.Now().UnixNano())
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+identifier+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	isolated, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	query := isolated.Query()
	query.Set("search_path", schema)
	isolated.RawQuery = query.Encode()
	st, err := NewPostgresStore(ctx, PostgresConfig{URL: isolated.String(), MaxConns: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	other := postgresTestAccount("sealpeer", "SealPeer", model.Item{Index: 4011})
	if err := st.CreateAccount(other); err != nil {
		t.Fatal(err)
	}
	owner := legacyOriginAccount()
	owner.CargoGold = 50
	owner.Cargo[0] = model.Item{Index: 3914}
	ch := &owner.CelestialCapsules[0].Character
	ch.Equip[0], ch.Equip[model.CapeSlot] = model.Item{Index: 21}, model.Item{Index: 747}
	ch.Equip[2] = model.Item{Index: 412, Eff: [6]byte{61, 5, 111, 1}}
	ch.Inv[3] = model.Item{Index: 3914, ActivatedUnix: 100, ExpiresUnix: 300, PausedUnix: 200}
	ch.Gold = 900
	// Timed items already have a UID when sealed.
	ch.Inv[3].UID, err = model.NewItemUID()
	if err != nil {
		t.Fatal(err)
	}
	if err = st.CreateAccount(owner); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := st.pool.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	defer exec("DELETE FROM accounts WHERE name_key=$1", owner.Name)
	conn, err := st.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	run := func(token string) (SealRecovery, error) {
		return RecoverLegacySeal(ctx, conn.Conn(), owner.Name, 7, token)
	}
	load := func() *model.Account {
		t.Helper()
		got, e := st.LoadAccount(owner.Name)
		if e != nil || got == nil {
			t.Fatalf("load recovered account: %v", e)
		}
		return got
	}
	before := load()
	beforeCapsule := before.CelestialCapsules[0]
	asset := beforeCapsule.Character.Equip[2]
	assertLedger := func(item model.Item, want string) {
		t.Helper()
		var account, location string
		err := st.pool.QueryRow(ctx, "SELECT account_key,location FROM item_instances WHERE uid=$1::text::uuid", item.UID).Scan(&account, &location)
		if err != nil || account != owner.Name || location != want {
			t.Fatalf("asset identity or location changed unexpectedly: %s, %s, %v", account, location, err)
		}
	}
	assertUnchanged := func() {
		t.Helper()
		if got := load(); !reflect.DeepEqual(got, before) {
			t.Fatal("preview or failed apply changed account state")
		}
		assertLedger(asset, "capsule[7]/equip[2]")
	}
	preview := func() SealRecovery {
		t.Helper()
		report, e := run("")
		if e != nil || report.Items != 2 || report.Gold != 900 || len(report.Digest) != 64 {
			t.Fatalf("unexpected preview %+v: %v", report, e)
		}
		return report
	}
	refuse := func(token string) {
		t.Helper()
		if _, e := run(token); e == nil {
			t.Fatal("expected recovery refusal")
		}
	}
	stamp := preview().Digest
	assertUnchanged()
	if _, err = RecoverLegacySeal(ctx, conn.Conn(), other.Name, 7, ""); err == nil {
		t.Fatal("another account obtained the seal preview")
	}
	exec("INSERT INTO game_processes(process) VALUES('seal-recovery-fixture')")
	defer exec("DELETE FROM game_processes WHERE process='seal-recovery-fixture'")
	refuse(stamp)
	exec("DELETE FROM game_processes WHERE process='seal-recovery-fixture'")
	exec("UPDATE accounts SET version=version+1 WHERE name_key=$1", owner.Name)
	refuse(stamp)
	assertUnchanged()

	exec("UPDATE item_instances SET account_key=$1,location='mismatched' WHERE uid=$2::text::uuid", other.Name, asset.UID)
	refuse("")
	exec("UPDATE item_instances SET account_key=$1,location='capsule[7]/equip[2]' WHERE uid=$2::text::uuid", owner.Name, asset.UID)
	assertUnchanged()

	stamp = preview().Digest
	exec(`CREATE FUNCTION fail_seal_recovery_fixture() RETURNS trigger LANGUAGE plpgsql
		AS $$ BEGIN RETURN NULL; END; $$`)
	defer exec("DROP FUNCTION fail_seal_recovery_fixture() CASCADE")
	exec(`CREATE TRIGGER fail_seal_recovery_fixture BEFORE UPDATE OF payload ON accounts
		FOR EACH ROW EXECUTE FUNCTION fail_seal_recovery_fixture()`)
	refuse(stamp)
	assertUnchanged()
	exec("DROP TRIGGER fail_seal_recovery_fixture ON accounts")

	second, err := st.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Release()
	outcome := make(chan error, 1)
	go func() {
		_, err := RecoverLegacySeal(ctx, second.Conn(), owner.Name, 7, stamp)
		outcome <- err
	}()
	_, applied := run(stamp)
	if concurrent := <-outcome; (applied == nil) == (concurrent == nil) {
		t.Fatalf("expected one concurrent apply: %v, %v", applied, concurrent)
	}
	refuse(stamp)
	got := load()
	expected := before
	expected.Cargo[1], expected.Cargo[2] = asset, beforeCapsule.Character.Inv[3]
	expected.CargoGold += beforeCapsule.Character.Gold
	expected.CelestialCapsules[0].Character.Equip[2] = model.Item{}
	expected.CelestialCapsules[0].Character.Inv[3] = model.Item{}
	expected.CelestialCapsules[0].Character.Gold = 0
	if !reflect.DeepEqual(got, expected) {
		t.Fatal("recovery changed state outside Cargo and the sealed assets")
	}
	assertLedger(asset, "cargo[1]")
	assertLedger(beforeCapsule.Character.Inv[3], "cargo[2]")
	assertLedger(got.Chars[0].Inv[0], "char["+got.Chars[0].UID+"]/inv[0]")
	if report, err := run(""); err != nil || report.Items != 0 || report.Gold != 0 {
		t.Fatalf("recovery replay reported assets: %+v, %v", report, err)
	}
}

func TestLegacySealRecoveryRejectsInsufficientCargo(t *testing.T) {
	a := legacyOriginAccount()
	capsule := &a.CelestialCapsules[0]
	capsule.Character.Gold = 50
	a.CargoGold = model.MaxGoldBalance - 49
	if _, _, err := moveCapsuleAssetsToCargo(a, capsule); err == nil {
		t.Fatal("Cargo gold overflow was accepted")
	}
	a.CargoGold = 0
	for i := range model.PlayerCargoSlots {
		a.Cargo[i] = model.Item{Index: 4011}
	}
	capsule.Character.Inv[0] = model.Item{Index: 4011, UID: capsule.SourceUID}
	if _, _, err := moveCapsuleAssetsToCargo(a, capsule); err == nil {
		t.Fatal("recovery accepted an asset without an available Cargo slot")
	}
}

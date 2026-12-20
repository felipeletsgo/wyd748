package store

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"wydgo/internal/model"
)

func TestOfflineOriginRepairBatch(t *testing.T) {
	st, group := criticalAccountsPostgresFixture(t)
	ctx := context.Background()
	a := legacyOriginAccount()
	if err := st.CreateAccount(a); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := st.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	defer exec("DELETE FROM accounts WHERE name_key=$1", a.Name)
	foreign := group[0].Chars[0].UID
	a.Chars[1].ArchMortalUID = foreign
	a.CelestialCapsules[0].Character.ArchMortalUID = foreign
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	exec("UPDATE accounts SET payload=$1 WHERE name_key=$2", raw, a.Name)
	exec("UPDATE characters SET mortal_uid=$1::text::uuid WHERE account_key=$2 AND slot=1", foreign, a.Name)
	conn, err := st.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	batch := []string{a.Name, group[1].Name}
	run := func(token string, want int) OriginRepair {
		t.Helper()
		report, e := RepairArchOrigins(ctx, conn.Conn(), batch, token)
		if want < 0 {
			if e == nil {
				t.Fatal("expected refusal")
			}
		} else if e != nil || report.Changed != want || len(report.Digest) != 64 {
			t.Fatalf("changed=%d err=%v", report.Changed, e)
		}
		return report
	}
	unchanged := func() {
		t.Helper()
		var ok bool
		if err := st.pool.QueryRow(ctx, "SELECT a.payload=$1::jsonb AND c.mortal_uid=$2::text::uuid FROM accounts a JOIN characters c ON a.name_key=c.account_key WHERE a.name_key=$3 AND c.slot=1", raw, foreign, a.Name).Scan(&ok); err != nil || !ok {
			t.Fatalf("partial write %v", err)
		}
	}
	preview := run("", 1)
	unchanged()
	exec("INSERT INTO game_processes(process) VALUES('lot86')")
	defer exec("DELETE FROM game_processes WHERE process='lot86'")
	run(preview.Digest, -1)
	exec("DELETE FROM game_processes WHERE process='lot86'")
	exec("INSERT INTO account_leases(account_key,process,channel,session) VALUES($1,'lot86',1,5)", a.Name)
	defer exec("DELETE FROM account_leases WHERE process='lot86'")
	run(preview.Digest, -1)
	exec("DELETE FROM account_leases WHERE process='lot86'")
	exec("UPDATE accounts SET version=version+1 WHERE name_key=lower($1)", group[1].Name)
	run(preview.Digest, -1)
	unchanged()
	preview = run("", 1)
	run(preview.Digest, 1)
	run("", 0)
	got, err := st.LoadAccount(a.Name)
	if err != nil || got == nil || got.Chars[1].ArchMortalUID != "" || got.Chars[1].ArchMortalLevel != 345 || got.CelestialCapsules[0].Character.ArchMortalUID != "" || got.CelestialCapsules[0].Character.ArchMortalLevel != 321 || got.Chars[0].Inv[0] != a.Chars[0].Inv[0] || got.Chars[1].Gold != 920 {
		t.Fatalf("repair failed %v", err)
	}
	// The second account has inconsistent identity. Roll back the SQL-only repair of the first one.
	exec("UPDATE characters SET mortal_uid=$1::text::uuid WHERE account_key=lower($2)", foreign, group[1].Name)
	preview = run("", 1)
	exec("UPDATE characters SET name_key='mismatch' WHERE account_key=$1 AND slot=1", a.Name)
	run(preview.Digest, -1)
	var retained bool
	if err := st.pool.QueryRow(ctx, "SELECT mortal_uid IS NOT NULL FROM characters WHERE account_key=lower($1)", group[1].Name).Scan(&retained); err != nil || !retained {
		t.Fatalf("lost SQL link on rollback %v", err)
	}
}

func TestOfflineOriginRepairApprovalBindsSchemaBeforeWrites(t *testing.T) {
	source, ctx := newIsolatedPostgresStoreForCoverage(t)
	copyStore, _ := newIsolatedPostgresStoreForCoverage(t)
	a := legacyOriginAccount()
	if err := source.CreateAccount(a); err != nil {
		t.Fatal(err)
	}
	a.Chars[1].ArchMortalUID = a.Chars[1].UID
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.pool.Exec(ctx, "UPDATE accounts SET payload=$1 WHERE name_key=$2", raw, a.Name); err != nil {
		t.Fatal(err)
	}
	borrowed, err := source.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer borrowed.Release()
	replica, err := copyStore.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer replica.Release()
	var schema string
	if err := borrowed.QueryRow(ctx, "SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	for _, relation := range []string{"accounts", "characters"} {
		if _, err := replica.Exec(ctx, "INSERT INTO "+relation+" SELECT * FROM "+
			pgx.Identifier{schema, relation}.Sanitize()); err != nil {
			t.Fatal(err)
		}
	}
	preview, err := RepairArchOrigins(ctx, borrowed.Conn(), []string{a.Name}, "")
	if err != nil || preview.Changed != 1 {
		t.Fatalf("source preview: %+v, %v", preview, err)
	}
	// A stale approval must stop before invoking any update on the copied rows.
	if _, err := replica.Exec(ctx, `CREATE FUNCTION unexpected_origin_write() RETURNS trigger LANGUAGE plpgsql
		AS $$ BEGIN RAISE EXCEPTION 'unexpected update before approval'; END; $$;
		CREATE TRIGGER reject_unapproved_origins BEFORE UPDATE OF payload ON accounts
		FOR EACH ROW EXECUTE FUNCTION unexpected_origin_write()`); err != nil {
		t.Fatal(err)
	}
	if _, err := RepairArchOrigins(ctx, replica.Conn(), []string{a.Name}, preview.Digest); err == nil ||
		!strings.Contains(err.Error(), "preview expired") {
		t.Fatalf("approval for the source reached the copied schema's writes: %v", err)
	}
	repaired, err := RepairArchOrigins(ctx, borrowed.Conn(), []string{a.Name}, preview.Digest)
	if err != nil || repaired.Changed != 1 {
		t.Fatalf("approval did not apply in the source schema: %+v, %v", repaired, err)
	}
	var unchanged bool
	if err := replica.QueryRow(ctx, "SELECT payload=$1::jsonb FROM accounts WHERE name_key=$2", raw, a.Name).
		Scan(&unchanged); err != nil || !unchanged {
		t.Fatalf("rejected copy repair changed a payload: %v", err)
	}
}

func TestOfflineOriginRepairRetryAfterInterruptedBatch(t *testing.T) {
	st, ctx := newIsolatedPostgresStoreForCoverage(t)
	conn, err := st.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	names := []string{"originfirst", "originsecond"}
	for _, name := range names {
		a := postgresTestAccount(name, name, model.Item{})
		arch := &a.Chars[0]
		arch.Evolution, arch.ArchMortalLevel, arch.Gold = "arch", 345, 920
		if err := st.CreateAccount(a); err != nil {
			t.Fatal(err)
		}
		arch.ArchMortalUID = arch.UID
		raw, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		exec("UPDATE accounts SET payload=$1 WHERE name_key=$2", raw, name)
		exec("UPDATE characters SET mortal_uid=character_uid WHERE account_key=$1", name)
	}
	preview, err := RepairArchOrigins(ctx, conn.Conn(), names, "")
	if err != nil || preview.Changed != 2 {
		t.Fatalf("preview: %+v, %v", preview, err)
	}
	exec(`CREATE FUNCTION interrupt_origin_batch() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN IF OLD.name_key='originsecond' THEN RETURN NULL; END IF; RETURN NEW; END; $$;
		CREATE TRIGGER interrupt_origin_batch BEFORE UPDATE OF payload ON accounts
		FOR EACH ROW EXECUTE FUNCTION interrupt_origin_batch()`)
	if _, err := RepairArchOrigins(ctx, conn.Conn(), names, preview.Digest); err == nil ||
		!strings.Contains(err.Error(), "account 2: missing account row") {
		t.Fatalf("interrupted repair did not report the second account: %v", err)
	}
	again, err := RepairArchOrigins(ctx, conn.Conn(), names, "")
	if err != nil || again != preview {
		t.Fatalf("interrupted batch changed the approved input: %+v, %v", again, err)
	}
	exec("DROP TRIGGER interrupt_origin_batch ON accounts")
	applied, err := RepairArchOrigins(ctx, conn.Conn(), names, preview.Digest)
	if err != nil || applied != preview {
		t.Fatalf("retry did not settle the same batch: %+v, %v", applied, err)
	}
	var repaired int
	err = conn.QueryRow(ctx, `SELECT count(*) FROM accounts a JOIN characters c ON c.account_key=a.name_key
		WHERE a.name_key=ANY($1) AND c.mortal_uid IS NULL
			AND a.payload #>> '{chars,0,archMortalUid}' IS NULL
			AND a.payload #>> '{chars,0,archMortalLevel}'='345' AND a.payload #>> '{chars,0,gold}'='920'`, names).Scan(&repaired)
	if err != nil || repaired != len(names) {
		t.Fatalf("retry repaired %d accounts without changing level or gold: %v", repaired, err)
	}
}

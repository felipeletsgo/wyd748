package store

import (
	"errors"
	"strings"
	"testing"
)

func TestInstalledSchemaMustHaveEveryRequiredObject(t *testing.T) {
	pool, ctx := newSchemaBootstrapPool(t)
	if err := applyPostgresSchema(ctx, pool, 0); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ change, missing string }{
		{`DROP TABLE donate_ledger CASCADE`, "table donate_ledger"},
		{`ALTER TABLE donate_ledger RENAME TO moved; CREATE VIEW donate_ledger AS SELECT * FROM moved`, "table donate_ledger"},
		{`ALTER TABLE accounts DROP COLUMN history_gold`, "column accounts.history_gold"},
		{`ALTER TABLE item_instances ALTER COLUMN activated_unix TYPE numeric`, "column item_instances.activated_unix bigint"},
		{`ALTER TABLE item_instances ALTER COLUMN effects DROP NOT NULL`, "column item_instances.effects bytea NOT NULL"},
		{`ALTER TABLE characters ALTER COLUMN mortal_uid SET NOT NULL`, "column characters.mortal_uid uuid"},
		{`ALTER TABLE accounts ALTER COLUMN version DROP DEFAULT`, "column accounts.version bigint NOT NULL 1"},
		{`ALTER TABLE character_states DROP CONSTRAINT character_states_pkey`, "constraint of character_states PRIMARY KEY (character_uid)"},
		{`ALTER TABLE item_instances DROP CONSTRAINT item_instances_account_key_location_key`, "constraint of item_instances UNIQUE (account_key, location)"},
		{`ALTER TABLE item_instances DROP CONSTRAINT item_instances_account_key_fkey,
			ADD FOREIGN KEY (account_key) REFERENCES accounts(name_key)`, "constraint of item_instances FOREIGN KEY (account_key) REFERENCES accounts(name_key) ON DELETE CASCADE"},
		{`ALTER TABLE item_instances DROP CONSTRAINT item_instances_account_key_fkey,
			ADD FOREIGN KEY (account_key) REFERENCES accounts(name_key) ON DELETE CASCADE NOT VALID`, "constraint of item_instances FOREIGN KEY"},
		{`ALTER TABLE item_instances DROP CONSTRAINT item_instances_timed_window_check`, "constraint of item_instances CHECK (activated_unix = 0"},
		{`ALTER TABLE characters DROP CONSTRAINT characters_slot_check, ADD CHECK (slot BETWEEN 0 AND 9)`, "constraint of characters CHECK (slot >= 0 AND slot <= 3)"},
		{`DROP INDEX channel_tickets_pending_idx`, "unique index CREATE UNIQUE INDEX channel_tickets_pending_idx"},
		{`ALTER VIEW player_public_guilds RESET (security_barrier)`, "view player_public_guilds security_barrier=true"},
		{`CREATE OR REPLACE VIEW player_public_guilds WITH (security_barrier=true) AS SELECT * FROM (` + "\x00" + `) v WHERE true`, "view player_public_guilds"},
		{`DROP FUNCTION wyd_change_account_password(text,text,text)`, "function CREATE OR REPLACE FUNCTION wyd_change_account_password"},
	} {
		t.Run(tc.missing, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if strings.Contains(tc.change, "\x00") {
				var definition string
				if err := tx.QueryRow(ctx, `SELECT rtrim(pg_get_viewdef('player_public_guilds'::regclass),';')`).Scan(&definition); err != nil {
					t.Fatal(err)
				}
				tc.change = strings.ReplaceAll(tc.change, "\x00", definition)
			}
			if _, err := tx.Exec(ctx, tc.change); err != nil {
				t.Fatalf("%s: %v", tc.change, err)
			}
			// The check rolls back this transaction, so the next case starts clean.
			if err := applyPostgresSchemaTx(ctx, tx, 0); !errors.Is(err, ErrPostgresSchemaIncompatible) || !strings.Contains(err.Error(), "missing "+tc.missing) {
				t.Errorf("%s returned %v", tc.change, err)
			}
		})
	}
	// Extra objects of the operator, and an ordinary index, do not stop a start.
	if _, err := pool.Exec(ctx, `CREATE TABLE operator_notes(id integer); ALTER TABLE accounts ADD COLUMN operator_note text;
		CREATE INDEX operator_idx ON accounts(updated_at); DROP INDEX characters_name_idx`); err != nil {
		t.Fatal(err)
	}
	before, err := readSchemaCatalog(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if err := applyPostgresSchema(ctx, pool, 0); err != nil {
		t.Fatalf("extra objects stopped the start: %v", err)
	}
	after, err := readSchemaCatalog(ctx, pool)
	if err != nil || strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Fatalf("the check changed the schema: %v", err)
	}
	var temporary int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_class WHERE relnamespace=pg_my_temp_schema()`).Scan(&temporary); err != nil || temporary != 0 {
		t.Fatalf("the check left %d temporary objects: %v", temporary, err)
	}
}

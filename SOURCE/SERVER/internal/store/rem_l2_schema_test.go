package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestRemL2SchemaDerivesCanonicalContract(t *testing.T) {
	contract, err := derivePostgresSchemaCatalog(postgresSchemaVersion, postgresCanonicalSchemaDDLs)
	if err != nil {
		t.Fatalf("derive canonical schema catalog: %v", err)
	}
	if contract.Version != postgresSchemaVersion {
		t.Fatalf("contract version = %d, want %d", contract.Version, postgresSchemaVersion)
	}

	wantTables := []string{
		"schema_migrations", "accounts", "character_names", "characters",
		"item_instances", "guild_state", "character_states", "premium_shop",
		"donate_credits", "donate_ledger", "web_auth_limits",
		"account_sanctions", "staff_audit", "account_logins", "account_notes",
		"npc_definitions", "npc_definition_revisions",
		"instance_runtime_state", "instance_channel_state",
		"guild_rows", "guild_registry_state",
		"game_processes", "account_leases",
		"channel_tickets", "channel_messages",
		"game_maintenance", "game_maintenance_operations", "game_events",
		"payment_orders", "payment_events", "account_emails", "password_resets",
		"game_event_totals", "game_event_cut",
	}
	if len(contract.Tables) != len(wantTables) {
		t.Fatalf("derived %d tables, want %d", len(contract.Tables), len(wantTables))
	}
	tableByName := make(map[string]schemaTableContract, len(contract.Tables))
	for _, tbl := range contract.Tables {
		tableByName[tbl.Name] = tbl
	}
	for _, name := range wantTables {
		if _, ok := tableByName[name]; !ok {
			t.Fatalf("derived contract missing canonical table %q", name)
		}
	}

	// Verify representative columns, normalized types, nullability, generated storage.
	accounts := tableByName["accounts"]
	if !slices.Equal(accounts.PrimaryKey, []string{"name_key"}) {
		t.Fatalf("accounts PK = %v, want [name_key]", accounts.PrimaryKey)
	}
	assertTableColumn(t, accounts, schemaColumnContract{Name: "name_key", Type: "text", NotNull: true})
	assertTableColumn(t, accounts, schemaColumnContract{Name: "payload", Type: "jsonb", NotNull: true})
	assertTableColumn(t, accounts, schemaColumnContract{Name: "created_at", Type: "timestamp with time zone", NotNull: true})

	chars := tableByName["characters"]
	assertTableColumn(t, chars, schemaColumnContract{Name: "mortal_uid", Type: "uuid", NotNull: false})
	if len(chars.Uniques) != 1 || !slices.Equal(chars.Uniques[0], []string{"account_key", "slot"}) {
		t.Fatalf("characters uniques = %v, want [[account_key slot]]", chars.Uniques)
	}
	if len(chars.ForeignKeys) != 2 {
		t.Fatalf("characters FKs = %+v, want 2", chars.ForeignKeys)
	}

	donateCredits := tableByName["donate_credits"]
	assertTableColumn(t, donateCredits, schemaColumnContract{Name: "id", Type: "bigint", NotNull: true})
	assertTableColumn(t, donateCredits, schemaColumnContract{Name: "applied_at", Type: "timestamp with time zone", NotNull: false})
	if len(donateCredits.Uniques) != 1 || !slices.Equal(donateCredits.Uniques[0], []string{"request_id"}) {
		t.Fatalf("donate_credits uniques = %v, want [[request_id]]", donateCredits.Uniques)
	}

	donateLedger := tableByName["donate_ledger"]
	assertHasFK(t, donateLedger, schemaForeignKeyContract{
		Columns: []string{"credit_id"}, RefTable: "donate_credits", RefColumns: []string{"id"}, OnDelete: "a",
	})
	assertHasFK(t, donateLedger, schemaForeignKeyContract{
		Columns: []string{"account_key"}, RefTable: "accounts", RefColumns: []string{"name_key"}, OnDelete: "c",
	})

	guildRows := tableByName["guild_rows"]
	assertTableColumn(t, guildRows, schemaColumnContract{Name: "name_key", Type: "text", NotNull: false, Generated: "s"})
	if len(guildRows.UniqueIndexes) != 1 || !slices.Equal(guildRows.UniqueIndexes[0].Columns, []string{"name_key"}) || guildRows.UniqueIndexes[0].Predicate != "" {
		t.Fatalf("guild_rows unique indexes = %+v", guildRows.UniqueIndexes)
	}

	tickets := tableByName["channel_tickets"]
	if len(tickets.UniqueIndexes) != 1 || !slices.Equal(tickets.UniqueIndexes[0].Columns, []string{"account_key"}) ||
		tickets.UniqueIndexes[0].Predicate != "(consumed_by is null)" {
		t.Fatalf("channel_tickets unique indexes = %+v", tickets.UniqueIndexes)
	}

	npcDefs := tableByName["npc_definitions"]
	if !slices.Equal(npcDefs.PrimaryKey, []string{"channel_id", "npc_key"}) {
		t.Fatalf("npc_definitions PK = %v", npcDefs.PrimaryKey)
	}
	assertHasNamedCheck(t, tableByName["item_instances"], "item_instances_timed_window_check")
	assertHasNamedCheck(t, npcDefs, "npc_definitions_exact_name_check")
	assertHasNamedCheck(t, tableByName["npc_definition_revisions"], "npc_definition_revisions_exact_name_check")

	accountNotes := tableByName["account_notes"]
	assertTableColumn(t, accountNotes, schemaColumnContract{Name: "bug_refs", Type: "text[]", NotNull: true})
	maintenance := tableByName["game_maintenance"]
	assertTableColumn(t, maintenance, schemaColumnContract{Name: "channels", Type: "smallint[]", NotNull: true})

	// Verify both portal views derived cleanly from canonical SQL.
	if len(contract.PortalViews) != 3 {
		t.Fatalf("derived %d portal views, want 3", len(contract.PortalViews))
	}
	viewByName := make(map[string]schemaViewContract, len(contract.PortalViews))
	for _, v := range contract.PortalViews {
		viewByName[v.Name] = v
	}

	prog, ok := viewByName["player_character_progression"]
	if !ok {
		t.Fatal("missing portal view player_character_progression")
	}
	if !prog.SecurityBarrier {
		t.Fatal("player_character_progression must require security_barrier")
	}
	wantProgCols := []schemaColumnContract{
		{Name: "character_uid", Type: "uuid"},
		{Name: "account_key", Type: "text"},
		{Name: "updated_at", Type: "timestamp with time zone"},
		{Name: "fame", Type: "bigint"},
	}
	if !slices.Equal(prog.Columns, wantProgCols) {
		t.Fatalf("player_character_progression columns = %+v, want %+v", prog.Columns, wantProgCols)
	}
	if !slices.Equal(prog.BaseRelations, []string{"character_states", "characters"}) {
		t.Fatalf("player_character_progression deps = %v", prog.BaseRelations)
	}

	marks := viewByName["player_guild_mark_targets"]
	if !marks.SecurityBarrier || !slices.Equal(marks.BaseRelations, []string{"guild_rows"}) ||
		len(marks.Columns) != 2 || marks.Columns[0].Name != "guild_id" || marks.Columns[1].Name != "projection" {
		t.Fatalf("unexpected guild mark projection: %+v", marks)
	}
	guilds, ok := viewByName["player_public_guilds"]
	if !ok {
		t.Fatal("missing portal view player_public_guilds")
	}
	if !guilds.SecurityBarrier {
		t.Fatal("player_public_guilds must require security_barrier")
	}
	wantGuildCols := []schemaColumnContract{
		{Name: "projection", Type: "jsonb"},
		{Name: "updated_at", Type: "timestamp with time zone"},
	}
	if !slices.Equal(guilds.Columns, wantGuildCols) {
		t.Fatalf("player_public_guilds columns = %+v, want %+v", guilds.Columns, wantGuildCols)
	}
	if !slices.Equal(guilds.BaseRelations, []string{"guild_state"}) {
		t.Fatalf("player_public_guilds deps = %v", guilds.BaseRelations)
	}
}

func TestRemL2SchemaCanonicalizesPostgresDecompiledChecks(t *testing.T) {
	cases := []struct {
		name  string
		ddl   string
		pgDef string
	}{
		{
			name:  "between",
			ddl:   `slot BETWEEN 0 AND 3`,
			pgDef: `CHECK (((slot >= 0) AND (slot <= 3)))`,
		},
		{
			name:  "empty_text_cast",
			ddl:   `name_key <> ''`,
			pgDef: `CHECK ((name_key <> ''::text))`,
		},
		{
			name:  "in_array_cast",
			ddl:   `source IN ('staff', 'web')`,
			pgDef: `CHECK ((source = ANY (ARRAY['staff'::text, 'web'::text])))`,
		},
		{
			name:  "large_bigint_literal_cast",
			ddl:   `version BETWEEN 1 AND 4294967295`,
			pgDef: `CHECK (((version >= 1) AND (version <= '4294967295'::bigint)))`,
		},
		{
			name:  "timed_window_nested_parens",
			ddl:   `(activated_unix = 0 AND expires_unix = 0) OR (activated_unix > 0 AND expires_unix >= activated_unix)`,
			pgDef: `CHECK ((((activated_unix = 0) AND (expires_unix = 0)) OR ((activated_unix > 0) AND (expires_unix >= activated_unix))))`,
		},
		{
			name:  "boolean_equality_null",
			ddl:   `(duration_minutes = 0) = (expires_at IS NULL)`,
			pgDef: `CHECK (((duration_minutes = 0) = (expires_at IS NULL)))`,
		},
		{
			name:  "boolean_equality_empty_text",
			ddl:   `(revoked_at IS NULL) = (revoked_by = '')`,
			pgDef: `CHECK (((revoked_at IS NULL) = (revoked_by = ''::text)))`,
		},
		{
			name:  "maintenance_not_in_and_in",
			ddl:   `phase NOT IN ('scheduled','draining') OR (execute_at IS NOT NULL AND mode IN ('shutdown','restart') AND cardinality(channels)>0)`,
			pgDef: `CHECK (((phase <> ALL (ARRAY['scheduled'::text, 'draining'::text])) OR ((execute_at IS NOT NULL) AND (mode = ANY (ARRAY['shutdown'::text, 'restart'::text])) AND (cardinality(channels) > 0))))`,
		},
		{
			name:  "partial_index_predicate",
			ddl:   `consumed_by IS NULL`,
			pgDef: `(consumed_by IS NULL)`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ddlToks, err := tokenizeSQL(tc.ddl)
			if err != nil {
				t.Fatalf("tokenize ddl: %v", err)
			}
			want, err := canonicalizeSQLTokens(ddlToks)
			if err != nil {
				t.Fatalf("canonicalize ddl: %v", err)
			}
			got := canonicalizeObservedSQLExpr(tc.pgDef)
			if got != want {
				t.Fatalf("canonical mismatch:\n  got:  %s\n  want: %s", got, want)
			}
		})
	}

	// Weakened or altered expressions must not match.
	if canonicalizeObservedSQLExpr(`CHECK ((amount >= 0))`) == canonicalizeObservedSQLExpr(`amount > 0`) {
		t.Fatal("weakened check amount >= 0 unexpectedly matched amount > 0")
	}
	if canonicalizeObservedSQLExpr(`CHECK (((slot >= 0) AND (slot <= 4)))`) == canonicalizeObservedSQLExpr(`slot BETWEEN 0 AND 3`) {
		t.Fatal("widened range check unexpectedly matched slot BETWEEN 0 AND 3")
	}
}

func TestRemL2SchemaAcceptsMatchingCatalogAndExtraRelations(t *testing.T) {
	contract, err := postgresSchemaCatalogContract()
	if err != nil {
		t.Fatal(err)
	}
	snap := observedCatalogFromContract(contract)

	// Simulate real PostgreSQL decompiled check syntax on several tables.
	replaceCheckDef(snap, "donate_credits", "source IN ('staff', 'web')",
		`CHECK ((source = ANY (ARRAY['staff'::text, 'web'::text])))`)
	replaceCheckDef(snap, "npc_definitions", "version BETWEEN 1 AND 4294967295",
		`CHECK (((version >= 1) AND (version <= '4294967295'::bigint)))`)
	replaceCheckDef(snap, "game_maintenance",
		"phase NOT IN ('scheduled','draining') OR (execute_at IS NOT NULL AND mode IN ('shutdown','restart') AND cardinality(channels)>0)",
		`CHECK (((phase <> ALL (ARRAY['scheduled'::text, 'draining'::text])) OR ((execute_at IS NOT NULL) AND (mode = ANY (ARRAY['shutdown'::text, 'restart'::text])) AND (cardinality(channels) > 0))))`)

	// Unrelated extra tables (such as test fault tables) must not break validation.
	snap.Relations["extra_test_table"] = observedRelation{Name: "extra_test_table", Kind: "r"}
	snap.Columns["extra_test_table"] = []observedColumn{{Name: "id", Type: "text", NotNull: true}}

	if err := contract.validate(snap); err != nil {
		t.Fatalf("expected matching catalog to pass, got: %v", err)
	}
}

func TestRemL2SchemaRejectsMissingRelationsAndIncompatibleColumnsOrConstraints(t *testing.T) {
	contract, err := postgresSchemaCatalogContract()
	if err != nil {
		t.Fatal(err)
	}
	base := observedCatalogFromContract(contract)

	cases := []struct {
		name       string
		mutate     func(s *schemaCatalogSnapshot)
		wantSubstr string
	}{
		{
			name: "missing_table",
			mutate: func(s *schemaCatalogSnapshot) {
				delete(s.Relations, "donate_credits")
			},
			wantSubstr: `missing table "donate_credits"`,
		},
		{
			name: "wrong_relation_kind_for_table",
			mutate: func(s *schemaCatalogSnapshot) {
				rel := s.Relations["accounts"]
				rel.Kind = "v"
				s.Relations["accounts"] = rel
			},
			wantSubstr: `relation "accounts" has kind "v", want table`,
		},
		{
			name: "missing_column",
			mutate: func(s *schemaCatalogSnapshot) {
				s.Columns["item_instances"] = slices.DeleteFunc(s.Columns["item_instances"], func(c observedColumn) bool {
					return c.Name == "expires_unix"
				})
			},
			wantSubstr: `table "item_instances": missing column "expires_unix"`,
		},
		{
			name: "incompatible_column_type",
			mutate: func(s *schemaCatalogSnapshot) {
				for i := range s.Columns["accounts"] {
					if s.Columns["accounts"][i].Name == "payload" {
						s.Columns["accounts"][i].Type = "text"
					}
				}
			},
			wantSubstr: `table "accounts": column "payload" type "text", want "jsonb"`,
		},
		{
			name: "nullable_where_not_null_required",
			mutate: func(s *schemaCatalogSnapshot) {
				for i := range s.Columns["accounts"] {
					if s.Columns["accounts"][i].Name == "payload" {
						s.Columns["accounts"][i].NotNull = false
					}
				}
			},
			wantSubstr: `table "accounts": column "payload" not_null=false, want true`,
		},
		{
			name: "not_null_where_nullable_required",
			mutate: func(s *schemaCatalogSnapshot) {
				for i := range s.Columns["characters"] {
					if s.Columns["characters"][i].Name == "mortal_uid" {
						s.Columns["characters"][i].NotNull = true
					}
				}
			},
			wantSubstr: `table "characters": column "mortal_uid" not_null=true, want false`,
		},
		{
			name: "missing_generated_storage",
			mutate: func(s *schemaCatalogSnapshot) {
				for i := range s.Columns["guild_rows"] {
					if s.Columns["guild_rows"][i].Name == "name_key" {
						s.Columns["guild_rows"][i].Generated = ""
					}
				}
			},
			wantSubstr: `table "guild_rows": column "name_key" generated="", want "s"`,
		},
		{
			name: "mismatched_primary_key",
			mutate: func(s *schemaCatalogSnapshot) {
				for i := range s.Constraints["npc_definitions"] {
					if s.Constraints["npc_definitions"][i].Type == "p" {
						s.Constraints["npc_definitions"][i].Columns = []string{"npc_key"}
					}
				}
			},
			wantSubstr: `table "npc_definitions": primary key (npc_key), want (channel_id, npc_key)`,
		},
		{
			name: "missing_unique_constraint",
			mutate: func(s *schemaCatalogSnapshot) {
				s.Constraints["item_instances"] = slices.DeleteFunc(s.Constraints["item_instances"], func(c observedConstraint) bool {
					return c.Type == "u"
				})
			},
			wantSubstr: `table "item_instances": missing unique constraint (account_key, location)`,
		},
		{
			name: "invalid_partial_unique_index",
			mutate: func(s *schemaCatalogSnapshot) {
				s.UniqueIndexes["channel_tickets"][0].Valid = false
			},
			wantSubstr: `table "channel_tickets": unique index (account_key) WHERE consumed_by is null is invalid`,
		},
		{
			name: "partial_unique_index_predicate_dropped",
			mutate: func(s *schemaCatalogSnapshot) {
				s.UniqueIndexes["channel_tickets"][0].Predicate = ""
			},
			wantSubstr: `table "channel_tickets": missing valid unique index (account_key) WHERE consumed_by is null`,
		},
		{
			name: "wrong_foreign_key_on_delete_action",
			mutate: func(s *schemaCatalogSnapshot) {
				for i := range s.Constraints["character_states"] {
					if s.Constraints["character_states"][i].Type == "f" {
						s.Constraints["character_states"][i].OnDelete = "a"
					}
				}
			},
			wantSubstr: `table "character_states": foreign key (character_uid) references characters(character_uid) has ON DELETE NO ACTION, want CASCADE`,
		},
		{
			name: "unvalidated_foreign_key",
			mutate: func(s *schemaCatalogSnapshot) {
				for i := range s.Constraints["character_states"] {
					if s.Constraints["character_states"][i].Type == "f" {
						s.Constraints["character_states"][i].Validated = false
					}
				}
			},
			wantSubstr: `table "character_states": foreign key (character_uid) references characters(character_uid) is not validated`,
		},
		{
			name: "altered_named_check_constraint",
			mutate: func(s *schemaCatalogSnapshot) {
				for i := range s.Constraints["item_instances"] {
					if s.Constraints["item_instances"][i].Name == "item_instances_timed_window_check" {
						s.Constraints["item_instances"][i].CheckDef = "CHECK ((activated_unix >= 0))"
						s.Constraints["item_instances"][i].CheckExpr = ""
					}
				}
			},
			wantSubstr: `table "item_instances": check constraint "item_instances_timed_window_check" expression mismatch`,
		},
		{
			name: "weakened_unnamed_check_constraint",
			mutate: func(s *schemaCatalogSnapshot) {
				replaceCheckDef(*s, "donate_ledger", "balance_after >= 0", "CHECK ((balance_after >= -1))")
			},
			wantSubstr: `table "donate_ledger": missing check constraint (balance_after >= 0)`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap := cloneObservedCatalog(base)
			tc.mutate(&snap)
			err := contract.validate(snap)
			if !errors.Is(err, ErrPostgresSchemaIncompatible) {
				t.Fatalf("expected ErrPostgresSchemaIncompatible, got: %v", err)
			}
			if !strings.Contains(err.Error(), tc.wantSubstr) {
				t.Fatalf("diagnostic %q does not contain %q", err.Error(), tc.wantSubstr)
			}
		})
	}
}

func TestRemL2SchemaConfirmsPortalViewsSeparately(t *testing.T) {
	contract, err := postgresSchemaCatalogContract()
	if err != nil {
		t.Fatal(err)
	}
	base := observedCatalogFromContract(contract)

	if mismatches := contract.validatePortalViews(base); len(mismatches) != 0 {
		t.Fatalf("matching portal views failed: %v", mismatches)
	}

	// Table-only defect must not fail separate portal view validation, while full contract rejects it.
	tableBroken := cloneObservedCatalog(base)
	delete(tableBroken.Relations, "premium_shop")
	if mismatches := contract.validatePortalViews(tableBroken); len(mismatches) != 0 {
		t.Fatalf("unrelated table defect failed portal view validation: %v", mismatches)
	}
	if err := contract.validate(tableBroken); !errors.Is(err, ErrPostgresSchemaIncompatible) {
		t.Fatalf("full contract accepted missing table: %v", err)
	}

	cases := []struct {
		name       string
		mutate     func(s *schemaCatalogSnapshot)
		wantSubstr string
	}{
		{
			name: "missing_progression_view",
			mutate: func(s *schemaCatalogSnapshot) {
				delete(s.Relations, "player_character_progression")
			},
			wantSubstr: `missing portal view "player_character_progression"`,
		},
		{
			name: "portal_view_is_table",
			mutate: func(s *schemaCatalogSnapshot) {
				rel := s.Relations["player_public_guilds"]
				rel.Kind = "r"
				s.Relations["player_public_guilds"] = rel
			},
			wantSubstr: `portal view "player_public_guilds": relation has kind "r", want view`,
		},
		{
			name: "missing_security_barrier",
			mutate: func(s *schemaCatalogSnapshot) {
				rel := s.Relations["player_character_progression"]
				rel.Options = nil
				s.Relations["player_character_progression"] = rel
			},
			wantSubstr: `portal view "player_character_progression": missing security_barrier=true option`,
		},
		{
			name: "missing_fame_column",
			mutate: func(s *schemaCatalogSnapshot) {
				s.Columns["player_character_progression"] = slices.DeleteFunc(s.Columns["player_character_progression"], func(c observedColumn) bool {
					return c.Name == "fame"
				})
			},
			wantSubstr: `portal view "player_character_progression": missing column "fame"`,
		},
		{
			name: "incompatible_projection_type",
			mutate: func(s *schemaCatalogSnapshot) {
				for i := range s.Columns["player_public_guilds"] {
					if s.Columns["player_public_guilds"][i].Name == "projection" {
						s.Columns["player_public_guilds"][i].Type = "text"
					}
				}
			},
			wantSubstr: `portal view "player_public_guilds": column "projection" type "text", want "jsonb"`,
		},
		{
			name: "unexpected_extra_column_leaks_payload",
			mutate: func(s *schemaCatalogSnapshot) {
				s.Columns["player_character_progression"] = append(s.Columns["player_character_progression"],
					observedColumn{Name: "payload", Type: "jsonb"})
			},
			wantSubstr: `portal view "player_character_progression": unexpected column "payload"`,
		},
		{
			name: "missing_base_relation_dependency",
			mutate: func(s *schemaCatalogSnapshot) {
				s.ViewDeps["player_character_progression"] = []string{"characters"}
			},
			wantSubstr: `portal view "player_character_progression": missing base relation dependency "character_states"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap := cloneObservedCatalog(base)
			tc.mutate(&snap)
			viewMismatches := contract.validatePortalViews(snap)
			if len(viewMismatches) == 0 {
				t.Fatalf("separate portal view check accepted defect %s", tc.name)
			}
			if !strings.Contains(strings.Join(viewMismatches, "; "), tc.wantSubstr) {
				t.Fatalf("portal view mismatches %v missing %q", viewMismatches, tc.wantSubstr)
			}
			err := contract.validate(snap)
			if !errors.Is(err, ErrPostgresSchemaIncompatible) || !strings.Contains(err.Error(), tc.wantSubstr) {
				t.Fatalf("full contract error = %v, want %q", err, tc.wantSubstr)
			}
		})
	}
}

func TestRemL2SchemaApplyTxValidatesFreshAndInstalledWithoutRowChanges(t *testing.T) {
	contract, err := postgresSchemaCatalogContract()
	if err != nil {
		t.Fatal(err)
	}
	validCatalog := observedCatalogFromContract(contract)

	t.Run("installed_matching", func(t *testing.T) {
		tx := &fakeSchemaTx{
			installed: true,
			version:   postgresSchemaVersion,
			catalog:   cloneObservedCatalog(validCatalog),
		}
		if err := applyPostgresSchemaTx(context.Background(), tx, 0); err != nil {
			t.Fatalf("matching installed schema rejected: %v", err)
		}
		if !tx.committed {
			t.Fatal("matching installed schema transaction did not commit")
		}
		if len(tx.execs) != 1 || !strings.Contains(tx.execs[0], "pg_advisory_xact_lock") {
			t.Fatalf("installed validation executed unexpected statements: %v", tx.execs)
		}
	})

	t.Run("installed_incomplete_rolls_back_without_mutations", func(t *testing.T) {
		broken := cloneObservedCatalog(validCatalog)
		delete(broken.Relations, "donate_ledger")
		tx := &fakeSchemaTx{
			installed: true,
			version:   postgresSchemaVersion,
			catalog:   broken,
		}
		err := applyPostgresSchemaTx(context.Background(), tx, 0)
		if !errors.Is(err, ErrPostgresSchemaIncompatible) || !strings.Contains(err.Error(), `missing table "donate_ledger"`) {
			t.Fatalf("unexpected error for incomplete installed schema: %v", err)
		}
		if tx.committed || !tx.rolledBack {
			t.Fatalf("incomplete schema tx state: committed=%t rolledBack=%t", tx.committed, tx.rolledBack)
		}
		if len(tx.execs) != 1 || !strings.Contains(tx.execs[0], "pg_advisory_xact_lock") {
			t.Fatalf("incomplete schema validation mutated database: %v", tx.execs)
		}
	})

	t.Run("installed_wrong_version_skips_catalog_scan", func(t *testing.T) {
		tx := &fakeSchemaTx{
			installed: true,
			version:   postgresSchemaVersion - 1,
			catalog:   cloneObservedCatalog(validCatalog),
		}
		err := applyPostgresSchemaTx(context.Background(), tx, 0)
		if err == nil || errors.Is(err, ErrPostgresSchemaIncompatible) || !strings.Contains(err.Error(), fmt.Sprintf("authorize the upgrade from v%d", postgresSchemaVersion-1)) {
			t.Fatalf("unexpected version mismatch error: %v", err)
		}
		if tx.committed || tx.catalogQueries != 0 {
			t.Fatalf("wrong version state: committed=%t catalogQueries=%d", tx.committed, tx.catalogQueries)
		}
	})

	t.Run("fresh_matching_validates_inside_same_transaction", func(t *testing.T) {
		tx := &fakeSchemaTx{
			installed:    false,
			freshCatalog: cloneObservedCatalog(validCatalog),
		}
		if err := applyPostgresSchemaTx(context.Background(), tx, 0); err != nil {
			t.Fatalf("fresh matching schema rejected: %v", err)
		}
		if !tx.committed {
			t.Fatal("fresh matching schema did not commit")
		}
		if tx.catalogQueries != 5 {
			t.Fatalf("fresh install ran %d catalog queries, want 5", tx.catalogQueries)
		}
		// Lock, canonical DDL, password function, payment order function, email functions and version row.
		if len(tx.execs) != 1+len(postgresCanonicalSchemaDDLs)+4 {
			t.Fatalf("fresh install executed %d statements, want %d", len(tx.execs), 1+len(postgresCanonicalSchemaDDLs)+4)
		}
	})

	t.Run("fresh_mismatch_rolls_back", func(t *testing.T) {
		broken := cloneObservedCatalog(validCatalog)
		delete(broken.Relations, "player_public_guilds")
		tx := &fakeSchemaTx{
			installed:    false,
			freshCatalog: broken,
		}
		err := applyPostgresSchemaTx(context.Background(), tx, 0)
		if !errors.Is(err, ErrPostgresSchemaIncompatible) || !strings.Contains(err.Error(), `missing portal view "player_public_guilds"`) {
			t.Fatalf("unexpected fresh mismatch error: %v", err)
		}
		if tx.committed || !tx.rolledBack {
			t.Fatalf("fresh mismatch tx state: committed=%t rolledBack=%t", tx.committed, tx.rolledBack)
		}
	})
}

func TestRemL2SchemaRejectsIncompleteSchemaBeforeFencingOrWorkerStartup(t *testing.T) {
	contract, err := postgresSchemaCatalogContract()
	if err != nil {
		t.Fatal(err)
	}
	validCatalog := observedCatalogFromContract(contract)

	for _, tc := range []struct {
		name   string
		mutate func(s *schemaCatalogSnapshot)
	}{
		{
			name: "missing_table_blocks_fence_and_worker",
			mutate: func(s *schemaCatalogSnapshot) {
				delete(s.Relations, "premium_shop")
			},
		},
		{
			name: "broken_portal_view_blocks_fence_and_worker",
			mutate: func(s *schemaCatalogSnapshot) {
				rel := s.Relations["player_public_guilds"]
				rel.Options = nil
				s.Relations["player_public_guilds"] = rel
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			broken := cloneObservedCatalog(validCatalog)
			tc.mutate(&broken)
			tx := &fakeSchemaTx{
				installed: true,
				version:   postgresSchemaVersion,
				catalog:   broken,
			}
			fenceCalled := false
			workerStarted := false
			err := runPostgresStoreStartup(
				func() error { return applyPostgresSchemaTx(context.Background(), tx, 0) },
				func() error {
					fenceCalled = true
					return nil
				},
				func() {
					workerStarted = true
				},
			)
			if !errors.Is(err, ErrPostgresSchemaIncompatible) {
				t.Fatalf("expected ErrPostgresSchemaIncompatible, got: %v", err)
			}
			if fenceCalled {
				t.Fatal("instance fencing ran despite incomplete schema")
			}
			if workerStarted {
				t.Fatal("persistence worker started despite incomplete schema")
			}
		})
	}

	// Matching schema runs validation, then fencing, then worker startup in order.
	var order []string
	tx := &fakeSchemaTx{
		installed: true,
		version:   postgresSchemaVersion,
		catalog:   cloneObservedCatalog(validCatalog),
	}
	if err := runPostgresStoreStartup(
		func() error {
			order = append(order, "schema")
			return applyPostgresSchemaTx(context.Background(), tx, 0)
		},
		func() error {
			order = append(order, "fence")
			return nil
		},
		func() {
			order = append(order, "worker")
		},
	); err != nil {
		t.Fatalf("matching startup failed: %v", err)
	}
	if !slices.Equal(order, []string{"schema", "fence", "worker"}) {
		t.Fatalf("startup order = %v, want [schema fence worker]", order)
	}
}

// --- Test helpers ---

func assertTableColumn(t *testing.T, tbl schemaTableContract, want schemaColumnContract) {
	t.Helper()
	for _, col := range tbl.Columns {
		if col.Name == want.Name {
			if col != want {
				t.Fatalf("table %q column %q = %+v, want %+v", tbl.Name, want.Name, col, want)
			}
			return
		}
	}
	t.Fatalf("table %q missing column %q", tbl.Name, want.Name)
}

func assertHasFK(t *testing.T, tbl schemaTableContract, want schemaForeignKeyContract) {
	t.Helper()
	for _, fk := range tbl.ForeignKeys {
		if fk.RefTable == want.RefTable && fk.OnDelete == want.OnDelete &&
			slices.Equal(fk.Columns, want.Columns) && slices.Equal(fk.RefColumns, want.RefColumns) {
			return
		}
	}
	t.Fatalf("table %q missing FK %+v (have %+v)", tbl.Name, want, tbl.ForeignKeys)
}

func assertHasNamedCheck(t *testing.T, tbl schemaTableContract, name string) {
	t.Helper()
	for _, chk := range tbl.Checks {
		if chk.Name == name {
			return
		}
	}
	t.Fatalf("table %q missing named check %q", tbl.Name, name)
}

func replaceCheckDef(snap schemaCatalogSnapshot, table, ddlExpr, newPGDef string) {
	target := canonicalizeObservedSQLExpr(ddlExpr)
	cons := snap.Constraints[table]
	for i := range cons {
		if cons[i].Type == "c" {
			cur := cons[i].CheckExpr
			if cur == "" {
				cur = canonicalizeObservedSQLExpr(cons[i].CheckDef)
			}
			if cur == target {
				cons[i].CheckDef = newPGDef
				cons[i].CheckExpr = ""
				return
			}
		}
	}
}

func observedCatalogFromContract(c schemaCatalogContract) schemaCatalogSnapshot {
	snap := schemaCatalogSnapshot{
		Relations:     make(map[string]observedRelation),
		Columns:       make(map[string][]observedColumn),
		Constraints:   make(map[string][]observedConstraint),
		UniqueIndexes: make(map[string][]observedUniqueIndex),
		ViewDeps:      make(map[string][]string),
	}
	for _, tbl := range c.Tables {
		snap.Relations[tbl.Name] = observedRelation{Name: tbl.Name, Kind: "r"}
		for _, col := range tbl.Columns {
			snap.Columns[tbl.Name] = append(snap.Columns[tbl.Name], observedColumn{
				Name:      col.Name,
				Type:      col.Type,
				NotNull:   col.NotNull,
				Generated: col.Generated,
			})
		}
		if len(tbl.PrimaryKey) > 0 {
			snap.Constraints[tbl.Name] = append(snap.Constraints[tbl.Name], observedConstraint{
				Name:      tbl.Name + "_pkey",
				Type:      "p",
				Validated: true,
				Columns:   slices.Clone(tbl.PrimaryKey),
			})
		}
		for i, uniq := range tbl.Uniques {
			snap.Constraints[tbl.Name] = append(snap.Constraints[tbl.Name], observedConstraint{
				Name:      fmt.Sprintf("%s_uniq_%d", tbl.Name, i),
				Type:      "u",
				Validated: true,
				Columns:   slices.Clone(uniq),
			})
		}
		for i, fk := range tbl.ForeignKeys {
			snap.Constraints[tbl.Name] = append(snap.Constraints[tbl.Name], observedConstraint{
				Name:       fmt.Sprintf("%s_fk_%d", tbl.Name, i),
				Type:       "f",
				Validated:  true,
				Columns:    slices.Clone(fk.Columns),
				RefTable:   fk.RefTable,
				RefColumns: slices.Clone(fk.RefColumns),
				OnDelete:   fk.OnDelete,
			})
		}
		for i, chk := range tbl.Checks {
			name := chk.Name
			if name == "" {
				name = fmt.Sprintf("%s_check_%d", tbl.Name, i)
			}
			snap.Constraints[tbl.Name] = append(snap.Constraints[tbl.Name], observedConstraint{
				Name:      name,
				Type:      "c",
				Validated: true,
				CheckDef:  "CHECK ((" + chk.Raw + "))",
				CheckExpr: chk.Expr,
			})
		}
		for _, idx := range tbl.UniqueIndexes {
			pred := ""
			if idx.RawPred != "" {
				pred = "(" + idx.RawPred + ")"
			}
			snap.UniqueIndexes[tbl.Name] = append(snap.UniqueIndexes[tbl.Name], observedUniqueIndex{
				Name:      idx.Name,
				Valid:     true,
				Columns:   slices.Clone(idx.Columns),
				Predicate: pred,
			})
		}
	}
	for _, v := range c.PortalViews {
		var opts []string
		if v.SecurityBarrier {
			opts = []string{"security_barrier=true"}
		}
		snap.Relations[v.Name] = observedRelation{Name: v.Name, Kind: "v", Options: opts}
		for _, col := range v.Columns {
			snap.Columns[v.Name] = append(snap.Columns[v.Name], observedColumn{
				Name: col.Name,
				Type: col.Type,
			})
		}
		snap.ViewDeps[v.Name] = slices.Clone(v.BaseRelations)
	}
	return snap
}

func cloneObservedCatalog(src schemaCatalogSnapshot) schemaCatalogSnapshot {
	dst := schemaCatalogSnapshot{
		Relations:     make(map[string]observedRelation, len(src.Relations)),
		Columns:       make(map[string][]observedColumn, len(src.Columns)),
		Constraints:   make(map[string][]observedConstraint, len(src.Constraints)),
		UniqueIndexes: make(map[string][]observedUniqueIndex, len(src.UniqueIndexes)),
		ViewDeps:      make(map[string][]string, len(src.ViewDeps)),
	}
	for k, v := range src.Relations {
		v.Options = slices.Clone(v.Options)
		dst.Relations[k] = v
	}
	for k, v := range src.Columns {
		dst.Columns[k] = slices.Clone(v)
	}
	for k, list := range src.Constraints {
		cp := make([]observedConstraint, len(list))
		for i, c := range list {
			c.Columns = slices.Clone(c.Columns)
			c.RefColumns = slices.Clone(c.RefColumns)
			cp[i] = c
		}
		dst.Constraints[k] = cp
	}
	for k, list := range src.UniqueIndexes {
		cp := make([]observedUniqueIndex, len(list))
		for i, idx := range list {
			idx.Columns = slices.Clone(idx.Columns)
			cp[i] = idx
		}
		dst.UniqueIndexes[k] = cp
	}
	for k, v := range src.ViewDeps {
		dst.ViewDeps[k] = slices.Clone(v)
	}
	return dst
}

type fakeSchemaTx struct {
	installed      bool
	occupied       bool
	version        int
	catalog        schemaCatalogSnapshot
	freshCatalog   schemaCatalogSnapshot
	execs          []string
	catalogQueries int
	committed      bool
	rolledBack     bool
}

func (f *fakeSchemaTx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	f.execs = append(f.execs, sql)
	if strings.Contains(sql, "INSERT INTO schema_migrations") && len(f.freshCatalog.Relations) > 0 {
		f.catalog = cloneObservedCatalog(f.freshCatalog)
	}
	return pgconn.CommandTag{}, nil
}

func (f *fakeSchemaTx) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "to_regclass"):
		return fakeSchemaRow{values: []any{f.installed}}
	case strings.Contains(sql, "FROM schema_migrations"):
		return fakeSchemaRow{values: []any{f.version}}
	case strings.Contains(sql, "SELECT EXISTS"):
		return fakeSchemaRow{values: []any{f.occupied}}
	default:
		return fakeSchemaRow{err: fmt.Errorf("unexpected QueryRow SQL: %s", sql)}
	}
}

func (f *fakeSchemaTx) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	f.catalogQueries++
	switch sql {
	case schemaCatalogRelationsQuery:
		names := sortedMapKeys(f.catalog.Relations)
		rows := make([][]any, 0, len(names))
		for _, name := range names {
			rel := f.catalog.Relations[name]
			rows = append(rows, []any{rel.Name, rel.Kind, slices.Clone(rel.Options)})
		}
		return &fakeSchemaRows{rows: rows}, nil
	case schemaCatalogColumnsQuery:
		names := sortedMapKeys(f.catalog.Columns)
		var rows [][]any
		for _, name := range names {
			for _, col := range f.catalog.Columns[name] {
				rows = append(rows, []any{name, col.Name, col.Type, col.NotNull, col.Generated})
			}
		}
		return &fakeSchemaRows{rows: rows}, nil
	case schemaCatalogConstraintsQuery:
		names := sortedMapKeys(f.catalog.Constraints)
		var rows [][]any
		for _, name := range names {
			for _, con := range f.catalog.Constraints[name] {
				rows = append(rows, []any{
					name, con.Name, con.Type, con.Validated,
					slices.Clone(con.Columns), con.RefTable, slices.Clone(con.RefColumns),
					con.OnDelete, con.CheckDef,
				})
			}
		}
		return &fakeSchemaRows{rows: rows}, nil
	case schemaCatalogUniqueIndexesQuery:
		names := sortedMapKeys(f.catalog.UniqueIndexes)
		var rows [][]any
		for _, name := range names {
			for _, idx := range f.catalog.UniqueIndexes[name] {
				rows = append(rows, []any{name, idx.Name, idx.Valid, slices.Clone(idx.Columns), idx.Predicate})
			}
		}
		return &fakeSchemaRows{rows: rows}, nil
	case schemaCatalogViewDepsQuery:
		names := sortedMapKeys(f.catalog.ViewDeps)
		var rows [][]any
		for _, name := range names {
			for _, dep := range f.catalog.ViewDeps[name] {
				rows = append(rows, []any{name, dep})
			}
		}
		return &fakeSchemaRows{rows: rows}, nil
	default:
		return nil, fmt.Errorf("unexpected Query SQL: %s", sql)
	}
}

func (f *fakeSchemaTx) Commit(_ context.Context) error {
	f.committed = true
	return nil
}

func (f *fakeSchemaTx) Rollback(_ context.Context) error {
	if !f.committed {
		f.rolledBack = true
	}
	return nil
}

func sortedMapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

type fakeSchemaRow struct {
	values []any
	err    error
}

func (r fakeSchemaRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	return scanFakeValues(dest, r.values)
}

type fakeSchemaRows struct {
	pgx.Rows
	rows   [][]any
	idx    int
	closed bool
}

func (r *fakeSchemaRows) Next() bool {
	if r.closed || r.idx >= len(r.rows) {
		return false
	}
	r.idx++
	return true
}

func (r *fakeSchemaRows) Scan(dest ...any) error {
	if r.idx <= 0 || r.idx > len(r.rows) {
		return errors.New("fakeSchemaRows: Scan called out of range")
	}
	return scanFakeValues(dest, r.rows[r.idx-1])
}

func (r *fakeSchemaRows) Err() error { return nil }
func (r *fakeSchemaRows) Close()     { r.closed = true }

func scanFakeValues(dest []any, src []any) error {
	if len(dest) != len(src) {
		return fmt.Errorf("scan arity mismatch: dest=%d src=%d", len(dest), len(src))
	}
	for i := range dest {
		switch d := dest[i].(type) {
		case *string:
			v, ok := src[i].(string)
			if !ok {
				return fmt.Errorf("arg %d: want string, got %T", i, src[i])
			}
			*d = v
		case *bool:
			v, ok := src[i].(bool)
			if !ok {
				return fmt.Errorf("arg %d: want bool, got %T", i, src[i])
			}
			*d = v
		case *int:
			v, ok := src[i].(int)
			if !ok {
				return fmt.Errorf("arg %d: want int, got %T", i, src[i])
			}
			*d = v
		case *[]string:
			v, ok := src[i].([]string)
			if !ok {
				return fmt.Errorf("arg %d: want []string, got %T", i, src[i])
			}
			*d = slices.Clone(v)
		default:
			return fmt.Errorf("arg %d: unsupported dest %T", i, dest[i])
		}
	}
	return nil
}

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrPostgresSchemaIncompatible reports that a schema with the expected
// version is missing required objects or has incompatible columns,
// constraints, or portal views.
var ErrPostgresSchemaIncompatible = errors.New("store: PostgreSQL schema catalog mismatch")

var postgresCanonicalSchemaDDLs = []string{
	postgresSchema, postgresProgressionSchema,
	postgresStaffOpsSchema, postgresAccountHistorySchema, postgresAccountNotesSchema,
	postgresNPCDefinitionsSchema, postgresInstanceRowsSchema, postgresGuildRowsSchema, postgresGuildPublicSchema,
	postgresAccountLeasesSchema, postgresChannelTicketsSchema, postgresChannelMessagesSchema,
	postgresMaintenanceSchema, postgresGameEventsSchema,
}

type schemaCatalogQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

type schemaTx interface {
	schemaCatalogQuerier
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

type schemaCatalogContract struct {
	Version     int
	Tables      []schemaTableContract
	PortalViews []schemaViewContract
}

type schemaTableContract struct {
	Name          string
	Columns       []schemaColumnContract
	PrimaryKey    []string
	Uniques       [][]string
	ForeignKeys   []schemaForeignKeyContract
	Checks        []schemaCheckContract
	UniqueIndexes []schemaUniqueIndexContract
}

type schemaColumnContract struct {
	Name      string
	Type      string
	NotNull   bool
	Generated string
}

type schemaForeignKeyContract struct {
	Columns    []string
	RefTable   string
	RefColumns []string
	OnDelete   string
}

type schemaCheckContract struct {
	Name string
	Expr string
	Raw  string
}

type schemaUniqueIndexContract struct {
	Name      string
	Columns   []string
	Predicate string
	RawPred   string
}

type schemaViewContract struct {
	Name            string
	SecurityBarrier bool
	Columns         []schemaColumnContract
	BaseRelations   []string
}

type observedRelation struct {
	Name    string
	Kind    string
	Options []string
}

type observedColumn struct {
	Name      string
	Type      string
	NotNull   bool
	Generated string
}

type observedConstraint struct {
	Name       string
	Type       string
	Validated  bool
	Columns    []string
	RefTable   string
	RefColumns []string
	OnDelete   string
	CheckDef   string
	CheckExpr  string
}

type observedUniqueIndex struct {
	Name      string
	Valid     bool
	Columns   []string
	Predicate string
}

type schemaCatalogSnapshot struct {
	Relations     map[string]observedRelation
	Columns       map[string][]observedColumn
	Constraints   map[string][]observedConstraint
	UniqueIndexes map[string][]observedUniqueIndex
	ViewDeps      map[string][]string
}

var (
	postgresSchemaContractOnce sync.Once
	postgresSchemaContract     schemaCatalogContract
	postgresSchemaContractErr  error
)

func postgresSchemaCatalogContract() (schemaCatalogContract, error) {
	postgresSchemaContractOnce.Do(func() {
		postgresSchemaContract, postgresSchemaContractErr = derivePostgresSchemaCatalog(
			postgresSchemaVersion, postgresCanonicalSchemaDDLs,
		)
	})
	return postgresSchemaContract, postgresSchemaContractErr
}

func runPostgresStoreStartup(apply func() error, fence func() error, finish func()) error {
	if err := apply(); err != nil {
		return fmt.Errorf("store: apply PostgreSQL schema: %w", err)
	}
	if fence != nil {
		if err := fence(); err != nil {
			return err
		}
	}
	finish()
	return nil
}

// applyPostgresSchemaTx installs the schema in an empty database or opens the
// current version. An older version changes only when upgradeFrom names it.
// Only the upgrade itself has the long limit. A normal start, also with an old
// upgradeFrom, keeps the short one.
func applyPostgresSchemaTx(parent context.Context, tx schemaTx, upgradeFrom int) error {
	ctx, cancel := context.WithTimeout(parent, postgresStartupTimeout)
	defer cancel()
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, postgresSchemaAdvisoryLock); err != nil {
		return err
	}

	var installed bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass(format('%I.schema_migrations', current_schema())) IS NOT NULL`).Scan(&installed); err != nil {
		return err
	}
	if installed {
		var version int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&version); err != nil {
			return err
		}
		if version != postgresSchemaVersion {
			upgrade, cancelUpgrade := context.WithTimeout(parent, postgresUpgradeTimeout)
			defer cancelUpgrade()
			if err := upgradePostgresSchemaTx(upgrade, tx, version, upgradeFrom); err != nil {
				return err
			}
			validation, cancelValidation := context.WithTimeout(parent, postgresStartupTimeout)
			defer cancelValidation()
			ctx = validation
			version = postgresSchemaVersion
		}
		if err := validatePostgresSchemaCatalog(ctx, tx, version); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}

	var occupied bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = current_schema() AND c.relkind IN ('r','p','v','m','f','S')
	)`).Scan(&occupied); err != nil {
		return err
	}
	if occupied {
		return errors.New("store: PostgreSQL schema is not empty and has no version")
	}
	for _, ddl := range postgresCanonicalSchemaDDLs {
		if _, err := tx.Exec(ctx, ddl); err != nil {
			return err
		}
	}
	// The catalog contract describes relations only, so the functions are separate.
	for _, function := range []string{postgresAccountPasswordFunction, postgresPaymentOrderFunction, postgresAccountEmailFunctions} {
		if _, err := tx.Exec(ctx, function); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations(version) VALUES ($1)`, postgresSchemaVersion); err != nil {
		return err
	}
	if err := validatePostgresSchemaCatalog(ctx, tx, postgresSchemaVersion); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func validatePostgresSchemaCatalog(ctx context.Context, q schemaCatalogQuerier, version int) error {
	contract, err := postgresSchemaCatalogContract()
	if err != nil {
		return fmt.Errorf("store: derive schema catalog contract: %w", err)
	}
	if version != contract.Version {
		return fmt.Errorf("%w: no contract for schema v%d (want v%d)", ErrPostgresSchemaIncompatible, version, contract.Version)
	}
	observed, err := loadPostgresSchemaCatalog(ctx, q)
	if err != nil {
		return fmt.Errorf("store: inspect PostgreSQL schema catalog: %w", err)
	}
	return contract.validate(observed)
}

const schemaCatalogRelationsQuery = `
SELECT c.relname, c.relkind::text, COALESCE(c.reloptions, ARRAY[]::text[])
FROM pg_catalog.pg_class c
JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = current_schema()
  AND c.relkind IN ('r', 'p', 'v', 'm')
ORDER BY c.relname`

const schemaCatalogColumnsQuery = `
SELECT c.relname, a.attname, pg_catalog.format_type(a.atttypid, a.atttypmod), a.attnotnull, a.attgenerated::text
FROM pg_catalog.pg_attribute a
JOIN pg_catalog.pg_class c ON c.oid = a.attrelid
JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = current_schema()
  AND c.relkind IN ('r', 'p', 'v', 'm')
  AND a.attnum > 0
  AND NOT a.attisdropped
ORDER BY c.relname, a.attnum`

const schemaCatalogConstraintsQuery = `
SELECT
	t.relname,
	con.conname,
	con.contype::text,
	con.convalidated,
	COALESCE(ARRAY(
		SELECT a.attname
		FROM pg_catalog.unnest(con.conkey) WITH ORDINALITY AS k(attnum, ord)
		JOIN pg_catalog.pg_attribute a
		  ON a.attrelid = t.oid AND a.attnum = k.attnum AND NOT a.attisdropped
		ORDER BY k.ord
	), ARRAY[]::text[]),
	COALESCE(rt.relname, ''),
	COALESCE(ARRAY(
		SELECT ra.attname
		FROM pg_catalog.unnest(con.confkey) WITH ORDINALITY AS k(attnum, ord)
		JOIN pg_catalog.pg_attribute ra
		  ON ra.attrelid = con.confrelid AND ra.attnum = k.attnum AND NOT ra.attisdropped
		ORDER BY k.ord
	), ARRAY[]::text[]),
	CASE WHEN con.contype = 'f' THEN con.confdeltype::text ELSE '' END,
	CASE WHEN con.contype = 'c' THEN pg_catalog.pg_get_constraintdef(con.oid, true) ELSE '' END
FROM pg_catalog.pg_constraint con
JOIN pg_catalog.pg_class t ON t.oid = con.conrelid
JOIN pg_catalog.pg_namespace n ON n.oid = t.relnamespace
LEFT JOIN pg_catalog.pg_class rt ON rt.oid = con.confrelid
LEFT JOIN pg_catalog.pg_namespace rn ON rn.oid = rt.relnamespace
WHERE n.nspname = current_schema()
  AND t.relkind IN ('r', 'p')
  AND con.contype IN ('p', 'u', 'f', 'c')
  AND (con.contype <> 'f' OR rn.nspname = current_schema())
ORDER BY t.relname, con.conname`

const schemaCatalogUniqueIndexesQuery = `
SELECT
	t.relname,
	ic.relname,
	i.indisvalid AND i.indisready,
	COALESCE(ARRAY(
		SELECT COALESCE(a.attname, '')
		FROM pg_catalog.generate_series(0, i.indnkeyatts - 1) AS k(pos)
		LEFT JOIN pg_catalog.pg_attribute a
		  ON a.attrelid = t.oid AND a.attnum = i.indkey[k.pos] AND NOT a.attisdropped
		ORDER BY k.pos
	), ARRAY[]::text[]),
	COALESCE(pg_catalog.pg_get_expr(i.indpred, i.indrelid), '')
FROM pg_catalog.pg_index i
JOIN pg_catalog.pg_class t ON t.oid = i.indrelid
JOIN pg_catalog.pg_class ic ON ic.oid = i.indexrelid
JOIN pg_catalog.pg_namespace n ON n.oid = t.relnamespace
WHERE n.nspname = current_schema()
  AND t.relkind IN ('r', 'p')
  AND i.indisunique
ORDER BY t.relname, ic.relname`

const schemaCatalogViewDepsQuery = `
SELECT DISTINCT v.relname, ref.relname
FROM pg_catalog.pg_class v
JOIN pg_catalog.pg_namespace vn ON vn.oid = v.relnamespace
JOIN pg_catalog.pg_rewrite rw ON rw.ev_class = v.oid
JOIN pg_catalog.pg_depend d ON d.classid = 'pg_catalog.pg_rewrite'::regclass AND d.objid = rw.oid
JOIN pg_catalog.pg_class ref ON d.refclassid = 'pg_catalog.pg_class'::regclass AND ref.oid = d.refobjid
JOIN pg_catalog.pg_namespace rn ON rn.oid = ref.relnamespace
WHERE vn.nspname = current_schema()
  AND rn.nspname = current_schema()
  AND v.relkind = 'v'
  AND ref.oid <> v.oid
  AND ref.relkind IN ('r', 'p', 'v', 'm')
ORDER BY v.relname, ref.relname`

func loadPostgresSchemaCatalog(ctx context.Context, q schemaCatalogQuerier) (schemaCatalogSnapshot, error) {
	snap := schemaCatalogSnapshot{
		Relations:     make(map[string]observedRelation),
		Columns:       make(map[string][]observedColumn),
		Constraints:   make(map[string][]observedConstraint),
		UniqueIndexes: make(map[string][]observedUniqueIndex),
		ViewDeps:      make(map[string][]string),
	}

	rows, err := q.Query(ctx, schemaCatalogRelationsQuery)
	if err != nil {
		return snap, err
	}
	for rows.Next() {
		var rel observedRelation
		if err := rows.Scan(&rel.Name, &rel.Kind, &rel.Options); err != nil {
			rows.Close()
			return snap, err
		}
		snap.Relations[rel.Name] = rel
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return snap, err
	}
	rows.Close()

	rows, err = q.Query(ctx, schemaCatalogColumnsQuery)
	if err != nil {
		return snap, err
	}
	for rows.Next() {
		var relName string
		var col observedColumn
		if err := rows.Scan(&relName, &col.Name, &col.Type, &col.NotNull, &col.Generated); err != nil {
			rows.Close()
			return snap, err
		}
		snap.Columns[relName] = append(snap.Columns[relName], col)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return snap, err
	}
	rows.Close()

	rows, err = q.Query(ctx, schemaCatalogConstraintsQuery)
	if err != nil {
		return snap, err
	}
	for rows.Next() {
		var relName string
		var con observedConstraint
		if err := rows.Scan(&relName, &con.Name, &con.Type, &con.Validated, &con.Columns,
			&con.RefTable, &con.RefColumns, &con.OnDelete, &con.CheckDef); err != nil {
			rows.Close()
			return snap, err
		}
		if con.Type == "c" && con.CheckDef != "" {
			con.CheckExpr = canonicalizeObservedSQLExpr(con.CheckDef)
		}
		snap.Constraints[relName] = append(snap.Constraints[relName], con)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return snap, err
	}
	rows.Close()

	rows, err = q.Query(ctx, schemaCatalogUniqueIndexesQuery)
	if err != nil {
		return snap, err
	}
	for rows.Next() {
		var relName, rawPred string
		var idx observedUniqueIndex
		if err := rows.Scan(&relName, &idx.Name, &idx.Valid, &idx.Columns, &rawPred); err != nil {
			rows.Close()
			return snap, err
		}
		if rawPred != "" {
			idx.Predicate = canonicalizeObservedSQLExpr(rawPred)
		}
		snap.UniqueIndexes[relName] = append(snap.UniqueIndexes[relName], idx)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return snap, err
	}
	rows.Close()

	rows, err = q.Query(ctx, schemaCatalogViewDepsQuery)
	if err != nil {
		return snap, err
	}
	for rows.Next() {
		var viewName, refName string
		if err := rows.Scan(&viewName, &refName); err != nil {
			rows.Close()
			return snap, err
		}
		snap.ViewDeps[viewName] = append(snap.ViewDeps[viewName], refName)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return snap, err
	}
	rows.Close()

	return snap, nil
}

func (c schemaCatalogContract) validate(observed schemaCatalogSnapshot) error {
	var mismatches []string
	mismatches = append(mismatches, c.validateTables(observed)...)
	mismatches = append(mismatches, c.validatePortalViews(observed)...)
	if len(mismatches) == 0 {
		return nil
	}
	return fmt.Errorf("%w (v%d): %s", ErrPostgresSchemaIncompatible, c.Version, strings.Join(mismatches, "; "))
}

func (c schemaCatalogContract) validateTables(observed schemaCatalogSnapshot) []string {
	var mismatches []string
	for _, want := range c.Tables {
		rel, ok := observed.Relations[want.Name]
		if !ok {
			mismatches = append(mismatches, fmt.Sprintf("missing table %q", want.Name))
			continue
		}
		if rel.Kind != "r" && rel.Kind != "p" {
			mismatches = append(mismatches, fmt.Sprintf("relation %q has kind %q, want table", want.Name, rel.Kind))
			continue
		}

		obsCols := make(map[string]observedColumn, len(observed.Columns[want.Name]))
		for _, col := range observed.Columns[want.Name] {
			obsCols[col.Name] = col
		}
		for _, wantCol := range want.Columns {
			gotCol, exists := obsCols[wantCol.Name]
			if !exists {
				mismatches = append(mismatches, fmt.Sprintf("table %q: missing column %q", want.Name, wantCol.Name))
				continue
			}
			if gotCol.Type != wantCol.Type {
				mismatches = append(mismatches, fmt.Sprintf("table %q: column %q type %q, want %q",
					want.Name, wantCol.Name, gotCol.Type, wantCol.Type))
			}
			if gotCol.NotNull != wantCol.NotNull {
				mismatches = append(mismatches, fmt.Sprintf("table %q: column %q not_null=%t, want %t",
					want.Name, wantCol.Name, gotCol.NotNull, wantCol.NotNull))
			}
			if gotCol.Generated != wantCol.Generated {
				mismatches = append(mismatches, fmt.Sprintf("table %q: column %q generated=%q, want %q",
					want.Name, wantCol.Name, gotCol.Generated, wantCol.Generated))
			}
		}

		cons := observed.Constraints[want.Name]
		if len(want.PrimaryKey) > 0 {
			mismatches = append(mismatches, validatePrimaryKey(want.Name, want.PrimaryKey, cons)...)
		}
		for _, wantUnique := range want.Uniques {
			if msg := validateUniqueConstraint(want.Name, wantUnique, cons); msg != "" {
				mismatches = append(mismatches, msg)
			}
		}
		for _, wantFK := range want.ForeignKeys {
			if msg := validateForeignKey(want.Name, wantFK, cons); msg != "" {
				mismatches = append(mismatches, msg)
			}
		}
		for _, wantCheck := range want.Checks {
			if msg := validateCheckConstraint(want.Name, wantCheck, cons); msg != "" {
				mismatches = append(mismatches, msg)
			}
		}
		for _, wantIdx := range want.UniqueIndexes {
			if msg := validateUniqueIndex(want.Name, wantIdx, observed.UniqueIndexes[want.Name]); msg != "" {
				mismatches = append(mismatches, msg)
			}
		}
	}
	return mismatches
}

// validatePortalViews confirms portal view compatibility separately within the
// same schema catalog contract.
func (c schemaCatalogContract) validatePortalViews(observed schemaCatalogSnapshot) []string {
	var mismatches []string
	for _, want := range c.PortalViews {
		rel, ok := observed.Relations[want.Name]
		if !ok {
			mismatches = append(mismatches, fmt.Sprintf("missing portal view %q", want.Name))
			continue
		}
		if rel.Kind != "v" {
			mismatches = append(mismatches, fmt.Sprintf("portal view %q: relation has kind %q, want view", want.Name, rel.Kind))
			continue
		}
		if want.SecurityBarrier && !hasRelOptionBoolTrue(rel.Options, "security_barrier") {
			mismatches = append(mismatches, fmt.Sprintf("portal view %q: missing security_barrier=true option", want.Name))
		}

		obsCols := make(map[string]observedColumn, len(observed.Columns[want.Name]))
		for _, col := range observed.Columns[want.Name] {
			obsCols[col.Name] = col
		}
		wantColSet := make(map[string]struct{}, len(want.Columns))
		for _, wantCol := range want.Columns {
			wantColSet[wantCol.Name] = struct{}{}
			gotCol, exists := obsCols[wantCol.Name]
			if !exists {
				mismatches = append(mismatches, fmt.Sprintf("portal view %q: missing column %q", want.Name, wantCol.Name))
				continue
			}
			if gotCol.Type != wantCol.Type {
				mismatches = append(mismatches, fmt.Sprintf("portal view %q: column %q type %q, want %q",
					want.Name, wantCol.Name, gotCol.Type, wantCol.Type))
			}
		}
		for _, gotCol := range observed.Columns[want.Name] {
			if _, expected := wantColSet[gotCol.Name]; !expected {
				mismatches = append(mismatches, fmt.Sprintf("portal view %q: unexpected column %q", want.Name, gotCol.Name))
			}
		}
		deps := observed.ViewDeps[want.Name]
		for _, base := range want.BaseRelations {
			if !slices.Contains(deps, base) {
				mismatches = append(mismatches, fmt.Sprintf("portal view %q: missing base relation dependency %q", want.Name, base))
			}
		}
	}
	return mismatches
}

func validatePrimaryKey(table string, want []string, cons []observedConstraint) []string {
	for _, con := range cons {
		if con.Type != "p" {
			continue
		}
		if !slices.Equal(con.Columns, want) {
			return []string{fmt.Sprintf("table %q: primary key (%s), want (%s)",
				table, strings.Join(con.Columns, ", "), strings.Join(want, ", "))}
		}
		if !con.Validated {
			return []string{fmt.Sprintf("table %q: primary key (%s) is not validated",
				table, strings.Join(want, ", "))}
		}
		return nil
	}
	return []string{fmt.Sprintf("table %q: missing primary key (%s)", table, strings.Join(want, ", "))}
}

func validateUniqueConstraint(table string, want []string, cons []observedConstraint) string {
	wantKey := sortedColumnsKey(want)
	unvalidated := false
	for _, con := range cons {
		if con.Type != "u" {
			continue
		}
		if sortedColumnsKey(con.Columns) == wantKey {
			if con.Validated {
				return ""
			}
			unvalidated = true
		}
	}
	if unvalidated {
		return fmt.Sprintf("table %q: unique constraint (%s) is not validated", table, strings.Join(want, ", "))
	}
	return fmt.Sprintf("table %q: missing unique constraint (%s)", table, strings.Join(want, ", "))
}

func validateForeignKey(table string, want schemaForeignKeyContract, cons []observedConstraint) string {
	var wrongDelete string
	unvalidated := false
	for _, con := range cons {
		if con.Type != "f" {
			continue
		}
		if con.RefTable != want.RefTable || !slices.Equal(con.Columns, want.Columns) || !slices.Equal(con.RefColumns, want.RefColumns) {
			continue
		}
		if con.OnDelete != want.OnDelete {
			wrongDelete = con.OnDelete
			continue
		}
		if !con.Validated {
			unvalidated = true
			continue
		}
		return ""
	}
	if unvalidated {
		return fmt.Sprintf("table %q: foreign key (%s) references %s(%s) is not validated",
			table, strings.Join(want.Columns, ", "), want.RefTable, strings.Join(want.RefColumns, ", "))
	}
	if wrongDelete != "" {
		return fmt.Sprintf("table %q: foreign key (%s) references %s(%s) has ON DELETE %s, want %s",
			table, strings.Join(want.Columns, ", "), want.RefTable, strings.Join(want.RefColumns, ", "),
			fkDeleteActionName(wrongDelete), fkDeleteActionName(want.OnDelete))
	}
	return fmt.Sprintf("table %q: missing foreign key (%s) references %s(%s) ON DELETE %s",
		table, strings.Join(want.Columns, ", "), want.RefTable, strings.Join(want.RefColumns, ", "),
		fkDeleteActionName(want.OnDelete))
}

func validateCheckConstraint(table string, want schemaCheckContract, cons []observedConstraint) string {
	namedExprMismatch := false
	unvalidated := false
	for _, con := range cons {
		if con.Type != "c" {
			continue
		}
		expr := con.CheckExpr
		if expr == "" && con.CheckDef != "" {
			expr = canonicalizeObservedSQLExpr(con.CheckDef)
		}
		if want.Name != "" {
			if con.Name != want.Name {
				continue
			}
			if expr != want.Expr {
				namedExprMismatch = true
				continue
			}
			if !con.Validated {
				unvalidated = true
				continue
			}
			return ""
		}
		if expr == want.Expr {
			if con.Validated {
				return ""
			}
			unvalidated = true
		}
	}
	if want.Name != "" {
		if unvalidated {
			return fmt.Sprintf("table %q: check constraint %q is not validated", table, want.Name)
		}
		if namedExprMismatch {
			return fmt.Sprintf("table %q: check constraint %q expression mismatch, want (%s)", table, want.Name, want.Raw)
		}
		return fmt.Sprintf("table %q: missing check constraint %q (%s)", table, want.Name, want.Raw)
	}
	if unvalidated {
		return fmt.Sprintf("table %q: check constraint (%s) is not validated", table, want.Raw)
	}
	return fmt.Sprintf("table %q: missing check constraint (%s)", table, want.Raw)
}

func validateUniqueIndex(table string, want schemaUniqueIndexContract, idxs []observedUniqueIndex) string {
	wantKey := sortedColumnsKey(want.Columns)
	invalid := false
	for _, idx := range idxs {
		if sortedColumnsKey(idx.Columns) != wantKey {
			continue
		}
		pred := idx.Predicate
		if pred != "" {
			pred = canonicalizeObservedSQLExpr(pred)
		}
		if pred != want.Predicate {
			continue
		}
		if idx.Valid {
			return ""
		}
		invalid = true
	}
	desc := fmt.Sprintf("(%s)", strings.Join(want.Columns, ", "))
	if want.RawPred != "" {
		desc += " WHERE " + want.RawPred
	}
	if invalid {
		return fmt.Sprintf("table %q: unique index %s is invalid", table, desc)
	}
	return fmt.Sprintf("table %q: missing valid unique index %s", table, desc)
}

func sortedColumnsKey(cols []string) string {
	cp := slices.Clone(cols)
	slices.Sort(cp)
	return strings.Join(cp, ",")
}

func fkDeleteActionName(code string) string {
	switch code {
	case "a":
		return "NO ACTION"
	case "r":
		return "RESTRICT"
	case "c":
		return "CASCADE"
	case "n":
		return "SET NULL"
	case "d":
		return "SET DEFAULT"
	default:
		return code
	}
}

func hasRelOptionBoolTrue(opts []string, key string) bool {
	prefix := strings.ToLower(key) + "="
	for _, opt := range opts {
		lower := strings.ToLower(strings.TrimSpace(opt))
		if !strings.HasPrefix(lower, prefix) {
			continue
		}
		switch strings.TrimPrefix(lower, prefix) {
		case "true", "on", "1", "yes":
			return true
		}
	}
	return false
}

// --- Canonical DDL derivation ---

type sqlTokenKind uint8

const (
	sqlTokIdent sqlTokenKind = iota
	sqlTokString
	sqlTokNumber
	sqlTokSymbol
)

type sqlToken struct {
	kind sqlTokenKind
	val  string
}

func (t sqlToken) isIdent(s string) bool { return t.kind == sqlTokIdent && t.val == s }
func (t sqlToken) isSym(s string) bool   { return t.kind == sqlTokSymbol && t.val == s }

func tokenizeSQL(src string) ([]sqlToken, error) {
	var out []sqlToken
	for i := 0; i < len(src); {
		ch := src[i]
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			i++
			continue
		}
		if ch == '-' && i+1 < len(src) && src[i+1] == '-' {
			i += 2
			for i < len(src) && src[i] != '\n' {
				i++
			}
			continue
		}
		if ch == '/' && i+1 < len(src) && src[i+1] == '*' {
			i += 2
			closed := false
			for i+1 < len(src) {
				if src[i] == '*' && src[i+1] == '/' {
					i += 2
					closed = true
					break
				}
				i++
			}
			if !closed {
				return nil, errors.New("unterminated SQL block comment")
			}
			continue
		}
		if ch == '\'' {
			i++
			var b strings.Builder
			closed := false
			for i < len(src) {
				if src[i] == '\'' {
					if i+1 < len(src) && src[i+1] == '\'' {
						b.WriteByte('\'')
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				b.WriteByte(src[i])
				i++
			}
			if !closed {
				return nil, errors.New("unterminated SQL string literal")
			}
			out = append(out, sqlToken{kind: sqlTokString, val: b.String()})
			continue
		}
		if ch == '"' {
			i++
			var b strings.Builder
			closed := false
			for i < len(src) {
				if src[i] == '"' {
					if i+1 < len(src) && src[i+1] == '"' {
						b.WriteByte('"')
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				b.WriteByte(src[i])
				i++
			}
			if !closed {
				return nil, errors.New("unterminated SQL quoted identifier")
			}
			out = append(out, sqlToken{kind: sqlTokIdent, val: strings.ToLower(b.String())})
			continue
		}
		if ch >= '0' && ch <= '9' {
			start := i
			for i < len(src) && src[i] >= '0' && src[i] <= '9' {
				i++
			}
			if i+1 < len(src) && src[i] == '.' && src[i+1] >= '0' && src[i+1] <= '9' {
				i++
				for i < len(src) && src[i] >= '0' && src[i] <= '9' {
					i++
				}
			}
			out = append(out, sqlToken{kind: sqlTokNumber, val: src[start:i]})
			continue
		}
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_' {
			start := i
			i++
			for i < len(src) {
				c := src[i]
				if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '$' {
					i++
				} else {
					break
				}
			}
			out = append(out, sqlToken{kind: sqlTokIdent, val: strings.ToLower(src[start:i])})
			continue
		}
		if i+2 < len(src) && src[i:i+3] == "->>" {
			out = append(out, sqlToken{kind: sqlTokSymbol, val: "->>"})
			i += 3
			continue
		}
		if i+1 < len(src) {
			two := src[i : i+2]
			if two == "::" || two == "<>" || two == "!=" || two == "<=" || two == ">=" || two == "->" {
				out = append(out, sqlToken{kind: sqlTokSymbol, val: two})
				i += 2
				continue
			}
		}
		switch ch {
		case '(', ')', '[', ']', ',', ';', '.', '=', '<', '>', '+', '-', '*', '/', '~':
			out = append(out, sqlToken{kind: sqlTokSymbol, val: string(ch)})
			i++
		default:
			return nil, fmt.Errorf("unexpected SQL character %q", ch)
		}
	}
	return out, nil
}

func splitSQLStatements(tokens []sqlToken) [][]sqlToken {
	var stmts [][]sqlToken
	depth := 0
	start := 0
	for i, tok := range tokens {
		if tok.isSym("(") {
			depth++
		} else if tok.isSym(")") && depth > 0 {
			depth--
		} else if tok.isSym(";") && depth == 0 {
			if i > start {
				stmts = append(stmts, tokens[start:i])
			}
			start = i + 1
		}
	}
	if start < len(tokens) {
		stmts = append(stmts, tokens[start:])
	}
	return stmts
}

func derivePostgresSchemaCatalog(version int, ddls []string) (schemaCatalogContract, error) {
	contract := schemaCatalogContract{Version: version}
	tableMap := make(map[string]schemaTableContract)
	var tableOrder []string
	var pendingUniqueIndexes [][]sqlToken
	var pendingViews [][]sqlToken

	for _, ddl := range ddls {
		tokens, err := tokenizeSQL(ddl)
		if err != nil {
			return schemaCatalogContract{}, fmt.Errorf("tokenize DDL: %w", err)
		}
		for _, stmt := range splitSQLStatements(tokens) {
			if len(stmt) == 0 {
				continue
			}
			if stmt[0].isIdent("insert") {
				continue
			}
			if !stmt[0].isIdent("create") {
				return schemaCatalogContract{}, fmt.Errorf("unsupported DDL statement starting with %q", stmt[0].val)
			}
			switch {
			case len(stmt) >= 2 && stmt[1].isIdent("table"):
				tbl, err := parseCreateTable(stmt)
				if err != nil {
					return schemaCatalogContract{}, err
				}
				if _, exists := tableMap[tbl.Name]; exists {
					return schemaCatalogContract{}, fmt.Errorf("duplicate table declaration %q", tbl.Name)
				}
				tableMap[tbl.Name] = tbl
				tableOrder = append(tableOrder, tbl.Name)
			case len(stmt) >= 3 && stmt[1].isIdent("unique") && stmt[2].isIdent("index"):
				pendingUniqueIndexes = append(pendingUniqueIndexes, stmt)
			case len(stmt) >= 2 && stmt[1].isIdent("index"):
				continue
			case (len(stmt) >= 2 && stmt[1].isIdent("view")) ||
				(len(stmt) >= 4 && stmt[1].isIdent("or") && stmt[2].isIdent("replace") && stmt[3].isIdent("view")):
				pendingViews = append(pendingViews, stmt)
			default:
				return schemaCatalogContract{}, fmt.Errorf("unsupported CREATE statement: %s", formatSQLTokens(stmt[:min(len(stmt), 4)]))
			}
		}
	}

	for _, stmt := range pendingUniqueIndexes {
		tableName, idx, err := parseCreateUniqueIndex(stmt)
		if err != nil {
			return schemaCatalogContract{}, err
		}
		tbl, ok := tableMap[tableName]
		if !ok {
			return schemaCatalogContract{}, fmt.Errorf("unique index %q references unknown table %q", idx.Name, tableName)
		}
		tbl.UniqueIndexes = append(tbl.UniqueIndexes, idx)
		tableMap[tableName] = tbl
	}

	for _, name := range tableOrder {
		contract.Tables = append(contract.Tables, tableMap[name])
	}

	seenViews := make(map[string]struct{}, len(pendingViews))
	for _, stmt := range pendingViews {
		view, err := parseCreateView(stmt, tableMap)
		if err != nil {
			return schemaCatalogContract{}, err
		}
		if _, exists := seenViews[view.Name]; exists {
			return schemaCatalogContract{}, fmt.Errorf("duplicate view declaration %q", view.Name)
		}
		seenViews[view.Name] = struct{}{}
		contract.PortalViews = append(contract.PortalViews, view)
	}

	return contract, nil
}

func findMatchingParen(tokens []sqlToken, openIdx int) (int, error) {
	if openIdx >= len(tokens) || !tokens[openIdx].isSym("(") {
		return -1, errors.New("expected '('")
	}
	depth := 0
	for i := openIdx; i < len(tokens); i++ {
		if tokens[i].isSym("(") {
			depth++
		} else if tokens[i].isSym(")") {
			depth--
			if depth == 0 {
				return i, nil
			}
		}
	}
	return -1, errors.New("unclosed '('")
}

func splitTopLevelCommas(tokens []sqlToken) [][]sqlToken {
	var parts [][]sqlToken
	parenDepth := 0
	caseDepth := 0
	start := 0
	for i, tok := range tokens {
		switch {
		case tok.isSym("("):
			parenDepth++
		case tok.isSym(")") && parenDepth > 0:
			parenDepth--
		case tok.isIdent("case"):
			caseDepth++
		case tok.isIdent("end") && caseDepth > 0:
			caseDepth--
		case tok.isSym(",") && parenDepth == 0 && caseDepth == 0:
			parts = append(parts, tokens[start:i])
			start = i + 1
		}
	}
	if start < len(tokens) {
		parts = append(parts, tokens[start:])
	}
	return parts
}

func parseIdentList(tokens []sqlToken, openIdx int) ([]string, int, error) {
	endIdx, err := findMatchingParen(tokens, openIdx)
	if err != nil {
		return nil, openIdx, err
	}
	parts := splitTopLevelCommas(tokens[openIdx+1 : endIdx])
	cols := make([]string, 0, len(parts))
	for _, part := range parts {
		if len(part) != 1 || part[0].kind != sqlTokIdent {
			return nil, openIdx, fmt.Errorf("expected column identifier in list, got %q", formatSQLTokens(part))
		}
		cols = append(cols, part[0].val)
	}
	return cols, endIdx + 1, nil
}

func parseSQLDataType(tokens []sqlToken, pos int) (string, bool, int, error) {
	if pos >= len(tokens) || tokens[pos].kind != sqlTokIdent {
		return "", false, pos, errors.New("expected SQL data type")
	}
	base := tokens[pos].val
	pos++
	switch base {
	case "timestamp", "time":
		if pos+2 < len(tokens) && tokens[pos+1].isIdent("time") && tokens[pos+2].isIdent("zone") {
			if tokens[pos].isIdent("with") {
				base += " with time zone"
				pos += 3
			} else if tokens[pos].isIdent("without") {
				base += " without time zone"
				pos += 3
			}
		}
	case "character":
		if pos < len(tokens) && tokens[pos].isIdent("varying") {
			base = "character varying"
			pos++
		}
	case "double":
		if pos < len(tokens) && tokens[pos].isIdent("precision") {
			base = "double precision"
			pos++
		}
	}
	if pos < len(tokens) && tokens[pos].isSym("(") {
		endIdx, err := findMatchingParen(tokens, pos)
		if err != nil {
			return "", false, pos, err
		}
		pos = endIdx + 1
	}
	arraySuffix := ""
	for pos+1 < len(tokens) && tokens[pos].isSym("[") && tokens[pos+1].isSym("]") {
		arraySuffix += "[]"
		pos += 2
	}
	notNull := false
	switch base {
	case "bigserial":
		base = "bigint"
		notNull = true
	case "serial":
		base = "integer"
		notNull = true
	case "smallserial":
		base = "smallint"
		notNull = true
	case "int", "int4":
		base = "integer"
	case "int8":
		base = "bigint"
	case "int2":
		base = "smallint"
	case "bool":
		base = "boolean"
	case "timestamptz":
		base = "timestamp with time zone"
	case "timestamp":
		base = "timestamp without time zone"
	case "varchar":
		base = "character varying"
	}
	return base + arraySuffix, notNull, pos, nil
}

func parseReferencesClause(tokens []sqlToken, pos int, localCols []string) (schemaForeignKeyContract, int, error) {
	if pos >= len(tokens) || tokens[pos].kind != sqlTokIdent {
		return schemaForeignKeyContract{}, pos, errors.New("expected referenced table name")
	}
	fk := schemaForeignKeyContract{
		Columns:  slices.Clone(localCols),
		RefTable: tokens[pos].val,
		OnDelete: "a",
	}
	pos++
	if pos < len(tokens) && tokens[pos].isSym("(") {
		refCols, nextPos, err := parseIdentList(tokens, pos)
		if err != nil {
			return schemaForeignKeyContract{}, pos, err
		}
		fk.RefColumns = refCols
		pos = nextPos
	} else {
		fk.RefColumns = slices.Clone(localCols)
	}
	for pos+2 < len(tokens) && tokens[pos].isIdent("on") && (tokens[pos+1].isIdent("delete") || tokens[pos+1].isIdent("update")) {
		isDelete := tokens[pos+1].isIdent("delete")
		pos += 2
		action := ""
		switch {
		case tokens[pos].isIdent("cascade"):
			action = "c"
			pos++
		case tokens[pos].isIdent("restrict"):
			action = "r"
			pos++
		case pos+1 < len(tokens) && tokens[pos].isIdent("no") && tokens[pos+1].isIdent("action"):
			action = "a"
			pos += 2
		case pos+1 < len(tokens) && tokens[pos].isIdent("set") && tokens[pos+1].isIdent("null"):
			action = "n"
			pos += 2
		case pos+1 < len(tokens) && tokens[pos].isIdent("set") && tokens[pos+1].isIdent("default"):
			action = "d"
			pos += 2
		default:
			return schemaForeignKeyContract{}, pos, fmt.Errorf("unsupported ON action %q", tokens[pos].val)
		}
		if isDelete {
			fk.OnDelete = action
		}
	}
	return fk, pos, nil
}

func isColumnClauseStarter(tok sqlToken) bool {
	if tok.kind != sqlTokIdent {
		return false
	}
	switch tok.val {
	case "not", "null", "primary", "unique", "check", "references", "constraint", "generated", "default":
		return true
	}
	return false
}

func parseCreateTable(stmt []sqlToken) (schemaTableContract, error) {
	pos := 2
	if pos+2 < len(stmt) && stmt[pos].isIdent("if") && stmt[pos+1].isIdent("not") && stmt[pos+2].isIdent("exists") {
		pos += 3
	}
	if pos >= len(stmt) || stmt[pos].kind != sqlTokIdent {
		return schemaTableContract{}, errors.New("CREATE TABLE missing table name")
	}
	tbl := schemaTableContract{Name: stmt[pos].val}
	pos++
	endIdx, err := findMatchingParen(stmt, pos)
	if err != nil {
		return schemaTableContract{}, fmt.Errorf("table %q: %w", tbl.Name, err)
	}
	elements := splitTopLevelCommas(stmt[pos+1 : endIdx])
	for _, elem := range elements {
		if len(elem) == 0 {
			continue
		}
		if elem[0].kind == sqlTokIdent && (elem[0].val == "constraint" || elem[0].val == "primary" ||
			elem[0].val == "unique" || elem[0].val == "check" || elem[0].val == "foreign") {
			p := 0
			conName := ""
			if elem[p].isIdent("constraint") {
				if p+1 >= len(elem) || elem[p+1].kind != sqlTokIdent {
					return schemaTableContract{}, fmt.Errorf("table %q: missing constraint name", tbl.Name)
				}
				conName = elem[p+1].val
				p += 2
			}
			if p >= len(elem) || elem[p].kind != sqlTokIdent {
				return schemaTableContract{}, fmt.Errorf("table %q: invalid table constraint", tbl.Name)
			}
			switch elem[p].val {
			case "primary":
				if p+1 >= len(elem) || !elem[p+1].isIdent("key") {
					return schemaTableContract{}, fmt.Errorf("table %q: expected KEY after PRIMARY", tbl.Name)
				}
				cols, _, err := parseIdentList(elem, p+2)
				if err != nil {
					return schemaTableContract{}, fmt.Errorf("table %q primary key: %w", tbl.Name, err)
				}
				tbl.PrimaryKey = cols
			case "unique":
				cols, _, err := parseIdentList(elem, p+1)
				if err != nil {
					return schemaTableContract{}, fmt.Errorf("table %q unique constraint: %w", tbl.Name, err)
				}
				tbl.Uniques = append(tbl.Uniques, cols)
			case "check":
				checkEnd, err := findMatchingParen(elem, p+1)
				if err != nil {
					return schemaTableContract{}, fmt.Errorf("table %q check constraint: %w", tbl.Name, err)
				}
				inner := elem[p+2 : checkEnd]
				canon, err := canonicalizeSQLTokens(inner)
				if err != nil {
					return schemaTableContract{}, fmt.Errorf("table %q check %q: %w", tbl.Name, formatSQLTokens(inner), err)
				}
				tbl.Checks = append(tbl.Checks, schemaCheckContract{
					Name: conName,
					Expr: canon,
					Raw:  formatSQLTokens(inner),
				})
			case "foreign":
				if p+1 >= len(elem) || !elem[p+1].isIdent("key") {
					return schemaTableContract{}, fmt.Errorf("table %q: expected KEY after FOREIGN", tbl.Name)
				}
				cols, nextPos, err := parseIdentList(elem, p+2)
				if err != nil {
					return schemaTableContract{}, fmt.Errorf("table %q foreign key: %w", tbl.Name, err)
				}
				if nextPos >= len(elem) || !elem[nextPos].isIdent("references") {
					return schemaTableContract{}, fmt.Errorf("table %q: expected REFERENCES in foreign key", tbl.Name)
				}
				fk, _, err := parseReferencesClause(elem, nextPos+1, cols)
				if err != nil {
					return schemaTableContract{}, fmt.Errorf("table %q foreign key: %w", tbl.Name, err)
				}
				tbl.ForeignKeys = append(tbl.ForeignKeys, fk)
			default:
				return schemaTableContract{}, fmt.Errorf("table %q: unsupported table constraint %q", tbl.Name, elem[p].val)
			}
			continue
		}

		if elem[0].kind != sqlTokIdent {
			return schemaTableContract{}, fmt.Errorf("table %q: expected column name, got %q", tbl.Name, elem[0].val)
		}
		colType, serialNotNull, p, err := parseSQLDataType(elem, 1)
		if err != nil {
			return schemaTableContract{}, fmt.Errorf("table %q column %q: %w", tbl.Name, elem[0].val, err)
		}
		col := schemaColumnContract{Name: elem[0].val, Type: colType, NotNull: serialNotNull}
		inlineName := ""
		for p < len(elem) {
			if elem[p].kind != sqlTokIdent {
				return schemaTableContract{}, fmt.Errorf("table %q column %q: unexpected token %q", tbl.Name, col.Name, elem[p].val)
			}
			switch elem[p].val {
			case "constraint":
				if p+1 >= len(elem) || elem[p+1].kind != sqlTokIdent {
					return schemaTableContract{}, fmt.Errorf("table %q column %q: missing constraint name", tbl.Name, col.Name)
				}
				inlineName = elem[p+1].val
				p += 2
			case "not":
				if p+1 >= len(elem) || !elem[p+1].isIdent("null") {
					return schemaTableContract{}, fmt.Errorf("table %q column %q: expected NULL after NOT", tbl.Name, col.Name)
				}
				col.NotNull = true
				p += 2
				inlineName = ""
			case "null":
				p++
				inlineName = ""
			case "primary":
				if p+1 >= len(elem) || !elem[p+1].isIdent("key") {
					return schemaTableContract{}, fmt.Errorf("table %q column %q: expected KEY after PRIMARY", tbl.Name, col.Name)
				}
				col.NotNull = true
				tbl.PrimaryKey = []string{col.Name}
				p += 2
				inlineName = ""
			case "unique":
				tbl.Uniques = append(tbl.Uniques, []string{col.Name})
				p++
				inlineName = ""
			case "default":
				p++
				depth := 0
				for p < len(elem) {
					if elem[p].isSym("(") {
						depth++
					} else if elem[p].isSym(")") && depth > 0 {
						depth--
					} else if depth == 0 && isColumnClauseStarter(elem[p]) {
						break
					}
					p++
				}
				inlineName = ""
			case "generated":
				if p+2 >= len(elem) || !elem[p+1].isIdent("always") || !elem[p+2].isIdent("as") {
					return schemaTableContract{}, fmt.Errorf("table %q column %q: unsupported GENERATED clause", tbl.Name, col.Name)
				}
				genEnd, err := findMatchingParen(elem, p+3)
				if err != nil {
					return schemaTableContract{}, fmt.Errorf("table %q column %q generated: %w", tbl.Name, col.Name, err)
				}
				p = genEnd + 1
				if p >= len(elem) || !elem[p].isIdent("stored") {
					return schemaTableContract{}, fmt.Errorf("table %q column %q: expected STORED", tbl.Name, col.Name)
				}
				col.Generated = "s"
				p++
				inlineName = ""
			case "check":
				checkEnd, err := findMatchingParen(elem, p+1)
				if err != nil {
					return schemaTableContract{}, fmt.Errorf("table %q column %q check: %w", tbl.Name, col.Name, err)
				}
				inner := elem[p+2 : checkEnd]
				canon, err := canonicalizeSQLTokens(inner)
				if err != nil {
					return schemaTableContract{}, fmt.Errorf("table %q column %q check %q: %w", tbl.Name, col.Name, formatSQLTokens(inner), err)
				}
				tbl.Checks = append(tbl.Checks, schemaCheckContract{
					Name: inlineName,
					Expr: canon,
					Raw:  formatSQLTokens(inner),
				})
				p = checkEnd + 1
				inlineName = ""
			case "references":
				fk, nextPos, err := parseReferencesClause(elem, p+1, []string{col.Name})
				if err != nil {
					return schemaTableContract{}, fmt.Errorf("table %q column %q references: %w", tbl.Name, col.Name, err)
				}
				tbl.ForeignKeys = append(tbl.ForeignKeys, fk)
				p = nextPos
				inlineName = ""
			default:
				return schemaTableContract{}, fmt.Errorf("table %q column %q: unsupported clause %q", tbl.Name, col.Name, elem[p].val)
			}
		}
		tbl.Columns = append(tbl.Columns, col)
	}

	if len(tbl.PrimaryKey) > 0 {
		for i := range tbl.Columns {
			if slices.Contains(tbl.PrimaryKey, tbl.Columns[i].Name) {
				tbl.Columns[i].NotNull = true
			}
		}
	}
	return tbl, nil
}

func parseCreateUniqueIndex(stmt []sqlToken) (string, schemaUniqueIndexContract, error) {
	pos := 3 // CREATE UNIQUE INDEX
	if pos+2 < len(stmt) && stmt[pos].isIdent("if") && stmt[pos+1].isIdent("not") && stmt[pos+2].isIdent("exists") {
		pos += 3
	}
	if pos >= len(stmt) || stmt[pos].kind != sqlTokIdent {
		return "", schemaUniqueIndexContract{}, errors.New("CREATE UNIQUE INDEX missing index name")
	}
	idx := schemaUniqueIndexContract{Name: stmt[pos].val}
	pos++
	if pos >= len(stmt) || !stmt[pos].isIdent("on") {
		return "", schemaUniqueIndexContract{}, fmt.Errorf("unique index %q missing ON", idx.Name)
	}
	pos++
	if pos >= len(stmt) || stmt[pos].kind != sqlTokIdent {
		return "", schemaUniqueIndexContract{}, fmt.Errorf("unique index %q missing table name", idx.Name)
	}
	tableName := stmt[pos].val
	pos++
	cols, nextPos, err := parseIdentList(stmt, pos)
	if err != nil {
		return "", schemaUniqueIndexContract{}, fmt.Errorf("unique index %q columns: %w", idx.Name, err)
	}
	idx.Columns = cols
	pos = nextPos
	if pos < len(stmt) && stmt[pos].isIdent("where") {
		predTokens := stmt[pos+1:]
		canon, err := canonicalizeSQLTokens(predTokens)
		if err != nil {
			return "", schemaUniqueIndexContract{}, fmt.Errorf("unique index %q predicate: %w", idx.Name, err)
		}
		idx.Predicate = canon
		idx.RawPred = formatSQLTokens(predTokens)
	}
	return tableName, idx, nil
}

func parseCreateView(stmt []sqlToken, tables map[string]schemaTableContract) (schemaViewContract, error) {
	pos := 1
	if pos+1 < len(stmt) && stmt[pos].isIdent("or") && stmt[pos+1].isIdent("replace") {
		pos += 2
	}
	if pos >= len(stmt) || !stmt[pos].isIdent("view") {
		return schemaViewContract{}, errors.New("expected VIEW")
	}
	pos++
	if pos >= len(stmt) || stmt[pos].kind != sqlTokIdent {
		return schemaViewContract{}, errors.New("CREATE VIEW missing view name")
	}
	view := schemaViewContract{Name: stmt[pos].val}
	pos++
	if pos < len(stmt) && stmt[pos].isIdent("with") {
		pos++
		endIdx, err := findMatchingParen(stmt, pos)
		if err != nil {
			return schemaViewContract{}, fmt.Errorf("view %q WITH options: %w", view.Name, err)
		}
		for _, opt := range splitTopLevelCommas(stmt[pos+1 : endIdx]) {
			if len(opt) == 1 && opt[0].isIdent("security_barrier") {
				view.SecurityBarrier = true
			} else if len(opt) == 3 && opt[0].isIdent("security_barrier") && opt[1].isSym("=") {
				switch opt[2].val {
				case "true", "on", "1", "yes":
					view.SecurityBarrier = true
				}
			}
		}
		pos = endIdx + 1
	}
	if pos >= len(stmt) || !stmt[pos].isIdent("as") {
		return schemaViewContract{}, fmt.Errorf("view %q missing AS", view.Name)
	}
	pos++
	if pos >= len(stmt) || !stmt[pos].isIdent("select") {
		return schemaViewContract{}, fmt.Errorf("view %q missing SELECT", view.Name)
	}
	pos++

	fromIdx := findTopLevelIdent(stmt, pos, "from")
	if fromIdx < 0 {
		return schemaViewContract{}, fmt.Errorf("view %q missing FROM", view.Name)
	}
	selectTokens := stmt[pos:fromIdx]
	fromEnd := len(stmt)
	for _, stop := range []string{"where", "group", "having", "order", "limit", "union", "intersect", "except"} {
		if idx := findTopLevelIdent(stmt, fromIdx+1, stop); idx >= 0 && idx < fromEnd {
			fromEnd = idx
		}
	}
	baseTables, aliases, err := parseViewFromClause(stmt[fromIdx+1:fromEnd], tables)
	if err != nil {
		return schemaViewContract{}, fmt.Errorf("view %q FROM clause: %w", view.Name, err)
	}
	view.BaseRelations = baseTables

	for _, item := range splitTopLevelCommas(selectTokens) {
		if len(item) == 0 {
			continue
		}
		var colName string
		var exprTokens []sqlToken
		if len(item) >= 3 && item[len(item)-2].isIdent("as") && item[len(item)-1].kind == sqlTokIdent {
			colName = item[len(item)-1].val
			exprTokens = item[:len(item)-2]
		} else if len(item) == 3 && item[0].kind == sqlTokIdent && item[1].isSym(".") && item[2].kind == sqlTokIdent {
			colName = item[2].val
			exprTokens = item
		} else if len(item) == 1 && item[0].kind == sqlTokIdent {
			colName = item[0].val
			exprTokens = item
		} else {
			return schemaViewContract{}, fmt.Errorf("view %q: cannot determine column name for %q", view.Name, formatSQLTokens(item))
		}
		colType, err := inferViewExprType(exprTokens, aliases, baseTables, tables)
		if err != nil {
			return schemaViewContract{}, fmt.Errorf("view %q column %q: %w", view.Name, colName, err)
		}
		view.Columns = append(view.Columns, schemaColumnContract{Name: colName, Type: colType})
	}
	return view, nil
}

func findTopLevelIdent(tokens []sqlToken, start int, ident string) int {
	parenDepth := 0
	caseDepth := 0
	for i := start; i < len(tokens); i++ {
		tok := tokens[i]
		switch {
		case tok.isSym("("):
			parenDepth++
		case tok.isSym(")") && parenDepth > 0:
			parenDepth--
		case tok.isIdent("case"):
			caseDepth++
		case tok.isIdent("end") && caseDepth > 0:
			caseDepth--
		case parenDepth == 0 && caseDepth == 0 && tok.isIdent(ident):
			return i
		}
	}
	return -1
}

func isFromJoinKeyword(tok sqlToken) bool {
	if tok.kind != sqlTokIdent {
		return false
	}
	switch tok.val {
	case "join", "inner", "left", "right", "full", "outer", "cross", "natural", "on", "using":
		return true
	}
	return false
}

func parseViewFromClause(tokens []sqlToken, tables map[string]schemaTableContract) ([]string, map[string]string, error) {
	var baseTables []string
	aliases := make(map[string]string)
	for i := 0; i < len(tokens); {
		if tokens[i].isSym(",") || (tokens[i].kind == sqlTokIdent && (tokens[i].val == "join" ||
			tokens[i].val == "inner" || tokens[i].val == "left" || tokens[i].val == "right" ||
			tokens[i].val == "full" || tokens[i].val == "outer" || tokens[i].val == "cross" ||
			tokens[i].val == "natural")) {
			i++
			continue
		}
		if tokens[i].isIdent("on") || tokens[i].isIdent("using") {
			i++
			depth := 0
			for i < len(tokens) {
				if tokens[i].isSym("(") {
					depth++
				} else if tokens[i].isSym(")") && depth > 0 {
					depth--
				} else if depth == 0 && (tokens[i].isSym(",") || isFromJoinKeyword(tokens[i])) {
					break
				}
				i++
			}
			continue
		}
		if tokens[i].kind != sqlTokIdent {
			return nil, nil, fmt.Errorf("unexpected token %q in FROM clause", tokens[i].val)
		}
		tableName := tokens[i].val
		if _, ok := tables[tableName]; !ok {
			return nil, nil, fmt.Errorf("unknown base table %q", tableName)
		}
		if !slices.Contains(baseTables, tableName) {
			baseTables = append(baseTables, tableName)
		}
		aliases[tableName] = tableName
		i++
		if i < len(tokens) && tokens[i].isIdent("as") {
			i++
		}
		if i < len(tokens) && tokens[i].kind == sqlTokIdent && !isFromJoinKeyword(tokens[i]) {
			aliases[tokens[i].val] = tableName
			i++
		}
	}
	slices.Sort(baseTables)
	if len(baseTables) == 0 {
		return nil, nil, errors.New("no base tables referenced")
	}
	return baseTables, aliases, nil
}

func inferViewExprType(tokens []sqlToken, aliases map[string]string, baseTables []string, tables map[string]schemaTableContract) (string, error) {
	for len(tokens) >= 2 && tokens[0].isSym("(") {
		endIdx, err := findMatchingParen(tokens, 0)
		if err != nil || endIdx != len(tokens)-1 {
			break
		}
		tokens = tokens[1 : len(tokens)-1]
	}
	if len(tokens) == 0 {
		return "", errors.New("empty view column expression")
	}

	// Trailing top-level explicit cast (e.g. 0::bigint or (...)::bigint).
	if castType, ok := trailingExplicitCast(tokens); ok {
		return castType, nil
	}

	// CASE ... END expression: unify all non-NULL THEN/ELSE branch types.
	if tokens[0].isIdent("case") && tokens[len(tokens)-1].isIdent("end") {
		branches := extractCaseBranches(tokens[1 : len(tokens)-1])
		resolved := ""
		for _, branch := range branches {
			if len(branch) == 1 && branch[0].isIdent("null") {
				continue
			}
			branchType, err := inferViewExprType(branch, aliases, baseTables, tables)
			if err != nil {
				return "", err
			}
			if resolved == "" {
				resolved = branchType
			} else if resolved != branchType {
				return "", fmt.Errorf("conflicting CASE branch types %q and %q", resolved, branchType)
			}
		}
		if resolved == "" {
			return "", errors.New("could not infer type of CASE expression")
		}
		return resolved, nil
	}

	// Top-level function call spanning the full expression.
	if len(tokens) >= 3 && tokens[0].kind == sqlTokIdent && tokens[1].isSym("(") {
		if endIdx, err := findMatchingParen(tokens, 1); err == nil && endIdx == len(tokens)-1 {
			switch tokens[0].val {
			case "jsonb_build_object", "jsonb_agg", "to_jsonb", "jsonb_set":
				return "jsonb", nil
			case "octet_length", "length", "cardinality":
				return "integer", nil
			case "lower", "btrim", "replace":
				return "text", nil
			case "coalesce":
				for _, arg := range splitTopLevelCommas(tokens[2:endIdx]) {
					if len(arg) == 1 && arg[0].isIdent("null") {
						continue
					}
					if argType, err := inferViewExprType(arg, aliases, baseTables, tables); err == nil {
						return argType, nil
					}
				}
			}
		}
	}

	// Qualified column reference alias.col.
	if len(tokens) == 3 && tokens[0].kind == sqlTokIdent && tokens[1].isSym(".") && tokens[2].kind == sqlTokIdent {
		tableName, ok := aliases[tokens[0].val]
		if !ok {
			return "", fmt.Errorf("unknown table alias %q", tokens[0].val)
		}
		for _, col := range tables[tableName].Columns {
			if col.Name == tokens[2].val {
				return col.Type, nil
			}
		}
		return "", fmt.Errorf("unknown column %s.%s", tableName, tokens[2].val)
	}

	// Unqualified column reference col.
	if len(tokens) == 1 && tokens[0].kind == sqlTokIdent {
		found := ""
		for _, tableName := range baseTables {
			for _, col := range tables[tableName].Columns {
				if col.Name == tokens[0].val {
					if found != "" && found != col.Type {
						return "", fmt.Errorf("ambiguous column %q", tokens[0].val)
					}
					found = col.Type
				}
			}
		}
		if found != "" {
			return found, nil
		}
	}

	return "", fmt.Errorf("cannot infer SQL type for expression %q", formatSQLTokens(tokens))
}

func trailingExplicitCast(tokens []sqlToken) (string, bool) {
	parenDepth := 0
	caseDepth := 0
	lastCast := -1
	for i, tok := range tokens {
		switch {
		case tok.isSym("("):
			parenDepth++
		case tok.isSym(")") && parenDepth > 0:
			parenDepth--
		case tok.isIdent("case"):
			caseDepth++
		case tok.isIdent("end") && caseDepth > 0:
			caseDepth--
		case parenDepth == 0 && caseDepth == 0 && tok.isSym("::"):
			lastCast = i
		}
	}
	if lastCast <= 0 || lastCast+1 >= len(tokens) {
		return "", false
	}
	typ, _, nextPos, err := parseSQLDataType(tokens, lastCast+1)
	if err != nil || nextPos != len(tokens) {
		return "", false
	}
	return typ, true
}

func extractCaseBranches(tokens []sqlToken) [][]sqlToken {
	var branches [][]sqlToken
	parenDepth := 0
	caseDepth := 0
	inResult := false
	start := 0
	for i, tok := range tokens {
		if tok.isSym("(") {
			parenDepth++
			continue
		}
		if tok.isSym(")") && parenDepth > 0 {
			parenDepth--
			continue
		}
		if parenDepth == 0 && tok.isIdent("case") {
			caseDepth++
			continue
		}
		if parenDepth == 0 && tok.isIdent("end") && caseDepth > 0 {
			caseDepth--
			continue
		}
		if parenDepth == 0 && caseDepth == 0 {
			switch {
			case tok.isIdent("then"), tok.isIdent("else"):
				if inResult && i > start {
					branches = append(branches, tokens[start:i])
				}
				inResult = true
				start = i + 1
			case tok.isIdent("when"):
				if inResult && i > start {
					branches = append(branches, tokens[start:i])
				}
				inResult = false
			}
		}
	}
	if inResult && start < len(tokens) {
		branches = append(branches, tokens[start:])
	}
	return branches
}

// --- SQL check & predicate expression canonicalizer ---

type sqlExprNode struct {
	kind string // "or", "and", "not", "cmp", "is", "array_cmp", "call", "ident", "str", "num", "bool"
	op   string
	val  string
	args []sqlExprNode
}

func (n sqlExprNode) format() string {
	switch n.kind {
	case "or", "and":
		parts := make([]string, len(n.args))
		for i, arg := range n.args {
			parts[i] = arg.format()
		}
		return "(" + strings.Join(parts, " "+n.kind+" ") + ")"
	case "not":
		return "(not " + n.args[0].format() + ")"
	case "cmp":
		return "(" + n.args[0].format() + " " + n.op + " " + n.args[1].format() + ")"
	case "is":
		return "(" + n.args[0].format() + " is " + n.op + ")"
	case "array_cmp":
		items := make([]string, len(n.args)-1)
		for i := 1; i < len(n.args); i++ {
			items[i-1] = n.args[i].format()
		}
		return "(" + n.args[0].format() + " " + n.op + " [" + strings.Join(items, ", ") + "])"
	case "call":
		args := make([]string, len(n.args))
		for i, arg := range n.args {
			args[i] = arg.format()
		}
		return n.val + "(" + strings.Join(args, ", ") + ")"
	case "str":
		return "'" + strings.ReplaceAll(n.val, "'", "''") + "'"
	default:
		return n.val
	}
}

type sqlExprParser struct {
	tokens []sqlToken
	pos    int
}

func canonicalizeObservedSQLExpr(expr string) string {
	tokens, err := tokenizeSQL(expr)
	if err != nil {
		return normalizeSQLWhitespace(expr)
	}
	canon, err := canonicalizeSQLTokens(tokens)
	if err != nil {
		return normalizeSQLWhitespace(expr)
	}
	return canon
}

func canonicalizeSQLTokens(tokens []sqlToken) (string, error) {
	p := &sqlExprParser{tokens: tokens}
	if p.pos < len(p.tokens) && p.tokens[p.pos].isIdent("check") {
		p.pos++
	}
	node, err := p.parseOr()
	if err != nil {
		return "", err
	}
	if p.pos != len(p.tokens) {
		return "", fmt.Errorf("unexpected trailing token %q", p.tokens[p.pos].val)
	}
	return node.format(), nil
}

func (p *sqlExprParser) parseOr() (sqlExprNode, error) {
	first, err := p.parseAnd()
	if err != nil {
		return sqlExprNode{}, err
	}
	args := flattenExpr("or", first)
	for p.pos < len(p.tokens) && p.tokens[p.pos].isIdent("or") {
		p.pos++
		next, err := p.parseAnd()
		if err != nil {
			return sqlExprNode{}, err
		}
		args = append(args, flattenExpr("or", next)...)
	}
	if len(args) == 1 {
		return args[0], nil
	}
	return sqlExprNode{kind: "or", args: args}, nil
}

func (p *sqlExprParser) parseAnd() (sqlExprNode, error) {
	first, err := p.parseNot()
	if err != nil {
		return sqlExprNode{}, err
	}
	args := flattenExpr("and", first)
	for p.pos < len(p.tokens) && p.tokens[p.pos].isIdent("and") {
		p.pos++
		next, err := p.parseNot()
		if err != nil {
			return sqlExprNode{}, err
		}
		args = append(args, flattenExpr("and", next)...)
	}
	if len(args) == 1 {
		return args[0], nil
	}
	return sqlExprNode{kind: "and", args: args}, nil
}

func flattenExpr(kind string, node sqlExprNode) []sqlExprNode {
	if node.kind == kind {
		return node.args
	}
	return []sqlExprNode{node}
}

func (p *sqlExprParser) parseNot() (sqlExprNode, error) {
	if p.pos < len(p.tokens) && p.tokens[p.pos].isIdent("not") {
		p.pos++
		inner, err := p.parseNot()
		if err != nil {
			return sqlExprNode{}, err
		}
		return sqlExprNode{kind: "not", args: []sqlExprNode{inner}}, nil
	}
	return p.parseComparison()
}

func (p *sqlExprParser) parseComparison() (sqlExprNode, error) {
	lhs, err := p.parsePrimary()
	if err != nil {
		return sqlExprNode{}, err
	}
	if p.pos >= len(p.tokens) {
		return lhs, nil
	}
	tok := p.tokens[p.pos]
	if tok.isIdent("is") {
		p.pos++
		negated := false
		if p.pos < len(p.tokens) && p.tokens[p.pos].isIdent("not") {
			negated = true
			p.pos++
		}
		if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != sqlTokIdent {
			return sqlExprNode{}, errors.New("expected target after IS")
		}
		target := p.tokens[p.pos].val
		p.pos++
		if negated {
			target = "not " + target
		}
		return sqlExprNode{kind: "is", op: target, args: []sqlExprNode{lhs}}, nil
	}
	if tok.isIdent("between") {
		p.pos++
		lo, err := p.parsePrimary()
		if err != nil {
			return sqlExprNode{}, err
		}
		if p.pos >= len(p.tokens) || !p.tokens[p.pos].isIdent("and") {
			return sqlExprNode{}, errors.New("expected AND in BETWEEN")
		}
		p.pos++
		hi, err := p.parsePrimary()
		if err != nil {
			return sqlExprNode{}, err
		}
		return sqlExprNode{
			kind: "and",
			args: []sqlExprNode{
				{kind: "cmp", op: ">=", args: []sqlExprNode{lhs, lo}},
				{kind: "cmp", op: "<=", args: []sqlExprNode{lhs, hi}},
			},
		}, nil
	}
	if tok.isIdent("not") && p.pos+1 < len(p.tokens) && p.tokens[p.pos+1].isIdent("in") {
		p.pos += 2
		items, err := p.parseParenPrimaryList()
		if err != nil {
			return sqlExprNode{}, err
		}
		return sqlExprNode{kind: "array_cmp", op: "<> all", args: append([]sqlExprNode{lhs}, items...)}, nil
	}
	if tok.isIdent("in") {
		p.pos++
		items, err := p.parseParenPrimaryList()
		if err != nil {
			return sqlExprNode{}, err
		}
		return sqlExprNode{kind: "array_cmp", op: "= any", args: append([]sqlExprNode{lhs}, items...)}, nil
	}
	if tok.kind == sqlTokSymbol {
		op := tok.val
		if op == "!=" {
			op = "<>"
		}
		switch op {
		case "=", "<>", "<", "<=", ">", ">=":
			p.pos++
			if p.pos < len(p.tokens) && ((op == "=" && p.tokens[p.pos].isIdent("any")) || (op == "<>" && p.tokens[p.pos].isIdent("all"))) {
				quant := p.tokens[p.pos].val
				p.pos++
				items, err := p.parseQuantifiedArray()
				if err != nil {
					return sqlExprNode{}, err
				}
				return sqlExprNode{kind: "array_cmp", op: op + " " + quant, args: append([]sqlExprNode{lhs}, items...)}, nil
			}
			rhs, err := p.parsePrimary()
			if err != nil {
				return sqlExprNode{}, err
			}
			return sqlExprNode{kind: "cmp", op: op, args: []sqlExprNode{lhs, rhs}}, nil
		}
	}
	return lhs, nil
}

func (p *sqlExprParser) parseParenPrimaryList() ([]sqlExprNode, error) {
	if p.pos >= len(p.tokens) || !p.tokens[p.pos].isSym("(") {
		return nil, errors.New("expected '(' after IN")
	}
	p.pos++
	var items []sqlExprNode
	for {
		item, err := p.parsePrimary()
		if err != nil {
			return nil, err
		}
		items = append(items, item)
		if p.pos < len(p.tokens) && p.tokens[p.pos].isSym(",") {
			p.pos++
			continue
		}
		break
	}
	if p.pos >= len(p.tokens) || !p.tokens[p.pos].isSym(")") {
		return nil, errors.New("expected ')' closing IN list")
	}
	p.pos++
	return items, nil
}

func (p *sqlExprParser) parseQuantifiedArray() ([]sqlExprNode, error) {
	if p.pos >= len(p.tokens) || !p.tokens[p.pos].isSym("(") {
		return nil, errors.New("expected '(' after ANY/ALL")
	}
	openCount := 0
	for p.pos < len(p.tokens) && p.tokens[p.pos].isSym("(") {
		openCount++
		p.pos++
	}
	if p.pos >= len(p.tokens) || !p.tokens[p.pos].isIdent("array") {
		return nil, errors.New("expected ARRAY inside ANY/ALL")
	}
	p.pos++
	if p.pos >= len(p.tokens) || !p.tokens[p.pos].isSym("[") {
		return nil, errors.New("expected '[' after ARRAY")
	}
	p.pos++
	var items []sqlExprNode
	for p.pos < len(p.tokens) && !p.tokens[p.pos].isSym("]") {
		item, err := p.parsePrimary()
		if err != nil {
			return nil, err
		}
		items = append(items, item)
		if p.pos < len(p.tokens) && p.tokens[p.pos].isSym(",") {
			p.pos++
			continue
		}
		break
	}
	if p.pos >= len(p.tokens) || !p.tokens[p.pos].isSym("]") {
		return nil, errors.New("expected ']' closing ARRAY")
	}
	p.pos++
	for p.pos < len(p.tokens) && p.tokens[p.pos].isSym("::") {
		p.pos++
		_, _, nextPos, err := parseSQLDataType(p.tokens, p.pos)
		if err != nil {
			return nil, err
		}
		p.pos = nextPos
	}
	for i := 0; i < openCount; i++ {
		if p.pos >= len(p.tokens) || !p.tokens[p.pos].isSym(")") {
			return nil, errors.New("expected ')' closing ANY/ALL")
		}
		p.pos++
		for p.pos < len(p.tokens) && p.tokens[p.pos].isSym("::") {
			p.pos++
			_, _, nextPos, err := parseSQLDataType(p.tokens, p.pos)
			if err != nil {
				return nil, err
			}
			p.pos = nextPos
		}
	}
	return items, nil
}

func (p *sqlExprParser) parsePrimary() (sqlExprNode, error) {
	if p.pos >= len(p.tokens) {
		return sqlExprNode{}, errors.New("unexpected end of SQL expression")
	}
	var node sqlExprNode
	tok := p.tokens[p.pos]
	switch {
	case tok.isSym("("):
		p.pos++
		inner, err := p.parseOr()
		if err != nil {
			return sqlExprNode{}, err
		}
		if p.pos >= len(p.tokens) || !p.tokens[p.pos].isSym(")") {
			return sqlExprNode{}, errors.New("expected ')'")
		}
		p.pos++
		node = inner
	case tok.kind == sqlTokString:
		p.pos++
		node = sqlExprNode{kind: "str", val: tok.val}
	case tok.kind == sqlTokNumber:
		p.pos++
		node = sqlExprNode{kind: "num", val: tok.val}
	case tok.isSym("-") && p.pos+1 < len(p.tokens) && p.tokens[p.pos+1].kind == sqlTokNumber:
		node = sqlExprNode{kind: "num", val: "-" + p.tokens[p.pos+1].val}
		p.pos += 2
	case tok.kind == sqlTokIdent:
		name := tok.val
		p.pos++
		if name == "pg_catalog" && p.pos+1 < len(p.tokens) && p.tokens[p.pos].isSym(".") && p.tokens[p.pos+1].kind == sqlTokIdent {
			name = p.tokens[p.pos+1].val
			p.pos += 2
		}
		if p.pos < len(p.tokens) && p.tokens[p.pos].isSym("(") {
			if name == "character_length" || name == "char_length" {
				name = "length"
			}
			p.pos++
			var args []sqlExprNode
			if p.pos < len(p.tokens) && !p.tokens[p.pos].isSym(")") {
				for {
					arg, err := p.parseOr()
					if err != nil {
						return sqlExprNode{}, err
					}
					args = append(args, arg)
					if p.pos < len(p.tokens) && p.tokens[p.pos].isSym(",") {
						p.pos++
						continue
					}
					break
				}
			}
			if p.pos >= len(p.tokens) || !p.tokens[p.pos].isSym(")") {
				return sqlExprNode{}, fmt.Errorf("expected ')' closing %s()", name)
			}
			p.pos++
			node = sqlExprNode{kind: "call", val: name, args: args}
		} else if name == "true" || name == "false" {
			node = sqlExprNode{kind: "bool", val: name}
		} else {
			node = sqlExprNode{kind: "ident", val: name}
		}
	default:
		return sqlExprNode{}, fmt.Errorf("unexpected token %q in SQL expression", tok.val)
	}

	for p.pos < len(p.tokens) && p.tokens[p.pos].isSym("::") {
		p.pos++
		castType, _, nextPos, err := parseSQLDataType(p.tokens, p.pos)
		if err != nil {
			return sqlExprNode{}, err
		}
		p.pos = nextPos
		if node.kind == "str" && isNumericSQLType(castType) && isNumericLiteral(node.val) {
			node = sqlExprNode{kind: "num", val: node.val}
		}
	}
	return node, nil
}

func isNumericSQLType(typ string) bool {
	switch typ {
	case "bigint", "integer", "smallint", "numeric":
		return true
	}
	return false
}

func isNumericLiteral(s string) bool {
	if s == "" {
		return false
	}
	i := 0
	if s[0] == '-' {
		i = 1
		if i == len(s) {
			return false
		}
	}
	dots := 0
	for ; i < len(s); i++ {
		if s[i] == '.' {
			dots++
			if dots > 1 {
				return false
			}
			continue
		}
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func formatSQLTokens(tokens []sqlToken) string {
	if len(tokens) == 0 {
		return ""
	}
	var b strings.Builder
	for i, tok := range tokens {
		if i > 0 {
			prev := tokens[i-1]
			needSpace := true
			if tok.isSym("(") && prev.kind == sqlTokIdent {
				needSpace = false
			} else if tok.isSym(")") || tok.isSym(",") || tok.isSym(".") || tok.isSym("]") || tok.isSym("::") ||
				prev.isSym("(") || prev.isSym(".") || prev.isSym("[") || prev.isSym("::") {
				needSpace = false
			}
			if needSpace {
				b.WriteByte(' ')
			}
		}
		if tok.kind == sqlTokString {
			b.WriteByte('\'')
			b.WriteString(strings.ReplaceAll(tok.val, "'", "''"))
			b.WriteByte('\'')
		} else {
			b.WriteString(tok.val)
		}
	}
	return b.String()
}

func normalizeSQLWhitespace(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

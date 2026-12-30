package store

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrPostgresSchemaIncompatible reports that a schema with the expected
// version does not have every table, column, constraint, view and function.
var ErrPostgresSchemaIncompatible = errors.New("store: PostgreSQL schema catalog mismatch")

// postgresSchemaDDLs creates a complete database. The functions come last.
var postgresSchemaDDLs = []string{
	postgresSchema, postgresProgressionSchema,
	postgresStaffOpsSchema, postgresAccountHistorySchema, postgresAccountNotesSchema,
	postgresNPCDefinitionsSchema, postgresInstanceRowsSchema, postgresGuildRowsSchema, postgresGuildPublicSchema,
	postgresAccountLeasesSchema, postgresChannelTicketsSchema, postgresChannelMessagesSchema,
	postgresMaintenanceSchema, postgresGameEventsSchema,
	postgresAccountPasswordFunction, postgresPaymentOrderFunction, postgresAccountEmailFunctions,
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
		}
		if err := validatePostgresSchemaCatalog(ctx, tx); err != nil {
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
	for _, ddl := range postgresSchemaDDLs {
		if _, err := tx.Exec(ctx, ddl); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations(version) VALUES ($1)`, postgresSchemaVersion); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// schemaCatalogQuery describes the objects of the current schema, one line for
// each. PostgreSQL writes every definition, so the installed schema and the
// reference use the same form. A constraint line has no name, because
// PostgreSQL selects most of them. A function can keep the line ends of the
// computer that built the server.
const schemaCatalogQuery = `
WITH relation AS (
	SELECT c.oid, c.relname, c.relkind, c.reloptions FROM pg_catalog.pg_class c
	WHERE c.relnamespace = current_schema()::regnamespace AND c.relkind IN ('r','p','v','m')
)
SELECT CASE WHEN relkind IN ('r','p') THEN format('table %s', relname)
	ELSE format('view %s %s %s', relname, COALESCE(array_to_string(reloptions, ','), ''), pg_get_viewdef(oid, true)) END FROM relation
UNION SELECT format('column %s.%s %s', r.relname, a.attname, concat_ws(' ', format_type(a.atttypid, a.atttypmod),
		CASE WHEN a.attnotnull THEN 'NOT NULL' END, NULLIF(a.attidentity::text, ''), NULLIF(a.attgenerated::text, ''), pg_get_expr(d.adbin, d.adrelid)))
	FROM relation r JOIN pg_catalog.pg_attribute a ON a.attrelid = r.oid AND a.attnum > 0 AND NOT a.attisdropped
	LEFT JOIN pg_catalog.pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
UNION SELECT format('constraint of %s %s', r.relname, pg_get_constraintdef(c.oid, true))
	FROM relation r JOIN pg_catalog.pg_constraint c ON c.conrelid = r.oid AND c.contype IN ('p','u','f','c')
UNION SELECT format('%s %s', CASE WHEN i.indisunique THEN 'unique index' ELSE 'index' END, pg_get_indexdef(i.indexrelid, 0, true))
	FROM relation r JOIN pg_catalog.pg_index i ON i.indrelid = r.oid AND i.indisvalid AND i.indisready
	WHERE NOT EXISTS (SELECT 1 FROM pg_catalog.pg_constraint c WHERE c.conindid = i.indexrelid AND c.contype IN ('p','u'))
UNION SELECT format('function %s', replace(replace(replace(pg_get_functiondef(p.oid), quote_ident(current_schema()) || '.', ''), 'pg_temp.', ''), chr(13), ''))
	FROM pg_catalog.pg_proc p WHERE p.pronamespace = current_schema()::regnamespace AND p.prokind = 'f'`

func readSchemaCatalog(ctx context.Context, q schemaCatalogQuerier) ([]string, error) {
	rows, err := q.Query(ctx, schemaCatalogQuery)
	if err != nil {
		return nil, err
	}
	objects, err := pgx.CollectRows(rows, pgx.RowTo[string])
	slices.Sort(objects)
	return objects, err
}

// validatePostgresSchemaCatalog compares the installed schema with the schema
// that this binary creates. PostgreSQL builds that reference from temporary
// objects and removes them again. Extra objects are valid. A missing ordinary
// index is only slower, so it does not stop the start.
func validatePostgresSchemaCatalog(ctx context.Context, tx schemaTx) error {
	installed, err := readSchemaCatalog(ctx, tx)
	if err != nil {
		return fmt.Errorf("store: inspect PostgreSQL schema catalog: %w", err)
	}
	reference := "SAVEPOINT schema_reference; SET LOCAL search_path TO pg_temp;\n" + strings.Join(postgresSchemaDDLs, ";\n")
	if _, err := tx.Exec(ctx, reference); err != nil {
		return fmt.Errorf("store: build the reference schema: %w", err)
	}
	expected, err := readSchemaCatalog(ctx, tx)
	if err != nil {
		return fmt.Errorf("store: inspect the reference schema: %w", err)
	}
	if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT schema_reference"); err != nil {
		return err
	}
	if len(expected) == 0 {
		return errors.New("store: the reference schema is empty")
	}
	var missing []string
	for _, object := range expected {
		if _, found := slices.BinarySearch(installed, object); found {
			continue
		}
		if strings.HasPrefix(object, "index ") {
			log.Printf("PostgreSQL schema: missing %s", object)
			continue
		}
		heading, _, _ := strings.Cut(object, "\n")
		missing = append(missing, "missing "+heading)
	}
	if len(missing) != 0 {
		return fmt.Errorf("%w (v%d): %s", ErrPostgresSchemaIncompatible, postgresSchemaVersion, strings.Join(missing, "; "))
	}
	return nil
}

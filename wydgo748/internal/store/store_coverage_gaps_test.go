package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresBeginWriteRejectsClosedAndReadOnlyStores(t *testing.T) {
	for _, tc := range []struct {
		name  string
		store *PostgresStore
		want  string
	}{
		{name: "closed", store: &PostgresStore{closed: true}, want: "closed"},
		{name: "read-only", store: &PostgresStore{readOnly: true}, want: "read-only"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if release, err := tc.store.beginPostgresWrite(); err == nil || release != nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("beginPostgresWrite() = release-nil:%t, %v; want %q rejection", release == nil, err, tc.want)
			}
		})
	}
	open := &PostgresStore{}
	release, err := open.beginPostgresWrite()
	if err != nil || release == nil {
		t.Fatalf("open writable store rejected: release-nil=%t err=%v", release == nil, err)
	}
	release()
}

func TestResolveTxnTargetCoversEveryTypedDestination(t *testing.T) {
	root := t.TempDir()
	store := &JSONStore{
		dir:               filepath.Join(root, "accounts"),
		guildsPath:        filepath.Join(root, "guilds.json"),
		instanceStatePath: filepath.Join(root, "instance-state.json"),
	}
	for _, tc := range []struct {
		name  string
		entry txnEntry
		want  string
		bad   string
	}{
		{name: "account", entry: txnEntry{File: "snapshot.json", Kind: txnKindAccount, Name: "Player"}, want: filepath.Join(store.dir, "Player.json")},
		{name: "guild registry", entry: txnEntry{File: "guilds.registry.json", Kind: txnKindGuilds}, want: store.guildsPath},
		{name: "instance state", entry: txnEntry{File: "instance-state.json", Kind: txnKindInstanceState}, want: store.instanceStatePath},
		{name: "unsafe journal file", entry: txnEntry{File: "../escape", Kind: txnKindGuilds}, bad: "arquivo invalido"},
		{name: "unsafe account name", entry: txnEntry{File: "snapshot.json", Kind: txnKindAccount, Name: "../escape"}, bad: "conta invalida"},
		{name: "unknown type", entry: txnEntry{File: "snapshot.json", Kind: "unknown"}, bad: "tipo desconhecido"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := store.resolveTxnTarget(tc.entry)
			if tc.bad != "" {
				if err == nil || !strings.Contains(err.Error(), tc.bad) {
					t.Fatalf("resolveTxnTarget() = %q, %v; want %q error", got, err, tc.bad)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("resolveTxnTarget() = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
	unconfigured := &JSONStore{dir: store.dir}
	for _, kind := range []string{txnKindGuilds, txnKindInstanceState} {
		if _, err := unconfigured.resolveTxnTarget(txnEntry{File: "state.json", Kind: kind}); err == nil {
			t.Errorf("unconfigured destination %q was accepted", kind)
		}
	}
}

func TestEnsureWithinRejectsEscapingTarget(t *testing.T) {
	root := t.TempDir()
	if err := ensureWithin(root, filepath.Join(root, "inside.json")); err != nil {
		t.Fatalf("contained path rejected: %v", err)
	}
	if err := ensureWithin(root, filepath.Join(root, "..", "outside.json")); err == nil {
		t.Fatal("path outside the root was accepted")
	}
}

func TestPostgresSingletonExportsReportClosedPool(t *testing.T) {
	newClosedPool := func() *pgxpool.Pool {
		t.Helper()
		config, err := pgxpool.ParseConfig("postgres://test:test@127.0.0.1:5432/wyd")
		if err != nil {
			t.Fatal(err)
		}
		pool, err := pgxpool.NewWithConfig(context.Background(), config)
		if err != nil {
			t.Fatal(err)
		}
		pool.Close()
		return pool
	}
	if err := (&PostgresStore{pool: newClosedPool()}).exportGuildSingleton(); err == nil {
		t.Fatal("guild singleton export accepted a closed pool")
	}
	if err := (&PostgresStore{pool: newClosedPool()}).exportInstanceSingleton(); err == nil {
		t.Fatal("instance singleton export accepted a closed pool")
	}
	store := &PostgresStore{pool: newClosedPool()}
	if state, err := store.LoadCharState("11111111-1111-4111-8111-111111111111"); err == nil || state != nil {
		t.Fatalf("charstate read accepted a closed pool: state=%+v err=%v", state, err)
	}
}

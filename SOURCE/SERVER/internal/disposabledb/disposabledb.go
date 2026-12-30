// Package disposabledb keeps tests and load tools away from operational
// databases. Tests delete and truncate shared tables, so a wrong connection
// address must stop them before the first statement.
package disposabledb

import (
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Check accepts only a database whose name says that it is disposable.
// A local address proves nothing: the operational database is local on its host.
func Check(url string) error {
	config, err := pgx.ParseConfig(url)
	if err != nil {
		return fmt.Errorf("the database address is invalid")
	}
	name := strings.ToLower(config.Database)
	for _, mark := range []string{"test", "validation", "fixture"} {
		if strings.Contains(name, mark) {
			return nil
		}
	}
	return fmt.Errorf("database %q is not disposable: its name must contain test, validation or fixture", config.Database)
}

// Main is the TestMain body of each package that has PostgreSQL tests. It
// examines every configured test database before the first test.
func Main(m interface{ Run() int }) {
	for _, entry := range os.Environ() {
		key, value, _ := strings.Cut(entry, "=")
		if value == "" || !strings.HasPrefix(key, "WYD_") || !strings.Contains(key, "TEST_") || !strings.HasSuffix(key, "_URL") {
			continue
		}
		if _, err := pgx.ParseConfig(value); err != nil {
			continue // No connection is possible with this address.
		}
		if err := Check(value); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", key, err)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}

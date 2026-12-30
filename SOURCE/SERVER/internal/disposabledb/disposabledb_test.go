package disposabledb

import "testing"

func TestCheckRefusesOperationalDatabases(t *testing.T) {
	for _, name := range []string{"wydgo_test", "wydgo_loadtest", "wyd_payment_validation", "fixture_marks41"} {
		if err := Check("postgres://u:p@127.0.0.1:5432/" + name + "?sslmode=disable"); err != nil {
			t.Error(err)
		}
	}
	for _, url := range []string{"postgres://u:p@127.0.0.1:5432/wydgo", "postgres://test:test@127.0.0.1:5432/wyd",
		"host=127.0.0.1 user=test dbname=wydgo", "postgres://u:p@test.example:5432/wydgo?application_name=test", "postgres://%zz"} {
		if Check(url) == nil {
			t.Errorf("accepted %q", url)
		}
	}
}

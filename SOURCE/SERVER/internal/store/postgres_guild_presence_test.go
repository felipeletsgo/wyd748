package store

import (
	"context"
	"testing"
	"time"
)

func TestGuildPresenceReadsLiveLeasesAndLastLogin(t *testing.T) {
	st, conn := accountLeasesStore(t, "gpresence1", "gpresence2", "gpresence3")
	ctx := context.Background()
	accounts := []string{"gpresence1", "gpresence2", "gpresence3"}
	remove := func() { _, _ = conn.Exec(ctx, `DELETE FROM accounts WHERE name_key = ANY($1::text[])`, accounts) }
	remove()
	t.Cleanup(remove)
	registerLeaseTestProcesses(t, conn, "w9-test/store/live", "w9-test/store/stopped")
	for _, query := range []string{
		`INSERT INTO accounts(name_key,payload) VALUES('gpresence1','{}'),('gpresence2','{}'),('gpresence3','{}')`,
		`UPDATE game_processes SET heartbeat_at=now()-interval '5 minutes' WHERE process='w9-test/store/stopped'`,
		`INSERT INTO account_leases(account_key,process,channel,session) VALUES('gpresence1','w9-test/store/live',1,1),('gpresence2','w9-test/store/stopped',1,1)`,
		`INSERT INTO account_logins(account_key,created_at) VALUES('gpresence2',now()-interval '9 days'),('gpresence2',now()-interval '2 hours')`,
	} {
		if _, err := conn.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	online, err := st.GuildAccountsOnline(ctx, accounts)
	if err != nil || len(online) != 1 || !online["gpresence1"] {
		t.Fatal(online, err)
	}
	logins, err := st.GuildLastLogins(ctx, accounts)
	if age := logins["gpresence2"]; err != nil || len(logins) != 1 || age < 2*time.Hour || age > 2*time.Hour+time.Minute {
		t.Fatal(logins, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := st.GuildAccountsOnline(canceled, accounts); err == nil {
		t.Fatal("a canceled presence read succeeded")
	}
	if _, err := st.GuildLastLogins(canceled, accounts); err == nil {
		t.Fatal("a canceled login read succeeded")
	}
}

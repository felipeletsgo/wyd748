package store

import (
	"slices"
	"testing"

	"wydgo/internal/model"
)

func TestReadActivityRelations(t *testing.T) {
	st, ctx := economyStore(t)
	owner, peer := economyAccounts(t, st)
	item := owner.Chars[0].Inv[0]
	owner.Chars[0].Inv[0], peer.Chars[0].Inv[1] = model.Item{}, item
	owner.Chars[0].Gold, peer.Chars[0].Gold = 700, 300
	economyContext(model.EconomyReasonTrade, "player trade", owner, peer)
	if err := st.SaveCriticalAccounts(owner, peer); err != nil {
		t.Fatal(err)
	}
	// Two live processes, one stopped process and another network.
	if _, err := st.pool.Exec(ctx, `INSERT INTO game_processes(process, heartbeat_at) VALUES
		('live', now()), ('second', now()), ('stopped', now() - interval '1 hour')`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, `INSERT INTO account_leases(account_key, process, channel, session, origin_hash) VALUES
		('ecoowner', 'live', 1, 1, sha256('a')), ('ecopeer', 'second', 2, 1, sha256('a')), ('gone', 'stopped', 1, 2, sha256('a')),
		('other', 'live', 1, 3, sha256('b')), ('unknown', 'live', 1, 4, NULL), ('unknown2', 'live', 1, 5, NULL)`); err != nil {
		t.Fatal(err)
	}
	got, err := st.ReadActivityRelations(ctx, "ecoowner")
	if err != nil || got.AsOf.IsZero() || got.Truncated || !slices.Equal(got.SameNetwork, []string{"ecopeer"}) || len(got.Partners) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	units := int64(item.Eff[1])
	if p := got.Partners[0]; p.Account != "ecopeer" || p.Exchanges != 1 || p.ItemsIn != 0 || p.ItemsOut != units ||
		p.GoldIn != 0 || p.GoldOut != 300 || !p.SameNetwork || p.LastAt.IsZero() {
		t.Fatalf("partner %+v, units %d", p, units)
	}
	if got, err = st.ReadActivityRelations(ctx, "ecopeer"); err != nil || got.Partners[0].ItemsIn != units || got.Partners[0].GoldIn != 300 {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err = st.ReadActivityRelations(ctx, "gone"); err != nil || len(got.SameNetwork) != 0 {
		t.Fatalf("a lease of a stopped process joined accounts: %+v %v", got, err)
	}
	if got, err = st.ReadActivityRelations(ctx, "unknown"); err != nil || len(got.SameNetwork) != 0 || len(got.Partners) != 0 {
		t.Fatalf("an unknown network joined accounts: %+v %v", got, err)
	}
	// The login history also relates accounts that are offline.
	if len(got.RecentNetwork) != 0 {
		t.Fatalf("neighbors without a login: %+v", got.RecentNetwork)
	}
	if _, err := st.pool.Exec(ctx, `INSERT INTO account_logins(account_key, client_ip, created_at) VALUES
		('ecoowner', '192.0.2.1', now()), ('ecoowner', '', now()), ('ecopeer', '', now()),
		('ecopeer', '192.0.2.1', now() - interval '40 days')`); err != nil {
		t.Fatal(err)
	}
	if got, err = st.ReadActivityRelations(ctx, "ecoowner"); err != nil || len(got.RecentNetwork) != 0 {
		t.Fatalf("an old or unknown address joined accounts: %+v %v", got.RecentNetwork, err)
	}
	if _, err := st.pool.Exec(ctx, `INSERT INTO account_logins(account_key, client_ip) VALUES ('ecopeer', '192.0.2.1'), ('ecopeer', '192.0.2.1')`); err != nil {
		t.Fatal(err)
	}
	if got, err = st.ReadActivityRelations(ctx, "ecoowner"); err != nil || len(got.RecentNetwork) != 1 ||
		got.RecentNetwork[0].Account != "ecopeer" || got.RecentNetwork[0].LastAt.IsZero() {
		t.Fatalf("offline neighbor: %+v %v", got.RecentNetwork, err)
	}
	if _, err = st.ReadActivityRelations(ctx, "bad name"); err == nil {
		t.Fatal("invalid account accepted")
	}
}

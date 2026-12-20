package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/model"
)

func TestStaffHistoryStatementSnapshots(t *testing.T) {
	st, _ := criticalAccountsPostgresFixture(t)
	ctx := context.Background()
	name := fmt.Sprintf("hs%010d", time.Now().UnixNano()%10_000_000_000)
	if _, _, err := st.ListAccountLogins(ctx, name, 1); !IsAccountMissing(err) {
		t.Fatal(err)
	}
	if _, _, err := st.ListAccountNotes(ctx, name, 1); !IsAccountMissing(err) {
		t.Fatal(err)
	}
	if _, _, err := st.ListSanctions(ctx, name, 1); !IsAccountMissing(err) {
		t.Fatal(err)
	}
	if rows, at, err := st.ListStaffAuditForAccount(ctx, name, 1); err != nil || at.IsZero() || rows == nil || len(rows) != 0 {
		t.Fatal(rows, at, err)
	}
	if err := st.CreateAccount(postgresTestAccount(name, "StampReader", model.Item{Index: 4011})); err != nil {
		t.Fatal(err)
	}
	defer st.pool.Exec(ctx, "DELETE FROM accounts WHERE name_key=$1", name)
	defer st.pool.Exec(ctx, "DELETE FROM staff_audit WHERE actor=$1", name)
	checkEmpty := func(size int, stamp time.Time, err error) {
		t.Helper()
		if err != nil || size != 0 || stamp.IsZero() {
			t.Fatal(size, stamp, err)
		}
	}
	logins, at, err := st.ListAccountLogins(ctx, name, 1)
	checkEmpty(len(logins), at, err)
	notes, at, err := st.ListAccountNotes(ctx, name, 1)
	checkEmpty(len(notes), at, err)
	sanctions, at, err := st.ListSanctions(ctx, name, 1)
	checkEmpty(len(sanctions), at, err)
	q := control.AuditQuery{Actor: name, Action: "history.view", Limit: 1}
	page, err := st.ListStaffAudit(ctx, q)
	checkEmpty(len(page.Entries), page.AsOf, err)
	mute, _, err := st.AddSanction(ctx, name, control.SanctionCommand{Version: 1, RequestID: name + "-stamp-0001", Account: name, Kind: control.SanctionMute, DurationMinutes: 10, Reason: "snapshot case"})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := st.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	for _, statement := range []string{
		"INSERT INTO account_logins(account_key,client_ip,channel) VALUES($1,'127.0.0.1',2)",
		"INSERT INTO account_notes(account_key,actor,body,bug_refs) VALUES($1,$1,'case note','{}')",
		"UPDATE account_sanctions SET revoked_at=now(),revoked_by=$1,revoke_reason='case closed' WHERE account_key=$1",
	} {
		if _, err := tx.Exec(ctx, statement, name); err != nil {
			t.Fatal(err)
		}
	}
	logins, at, err = st.ListAccountLogins(ctx, name, 1)
	checkEmpty(len(logins), at, err)
	notes, at, err = st.ListAccountNotes(ctx, name, 1)
	checkEmpty(len(notes), at, err)
	sanctions, at, err = st.ListSanctions(ctx, name, 1)
	if err != nil || len(sanctions) != 1 || !sanctions[0].Active || sanctions[0].ID != mute.ID || !sanctions[0].ExpiresAt.After(at) {
		t.Fatal(sanctions, at, err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	sanctions, at, err = st.ListSanctions(ctx, name, 1)
	if err != nil || len(sanctions) != 1 || sanctions[0].Active || sanctions[0].RevokedAt == nil || sanctions[0].RevokedAt.After(at) {
		t.Fatal(sanctions, at, err)
	}
	logins, at, err = st.ListAccountLogins(ctx, name, 1)
	if err != nil || len(logins) != 1 || logins[0].At.After(at) || logins[0].Channel != 2 || logins[0].ClientIP != "127.0.0.1" {
		t.Fatal(logins, at, err)
	}
	notes, at, err = st.ListAccountNotes(ctx, name, 1)
	if err != nil || len(notes) != 1 || notes[0].At.After(at) || notes[0].BugRefs == nil {
		t.Fatal(notes, at, err)
	}
	for _, action := range []string{q.Action, "history.other", q.Action} {
		if err := st.AppendStaffAudit(ctx, control.AuditEntry{Actor: name, Action: action, Result: "ok", Details: map[string]any{"target_account": name}}); err != nil {
			t.Fatal(err)
		}
	}
	audit, at, err := st.ListStaffAuditForAccount(ctx, name, 2)
	if err != nil || len(audit) != 2 || audit[0].At.After(at) || audit[0].ID <= audit[1].ID || audit[0].Details["target_account"] != name {
		t.Fatal(audit, at, err)
	}
	page, err = st.ListStaffAudit(ctx, q)
	if err != nil || len(page.Entries) != 1 || page.NextBefore != audit[0].ID || page.Entries[0].At.After(page.AsOf) {
		t.Fatal(page, err)
	}
	q.Before = page.NextBefore
	page, err = st.ListStaffAudit(ctx, q)
	if err != nil || len(page.Entries) != 1 || page.NextBefore != 0 || page.Entries[0].ID >= audit[1].ID || page.Entries[0].Action != q.Action {
		t.Fatal(page, err)
	}
}

func TestStaffActiveSanctionPages(t *testing.T) {
	st, _ := criticalAccountsPostgresFixture(t)
	ctx := context.Background()
	name := fmt.Sprintf("ap%010d", time.Now().UnixNano()%10_000_000_000)
	if err := st.CreateAccount(postgresTestAccount(name, "ActivePages", model.Item{Index: 4011})); err != nil {
		t.Fatal(err)
	}
	defer st.pool.Exec(ctx, "DELETE FROM accounts WHERE name_key=$1", name)
	read := func(before int64, bans, mutes, n int) control.SanctionsView {
		t.Helper()
		view, err := st.ReadSanctions(ctx, name, before)
		if err != nil || view.ActiveBans != bans || view.ActiveMutes != mutes || view.Active == nil || len(view.Active) != n || view.AsOf.IsZero() || view.Account != name {
			t.Fatal(view, err)
		}
		return view
	}
	read(0, 0, 0, 0)
	if _, err := st.pool.Exec(ctx, `INSERT INTO account_sanctions(account_key,kind,reason,actor,duration_minutes,request_id,expires_at)
 SELECT $1::text,CASE WHEN n%2=1 THEN 'ban' ELSE 'mute' END,'page test','staff',CASE WHEN n>101 THEN 1 ELSE 0 END,
 $1::text||'-page-'||n,CASE WHEN n>101 THEN now()-interval '1 minute' END FROM generate_series(1,151) n`, name); err != nil {
		t.Fatal(err)
	}
	first := read(0, 51, 50, 50)
	if len(first.Sanctions) != 50 || first.NextActiveBefore != first.Active[49].ID {
		t.Fatal("page boundary")
	}
	for _, item := range first.Sanctions {
		if item.Active || item.ExpiresAt == nil || item.ExpiresAt.After(first.AsOf) {
			t.Fatal(item)
		}
	}
	second := read(first.NextActiveBefore, 51, 50, 50)
	third := read(second.NextActiveBefore, 51, 50, 1)
	if third.NextActiveBefore != 0 || second.NextActiveBefore != second.Active[49].ID {
		t.Fatal("invalid continuation")
	}
	var last int64
	for _, page := range []control.SanctionsView{first, second, third} {
		for _, item := range page.Active {
			if !item.Active || item.Account != name || last != 0 && item.ID >= last {
				t.Fatal(item)
			}
			last = item.ID
		}
	}
	if _, changed, err := st.RevokeSanction(ctx, last, name, "ban", "staff", "appeal"); err != nil || !changed {
		t.Fatal(changed, err)
	}
	if got := read(first.NextActiveBefore, 50, 50, 50); got.NextActiveBefore != 0 {
		t.Fatal("extra page")
	}
	read(second.NextActiveBefore, 50, 50, 0)
	if _, err := st.ReadSanctions(ctx, name, -1); err == nil {
		t.Fatal("negative cursor")
	}
	if _, err := st.ReadSanctions(ctx, "missing27", 0); !IsAccountMissing(err) {
		t.Fatal(err)
	}
}

func TestStaffAtomicSanctionReplacement(t *testing.T) {
	st, _ := criticalAccountsPostgresFixture(t)
	ctx := context.Background()
	name := fmt.Sprintf("ax%010d", time.Now().UnixNano()%10_000_000_000)
	if err := st.CreateAccount(postgresTestAccount(name, "AtomicPage", model.Item{Index: 4011})); err != nil {
		t.Fatal(err)
	}
	defer st.pool.Exec(ctx, "DELETE FROM accounts WHERE name_key=$1", name)
	if _, _, err := st.AddSanction(ctx, name, control.SanctionCommand{Version: 1, RequestID: name + "-initial", Account: name, Kind: control.SanctionMute, DurationMinutes: 15, Reason: "first entry"}); err != nil {
		t.Fatal(err)
	}
	tx, err := st.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "UPDATE account_sanctions SET revoked_at=now(),revoked_by=$1,revoke_reason='change' WHERE account_key=$1", name); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO account_sanctions(account_key,kind,reason,actor,duration_minutes,request_id) VALUES($1,'ban','replacement','staff',0,$2)", name, name+"-replacement"); err != nil {
		t.Fatal(err)
	}
	check := func(kind string, bans, mutes, history int) {
		t.Helper()
		v, err := st.ReadSanctions(ctx, name, 0)
		if err != nil || v.ActiveBans != bans || v.ActiveMutes != mutes || len(v.Sanctions) != history || len(v.Active) != 1 || v.Active[0].Kind != kind || v.Active[0].ID != v.Sanctions[0].ID {
			t.Fatal(v, err)
		}
		for i, item := range v.Sanctions {
			if item.Active != (i == 0) || item.CreatedAt.After(v.AsOf) || item.RevokedAt != nil && item.RevokedAt.After(v.AsOf) {
				t.Fatal(item, v.AsOf)
			}
		}
	}
	check("mute", 0, 1, 1)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	check("ban", 1, 0, 2)
	rows, at, err := st.ListSanctions(ctx, name, 1)
	if err != nil || len(rows) != 1 || rows[0].Kind != "ban" || at.IsZero() {
		t.Fatal(rows, at, err)
	}
}

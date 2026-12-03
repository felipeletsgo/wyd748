package webadmin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/logreader"
	"wydgo/internal/store"
)

type testHistory struct {
	pruned       int
	pruneCounts  []int64
	pruneErr     error
	pruneCutoffs []time.Time
	pruneLimits  []int
	loginErr     error
	auditErr     error
}

func (h testHistory) ListAccountLogins(_ context.Context, account string, _ int) ([]control.AccountLogin, time.Time, error) {
	if h.loginErr != nil {
		return nil, time.Time{}, h.loginErr
	}
	return []control.AccountLogin{{At: time.Now(), ClientIP: "203.0.113.7", Channel: 1}}, time.Now(), nil
}

func (h testHistory) ListStaffAuditForAccount(_ context.Context, account string, _ int) ([]control.AuditEntry, time.Time, error) {
	if h.auditErr != nil {
		return nil, time.Time{}, h.auditErr
	}
	return []control.AuditEntry{{ID: 3, Action: "account.sanction", Result: "ok", Details: map[string]any{"target_account": account}}}, time.Now(), nil
}

func (h *testHistory) PruneAccountLogins(_ context.Context, cutoff time.Time, limit int) (int64, error) {
	h.pruned++
	h.pruneCutoffs = append(h.pruneCutoffs, cutoff)
	h.pruneLimits = append(h.pruneLimits, limit)
	if h.pruneErr != nil {
		return 0, h.pruneErr
	}
	if len(h.pruneCounts) == 0 {
		return 0, nil
	}
	count := h.pruneCounts[0]
	h.pruneCounts = h.pruneCounts[1:]
	return count, nil
}

type testStorage struct{ err error }

func (s testStorage) ReadCharacterStorage(_ context.Context, account, uid string) (control.CharacterStorage, error) {
	if s.err != nil {
		return control.CharacterStorage{}, s.err
	}
	return control.CharacterStorage{Version: 1, Account: account, UID: uid, Equipment: []control.StoredItem{{Slot: 6, ItemID: 801}},
		Inventory: []control.StoredItem{{Slot: 0, ItemID: 400}}, Cargo: []control.StoredItem{}}, nil
}

type testLogs struct {
	request logreader.Request
	reply   logreader.Response
	err     error
}

func TestHistoryErrorHidesBackendDetails(t *testing.T) {
	response := httptest.NewRecorder()
	historyError(response, errors.New("private database detail"))
	if response.Code != 503 || !strings.Contains(response.Body.String(), "history_unavailable") ||
		strings.Contains(response.Body.String(), "private database detail") {
		t.Fatalf("history error response=%d %q", response.Code, response.Body.String())
	}
}

func TestAccountPageRoutesRequireAuthentication(t *testing.T) {
	h, _, _, _ := newTestHandler(t)
	for _, path := range []string{
		"/api/v1/staff/accounts/fixture/logins",
		"/api/v1/staff/accounts/fixture/actions",
		"/api/v1/staff/players/fixture-1/storage?account=fixture",
	} {
		if response := request(h, "GET", path, "", nil, ""); response.Code != http.StatusUnauthorized {
			t.Errorf("unauthenticated account page %s: %d %s", path, response.Code, response.Body.String())
		}
	}
}

func TestAccountHistoryAndStorageHideBackendFailures(t *testing.T) {
	h, entries, _, _ := newTestHandler(t)
	h.cfg.AccountHistory = &testHistory{
		loginErr: errors.New("private login database detail"),
		auditErr: errors.New("private audit database detail"),
	}
	h.cfg.Storage = testStorage{err: errors.New("private storage database detail")}
	entries["operator"] = Staff{Capabilities: []string{
		StatusCapability, PlayersCapability, control.AuditReadCapability,
	}}
	cookie, _, _ := loginTest(t, h)
	for _, test := range []struct{ path, code string }{
		{path: "/api/v1/staff/accounts/fixture/logins", code: "history_unavailable"},
		{path: "/api/v1/staff/accounts/fixture/actions", code: "history_unavailable"},
		{path: "/api/v1/staff/players/fixture-1/storage?account=fixture", code: "storage_unavailable"},
	} {
		response := request(h, "GET", test.path, "", cookie, "")
		if response.Code != 503 || !strings.Contains(response.Body.String(), test.code) ||
			strings.Contains(response.Body.String(), "private ") {
			t.Errorf("%s exposed backend failure: status=%d body=%s", test.path, response.Code, response.Body.String())
		}
	}
}

func TestMissingAccountPersistenceErrorsBecomeNotFoundResponses(t *testing.T) {
	url := strings.TrimSpace(os.Getenv("WYD_TEST_POSTGRES_URL"))
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	backend, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: url, MaxConns: 2})
	if err != nil {
		t.Fatal("open isolated PostgreSQL test store")
	}
	defer backend.Close()
	account := fmt.Sprintf("miss%08x", uint32(time.Now().UnixNano()))
	if _, _, err := backend.ListAccountLogins(ctx, account, 50); !store.IsAccountMissing(err) {
		t.Fatalf("login history did not classify an absent account: %v", err)
	}
	h, entries, _, _ := newTestHandler(t)
	h.cfg.AccountHistory, h.cfg.Storage, h.cfg.Notes = backend, backend, backend
	entries["operator"] = Staff{Capabilities: []string{
		StatusCapability, PlayersCapability, control.AuditReadCapability, control.MuteCapability,
	}}
	cookie, _, _ := loginTest(t, h)
	for _, test := range []struct{ path, code string }{
		{path: "/api/v1/staff/accounts/" + account + "/logins", code: "unknown_account"},
		{path: "/api/v1/staff/accounts/" + account + "/notes", code: "unknown_account"},
		{path: "/api/v1/staff/players/00000000000000000000000000000001/storage?account=" + account, code: "persistent_not_found"},
	} {
		response := request(h, "GET", test.path, "", cookie, "")
		if response.Code != 404 || !strings.Contains(response.Body.String(), test.code) {
			t.Errorf("%s returned status=%d body=%s, want 404 %s", test.path, response.Code, response.Body.String(), test.code)
		}
	}
}

func (l *testLogs) Do(_ context.Context, r logreader.Request) (logreader.Response, error) {
	l.request = r
	return l.reply, l.err
}

func TestAccountPageEndpoints(t *testing.T) {
	h, entries, _, _ := newTestHandler(t)
	h.cfg.AccountHistory, h.cfg.Storage = &testHistory{}, testStorage{}
	h.cfg.ItemName = func(id uint16) string { return map[uint16]string{801: "Sword_of_Test"}[id] }
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, PlayersCapability}}
	cookie, _, _ := loginTest(t, h)
	r := request(h, "GET", "/api/v1/staff/accounts/fixture/logins", "", cookie, "")
	var logins control.AccountLogins
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &logins) != nil || logins.IPVisible || logins.Logins[0].ClientIP != "" {
		t.Fatal("IP leaked without capability", r.Body.String())
	}
	if r := request(h, "GET", "/api/v1/staff/accounts/fixture/actions", "", cookie, ""); r.Code != 403 {
		t.Fatal("staff actions need staff.audit.read", r.Code)
	}
	if r := request(h, "GET", "/api/v1/staff/accounts/bad%20name/logins", "", cookie, ""); r.Code != 400 || !strings.Contains(r.Body.String(), "invalid_account") {
		t.Fatal("invalid account path accepted", r.Code, r.Body.String())
	}
	r = request(h, "GET", "/api/v1/staff/players/fixture-1/storage?account=Fixture", "", cookie, "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"name":"Sword of Test"`) || !strings.Contains(r.Body.String(), `"account":"fixture"`) {
		t.Fatal(r.Code, r.Body.String())
	}
	if r := request(h, "GET", "/api/v1/staff/players/fixture-1/storage?account=bad%20name", "", cookie, ""); r.Code != 400 {
		t.Fatal(r.Code)
	}
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, PlayersCapability, control.AccountIPCapability, control.AuditReadCapability}}
	cookie, _, _ = loginTest(t, h)
	r = request(h, "GET", "/api/v1/staff/accounts/fixture/logins", "", cookie, "")
	if json.Unmarshal(r.Body.Bytes(), &logins) != nil || !logins.IPVisible || logins.Logins[0].ClientIP != "203.0.113.7" {
		t.Fatal(r.Body.String())
	}
	if r := request(h, "GET", "/api/v1/staff/accounts/fixture/actions", "", cookie, ""); r.Code != 200 || !strings.Contains(r.Body.String(), "account.sanction") {
		t.Fatal(r.Code, r.Body.String())
	}
}

func TestServerLogsAndBackupsUseOnlyTheHelper(t *testing.T) {
	h, entries, _, _ := newTestHandler(t)
	logs := &testLogs{reply: logreader.Response{Version: 1, Entries: []logreader.Entry{{Cursor: "c1", Message: "LOGIN"}}, NextCursor: "c1"}}
	if response := request(h, "GET", "/api/v1/staff/backups", "", nil, ""); response.Code != 401 {
		t.Fatal("anonymous backup request", response.Code)
	}
	entries["operator"] = Staff{Capabilities: []string{StatusCapability}}
	cookie, _, _ := loginTest(t, h)
	if r := request(h, "GET", "/api/v1/staff/logs?source=game", "", cookie, ""); r.Code != 403 {
		t.Fatal("server.status must not grant logs", r.Code)
	}
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, control.LogsCapability}}
	cookie, _, _ = loginTest(t, h)
	if r := request(h, "GET", "/api/v1/staff/logs?source=game", "", cookie, ""); r.Code != 503 || !strings.Contains(r.Body.String(), "logs_unavailable") {
		t.Fatal("logs without a helper", r.Code)
	}
	h.cfg.Logs = logs
	for _, bad := range []string{"source=sshd", "source=game&limit=501", "source=game&since=yesterday", "source=game&priority=9"} {
		if r := request(h, "GET", "/api/v1/staff/logs?"+bad, "", cookie, ""); r.Code != 400 {
			t.Fatal("accepted", bad, r.Code)
		}
	}
	r := request(h, "GET", "/api/v1/staff/logs?source=player&query=LOGIN&limit=50&priority=3", "", cookie, "")
	if r.Code != 200 || logs.request.Source != "player" || logs.request.Limit != 50 || logs.request.Priority != 3 ||
		logs.request.Until.Sub(logs.request.Since) != time.Hour || !strings.Contains(r.Body.String(), `"nextCursor":"c1"`) {
		t.Fatal(r.Code, r.Body.String(), logs.request)
	}
	logs.err = logreader.ErrUnavailable
	if r := request(h, "GET", "/api/v1/staff/logs?source=game", "", cookie, ""); r.Code != 503 || !strings.Contains(r.Body.String(), "logs_unavailable") {
		t.Fatal("unavailable helper error was not normalized", r.Code, r.Body.String())
	}
	logs.err = nil
	logs.reply = logreader.Response{Version: 1}
	if r := request(h, "GET", "/api/v1/staff/logs?source=game", "", cookie, ""); r.Code != 200 || !strings.Contains(r.Body.String(), `"entries":[]`) {
		t.Fatal("nil log entries were not normalized", r.Code, r.Body.String())
	}
	logs.reply = logreader.Response{Version: 1, Error: "cursor_expired"}
	if r := request(h, "GET", "/api/v1/staff/logs?source=game&cursor=c1", "", cookie, ""); r.Code != 410 {
		t.Fatal(r.Code)
	}
	at := time.Date(2026, 10, 22, 4, 15, 0, 0, time.UTC)
	logs.reply = logreader.Response{Version: 1, Backup: &logreader.Receipt{At: at, Archive: "wydgo-x.dump", Bytes: 9}}
	if r := request(h, "GET", "/api/v1/staff/backups", "", cookie, ""); r.Code != 200 || logs.request.Kind != logreader.KindBackup ||
		!strings.Contains(r.Body.String(), "wydgo-x.dump") || !strings.Contains(r.Body.String(), `"restoreTest":null`) {
		t.Fatal(r.Code, r.Body.String())
	}
	logs.reply = logreader.Response{}
	logs.err = errors.New("private helper detail")
	if r := request(h, "GET", "/api/v1/staff/backups", "", cookie, ""); r.Code != 503 || strings.Contains(r.Body.String(), "private helper detail") {
		t.Fatal("backup helper failure leaked details", r.Code, r.Body.String())
	}
	logs.err = nil
	logs.reply = logreader.Response{Error: "busy"}
	if r := request(h, "GET", "/api/v1/staff/backups", "", cookie, ""); r.Code != 429 || r.Header().Get("Retry-After") != "2" {
		t.Fatal("busy backup helper was not rate-limited", r.Code, r.Header())
	}
}

func TestLoginRetentionRunsWithAuditRetention(t *testing.T) {
	h, _, _, audit := newTestHandler(t)
	if deleted, more := h.pruneLogins(context.Background()); deleted != 0 || more {
		t.Fatal("missing history store should be a no-op", deleted, more)
	}
	now := time.Date(2026, 10, 22, 4, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return now }
	counts := make([]int64, auditPruneBatches)
	for i := range counts {
		counts[i] = auditPruneBatch
	}
	counts = append(counts, 7)
	history := &testHistory{pruneCounts: counts}
	h.cfg.AccountHistory = history
	deleted, more := h.pruneLogins(context.Background())
	if deleted != auditPruneBatch*auditPruneBatches || !more || history.pruned != auditPruneBatches {
		t.Fatal("login prune exceeded its batch bound", deleted, more, history.pruned)
	}
	if len(history.pruneCutoffs) != auditPruneBatches || !history.pruneCutoffs[0].Equal(now.Add(-control.LoginHistoryRetention)) ||
		history.pruneLimits[0] != auditPruneBatch {
		t.Fatal("login prune used the wrong retention window or batch size", history.pruneCutoffs, history.pruneLimits)
	}
	if deleted, more := h.pruneLogins(context.Background()); deleted != 7 || more {
		t.Fatal("login prune did not finish remaining rows", deleted, more)
	}
	history.pruneErr = errors.New("private database detail")
	if deleted, more := h.pruneLogins(context.Background()); deleted != 0 || more || strings.Contains(audit.String(), "private database detail") {
		t.Fatal("failed login prune exposed backend details", deleted, more, audit.String())
	}
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"expvar"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

// webhook is a local receiver. It answers with the given status codes, then 204.
func webhook(t *testing.T, statuses ...int) (*alerter, chan alertMessage) {
	t.Helper()
	received := make(chan alertMessage, 100)
	var mu sync.Mutex
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if len(statuses) != 0 {
			w.Header().Set("Location", "/elsewhere")
			w.WriteHeader(statuses[0])
			statuses = statuses[1:]
			return
		}
		var message alertMessage
		if err := json.NewDecoder(r.Body).Decode(&message); err != nil || r.Method != http.MethodPost || r.URL.Path != "/hook/secret-token" {
			t.Errorf("request %s %s: %v", r.Method, r.URL.Path, err)
		}
		received <- message
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	alerts, err := newAlerter(server.URL+"/hook/secret-token", 2)
	if err != nil {
		t.Fatal(err)
	}
	alerts.client.Transport, alerts.retries = server.Client().Transport, quickRetries
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go alerts.run(ctx)
	return alerts, received
}

func receive(t *testing.T, received chan alertMessage) alertMessage {
	t.Helper()
	select {
	case message := <-received:
		return message
	case <-time.After(10 * time.Second):
		t.Fatal("no alert arrived")
		return alertMessage{}
	}
}

func noAlert(t *testing.T, received chan alertMessage) {
	t.Helper()
	select {
	case message := <-received:
		t.Fatalf("unexpected alert %+v", message)
	case <-time.After(100 * time.Millisecond):
	}
}

func captureLog(t *testing.T) func() string {
	t.Helper()
	var mu sync.Mutex
	var buffer bytes.Buffer
	log.SetOutput(writerFunc(func(p []byte) (int, error) { mu.Lock(); defer mu.Unlock(); return buffer.Write(p) }))
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return func() string { mu.Lock(); defer mu.Unlock(); return buffer.String() }
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

var quickRetries = []time.Duration{time.Millisecond, time.Millisecond}

func auditReport() *store.EconomyAuditReport {
	return &store.EconomyAuditReport{Until: time.Now(), Accounts: 3, DifferenceTotal: 7, GrowthTotal: 1,
		Differences: []store.EconomyDifference{{Kind: store.EconomyDifferenceGold, Account: "privateplayer", Expected: 5, Actual: 9}},
		Growth:      []store.EconomyGrowth{{Kind: store.EconomyGrowthGoldHour, Account: "privateplayer", Hour: time.Now().Truncate(time.Hour), Amount: 10}}}
}

func TestMonitorConfig(t *testing.T) {
	load := func(values map[string]string) (monitorConfig, error) {
		return loadMonitorConfig(func(name string) string { return values[name] })
	}
	cfg, err := load(nil)
	if err != nil || cfg.interval != 6*time.Hour || cfg.audit.GoldPerHour != 0 || cfg.audit.MinUnexplainedUnits != 1 || cfg.audit.MaxRows != 100 ||
		cfg.cut != (store.EconomyCutConfig{Short: 48 * time.Hour, Long: 30 * 24 * time.Hour, Monthly: 90 * 24 * time.Hour}) || cfg.maximum != 10<<30 {
		t.Fatalf("defaults %+v %v", cfg, err)
	}
	cfg, err = load(map[string]string{auditIntervalEnv: "1h", auditGoldPerHourEnv: "5000", auditMinimumUnitsEnv: "3"})
	if err != nil || cfg.interval != time.Hour || cfg.audit.GoldPerHour != 5000 || cfg.audit.MinUnexplainedUnits != 3 {
		t.Fatalf("values %+v %v", cfg, err)
	}
	if cfg, err = load(map[string]string{auditIntervalEnv: "0"}); err != nil || cfg.interval != 0 {
		t.Fatalf("disabled %+v %v", cfg, err)
	}
	if cfg, err = load(map[string]string{historyDaysEnv: "7", historyMaximumEnv: "3"}); err != nil || cfg.cut.Short != 7*24*time.Hour || cfg.maximum != 3<<30 {
		t.Fatalf("history %+v %v", cfg, err)
	}
	if cfg, err = load(map[string]string{historyDaysEnv: "0", historyMaximumEnv: "0"}); err != nil || !cfg.cut.Off || cfg.maximum != 0 {
		t.Fatalf("complete history %+v %v", cfg, err)
	}
	for _, wrong := range [][2]string{{auditIntervalEnv, "1m"}, {auditGoldPerHourEnv, "-1"}, {auditMinimumUnitsEnv, "many"},
		{historyDaysEnv, "1"}, {historyDaysEnv, "-2"}, {historyDaysEnv, "31"}, {historyDaysEnv, "2d"}, {historyMaximumEnv, "-1"}, {historyMaximumEnv, "9999999999"}} {
		cfg, err := load(map[string]string{wrong[0]: wrong[1]})
		if err == nil || !strings.Contains(err.Error(), wrong[0]) {
			t.Fatalf("%s=%s returned %v", wrong[0], wrong[1], err)
		}
		// The audit continues with the default. Only the cut stops, and only for its own value.
		if cfg.interval != 6*time.Hour || cfg.audit.GoldPerHour != 0 || cfg.audit.MinUnexplainedUnits != 1 || cfg.maximum != 10<<30 ||
			cfg.cut.Off != (wrong[0] == historyDaysEnv) {
			t.Fatalf("%s=%s returned %+v", wrong[0], wrong[1], cfg)
		}
	}
}

func TestAlertWebhookAddress(t *testing.T) {
	if alerts, err := newAlerter("", 1); alerts != nil || err != nil {
		t.Fatalf("empty address: %v %v", alerts, err)
	}
	var disabled *alerter
	disabled.notify("server_started", []string{"start"}, 1)
	for _, address := range []string{"http://example.test/secret-token", "https:///secret-token", "secret-token", "https://%zz/secret-token"} {
		if alerts, err := newAlerter(address, 1); alerts != nil || err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatalf("%q returned %v %v", address, alerts, err)
		}
	}
}

func TestEachAlertReachesTheWebhook(t *testing.T) {
	logged := captureLog(t)
	alerts, received := webhook(t)
	alerts.notify("server_started", []string{"start"}, 1)
	publishEconomyAudit(auditReport(), alerts)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runs := make(chan bool)
	go runEconomyAudits(ctx, func(context.Context, time.Time) (*store.EconomyAuditReport, error) {
		select {
		case runs <- true:
		case <-ctx.Done():
		}
		return nil, &pgconn.PgError{Code: "57014", Message: "canceling statement"}
	}, nil, alerts, 0, 0, time.Hour)
	<-runs
	for _, counter := range watchedCounters {
		for _, name := range counter.metrics {
			metric, ok := expvar.Get(name).(*expvar.Int)
			if !ok {
				t.Fatalf("the counter %s does not exist", name)
			}
			metric.Add(1)
		}
	}
	go watchProcess(ctx, alerts, func(context.Context) error { return errors.New("down") }, time.Millisecond)

	want := map[string]bool{"server_started": true, "economy_difference": true, "economy_growth": true, "economy_audit_failed": true,
		"persistence_quarantine": true, "economy_write_rejected": true, "database_write_failed": true, "database_unavailable": true, "rejected_actions": true}
	for len(want) != 0 {
		message := receive(t, received)
		if !want[message.Alert] {
			t.Fatalf("unexpected or repeated alert %+v", message)
		}
		delete(want, message.Alert)
		fresh := 1
		if message.Alert == "economy_difference" {
			fresh = 2 // The report lists one of seven, so the total is also new.
		}
		if message.Channel != 2 || message.New != fresh || message.Time.IsZero() || !strings.Contains(message.Text, message.Alert) ||
			strings.Contains(fmt.Sprintf("%+v", message), "privateplayer") {
			t.Fatalf("message %+v", message)
		}
		if message.Alert == "economy_difference" && message.Total != 7 {
			t.Fatalf("message %+v", message)
		}
	}
	noAlert(t, received) // The database stays down and the counters stay high.
	for _, line := range []string{`ECONOMY difference kind=gold account="privateplayer" other="" item=0 uid= expected=5 actual=9`,
		`ECONOMY growth kind=gold_per_hour account="privateplayer"`, "ECONOMY audit accounts=3", "ECONOMY audit failed: PostgreSQL 57014"} {
		if !strings.Contains(logged(), line) {
			t.Errorf("the log has no %q:\n%s", line, logged())
		}
	}
	if got := metricEconomyAuditLast.Get("differences").String(); got != "7" {
		t.Errorf("metric differences=%s", got)
	}
}

func TestAlertsDoNotRepeat(t *testing.T) {
	alerts, received := webhook(t)
	var mu sync.Mutex
	now := time.Now()
	alerts.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	report := auditReport()
	report.Growth, report.GrowthTotal, report.DifferenceTotal = nil, 0, 1
	publishEconomyAudit(report, alerts)
	receive(t, received)
	report.Differences[0].Actual = 12 // The player continues to play.
	publishEconomyAudit(report, alerts)
	noAlert(t, received)
	report.Differences = append(report.Differences, store.EconomyDifference{Kind: store.EconomyDifferenceDonate, Account: "other"})
	report.DifferenceTotal = 2
	publishEconomyAudit(report, alerts)
	if message := receive(t, received); message.New != 1 {
		t.Fatalf("second finding %+v", message)
	}
	mu.Lock()
	now = now.Add(alertRepeat)
	mu.Unlock()
	publishEconomyAudit(report, alerts)
	if message := receive(t, received); message.New != 2 {
		t.Fatalf("the next day %+v", message)
	}
}

func TestCounterAlertSurvivesAnOutageOfTheReceiver(t *testing.T) {
	logged := captureLog(t)
	alerts, received := webhook(t, 500, 500, 500)
	counter := new(expvar.Int)
	expvar.Publish("test_outage_total", counter)
	second := new(expvar.Int)
	expvar.Publish("test_refusal_total", second)
	saved := watchedCounters
	watchedCounters = []watchedCounter{{"persistence_quarantine", []string{"test_outage_total", "test_refusal_total"}}}
	var clock sync.Mutex
	now := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	alerts.now = func() time.Time { clock.Lock(); defer clock.Unlock(); return now }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	t.Cleanup(func() { cancel(); <-done; watchedCounters = saved })
	counter.Add(1)
	go func() {
		defer close(done)
		watchProcess(ctx, alerts, func(context.Context) error { return nil }, time.Millisecond)
	}()
	if message := receive(t, received); message.Alert != "persistence_quarantine" || message.Total != 1 || !strings.Contains(logged(), "not delivered") {
		t.Fatalf("%+v", message)
	}
	noAlert(t, received)
	counter.Add(1) // The hour already has an alert. The next hour reports this increase.
	noAlert(t, received)
	clock.Lock()
	now = now.Add(time.Hour)
	clock.Unlock()
	if message := receive(t, received); message.Total != 2 {
		t.Fatalf("%+v", message)
	}
	noAlert(t, received)
	// One alert reports both counters of the same kind. The next hour stays quiet.
	clock.Lock()
	now = now.Add(time.Hour)
	second.Add(1)
	clock.Unlock()
	if message := receive(t, received); message.Total != 3 {
		t.Fatalf("%+v", message)
	}
	clock.Lock()
	now = now.Add(time.Hour)
	clock.Unlock()
	noAlert(t, received)
}

func TestAlertDeliveryFailures(t *testing.T) {
	logged := captureLog(t)
	// Three failures use all attempts. The next notify then sends it again.
	alerts, received := webhook(t, 500, 302, 429)
	alerts.notify("server_started", []string{"start"}, 1)
	for deadline := time.Now().Add(5 * time.Second); !strings.Contains(logged(), "not delivered: HTTP status 429"); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("log: %s", logged())
		}
	}
	noAlert(t, received)
	alerts.notify("server_started", []string{"start"}, 1)
	receive(t, received)

	closed := httptest.NewTLSServer(http.NotFoundHandler())
	address := closed.URL
	closed.Close()
	offline, err := newAlerter(address+"/secret-token", 1)
	if err != nil {
		t.Fatal(err)
	}
	offline.retries = quickRetries
	offline.deliver(context.Background(), alertMessage{Alert: "offline"})
	stalled := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // The server sees the end of the connection only after the body.
		<-r.Context().Done()
	}))
	defer stalled.Close()
	slow, err := newAlerter(stalled.URL+"/secret-token", 1)
	if err != nil {
		t.Fatal(err)
	}
	slow.client.Transport, slow.client.Timeout, slow.retries = stalled.Client().Transport, 20*time.Millisecond, quickRetries
	slow.deliver(context.Background(), alertMessage{Alert: "slow"})
	if text := logged(); !strings.Contains(text, "alert offline not delivered: connection failed") ||
		!strings.Contains(text, "alert slow not delivered: timeout") || strings.Contains(text, "secret-token") || strings.Contains(text, "127.0.0.1") {
		t.Fatalf("log: %s", text)
	}

	// Without a worker the queue fills. notify still returns at once.
	for i := range alertQueueSize + 3 {
		offline.notify("burst", []string{fmt.Sprint(i)}, 1)
	}
	if len(offline.queue) != alertQueueSize || len(offline.sent) != alertQueueSize {
		t.Fatalf("queue=%d sent=%d", len(offline.queue), len(offline.sent))
	}
}

func TestEconomyAuditLoop(t *testing.T) {
	logged := captureLog(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	until := time.Now().Add(time.Hour)
	var windows []time.Time
	cuts := 0
	done := make(chan struct{})
	go func() {
		defer close(done)
		runEconomyAudits(ctx, func(ctx context.Context, since time.Time) (*store.EconomyAuditReport, error) {
			windows = append(windows, since)
			if _, limited := ctx.Deadline(); !limited {
				t.Error("the audit has no time limit")
			}
			switch len(windows) {
			case 1:
				time.Sleep(20 * time.Millisecond) // one step of the coarse Windows clock
				return nil, store.ErrEconomyAuditBusy
			case 2:
				panic("defect")
			case 3:
				return &store.EconomyAuditReport{Until: until}, nil
			}
			cancel()
			return nil, ctx.Err()
		}, func(context.Context, *store.EconomyAuditReport) (store.EconomyCutReport, error) {
			cuts++
			return store.EconomyCutReport{}, nil
		}, nil, 0, 0, time.Millisecond)
	}()
	<-done
	if cuts != 1 { // only after the complete audit
		t.Fatalf("%d cuts", cuts)
	}
	// The other process audited until now, so its last audit gives the next start.
	if len(windows) != 4 || !windows[1].After(windows[0]) || !windows[1].Equal(windows[2]) || !windows[3].Equal(until.Add(-auditOverlap)) {
		t.Fatalf("windows %v", windows)
	}
	if !strings.Contains(logged(), "ECONOMY audit panic: defect") {
		t.Fatalf("log: %s", logged())
	}
	secret := &pgconn.ConnectError{Config: &pgconn.Config{Host: "203.0.113.9", User: "owner"}}
	if text := auditFailure(fmt.Errorf("open: %w", secret)); text != "database connection" {
		t.Fatalf("failure text %q", text)
	}
}

func TestEconomyCutFollowsTheAudit(t *testing.T) {
	logged := captureLog(t)
	audit := &store.EconomyAuditReport{Until: time.Now()}
	for _, test := range []struct {
		name       string
		report     store.EconomyCutReport
		err        error
		log, alert string
	}{
		{"completed", store.EconomyCutReport{Removed: 5, Bytes: 3 << 20, Behind: 48 * time.Hour}, nil, "ECONOMY history cut removed=5 size=3MB", ""},
		{"paused", store.EconomyCutReport{Paused: true}, nil, "ECONOMY history cut paused after a difference", "economy_cut_stopped"},
		{"failed once", store.EconomyCutReport{Behind: 23 * time.Hour}, &pgconn.PgError{Code: "57014", Message: "canceling statement"},
			"ECONOMY history cut stopped after 0 events: PostgreSQL 57014", ""},
		{"no complete cut for a day", store.EconomyCutReport{Removed: 9, Behind: 24 * time.Hour}, context.DeadlineExceeded,
			"ECONOMY history cut stopped after 9 events: timeout", "economy_cut_stopped"},
		{"last cut in the future", store.EconomyCutReport{Behind: -time.Hour}, context.DeadlineExceeded,
			"ECONOMY history cut stopped after 0 events: timeout", "economy_cut_stopped"},
		{"no connection", store.EconomyCutReport{}, &pgconn.ConnectError{Config: &pgconn.Config{}},
			"ECONOMY history cut stopped after 0 events: database connection", "economy_cut_stopped"},
		{"large", store.EconomyCutReport{Bytes: 5 << 20}, nil, "ECONOMY history uses 5 MB, more than the expected 4 MB", "economy_history_large"},
		{"large after a failure", store.EconomyCutReport{Bytes: 6 << 20, Behind: time.Hour}, context.DeadlineExceeded, "ECONOMY history uses 6 MB", "economy_history_large"},
	} {
		t.Run(test.name, func(t *testing.T) {
			alerts, received := webhook(t)
			cutOnce(context.Background(), func(ctx context.Context, given *store.EconomyAuditReport) (store.EconomyCutReport, error) {
				if _, limited := ctx.Deadline(); !limited || given != audit {
					t.Errorf("limited=%t audit=%+v", limited, given)
				}
				return test.report, test.err
			}, audit, alerts, 4<<20)
			if !strings.Contains(logged(), test.log) {
				t.Fatalf("log: %s", logged())
			}
			if test.alert != "" {
				if message := receive(t, received); message.Alert != test.alert {
					t.Fatalf("%+v", message)
				}
			}
			noAlert(t, received)
		})
	}
	alerts, received := webhook(t)
	cutOnce(context.Background(), func(context.Context, *store.EconomyAuditReport) (store.EconomyCutReport, error) { panic("defect") }, audit, alerts, 0)
	if message := receive(t, received); message.Alert != "economy_cut_stopped" || !strings.Contains(logged(), "ECONOMY history cut panic: defect") {
		t.Fatalf("%+v log: %s", message, logged())
	}
}

func TestDiskAlert(t *testing.T) {
	logged := captureLog(t)
	alerts, received := webhook(t)
	var space atomic.Int64
	var known atomic.Bool
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	free := func() (int64, bool) { return space.Load(), known.Load() }
	go watchDisk(ctx, alerts, free, time.Millisecond)
	go watchDisk(ctx, nil, free, time.Millisecond) // the log does not need a destination
	noAlert(t, received)                           // unknown
	space.Store(diskReserve)
	known.Store(true)
	noAlert(t, received)
	space.Store(diskReserve - 1)
	if message := receive(t, received); message.Alert != "disk_low" {
		t.Fatalf("%+v", message)
	}
	noAlert(t, received)
	space.Store(diskCritical - 1)
	if message := receive(t, received); message.Alert != "disk_low" {
		t.Fatalf("%+v", message)
	}
	noAlert(t, received)
	if text := logged(); strings.Count(text, "free disk space is low: 5119 MB") != 2 || strings.Count(text, "free disk space is critical: 2047 MB") != 2 {
		t.Fatalf("log: %s", text)
	}
}

// Two channel processes share one database and one destination.
func TestTwoChannelsSendOneEconomyAlert(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal("open the test database")
	}
	defer db.Close(ctx)
	schema := fmt.Sprintf("wyd_monitor_%x", time.Now().UnixNano())
	if _, err := db.Exec(ctx, "CREATE SCHEMA "+schema+"; SET search_path="+schema); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = db.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE") }()
	separator := "?"
	if strings.Contains(url, "?") {
		separator = "&"
	}
	stores := make([]*store.PostgresStore, 2)
	for i := range stores {
		if stores[i], err = store.NewPostgresStore(ctx, store.PostgresConfig{URL: url + separator + "search_path=" + schema, MaxConns: 2,
			FenceGameInstance: true, FenceChannel: byte(i + 1), InstanceChannel: byte(i + 1)}); err != nil {
			t.Fatal(err)
		}
		defer stores[i].Close()
	}
	if err := stores[0].CreateAccount(&model.Account{Name: "monitored", PasswordHash: "hash", CargoGold: 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `UPDATE accounts SET payload=jsonb_set(payload,'{cargoGold}','11')`); err != nil {
		t.Fatal(err)
	}
	logged := captureLog(t)
	alerts, received := webhook(t)
	skipped := func() string {
		if value := metricEconomyAuditRuns.Get("skipped"); value != nil {
			return value.String()
		}
		return "0"
	}
	before := skipped()
	var stopped sync.WaitGroup
	loops, stop := context.WithCancel(ctx)
	for _, st := range stores {
		auditor := st.NewEconomyAuditor(store.EconomyAuditConfig{MaxRows: 10})
		stopped.Go(func() {
			defer auditor.Close()
			runEconomyAudits(loops, auditor.Run, func(ctx context.Context, audit *store.EconomyAuditReport) (store.EconomyCutReport, error) {
				report, err := auditor.Cut(ctx, store.EconomyCutConfig{}, audit)
				if ctx.Err() == nil && (err != nil || !report.Paused || report.Removed != 0) { // the test can end during a cut
					t.Errorf("cut after a difference: %+v %v", report, err)
				}
				return report, err
			}, alerts, 0, 0, 10*time.Millisecond)
		})
	}
	got := map[string]int{}
	for range 2 {
		message := receive(t, received)
		got[message.Alert] += message.New + message.Total
	}
	if got["economy_difference"] != 2 || got["economy_cut_stopped"] != 2 {
		t.Fatalf("alerts %v", got)
	}
	noAlert(t, received)
	stop()
	stopped.Wait()
	if skipped() == before || !strings.Contains(logged(), `kind=gold account="monitored"`) || strings.Contains(logged(), "audit failed") {
		t.Fatalf("skipped=%s log: %s", skipped(), logged())
	}
}

func TestNtfyMessages(t *testing.T) {
	for _, address := range []string{"https://ntfy.sh", "https://ntfy.sh/", "https://ntfy.sh/a/b", "https://ntfy.sh:444/topic",
		"https://user:secret@ntfy.sh/topic", "https://ntfy.sh/topic?auth=secret"} {
		if alerts, err := newAlerter(address, 1); alerts != nil || err == nil {
			t.Fatalf("%q returned %v %v", address, alerts, err)
		}
	}
	alerts, err := newAlerter("https://ntfy.sh/private-topic/", 2)
	if err != nil || alerts.url != "https://ntfy.sh/" || alerts.topic != "private-topic" {
		t.Fatalf("ntfy address: %+v %v", alerts, err)
	}
	received := make(chan map[string]any, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		received <- body
	}))
	defer server.Close()
	alerts.url, alerts.client.Transport = server.URL+"/", server.Client().Transport
	kinds := []string{"server_started", "economy_difference", "economy_growth", "economy_audit_failed", "persistence_quarantine",
		"economy_write_rejected", "database_write_failed", "database_unavailable", "rejected_actions",
		"economy_cut_stopped", "economy_history_large", "disk_low", "wrong_setting"}
	if len(kinds) != len(alertTexts) {
		t.Fatalf("%d texts for %d alerts", len(alertTexts), len(kinds))
	}
	for _, counter := range watchedCounters {
		if !slices.Contains(kinds, counter.alert) {
			t.Errorf("%s is not in this test", counter.alert)
		}
	}
	for _, kind := range append(kinds, "future_alert") {
		seen := map[any]bool{}
		for _, alerts.portuguese = range []bool{false, true} {
			alerts.deliver(context.Background(), alertMessage{Alert: kind, Text: "text", Channel: 2, New: 3, Total: 7})
			body := <-received
			title, message := fmt.Sprint(body["title"]), fmt.Sprint(body["message"])
			priority, _ := body["priority"].(float64)
			if len(body) != 4 || body["topic"] != "private-topic" || !strings.HasPrefix(title, "WYD CH2: ") || len(title) < 12 ||
				!strings.Contains(message, ": 3.") || !strings.Contains(message, ": 7.") || !strings.HasSuffix(message, kind) || priority < 1 || priority > 5 {
				t.Fatalf("%s: %v", kind, body)
			}
			seen[title+message] = true
		}
		if len(seen) != 2 {
			t.Errorf("%s has one language", kind)
		}
	}
}

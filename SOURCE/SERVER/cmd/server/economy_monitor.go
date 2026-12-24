package main

import (
	"context"
	"errors"
	"expvar"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"wydgo/internal/store"
)

// The monitor runs the economy audit and watches the counters of this process
// (DOCS/server/operations.md, "Economy audit and alerts"). It runs outside the
// World and never changes an account or an item.

const (
	alertWebhookEnv      = "WYD_ALERT_WEBHOOK_URL"
	auditIntervalEnv     = "WYD_ECONOMY_AUDIT_INTERVAL"
	auditGoldPerHourEnv  = "WYD_ECONOMY_GOLD_PER_HOUR"
	auditMinimumUnitsEnv = "WYD_ECONOMY_UNEXPLAINED_UNITS"

	auditDefaultInterval = 6 * time.Hour
	auditMinimumInterval = 10 * time.Minute
	auditFirstDelay      = 5 * time.Minute  // after the login peak of a restart
	auditTimeout         = 20 * time.Minute // the snapshot must not stop vacuum for longer
	auditMaxRows         = 100
	auditFirstWindow     = 24 * time.Hour
	// auditOverlap covers a transaction that started before the last snapshot.
	auditOverlap = 5 * time.Minute

	watchInterval = time.Minute
	pingFailures  = 3
)

var (
	metricEconomyAuditRuns     = expvar.NewMap("economy_audit_runs_total")
	metricEconomyAuditFindings = expvar.NewMap("economy_audit_findings_total")
	metricEconomyAuditLast     = expvar.NewMap("economy_audit_last")
)

// watchedCounters maps a counter of this process to its alert.
var watchedCounters = []struct{ metric, alert string }{
	{"world_critical_quarantined", "persistence_quarantine"},
	{"postgres_economy_rejected_writes_total", "economy_write_rejected"},
	{"postgres_async_failures_total", "database_write_failed"},
	{"world_critical_database_refusals_total", "database_write_failed"},
	{"world_security_disconnects_total", "rejected_actions"},
}

type monitorConfig struct {
	interval time.Duration // zero disables the audit
	audit    store.EconomyAuditConfig
}

func loadMonitorConfig(getenv func(string) string) (monitorConfig, error) {
	cfg := monitorConfig{interval: auditDefaultInterval,
		audit: store.EconomyAuditConfig{MinUnexplainedUnits: 1, MaxRows: auditMaxRows}}
	if value := getenv(auditIntervalEnv); value != "" {
		interval, err := time.ParseDuration(value)
		if err != nil || interval != 0 && interval < auditMinimumInterval {
			return cfg, fmt.Errorf("%s must be 0 or a duration of at least %s", auditIntervalEnv, auditMinimumInterval)
		}
		cfg.interval = interval
	}
	for name, limit := range map[string]*int64{auditGoldPerHourEnv: &cfg.audit.GoldPerHour, auditMinimumUnitsEnv: &cfg.audit.MinUnexplainedUnits} {
		if value := getenv(name); value != "" {
			number, err := strconv.ParseInt(value, 10, 64)
			if err != nil || number < 0 {
				return cfg, fmt.Errorf("%s must be a whole number, zero or larger", name)
			}
			*limit = number
		}
	}
	return cfg, nil
}

// startMonitors reads the environment and starts the background work. A wrong
// value disables only its own part, and the log reports it.
func startMonitors(ctx context.Context, st *store.PostgresStore, channel byte, getenv func(string) string) {
	alerts, err := newAlerter(getenv(alertWebhookEnv), channel)
	if err != nil {
		log.Printf("ERROR: alerts disabled: %s: %v", alertWebhookEnv, err)
	}
	if alerts != nil {
		switch language := strings.ToLower(getenv(alertLanguageEnv)); language {
		case "", "en":
		case "pt":
			alerts.portuguese = true
		default:
			log.Printf("ERROR: %s must be en or pt; alerts use English", alertLanguageEnv)
		}
		go alerts.run(ctx)
		// This message also proves that the destination works.
		alerts.notify("server_started", []string{"start"}, 1)
	}
	go watchProcess(ctx, alerts, st.Ping, watchInterval)
	cfg, err := loadMonitorConfig(getenv)
	if err != nil {
		log.Printf("ERROR: economy audit disabled: %v", err)
		return
	}
	if cfg.interval == 0 {
		log.Print("economy audit disabled")
		return
	}
	auditor := st.NewEconomyAuditor(cfg.audit)
	log.Printf("economy audit: every %s, gold limit %d/hour, alerts=%t", cfg.interval, cfg.audit.GoldPerHour, alerts != nil)
	go func() {
		defer auditor.Close()
		runEconomyAudits(ctx, auditor.Run, alerts, auditFirstDelay, cfg.interval)
	}()
}

type economyAuditRun func(context.Context, time.Time) (*store.EconomyAuditReport, error)

func runEconomyAudits(ctx context.Context, run economyAuditRun, alerts *alerter, delay, interval time.Duration) {
	since := time.Now().Add(-auditFirstWindow)
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = interval
		report, err := auditOnce(ctx, run, since)
		switch {
		case ctx.Err() != nil:
			return
		case errors.Is(err, store.ErrEconomyAuditBusy):
			// The other channel audits the shared database.
			metricEconomyAuditRuns.Add("skipped", 1)
		case err != nil:
			metricEconomyAuditRuns.Add("failed", 1)
			log.Printf("ERROR: ECONOMY audit failed: %s", auditFailure(err))
			alerts.notify("economy_audit_failed", []string{"audit"}, 1)
		default:
			metricEconomyAuditRuns.Add("completed", 1)
			since = report.Until.Add(-auditOverlap)
			publishEconomyAudit(report, alerts)
		}
	}
}

// auditOnce turns a panic into an error. A defect here cannot stop the game.
func auditOnce(ctx context.Context, run economyAuditRun, since time.Time) (report *store.EconomyAuditReport, err error) {
	defer func() {
		if cause := recover(); cause != nil {
			report, err = nil, errors.New("internal error")
			log.Printf("ERROR: ECONOMY audit panic: %v", cause)
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, auditTimeout)
	defer cancel()
	return run(ctx, since)
}

// auditFailure omits the database address and user of a connection error.
func auditFailure(err error) string {
	var connection *pgconn.ConnectError
	var database *pgconn.PgError
	switch {
	case errors.As(err, &connection):
		return "database connection"
	case errors.As(err, &database):
		return fmt.Sprintf("PostgreSQL %s: %s", database.Code, database.Message)
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	default:
		return "internal error or lost connection"
	}
}

func publishEconomyAudit(report *store.EconomyAuditReport, alerts *alerter) {
	last := func(name string, value int64) {
		number := new(expvar.Int)
		number.Set(value)
		metricEconomyAuditLast.Set(name, number)
	}
	last("accounts", int64(report.Accounts))
	last("items", int64(report.Items))
	last("pending_accounts", int64(report.PendingAccounts))
	last("differences", int64(report.DifferenceTotal))
	last("growth", int64(report.GrowthTotal))
	last("max_gold_hour", report.MaxGoldHour)
	last("duration_ms", report.Duration.Milliseconds())
	last("finished_unix", report.Until.Add(report.Duration).Unix())

	var differences, growth []string
	for _, d := range report.Differences {
		metricEconomyAuditFindings.Add(d.Kind, 1)
		log.Printf("ERROR: ECONOMY difference kind=%s account=%q other=%q item=%d uid=%s expected=%d actual=%d",
			d.Kind, d.Account, d.Other, d.ItemIndex, d.ItemUID, d.Expected, d.Actual)
		// The amounts of an open difference change while the player plays.
		d.Expected, d.Actual = 0, 0
		differences = append(differences, fmt.Sprintf("%+v", d))
	}
	for _, g := range report.Growth {
		metricEconomyAuditFindings.Add(g.Kind, 1)
		hour := ""
		if g.Kind == store.EconomyGrowthGoldHour {
			hour = g.Hour.UTC().Format(time.RFC3339)
		}
		log.Printf("WARNING: ECONOMY growth kind=%s account=%q reason=%s detail=%q item=%d uid=%s hour=%s amount=%d",
			g.Kind, g.Account, g.Reason, g.Detail, g.ItemIndex, g.ItemUID, hour, g.Amount)
		// The amount can grow in the same hour. That is not a new finding.
		g.Amount = 0
		growth = append(growth, fmt.Sprintf("%+v", g))
	}
	log.Printf("ECONOMY audit accounts=%d items=%d pending_accounts=%d pending_items=%d differences=%d growth=%d max_gold_hour=%d duration=%s",
		report.Accounts, report.Items, report.PendingAccounts, report.PendingItems, report.DifferenceTotal, report.GrowthTotal,
		report.MaxGoldHour, report.Duration.Round(time.Millisecond))
	// The list has a limit. A new total then still sends an alert.
	if report.DifferenceTotal > len(differences) {
		differences = append(differences, fmt.Sprintf("total %d", report.DifferenceTotal))
	}
	if report.GrowthTotal > len(growth) {
		growth = append(growth, fmt.Sprintf("total %d", report.GrowthTotal))
	}
	alerts.notify("economy_difference", differences, report.DifferenceTotal)
	alerts.notify("economy_growth", growth, report.GrowthTotal)
}

// watchProcess sends an alert when a watched counter increases, at most one
// each hour, and when the database does not answer several checks in sequence.
func watchProcess(ctx context.Context, alerts *alerter, ping func(context.Context) error, interval time.Duration) {
	if alerts == nil {
		return // The metrics and the log already show these events.
	}
	previous := make(map[string]int64)
	failures := 0
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		hour := alerts.now().UTC().Format("2006010215")
		for _, counter := range watchedCounters {
			value, ok := expvar.Get(counter.metric).(*expvar.Int)
			if !ok {
				continue
			}
			total := value.Value()
			if total <= previous[counter.metric] && !alerts.undelivered(counter.alert) {
				continue
			}
			// An increase that found no place, or came after the alert of this
			// hour, stays due for the next hour.
			if total > 0 && alerts.notify(counter.alert, []string{hour}, int(total)) {
				previous[counter.metric] = total
			}
		}
		check, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := ping(check)
		cancel()
		if err == nil {
			failures = 0
		} else if failures++; failures >= pingFailures && ctx.Err() == nil {
			alerts.notify("database_unavailable", []string{hour}, failures)
		}
	}
}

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
// World and never changes an account or an item. After a clean audit it shortens
// the item and gold history.

const (
	alertWebhookEnv      = "WYD_ALERT_WEBHOOK_URL"
	auditIntervalEnv     = "WYD_ECONOMY_AUDIT_INTERVAL"
	auditGoldPerHourEnv  = "WYD_ECONOMY_GOLD_PER_HOUR"
	auditMinimumUnitsEnv = "WYD_ECONOMY_UNEXPLAINED_UNITS"
	historyDaysEnv       = "WYD_ECONOMY_HISTORY_DAYS"
	historyMaximumEnv    = "WYD_ECONOMY_HISTORY_MAX_GB"

	auditDefaultInterval = 6 * time.Hour
	auditMinimumInterval = 10 * time.Minute
	auditFirstDelay      = 5 * time.Minute  // after the login peak of a restart
	auditTimeout         = 20 * time.Minute // the snapshot must not stop vacuum for longer
	auditMaxRows         = 100
	auditFirstWindow     = 24 * time.Hour
	// auditOverlap covers a transaction that started before the last snapshot.
	auditOverlap = 5 * time.Minute

	historyDefaultDays      = 2
	historyMinimumDays      = 2 // the staff must have time to read a finding
	historyDefaultMaximumGB = 10
	cutTimeout              = 20 * time.Minute
	cutStoppedAfter         = 24 * time.Hour

	watchInterval = time.Minute
	pingFailures  = 3
	// The archive drops its files below 3 GB (WYD_WAL_RESERVE_MB), so this
	// warning comes first.
	diskReserve  = 5 << 30
	diskCritical = 2 << 30
)

var (
	metricEconomyAuditRuns     = expvar.NewMap("economy_audit_runs_total")
	metricEconomyAuditFindings = expvar.NewMap("economy_audit_findings_total")
	metricEconomyAuditLast     = expvar.NewMap("economy_audit_last")
	metricEconomyCutRuns       = expvar.NewMap("economy_cut_runs_total")
	metricEconomyCutRemoved    = expvar.NewInt("economy_cut_removed_total")
	metricEconomyHistoryBytes  = expvar.NewInt("economy_history_bytes")
)

type watchedCounter struct {
	alert   string
	metrics []string
}

// watchedCounters maps each alert to its counters of this process.
var watchedCounters = []watchedCounter{
	{"persistence_quarantine", []string{"world_critical_quarantined"}},
	{"economy_write_rejected", []string{"postgres_economy_rejected_writes_total"}},
	{"database_write_failed", []string{"postgres_async_failures_total", "world_critical_database_refusals_total"}},
	{"rejected_actions", []string{"world_security_disconnects_total"}},
}

type monitorConfig struct {
	interval time.Duration // zero disables the audit
	audit    store.EconomyAuditConfig
	cut      store.EconomyCutConfig
	maximum  int64 // expected size of the history in bytes, or zero
}

// loadMonitorConfig keeps the default of a wrong value, so a mistake does not
// stop the audit. A wrong time for the history keeps every event.
func loadMonitorConfig(getenv func(string) string) (cfg monitorConfig, wrong error) {
	refuse := func(format string, args ...any) { wrong = errors.Join(wrong, fmt.Errorf(format, args...)) }
	cfg = monitorConfig{interval: auditDefaultInterval,
		audit:   store.EconomyAuditConfig{MinUnexplainedUnits: 1, MaxRows: auditMaxRows},
		cut:     store.EconomyCutConfig{Short: historyDefaultDays * 24 * time.Hour, Long: store.EconomyCutLong, Monthly: store.EconomyCutMonthly},
		maximum: historyDefaultMaximumGB << 30}
	if value := getenv(auditIntervalEnv); value != "" {
		interval, err := time.ParseDuration(value)
		if err != nil || interval != 0 && interval < auditMinimumInterval {
			refuse("%s must be 0 or a duration of at least %s", auditIntervalEnv, auditMinimumInterval)
		} else {
			cfg.interval = interval
		}
	}
	for name, limit := range map[string]*int64{auditGoldPerHourEnv: &cfg.audit.GoldPerHour, auditMinimumUnitsEnv: &cfg.audit.MinUnexplainedUnits} {
		if value := getenv(name); value != "" {
			number, err := strconv.ParseInt(value, 10, 64)
			if err != nil || number < 0 {
				refuse("%s must be a whole number, zero or larger", name)
			} else {
				*limit = number
			}
		}
	}
	if value := getenv(historyDaysEnv); value != "" {
		days, err := strconv.Atoi(value)
		longest := int(store.EconomyCutLong / (24 * time.Hour))
		if err != nil || days != 0 && (days < historyMinimumDays || days > longest) {
			refuse("%s must be 0 or a number of days from %d to %d", historyDaysEnv, historyMinimumDays, longest)
			days = 0
		}
		cfg.cut.Short, cfg.cut.Off = time.Duration(days)*24*time.Hour, days == 0
	}
	if value := getenv(historyMaximumEnv); value != "" {
		size, err := strconv.ParseInt(value, 10, 64)
		if err != nil || size < 0 || size > 1<<20 {
			refuse("%s must be a whole number of gigabytes, zero or larger", historyMaximumEnv)
		} else {
			cfg.maximum = size << 30
		}
	}
	return cfg, wrong
}

// startMonitors reads the environment and starts the background work. The log
// and an alert report a wrong value.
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
	go watchDisk(ctx, alerts, freeDiskSpace, watchInterval)
	cfg, wrong := loadMonitorConfig(getenv)
	if wrong != nil {
		log.Printf("ERROR: wrong economy setting: %v", wrong)
		alerts.notify("wrong_setting", []string{"economy"}, 1)
	}
	if cfg.interval == 0 {
		log.Print("economy audit disabled")
		return
	}
	auditor := st.NewEconomyAuditor(cfg.audit)
	cut := func(ctx context.Context, audit *store.EconomyAuditReport) (store.EconomyCutReport, error) {
		return auditor.Cut(ctx, cfg.cut, audit)
	}
	log.Printf("economy audit: every %s, gold limit %d/hour, history cut=%t after %s, alerts=%t",
		cfg.interval, cfg.audit.GoldPerHour, !cfg.cut.Off, cfg.cut.Short, alerts != nil)
	go func() {
		defer auditor.Close()
		runEconomyAudits(ctx, func(ctx context.Context, since time.Time) (*store.EconomyAuditReport, error) {
			if wrong != nil { // Repeat it each day, also when the first message did not arrive.
				alerts.notify("wrong_setting", []string{"economy"}, 1)
			}
			return auditor.Run(ctx, since)
		}, cut, alerts, cfg.maximum, auditFirstDelay, cfg.interval)
	}()
}

type (
	economyAuditRun func(context.Context, time.Time) (*store.EconomyAuditReport, error)
	economyCutRun   func(context.Context, *store.EconomyAuditReport) (store.EconomyCutReport, error)
)

// runEconomyAudits audits at each interval and then cuts the history.
func runEconomyAudits(ctx context.Context, run economyAuditRun, cut economyCutRun, alerts *alerter, maximum int64, delay, interval time.Duration) {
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
			// This process can own the audit after weeks. It then continues where the
			// other one ended, and not at its own start.
			since = time.Now().Add(-auditFirstWindow)
		case err != nil:
			metricEconomyAuditRuns.Add("failed", 1)
			log.Printf("ERROR: ECONOMY audit failed: %s", auditFailure(err))
			alerts.notify("economy_audit_failed", []string{"audit"}, 1)
		default:
			metricEconomyAuditRuns.Add("completed", 1)
			since = report.Until.Add(-auditOverlap)
			publishEconomyAudit(report, alerts)
			cutOnce(ctx, cut, report, alerts, maximum)
		}
	}
}

// cutOnce shortens the history after an audit. A failure here leaves the
// history longer and never stops the game.
func cutOnce(ctx context.Context, cut economyCutRun, audit *store.EconomyAuditReport, alerts *alerter, maximum int64) {
	defer func() {
		if cause := recover(); cause != nil {
			metricEconomyCutRuns.Add("failed", 1)
			log.Printf("ERROR: ECONOMY history cut panic: %v", cause)
			alerts.notify("economy_cut_stopped", []string{"failed"}, 1)
		}
	}()
	limited, cancel := context.WithTimeout(ctx, cutTimeout)
	defer cancel()
	report, err := cut(limited, audit)
	if ctx.Err() != nil {
		return
	}
	metricEconomyCutRemoved.Add(report.Removed)
	if report.Bytes != 0 { // The size is known also when the cut fails later.
		metricEconomyHistoryBytes.Set(report.Bytes)
	}
	if maximum != 0 && report.Bytes > maximum {
		log.Printf("WARNING: ECONOMY history uses %d MB, more than the expected %d MB", report.Bytes>>20, maximum>>20)
		alerts.notify("economy_history_large", []string{"size"}, 1)
	}
	switch {
	case err != nil:
		metricEconomyCutRuns.Add("failed", 1)
		log.Printf("ERROR: ECONOMY history cut stopped after %d events: %s", report.Removed, auditFailure(err))
		// Zero means that the database did not give the time of the last cut. A
		// clock that moved back makes the time negative, thus also unknown.
		if report.Behind <= 0 || report.Behind >= cutStoppedAfter {
			alerts.notify("economy_cut_stopped", []string{"failed"}, 1)
		}
	case report.Paused:
		metricEconomyCutRuns.Add("paused", 1)
		log.Print("WARNING: ECONOMY history cut paused after a difference. Read operations.md before you continue it")
		alerts.notify("economy_cut_stopped", []string{"paused"}, 1)
	default:
		metricEconomyCutRuns.Add("completed", 1)
		log.Printf("ECONOMY history cut removed=%d size=%dMB duration=%s", report.Removed, report.Bytes>>20, report.Duration.Round(time.Millisecond))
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

// watchDisk reports a disk that becomes full. free returns false if it cannot
// know the value. The log shows it again each day.
func watchDisk(ctx context.Context, alerts *alerter, free func() (int64, bool), interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	reported := make(map[string]time.Time)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		space, known := free()
		if !known || space >= diskReserve {
			continue
		}
		level := "low"
		if space < diskCritical {
			level = "critical"
		}
		if at, seen := reported[level]; !seen || time.Since(at) >= alertRepeat {
			reported[level] = time.Now()
			log.Printf("ERROR: free disk space is %s: %d MB", level, space>>20)
		}
		alerts.notify("disk_low", []string{level}, 1)
	}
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
			total := int64(0)
			for _, metric := range counter.metrics {
				if value, ok := expvar.Get(metric).(*expvar.Int); ok {
					total += value.Value()
				}
			}
			if total <= previous[counter.alert] && !alerts.undelivered(counter.alert) {
				continue
			}
			// An increase that found no place, or came after the alert of this
			// hour, stays due for the next hour.
			if total > 0 && alerts.notify(counter.alert, []string{hour}, int(total)) {
				previous[counter.alert] = total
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

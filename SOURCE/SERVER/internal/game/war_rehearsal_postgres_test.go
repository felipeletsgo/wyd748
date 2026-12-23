package game

import (
	"context"
	"net/url"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

// warPostgres runs the rehearsal on the production store. A proxy cuts the
// connection at one COMMIT, so the World receives a real unknown outcome.
type warPostgres struct {
	t      *testing.T
	proxy  *commitCutProxy
	url    string
	direct *store.PostgresStore
}

// The World has one connection, so no idle connection can resolve the cut.
func (d *warPostgres) connect(address string) *store.PostgresStore {
	d.t.Helper()
	pg, err := store.NewPostgresStore(context.Background(), store.PostgresConfig{URL: address, MaxConns: 1})
	if err != nil {
		d.t.Fatal(err)
	}
	d.t.Cleanup(pg.Close)
	return pg
}

func (d *warPostgres) open(t *testing.T, w *World) store.Store {
	t.Helper()
	if d.proxy.refuse.Load() {
		time.Sleep(200 * time.Millisecond) // the cut drops its last connections
		d.proxy.refuse.Store(false)
	}
	pg := d.connect(d.url)
	channel := w.channel
	w.store, w.guildVersioning = pg, true
	if err := w.loadGuildRowVersions(); err != nil {
		t.Fatal(err)
	}
	w.guilds.BindStoredWars(channel)
	return pg
}

func (d *warPostgres) stored(h *warRehearsal) *warState {
	d.t.Helper()
	guilds, err := d.direct.LoadGuilds()
	if err != nil {
		d.t.Fatal(err)
	}
	guilds.BindStoredWars(h.w.channel)
	state := &warState{guilds: guilds, accounts: map[string]*model.Account{}}
	for _, name := range h.names {
		account, err := d.direct.LoadAccount(name)
		if err != nil || account == nil {
			d.t.Fatalf("load %s: %v", name, err)
		}
		state.accounts[accountSessionKey(name)] = account
	}
	return state
}

// onPostgres moves the initial state of a rehearsal to a private schema.
func (h *warRehearsal) onPostgres() *warRehearsal {
	h.t.Helper()
	_, address := isolatedAuditProcessSchema(h.t, context.Background())
	parsed, err := url.Parse(address)
	if err != nil {
		h.t.Fatal(err)
	}
	d := &warPostgres{t: h.t, proxy: newCommitCutProxy(h.t, parsed.Host)}
	parsed.Host = d.proxy.listener.Addr().String()
	d.url, d.direct = parsed.String(), d.connect(address)
	initial := h.st.stored()
	for _, name := range h.names {
		if err := d.direct.CreateAccount(initial.accounts[accountSessionKey(name)]); err != nil {
			h.t.Fatal(err)
		}
	}
	if err := d.direct.SaveCriticalGameState(initial.guilds, nil, "", nil); err != nil {
		h.t.Fatal(err)
	}
	h.pg = d
	h.restart()
	h.login(0, 2100, 2100)
	h.login(1, 2101, 2100)
	return h
}

// cut arms the proxy for the next COMMIT whose transaction has the marker.
func (h *warRehearsal) cut(outcome warOutcome, marker string) {
	mode := cutBeforeAndIsolateDB
	if outcome == warUnknownKept {
		mode = cutAfterAndIsolateDB
	}
	h.pg.proxy.arm(mode, marker)
}

func (h *warRehearsal) requireCut() {
	h.t.Helper()
	if h.pg.proxy.cuts.Load() != 1 {
		h.t.Fatal("the selected COMMIT did not occur")
	}
	if h.recoveries != 1 {
		h.t.Fatalf("%d restarts resolved an unknown COMMIT, want 1", h.recoveries)
	}
}

func warPostgresCases(t *testing.T, steps []string, run func(t *testing.T, step string, outcome warOutcome)) {
	for _, step := range steps {
		for _, outcome := range []warOutcome{warUnknownKept, warUnknownLost} {
			t.Run(step+"/"+string(outcome), func(t *testing.T) { run(t, step, outcome) })
		}
	}
}

func TestWarRehearsalTowerPostgres(t *testing.T) {
	warPostgresCases(t, []string{"capture", "finish", "delivery"}, func(t *testing.T, step string, outcome warOutcome) {
		h := newTowerRehearsal(t).onPostgres()
		before := h.ledger()
		recoverWorld := func() {
			if h.contained() {
				h.restart()
			}
		}
		h.until("21:06:00")
		if step == "capture" {
			h.cut(outcome, "tower/2026-09-14/capture/1")
		}
		h.captureTower(1)
		h.until("21:34:58")
		h.login(1, warTowerX, warTowerY)
		if step == "finish" {
			h.cut(outcome, "tower/2026-09-14/finish/1")
		}
		h.until("21:35:00")
		finished := !h.contained() || outcome == warUnknownKept
		if step == "delivery" {
			h.cut(outcome, "war medal") // the operation name in the item history
		}
		h.until("21:35:10")
		recoverWorld()
		h.login(1, 2101, 2100)
		h.until("21:40:00")
		h.requireCut()
		want := "fame/1-1000 fame/2+100 medal/beta+2"
		if !finished {
			// The new process found no witness of the cutoff in the arena.
			want = "fame/1-1000 fame/2+100 medal/beta+1"
		}
		if warMedals(h.stored()) != 0 {
			t.Fatal("a medal claim was not delivered")
		}
		h.requireChange(before, want)
		h.restart()
		h.login(1, warTowerX, warTowerY)
		h.until("21:45:00")
		h.requireChange(before, want)
	})
}

func TestWarRehearsalCityPostgres(t *testing.T) {
	warPostgresCases(t, []string{"bid", "settlement"}, func(t *testing.T, step string, outcome warOutcome) {
		h := newCityRehearsal(t).onPostgres()
		before := h.ledger()
		h.jump("2026-09-12 12:00:00")
		if step == "bid" {
			h.cut(outcome, `"bid":300`)
		}
		h.bidCity(1, 0, 300)
		h.requireChange(before, "bid/2+300 fame/2-300")
		h.jump("2026-09-13 00:00:01")
		h.jump("2026-09-13 19:59:00")
		h.enterCity(0, 1) // no fight there
		h.enterCity(1, 0)
		h.until("20:30:58")
		if step == "settlement" {
			h.cut(outcome, `"phase":"finished"`)
		}
		h.until("20:31:02")
		if h.contained() {
			h.restart()
		}
		h.until("20:32:00")
		h.requireCut()
		want := "fame/1-2000 fame/2-1950 owner/1/Armia+1"
		if step == "settlement" && outcome == warUnknownLost {
			want = "fame/1-2000 fame/2-2000" // the interrupted battle keeps the owners
		}
		h.requireChange(before, want)
		h.restart()
		h.until("20:33:00")
		h.requireChange(before, want)
	})
}

func TestWarRehearsalNoatumPostgres(t *testing.T) {
	warPostgresCases(t, []string{"breach", "capture"}, func(t *testing.T, step string, outcome warOutcome) {
		h := newScheduledRehearsal(t, "2026-09-20 20:59", setupNoatumRehearsal).onPostgres()
		before := h.ledger()
		h.until("21:06:02")
		if step == "breach" {
			h.cut(outcome, `"breaches":2`)
		}
		h.breachNoatum(0, noatumRehearsalTower)
		h.until("21:15:02")
		h.login(0, 1046, 1690)
		if step == "capture" {
			h.cut(outcome, `"captured":true`)
		}
		h.until("21:19:00")
		if h.contained() {
			h.restart()
			h.login(0, 1046, 1690)
			h.until("21:23:00")
		}
		h.requireCut()
		h.requireChange(before, "fame/1+650 fame/2-650 owner/1/Noatum-1")
		if s := h.w.guilds.Wars.Castle; s.Victories != 1 || !s.Captured || s.Breaches != 1<<noatumRehearsalTower {
			t.Fatalf("the conquest is not stored once: %+v", s)
		}
	})
}

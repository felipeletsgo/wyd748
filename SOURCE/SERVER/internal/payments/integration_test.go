package payments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"wydgo/internal/account"
	"wydgo/internal/store"
)

// fakeStripe keeps checkouts as the provider does: one for each idempotency
// key, with its refunds and disputes.
type fakeStripe struct {
	mu       sync.Mutex
	keys     map[string]*fakeSession
	sessions map[string]*fakeSession
	fail     func(path string) int // HTTP status, or -1 for an answer that never arrives
	creates  int
}

type fakeEntry struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
	Status   string `json:"status"`
}

type fakeSession struct {
	id, order, intent, currency, status, content, application string
	amount                                                    int64
	paid                                                      bool
	refunds, disputes                                         []fakeEntry
}

// setFail needs the lock: a stopped check can leave a request in progress.
func (f *fakeStripe) setFail(fail func(path string) int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail = fail
}

func (f *fakeStripe) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	code := 0
	if f.fail != nil {
		code = f.fail(r.URL.Path)
	}
	if code > 0 {
		w.WriteHeader(code)
		return
	}
	if r.Header.Get("Authorization") != "Bearer rk_test_fixture" {
		w.WriteHeader(401)
		return
	}
	reply := func(value any) {
		if code < 0 {
			panic(http.ErrAbortHandler) // the provider did the work, but the answer is lost
		}
		_ = json.NewEncoder(w).Encode(value)
	}
	list := func(pick func(*fakeSession) []fakeEntry) {
		for _, session := range f.sessions {
			if session.intent == r.URL.Query().Get("payment_intent") {
				reply(map[string]any{"data": pick(session), "has_more": false})
				return
			}
		}
		reply(map[string]any{"data": []any{}})
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/checkout/sessions":
		_ = r.ParseForm()
		key, content := r.Header.Get("Idempotency-Key"), r.PostForm.Encode()
		session := f.keys[key]
		if session != nil && session.content != content {
			w.WriteHeader(400)
			return
		}
		if session == nil {
			f.creates++
			session = &fakeSession{id: fmt.Sprintf("cs_test_%d", f.creates), intent: fmt.Sprintf("pi_%d", f.creates), content: content,
				order: r.PostForm.Get("client_reference_id"), currency: r.PostForm.Get("line_items[0][price_data][currency]"), status: "open",
				application: r.PostForm.Get("metadata[application]")}
			_, _ = fmt.Sscan(r.PostForm.Get("line_items[0][price_data][unit_amount]"), &session.amount)
			f.keys[key], f.sessions[session.id] = session, session
		}
		reply(map[string]any{"id": session.id, "url": "https://checkout.stripe.com/c/pay/" + session.id})
	case r.URL.Path == "/v1/refunds":
		list(func(s *fakeSession) []fakeEntry { return s.refunds })
	case r.URL.Path == "/v1/disputes": // the key has no permission
		w.WriteHeader(403)
	default:
		session := f.sessions[strings.TrimPrefix(r.URL.Path, "/v1/checkout/sessions/")]
		if session == nil {
			w.WriteHeader(404)
			return
		}
		answer := map[string]any{"id": session.id, "client_reference_id": session.order, "status": session.status,
			"metadata": map[string]any{"application": session.application}, "payment_status": "unpaid",
			"amount_total": session.amount, "currency": session.currency, "livemode": false, "payment_intent": nil}
		if session.paid {
			var refunded int64
			for _, refund := range session.refunds {
				refunded += refund.Amount // the total can still contain a failed refund
			}
			answer["payment_status"] = "paid"
			answer["payment_intent"] = map[string]any{"id": session.intent, "latest_charge": map[string]any{"currency": session.currency,
				"amount_captured": session.amount, "amount_refunded": refunded, "refunded": refunded >= session.amount, "disputed": len(session.disputes) != 0}}
		}
		reply(answer)
	}
}

// lateProvider changes the payment once, after the provider answered.
type lateProvider struct {
	Provider
	after func()
}

func (p *lateProvider) Payment(ctx context.Context, session string) (Payment, error) {
	payment, err := p.Provider.Payment(ctx, session)
	if after := p.after; after != nil {
		p.after = nil
		after()
	}
	return payment, err
}

type paymentFixture struct {
	t        *testing.T
	owner    *pgxpool.Pool
	game     *store.PostgresStore
	stripe   *fakeStripe
	worker   *Worker
	handler  http.Handler
	accounts []string
	events   int
}

const (
	fixtureDonate = 1000
	fixtureAmount = 990
)

func newPaymentFixture(t *testing.T) *paymentFixture {
	t.Helper()
	ownerURL, paymentURL := os.Getenv("WYD_TEST_PAYMENT_OWNER_URL"), os.Getenv("WYD_TEST_PAYMENT_DATABASE_URL")
	if ownerURL == "" || paymentURL == "" {
		t.Skip("dedicated payment database fixture is not configured")
	}
	for _, raw := range []string{ownerURL, paymentURL} {
		if cfg, err := pgxpool.ParseConfig(raw); err != nil || cfg.ConnConfig.Database != "wyd_payment_validation" {
			t.Fatal("integration requires the dedicated wyd_payment_validation database")
		}
	}
	ctx := context.Background()
	game, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: ownerURL, MaxConns: 2, GuildsTxtPath: filepath.Join(t.TempDir(), "Guilds.txt")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(game.Close)
	owner, err := pgxpool.New(ctx, ownerURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)
	privileges, err := os.ReadFile(os.Getenv("WYD_TEST_PAYMENT_PRIVILEGES"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(privileges)); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `TRUNCATE payment_orders, payment_events, donate_credits, donate_ledger, accounts, game_events CASCADE`); err != nil {
		t.Fatal(err)
	}
	payments, err := OpenStore(ctx, paymentURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(payments.Close)
	f := &paymentFixture{t: t, owner: owner, game: game,
		stripe: &fakeStripe{keys: map[string]*fakeSession{}, sessions: map[string]*fakeSession{}}}
	server := httptest.NewServer(f.stripe)
	t.Cleanup(server.Close)
	client := NewStripe("rk_test_fixture", "https://example.test")
	client.base = server.URL
	catalog := Catalog{Version: 1, Currency: "brl", Packages: []Package{{ID: "d1000", Donate: fixtureDonate, Amount: fixtureAmount}}}
	f.worker = &Worker{Store: payments, Provider: client, Catalog: catalog, TestAccounts: map[string]bool{}}
	for i := range 4 {
		name := fmt.Sprintf("buyer%d", i)
		if _, err := account.Create(game, name, "Safe1234", "Safe1234"); err != nil {
			t.Fatal(err)
		}
		f.accounts, f.worker.TestAccounts[name] = append(f.accounts, name), true
	}
	// Some tests give an order an earlier time. Its account must be older.
	f.exec(`UPDATE accounts SET created_at=now()-interval '1 year'`)
	if f.handler, err = NewHandler(Config{Origin: "https://example.test", WebhookSecret: testSecret, Catalog: catalog}, payments); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *paymentFixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.owner.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

// bans returns the bans of an account that the staff did not revoke.
func (f *paymentFixture) bans(name string) (active int) {
	f.t.Helper()
	state, err := f.game.ActiveSanctionState(context.Background(), name)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := f.owner.QueryRow(context.Background(), `SELECT count(*) FROM account_sanctions WHERE account_key=$1 AND kind='ban'
		AND actor='stripe' AND revoked_at IS NULL`, name).Scan(&active); err != nil {
		f.t.Fatal(err)
	}
	if (active > 0) != state.BanUntil.Equal(store.PermanentSanction) {
		f.t.Fatalf("%s has %d bans, but the login reads %v", name, active, state.BanUntil)
	}
	return active
}

func (f *paymentFixture) revokeBans() {
	f.exec(`UPDATE account_sanctions SET revoked_at=now(), revoked_by='staff' WHERE revoked_at IS NULL`)
}

// request starts an order. The staff first revokes the bans of earlier reversals.
func (f *paymentFixture) request(name string) string {
	f.t.Helper()
	f.revokeBans()
	var order *string
	if err := f.owner.QueryRow(context.Background(), `SELECT wyd_request_payment_order($1,'d1000','en')::text`, name).Scan(&order); err != nil {
		f.t.Fatal(err)
	}
	if order == nil {
		return ""
	}
	return *order
}

// due makes every order wait for a check, as the schedule does later.
func (f *paymentFixture) due() {
	f.exec(`UPDATE payment_orders SET next_check_at=now() WHERE state<>'failed'`)
}

func (f *paymentFixture) drain() {
	f.t.Helper()
	for range 500 {
		worked, err := f.worker.Step(context.Background())
		if err != nil {
			f.t.Fatal(err)
		}
		if !worked {
			return
		}
	}
	f.t.Fatal("the orders never settle")
}

func (f *paymentFixture) state(order string) (state string, credits, reversed int64) {
	f.t.Helper()
	if err := f.owner.QueryRow(context.Background(), `SELECT state, reversed_donate,
		COALESCE((SELECT sum(amount) FROM donate_credits WHERE payment_order=order_id),0)::bigint FROM payment_orders WHERE order_id=$1::uuid`, order).
		Scan(&state, &reversed, &credits); err != nil {
		f.t.Fatal(err)
	}
	return state, credits, reversed
}

func (f *paymentFixture) want(order, state string, credits int64) {
	f.t.Helper()
	if got, given, _ := f.state(order); got != state || given != credits {
		f.t.Fatalf("order is %s with %d Donate, want %s with %d", got, given, state, credits)
	}
}

func (f *paymentFixture) session(order string) *fakeSession {
	f.stripe.mu.Lock()
	defer f.stripe.mu.Unlock()
	for _, session := range f.stripe.sessions {
		if session.order == order {
			return session
		}
	}
	return nil
}

func (f *paymentFixture) send(body, header string) int {
	request := httptest.NewRequest(http.MethodPost, "https://example.test/api/payment/v1/stripe", strings.NewReader(body))
	request.Header.Set("Stripe-Signature", header)
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response.Code
}

func (f *paymentFixture) event(id, kind string, object map[string]any) string {
	body, _ := json.Marshal(map[string]any{"id": id, "type": kind, "livemode": false, "data": map[string]any{"object": object}})
	return string(body)
}

func (f *paymentFixture) notify(session *fakeSession, kind string) {
	f.t.Helper()
	f.events++
	object := map[string]any{"object": "checkout.session", "id": session.id, "client_reference_id": session.order,
		"metadata": map[string]any{"application": session.application}}
	if !strings.HasPrefix(kind, "checkout") {
		object = map[string]any{"object": "charge", "payment_intent": session.intent}
	}
	body := f.event(fmt.Sprintf("evt_%d", f.events), kind, object)
	for range 2 { // each event arrives twice
		code := f.send(body, sign(body, testSecret, time.Now()))
		if code == 503 && kind == "checkout.session.completed" {
			var stored string
			if err := f.owner.QueryRow(context.Background(), `SELECT session_id FROM payment_orders WHERE order_id=$1::uuid`, session.order).
				Scan(&stored); err != nil || stored == session.id {
				f.t.Fatalf("webhook refused the checkout of the order, err=%v", err)
			}
			return // the player cannot pay a checkout that nobody showed
		}
		if code != 200 {
			f.t.Fatalf("webhook answered %d", code)
		}
	}
}

func (f *paymentFixture) audit() map[string]int {
	f.t.Helper()
	auditor := f.game.NewEconomyAuditor(store.EconomyAuditConfig{MaxRows: 50})
	defer auditor.Close()
	report, err := auditor.Run(context.Background(), time.Now().Add(-time.Hour))
	if err != nil {
		f.t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, difference := range report.Differences {
		kinds[difference.Kind]++
	}
	return kinds
}

func TestPaymentOrdersIntegration(t *testing.T) {
	t.Run("life of an order", testOrderLife)
	t.Run("role limits", testPaymentRole)
	t.Run("refusals", testOrderRefusals)
	t.Run("ban after a reversal", testReversalBan)
	t.Run("random events and failures", testRandomPayments)
	t.Run("two processes", testTwoWorkers)
}

func testOrderLife(t *testing.T) {
	f := newPaymentFixture(t)
	order := f.request("buyer0")
	f.drain()
	f.want(order, StateOpen, 0)
	session := f.session(order)
	if session == nil || session.amount != fixtureAmount || session.currency != "brl" {
		t.Fatalf("checkout %+v", session)
	}

	// A forged event and a real event before the payment give nothing.
	paid := f.event("evt_forged", "checkout.session.completed", map[string]any{"object": "checkout.session", "client_reference_id": order,
		"metadata": map[string]any{"application": "wyd"}, "payment_status": "paid", "amount_total": fixtureAmount})
	if code := f.send(paid, sign(paid, "whsec_wrong_secret_value", time.Now())); code != 400 {
		t.Fatalf("forged event answered %d", code)
	}
	if code := f.send(paid, sign(paid, testSecret, time.Now())); code != 200 {
		t.Fatalf("signed event answered %d", code)
	}
	f.drain()
	f.want(order, StateOpen, 0)

	session.status, session.paid = "complete", true
	f.notify(session, "checkout.session.completed")
	f.drain()
	f.want(order, StatePaid, fixtureDonate)
	for range 3 {
		f.due()
		f.drain()
	}
	f.want(order, StatePaid, fixtureDonate)

	// Refund a half, then the payment provider reports that it failed.
	session.refunds = []fakeEntry{{Amount: 495, Currency: "brl", Status: "pending"}}
	f.notify(session, "charge.refunded")
	f.drain()
	f.want(order, StatePaid, 500)
	session.refunds[0].Status = "failed"
	f.notify(session, "refund.failed")
	f.drain()
	f.want(order, StatePaid, fixtureDonate)

	// A refund arrives after the check read the provider, but before it settles.
	// The old answer must not end the new check.
	late := &lateProvider{Provider: f.worker.Provider, after: func() {
		session.refunds = append(session.refunds, fakeEntry{Amount: fixtureAmount, Currency: "brl", Status: "succeeded"})
		f.notify(session, "charge.refunded")
	}}
	f.worker.Provider = late
	f.due()
	f.drain()
	f.want(order, StatePaid, 0)
	session.refunds[1].Status = "canceled"
	f.due()
	f.drain()
	f.want(order, StatePaid, fixtureDonate)
	if kinds := f.audit(); len(kinds) != 0 {
		t.Fatalf("audit after normal payments: %v", kinds)
	}

	// A player who waits comes before an older check of a paid order. A failed
	// answer of the provider delays a new order for a short time only.
	f.exec(`UPDATE payment_orders SET next_check_at=now()-interval '1 day'`)
	waiting := f.request("buyer2")
	claimed, err := f.worker.Store.Claim(context.Background(), false)
	if err != nil || claimed == nil || claimed.ID != waiting {
		t.Fatalf("first claim %+v, want order %s, err=%v", claimed, waiting, err)
	}
	f.due()
	f.drain()
	f.exec(`UPDATE payment_orders SET next_check_at=CASE WHEN order_id='` + waiting + `' THEN now() END`)
	f.stripe.setFail(func(string) int { return 500 })
	if _, err := f.worker.Step(context.Background()); !errors.Is(err, ErrProviderFailed) {
		t.Fatalf("failed answer: %v", err)
	}
	f.stripe.setFail(nil)
	var soon bool
	if err := f.owner.QueryRow(context.Background(), `SELECT next_check_at BETWEEN now()+interval '5 seconds' AND now()+interval '11 seconds'
		FROM payment_orders WHERE order_id=$1::uuid`, waiting).Scan(&soon); err != nil || !soon {
		t.Fatalf("retry of a new order soon=%t err=%v", soon, err)
	}

	// The game applies the inbox once, and the ledger ends at the balance.
	credits, err := f.game.PendingDonateCredits(context.Background(), []string{"buyer0"}, 50)
	if err != nil || len(credits) != 5 {
		t.Fatalf("credits=%+v err=%v", credits, err)
	}
	buyer, err := f.game.LoadAccount("buyer0")
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	var ledger []store.DonateLedgerEntry
	for _, credit := range credits {
		rows, ok := store.ApplyDonate(buyer, credit.Amount, store.DonateLedgerEntry{Kind: store.DonateKindCredit, CreditID: credit.ID})
		if !ok {
			t.Fatal("credit refused")
		}
		ids, ledger = append(ids, credit.ID), append(ledger, rows...)
	}
	if err := f.game.SaveDonateAccount(buyer, ids, ledger, 0); err != nil {
		t.Fatal(err)
	}
	if err := f.game.SaveDonateAccount(buyer, ids, ledger, 0); !errors.Is(err, store.ErrDonateCreditApplied) {
		t.Fatalf("second application: %v", err)
	}
	// The player spends all, and the bank then takes the money back.
	buyer.Donate = 0
	if err := f.game.SaveDonateAccount(buyer, nil, []store.DonateLedgerEntry{{Account: "buyer0", Delta: -fixtureDonate, Kind: store.DonateKindPurchase}}, 0); err != nil {
		t.Fatal(err)
	}
	session.disputes = []fakeEntry{{Status: "needs_response"}}
	f.notify(session, "charge.dispute.created")
	f.drain()
	credits, err = f.game.PendingDonateCredits(context.Background(), []string{"buyer0"}, 50)
	if err != nil || len(credits) != 1 || credits[0].Amount != -fixtureDonate {
		t.Fatalf("credits=%+v err=%v", credits, err)
	}
	rows, ok := store.ApplyDonate(buyer, credits[0].Amount, store.DonateLedgerEntry{Kind: store.DonateKindCredit, CreditID: credits[0].ID})
	if !ok || len(rows) != 0 || buyer.DonateDebt != fixtureDonate {
		t.Fatalf("debt=%d rows=%+v", buyer.DonateDebt, rows)
	}
	if err := f.game.SaveDonateAccount(buyer, []int64{credits[0].ID}, rows, 0); err != nil {
		t.Fatal(err)
	}
	if summary, err := f.game.DonateSummary(context.Background(), "buyer0", 20); err != nil || summary.Balance != 0 || summary.Debt != fixtureDonate {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
	if kinds := f.audit(); len(kinds) != 0 {
		t.Fatalf("audit after a debt: %v", kinds)
	}
	// A manual credit without a payment, or a lost one, reaches the operator.
	f.exec(`UPDATE donate_credits SET amount=amount+1 WHERE id=(SELECT min(id) FROM donate_credits)`)
	if kinds := f.audit(); kinds[store.EconomyDifferencePayment] != 1 {
		t.Fatalf("audit of a changed credit: %v", kinds)
	}
}

// A refund or dispute bans the account once. The staff can revoke the ban.
func testReversalBan(t *testing.T) {
	f := newPaymentFixture(t)
	order := f.request("buyer0")
	f.drain()
	session := f.session(order)
	step := func(name string, want int) {
		t.Helper()
		f.due()
		f.drain()
		if got := f.bans("buyer0"); got != want {
			t.Fatalf("%s: %d bans, want %d", name, got, want)
		}
	}
	session.status = "complete" // a Pix that the bank did not settle yet
	step("pending Pix", 0)
	f.want(order, StateOpen, 0)
	session.paid = true
	step("payment", 0)
	session.disputes = []fakeEntry{{Status: "needs_response"}}
	step("dispute", 1)
	f.want(order, StatePaid, 0)
	step("repeated check", 1)
	var refused *pgconn.PgError
	if _, err := f.owner.Exec(context.Background(), `SELECT wyd_request_payment_order('buyer0','d1000','en')`); !errors.As(err, &refused) || refused.Code != "WYBAN" {
		t.Fatalf("order of a banned account: %v", err)
	}
	session.disputes[0].Status = "won"
	step("won dispute", 1) // The staff decides.
	f.want(order, StatePaid, 0)
	session.disputes = nil
	step("cleared dispute", 1) // The Donate returns, the ban stays.
	f.want(order, StatePaid, 1000)
	f.revokeBans()
	step("revoked", 0)
	order = f.request("buyer0")
	f.drain()
	session = f.session(order)
	session.status, session.paid = "complete", true
	step("second payment", 0)
	session.refunds = []fakeEntry{{Amount: 100, Currency: "brl", Status: "succeeded"}}
	step("partial refund", 1)
	f.revokeBans()
	step("same refund after a revocation", 0)
	session.refunds[0].Amount = fixtureAmount
	step("larger refund", 1)
	// A larger reversal bans again also while an earlier ban is active, so a
	// revocation at the same time cannot hide it.
	order = f.request("buyer0")
	f.drain()
	session = f.session(order)
	session.status, session.paid = "complete", true
	session.refunds = []fakeEntry{{Amount: 100, Currency: "brl", Status: "succeeded"}}
	step("first part", 1)
	session.refunds[0].Amount = 200
	step("second part", 2)

	// The refund can arrive before the first check of the payment. No credit exists then.
	early := f.request("buyer1")
	f.drain()
	other := f.session(early)
	other.status, other.paid = "complete", true
	other.refunds = []fakeEntry{{Amount: fixtureAmount, Currency: "brl", Status: "succeeded"}}
	f.due()
	f.drain()
	f.want(early, StatePaid, 0)
	if f.bans("buyer1") != 1 || f.bans("buyer2") != 0 {
		t.Fatal("a refund before the credit, or an account without a refund")
	}
	// A reversal of an earlier account does not ban a new account with its name.
	ctx := context.Background()
	old := f.request("buyer2")
	f.drain()
	if _, err := f.owner.Exec(ctx, `CREATE TEMP TABLE same_name AS SELECT name_key, payload FROM accounts WHERE name_key='buyer2';
		DELETE FROM accounts WHERE name_key='buyer2'; INSERT INTO accounts(name_key,payload) SELECT name_key, payload FROM same_name`); err != nil {
		t.Fatal(err)
	}
	gone := f.session(old)
	gone.status, gone.paid = "complete", true
	gone.refunds = []fakeEntry{{Amount: fixtureAmount, Currency: "brl", Status: "succeeded"}}
	f.due()
	f.drain()
	if f.bans("buyer2") != 0 {
		t.Fatal("the new account got the ban of the earlier account")
	}
	// An order waits for a deletion of its account, and then does not start.
	deletion, err := f.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = deletion.Rollback(ctx) }()
	if _, err := deletion.Exec(ctx, `DELETE FROM accounts WHERE name_key='buyer3'`); err != nil {
		t.Fatal(err)
	}
	waiting := make(chan error, 1)
	go func() {
		_, err := f.owner.Exec(ctx, `SELECT wyd_request_payment_order('buyer3','d1000','en')`)
		waiting <- err
	}()
	select {
	case err := <-waiting:
		t.Fatalf("the order did not wait for the deletion: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := deletion.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-waiting; !errors.As(err, &refused) || refused.Code != "23503" {
		t.Fatalf("order during a deletion: %v", err)
	}
	// The payment role cannot write a ban itself.
	if _, err := f.worker.Store.pool.Exec(context.Background(), `INSERT INTO account_sanctions(account_key,kind,reason,actor,duration_minutes,request_id)
		VALUES('buyer2','ban','x','stripe',0,'x')`); !errors.As(err, &refused) || refused.Code != "42501" {
		t.Fatalf("direct ban: %v", err)
	}
}

// The payment credential cannot reach the game, even when it leaks.
func testPaymentRole(t *testing.T) {
	f := newPaymentFixture(t)
	order := f.request("buyer0")
	f.drain()
	pool, ctx := f.worker.Store.pool, context.Background()
	refused := func(want, sql string, args ...any) {
		t.Helper()
		var pgerr *pgconn.PgError
		if _, err := pool.Exec(ctx, sql, args...); !errors.As(err, &pgerr) || pgerr.Code != want {
			t.Errorf("%s: %v", sql, err)
		}
	}
	for _, sql := range []string{`SELECT payload FROM accounts`, `UPDATE accounts SET payload=payload`, `SELECT * FROM donate_ledger`,
		`UPDATE donate_credits SET amount=1`, `DELETE FROM donate_credits`, `DELETE FROM payment_orders`, `DELETE FROM payment_events`,
		`INSERT INTO payment_orders(order_id,account_key,package_id,locale) VALUES(gen_random_uuid(),'buyer0','d1000','en')`,
		`UPDATE payment_orders SET account_key='buyer1'`, `CREATE TABLE escape(id int)`, `SET ROLE wyd_game`,
		`SELECT wyd_request_payment_order('buyer0','d1000','en')`, `DROP TRIGGER wyd_payment_credit ON donate_credits`} {
		refused("42501", sql)
	}
	const credit = `INSERT INTO donate_credits(account_key,amount,reason,source,actor,payment_order) VALUES($1,$2,'test','web','stripe',$3::uuid)`
	refused("23514", credit, "buyer0", 10, nil)
	refused("23514", credit, "buyer1", 10, order)
	refused("23514", credit, "buyer0", fixtureDonate+1, order)
	refused("23514", credit, "buyer0", -1, order)
	refused("23514", `INSERT INTO donate_credits(account_key,amount,reason,source) VALUES('buyer0',5,'test','staff')`)
	// Two transactions of the role cannot pass the limit together.
	first, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	f.exec(`UPDATE payment_orders SET donate=$2 WHERE order_id=$1::uuid`, order, fixtureDonate)
	if _, err := first.Exec(ctx, credit, "buyer0", fixtureDonate, order); err != nil {
		t.Fatal(err)
	}
	second := make(chan error, 1)
	go func() {
		_, err := pool.Exec(ctx, credit, "buyer0", fixtureDonate, order)
		second <- err
	}()
	select {
	case err := <-second:
		t.Fatalf("the second credit did not wait: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := first.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var refusal *pgconn.PgError
	if err := <-second; !errors.As(err, &refusal) || refusal.Code != "23514" {
		t.Fatalf("second credit: %v", err)
	}
	// The staff can still give a credit, but never a negative one.
	f.exec(`INSERT INTO donate_credits(account_key,amount,reason,source) VALUES('buyer0',5,'test','staff')`)
	if _, err := f.owner.Exec(ctx, `INSERT INTO donate_credits(account_key,amount,reason,source) VALUES('buyer0',-5,'test','staff')`); err == nil {
		t.Error("negative credit without an order accepted")
	}
}

func testOrderRefusals(t *testing.T) {
	f := newPaymentFixture(t)

	// The provider creates a checkout, but its answer never arrives.
	f.stripe.setFail(func(string) int { return -1 })
	lost := f.request("buyer3")
	if _, err := f.worker.Step(context.Background()); !errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("lost answer: %v", err)
	}
	f.exec(`UPDATE payment_orders SET created_at=now()-interval '20 minutes', next_check_at=now()`)
	f.stripe.setFail(nil)
	f.drain()
	unseen := f.session(lost)
	f.notify(unseen, "checkout.session.expired")
	f.drain()
	f.want(lost, StateFailed, 0)
	unseen.status, unseen.paid = "complete", true
	f.notify(unseen, "checkout.session.completed")
	f.drain()
	f.want(lost, StatePaid, fixtureDonate)
	f.exec(`TRUNCATE payment_orders, payment_events, donate_credits CASCADE`)
	f.stripe.creates = 0
	first, second := f.request("buyer0"), f.request("buyer0")
	if first == "" || second == "" || f.request("buyer0") != "" || f.request("nobody") != "" {
		t.Fatal("wrong limit of open orders or unknown account")
	}
	f.exec(`UPDATE payment_orders SET state='expired'`)
	for i := range 9 {
		if created := f.request("buyer0") != ""; created != (i < 8) {
			t.Fatalf("order %d of the day: created=%t", i+3, created)
		}
		f.exec(`UPDATE payment_orders SET state='expired', next_check_at=NULL`)
	}

	delete(f.worker.TestAccounts, "buyer1")
	stranger := f.request("buyer1")
	f.drain()
	f.want(stranger, StateFailed, 0)
	if f.stripe.creates != 0 {
		t.Fatal("a public test card could give Donate")
	}

	// The provider answers for each order with something different.
	unsafe := func(name string, change func(*fakeSession)) {
		t.Helper()
		f.exec(`DELETE FROM payment_orders`)
		order := f.request("buyer2")
		f.drain()
		session := f.session(order)
		session.status, session.paid = "complete", true
		change(session)
		f.due()
		f.drain()
		if state, credits, _ := f.state(order); state != StateReview || credits != 0 {
			t.Errorf("%s: %s with %d Donate", name, state, credits)
		}
		if kinds := f.audit(); kinds[store.EconomyDifferenceReview] != 1 {
			t.Errorf("%s: the audit reports %v", name, kinds)
		}
	}
	unsafe("smaller amount", func(s *fakeSession) { s.amount = 1 })
	unsafe("other currency", func(s *fakeSession) { s.currency = "usd" })
	unsafe("other order", func(s *fakeSession) { s.order = first })
	unsafe("other application", func(s *fakeSession) { s.application = "other" })

	// The database of the live mode never accepts a test event or test order.
	f.exec(`DELETE FROM payment_orders`)
	order := f.request("buyer2")
	f.drain()
	live := *f.worker
	live.Live = true
	f.due()
	if worked, err := live.Step(context.Background()); worked || err != nil {
		t.Fatalf("live process checked a test order: %v", err)
	}
	f.exec(`UPDATE payment_orders SET live=true`)
	session := f.session(order)
	session.status, session.paid = "complete", true
	if worked, err := live.Step(context.Background()); !worked || err != nil {
		t.Fatal(err)
	}
	f.want(order, StateReview, 0)

	// An account that no longer exists keeps its order for the staff.
	f.exec(`DELETE FROM payment_orders`)
	order = f.request("buyer3")
	f.drain()
	session = f.session(order)
	session.status, session.paid = "complete", true
	f.exec(`DELETE FROM accounts WHERE name_key='buyer3'`)
	f.due()
	f.drain()
	f.want(order, StateReview, 0)

	// A new account with the name of a deleted account receives nothing again.
	f.exec(`DELETE FROM payment_orders`)
	order = f.request("buyer1")
	f.worker.TestAccounts["buyer1"] = true
	f.drain()
	session = f.session(order)
	session.status, session.paid = "complete", true
	f.due()
	f.drain()
	f.want(order, StatePaid, fixtureDonate)
	f.exec(`DELETE FROM accounts WHERE name_key='buyer1'`)
	if _, err := account.Create(f.game, "buyer1", "Safe1234", "Safe1234"); err != nil {
		t.Fatal(err)
	}
	if kinds := f.audit(); len(kinds) != 0 {
		t.Fatalf("audit of a new account with an old name: %v", kinds)
	}
	f.due()
	f.drain()
	f.want(order, StateReview, 0)

	// The event of another project never selects its checkout for an order.
	f.exec(`DELETE FROM payment_orders`)
	order = f.request("buyer2")
	foreign := &fakeSession{id: "cs_test_foreign", order: order, intent: "pi_foreign", application: "other"}
	f.notify(foreign, "checkout.session.completed")
	var adopted bool
	if err := f.owner.QueryRow(context.Background(), `SELECT session_id IS NOT NULL FROM payment_orders`).Scan(&adopted); err != nil || adopted {
		t.Fatalf("foreign checkout adopted=%t err=%v", adopted, err)
	}

	// An order that waits too long never opens a checkout.
	f.exec(`DELETE FROM payment_orders`)
	order = f.request("buyer2")
	f.exec(`UPDATE payment_orders SET created_at=now()-interval '20 minutes'`)
	f.drain()
	f.want(order, StateFailed, 0)
}

// testRandomPayments compares every order with the provider after random
// payments, reversals, lost or repeated events, provider failures and stops.
func testRandomPayments(t *testing.T) {
	f := newPaymentFixture(t)
	seed := time.Now().UnixNano()
	t.Logf("seed %d", seed)
	rng := rand.New(rand.NewSource(seed))
	failures := rand.New(rand.NewSource(seed + 1)) // the server uses it with its lock
	f.stripe.setFail(func(string) int {
		switch failures.Intn(12) {
		case 0:
			return 500
		case 1:
			return 429
		case 2:
			return -1
		}
		return 0
	})
	ctx := context.Background()
	for step := range 1500 {
		name := f.accounts[rng.Intn(len(f.accounts))]
		f.stripe.mu.Lock()
		var sessions []*fakeSession
		for i := 1; i <= f.stripe.creates; i++ {
			sessions = append(sessions, f.stripe.sessions[fmt.Sprintf("cs_test_%d", i)])
		}
		f.stripe.mu.Unlock()
		if len(sessions) == 0 || rng.Intn(12) == 0 {
			f.request(name)
			f.exec(`UPDATE payment_orders SET created_at=created_at-interval '2 hours' WHERE account_key=$1 AND state<>'requested'`, name)
			_, _ = f.worker.Step(ctx)
			continue
		}
		session := sessions[rng.Intn(len(sessions))]
		f.stripe.mu.Lock()
		kind := "charge.refunded"
		switch action := rng.Intn(6); {
		case !session.paid && session.status == "open" && action < 3:
			session.status, session.paid, kind = "complete", true, "checkout.session.completed"
		case !session.paid && session.status == "open" && action == 3:
			session.status, kind = "expired", "checkout.session.expired"
		case session.paid && action == 0 && len(session.refunds) < 4:
			session.refunds = append(session.refunds, fakeEntry{Amount: 1 + rng.Int63n(400), Currency: "brl", Status: "succeeded"})
		case len(session.refunds) != 0 && action == 1:
			session.refunds[rng.Intn(len(session.refunds))].Status = []string{"failed", "succeeded", "canceled"}[rng.Intn(3)]
		case session.paid && action == 2 && len(session.disputes) == 0:
			session.disputes = []fakeEntry{{Amount: fixtureAmount, Currency: "brl", Status: "needs_response"}}
		case len(session.disputes) != 0 && action == 3:
			session.disputes[0].Status = []string{"won", "lost", "under_review"}[rng.Intn(3)]
		}
		f.stripe.mu.Unlock()
		if rng.Intn(3) != 0 { // the others are lost
			f.notify(session, kind)
		}
		if rng.Intn(10) == 0 {
			f.due()
		}
		for range rng.Intn(4) {
			// The process can stop at any time during a check.
			stop, cancel := context.WithCancel(ctx)
			if rng.Intn(6) == 0 {
				stop, cancel = context.WithTimeout(ctx, time.Duration(rng.Intn(4000))*time.Microsecond)
			}
			_, _ = f.worker.Step(stop)
			cancel()
		}
		var wrong int
		if err := f.owner.QueryRow(ctx, `SELECT count(*) FROM payment_orders o WHERE
			(SELECT COALESCE(sum(amount),0) FROM donate_credits WHERE payment_order=o.order_id) <>
			CASE WHEN o.paid_at IS NULL THEN 0 ELSE o.donate-o.reversed_donate END`).Scan(&wrong); err != nil || wrong != 0 {
			t.Fatalf("step %d: %d orders disagree with their credits, err=%v", step, wrong, err)
		}
	}
	// The provider works again. The schedule alone must repair every order.
	f.stripe.setFail(nil)
	for range 3 {
		f.due()
		f.drain()
	}
	paid, reversed := 0, 0
	for _, session := range f.stripe.sessions {
		state, credits, _ := f.state(session.order)
		// A lost answer can leave two checkouts for one order. The order has one.
		var stored string
		if err := f.owner.QueryRow(ctx, `SELECT COALESCE(session_id,'') FROM payment_orders WHERE order_id=$1::uuid`, session.order).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if stored != session.id {
			continue // no player received the address of this checkout
		}
		if !session.paid {
			if credits != 0 {
				t.Errorf("unpaid order gave %d", credits)
			}
			continue
		}
		var back int64
		for _, refund := range session.refunds {
			if refund.Status == "succeeded" {
				back += refund.Amount
			}
		}
		if len(session.disputes) != 0 {
			back = session.amount
		}
		if back > 0 {
			reversed++
		}
		paid++
		if want := int64(fixtureDonate - reversedDonate(fixtureDonate, fixtureAmount, back)); state != StatePaid || credits != want {
			t.Errorf("order %s: %s with %d, want %d after %d reversed", session.order, state, credits, want, back)
		}
	}
	if paid < 20 || reversed < 10 {
		t.Fatalf("only %d paid and %d reversed orders", paid, reversed)
	}
	if kinds := f.audit(); len(kinds) != 0 {
		t.Fatalf("audit: %v", kinds)
	}
	t.Logf("%d checkouts, %d paid, %d reversed, %d events", len(f.stripe.sessions), paid, reversed, f.events)
}

func testTwoWorkers(t *testing.T) {
	f := newPaymentFixture(t)
	var orders []string
	for _, name := range f.accounts {
		orders = append(orders, f.request(name), f.request(name))
	}
	run := func() {
		var group sync.WaitGroup
		for range 4 {
			group.Go(func() {
				for range 20 {
					if _, err := f.worker.Step(context.Background()); err != nil {
						t.Error(err)
					}
				}
			})
		}
		group.Wait()
	}
	run()
	for _, order := range orders {
		f.want(order, StateOpen, 0)
		session := f.session(order)
		session.status, session.paid = "complete", true
		if len(session.id)%2 == 0 {
			session.refunds = []fakeEntry{{Amount: 99, Currency: "brl", Status: "succeeded"}}
		}
	}
	for range 5 {
		f.due()
		run()
	}
	for _, order := range orders {
		want := int64(fixtureDonate)
		if len(f.session(order).refunds) != 0 {
			want = 900
		}
		f.want(order, StatePaid, want)
	}
}

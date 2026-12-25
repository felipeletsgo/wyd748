package playerportal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// testRestrictedOrders proves that the website can start and read an order,
// but cannot choose its price, state or account.
func testRestrictedOrders(t *testing.T, ctx context.Context, owner *pgxpool.Pool, db *Database) {
	t.Helper()
	order, err := db.RequestOrder(ctx, "WebPlayer", "d1000", "pt")
	if err != nil || order.State != "requested" || order.Package != "d1000" || order.Donate != 0 || order.CheckoutURL != "" {
		t.Fatalf("order=%+v err=%v", order, err)
	}
	if _, err := db.RequestOrder(ctx, "webplayer", "d1000", "en"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"webplayer", "missing"} {
		if _, err := db.RequestOrder(ctx, name, "d1000", "en"); !errors.Is(err, ErrOrderLimit) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := owner.Exec(ctx, `UPDATE payment_orders SET state='paid', donate=1000, amount=990, currency='brl', checkout_url='https://old', paid_at=now(), live=true
		WHERE order_id=$1::uuid`, order.ID); err != nil {
		t.Fatal(err)
	}
	orders, err := db.Orders(ctx, "WEBPLAYER")
	if err != nil || len(orders) != 2 || orders[1].ID != order.ID || orders[1].Donate != 1000 || orders[1].PaidAt == nil || orders[1].CheckoutURL != "" {
		t.Fatalf("orders=%+v err=%v", orders, err)
	}
	if orders, err := db.Orders(ctx, "missing"); err != nil || orders == nil || len(orders) != 0 {
		t.Fatalf("another account: %+v %v", orders, err)
	}
	for _, sql := range []string{`UPDATE payment_orders SET state='paid'`, `DELETE FROM payment_orders`, `SELECT problem FROM payment_orders`,
		`INSERT INTO payment_orders(order_id,account_key,package_id,locale) VALUES(gen_random_uuid(),'webplayer','d1000','en')`,
		`INSERT INTO donate_credits(account_key,amount,reason,source) VALUES('webplayer',1,'forged','web')`, `SELECT * FROM payment_events`} {
		var pgerr *pgconn.PgError
		if _, err := db.pool.Exec(ctx, sql); !errors.As(err, &pgerr) || pgerr.Code != "42501" {
			t.Errorf("%s: %v", sql, err)
		}
	}
	// payment-privileges.sql refuses a banned account with this code.
	if _, err := owner.Exec(ctx, `DELETE FROM payment_orders;
		CREATE FUNCTION fixture_ban() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'banned' USING ERRCODE='WYBAN'; END $$;
		CREATE TRIGGER fixture_ban BEFORE INSERT ON payment_orders FOR EACH ROW EXECUTE FUNCTION fixture_ban()`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.RequestOrder(ctx, "webplayer", "d1000", "en"); !errors.Is(err, ErrAccountBanned) {
		t.Fatalf("banned account: %v", err)
	}
	if _, err := owner.Exec(ctx, `DROP TRIGGER fixture_ban ON payment_orders; DROP FUNCTION fixture_ban()`); err != nil {
		t.Fatal(err)
	}
}

type orderBackend struct {
	*memoryBackend
	account, offer, locale string
	calls                  int
	err                    error
}

func (b *orderBackend) RequestOrder(_ context.Context, account, offer, locale string) (Order, error) {
	b.calls++
	b.account, b.offer, b.locale = account, offer, locale
	return Order{ID: "11111111-2222-4333-8444-555555555555", Package: offer, State: "requested"}, b.err
}

func (b *orderBackend) Orders(_ context.Context, account string) ([]Order, error) {
	b.account = account
	return []Order{}, b.err
}

func TestOrderRequests(t *testing.T) {
	h, memory := testHandler(t)
	backend := &orderBackend{memoryBackend: memory}
	h.cfg.Backend = backend
	cookie, signed := authenticatedSession(t, h, "TestPlayer")
	csrf := signed.CSRF
	post := func(body, token string, signedIn bool) int {
		t.Helper()
		sent := cookie
		if !signedIn {
			sent = nil
		}
		return request(h, http.MethodPost, "/api/player/v1/orders", body, sent, token).Code
	}
	const valid = `{"package":"d1000","locale":"pt"}`
	for name, c := range map[string]struct {
		body, token string
		signedIn    bool
		want        int
	}{
		"no session": {valid, csrf, false, 403}, "no token": {valid, "", true, 403}, "price from the browser": {`{"package":"d1000","locale":"pt","amount":1}`, csrf, true, 400},
		"package": {`{"package":"D 1","locale":"pt"}`, csrf, true, 422}, "locale": {`{"package":"d1000","locale":"fr"}`, csrf, true, 422},
	} {
		if got := post(c.body, c.token, c.signedIn); got != c.want {
			t.Errorf("%s: HTTP %d", name, got)
		}
	}
	if backend.calls != 0 {
		t.Fatal("a refused request reached the database")
	}
	if got := post(valid, csrf, true); got != 201 || backend.account != "TestPlayer" || backend.offer != "d1000" || backend.locale != "pt" {
		t.Fatalf("HTTP %d backend=%+v", got, backend)
	}
	backend.err = ErrOrderLimit
	if got := post(valid, csrf, true); got != 429 {
		t.Fatalf("limit: HTTP %d", got)
	}
	backend.err = ErrAccountBanned
	if got := post(valid, csrf, true); got != 409 {
		t.Fatalf("banned account: HTTP %d", got)
	}
	backend.err = errors.New("private")
	if got := post(valid, csrf, true); got != 503 {
		t.Fatalf("failure: HTTP %d", got)
	}
	backend.err = nil
	if got := request(h, http.MethodGet, "/api/player/v1/orders", "", nil, "").Code; got != 401 {
		t.Fatalf("list without a session: HTTP %d", got)
	}
	response := request(h, http.MethodGet, "/api/player/v1/orders", "", cookie, "")
	var list struct {
		Version int
		Orders  []Order
	}
	if err := json.Unmarshal(response.Body.Bytes(), &list); response.Code != 200 || err != nil || list.Version != 1 || list.Orders == nil {
		t.Fatalf("list: HTTP %d %s", response.Code, response.Body)
	}
}

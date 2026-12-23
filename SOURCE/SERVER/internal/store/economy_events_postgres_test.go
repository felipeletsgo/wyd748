package store

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"wydgo/internal/model"
)

type economyRow struct {
	ID                                               int64
	Operation                                        string
	Ordinal, Channel                                 int
	Reason, Detail, Kind, Account, Counterpart, Item string
	Character, Related, Location                     string
	Index                                            int
	Delta, Balance                                   int64
}

func economyRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, where string, args ...any) []economyRow {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT id,operation_id::text,ordinal,channel,reason,detail,kind,account_key,counterpart,
		COALESCE(replace(item_uid::text,'-',''),''),COALESCE(replace(character_uid::text,'-',''),''),
		COALESCE(replace(related_uid::text,'-',''),''),location,item_index,delta,balance_after
		FROM game_events WHERE `+where+` ORDER BY id`, args...)
	if err != nil {
		t.Fatal(err)
	}
	result, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (economyRow, error) {
		var r economyRow
		err := row.Scan(&r.ID, &r.Operation, &r.Ordinal, &r.Channel, &r.Reason, &r.Detail, &r.Kind, &r.Account, &r.Counterpart,
			&r.Item, &r.Character, &r.Related, &r.Location, &r.Index, &r.Delta, &r.Balance)
		return r, err
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func economyKinds(rows []economyRow) string {
	kinds := make([]string, len(rows))
	for i, row := range rows {
		kinds[i] = row.Kind
	}
	return strings.Join(kinds, " ")
}

// verifyEconomyHistory compares the sum of the events of each stored account
// with its payload. It does not use the derivation code.
func verifyEconomyHistory(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT payload FROM accounts`)
	if err != nil {
		t.Fatal(err)
	}
	payloads, err := pgx.CollectRows(rows, pgx.RowTo[[]byte])
	if err != nil {
		t.Fatal(err)
	}
	for _, payload := range payloads {
		var account model.Account
		if err := decodeAccountJSON(payload, &account); err != nil {
			t.Fatal(err)
		}
		wantGold, wantUnits := economyTestTotals(&account)
		var gold, last int64
		units, balances := map[uint16]int64{}, map[string]int64{}
		for _, row := range economyRows(t, ctx, pool, "account_key=$1", strings.ToLower(account.Name)) {
			if row.Index == 0 {
				gold += row.Delta
				if last = row.Balance; last != gold {
					t.Fatalf("%s: gold balance %d after a sum of %d", account.Name, last, gold)
				}
				continue
			}
			if units[uint16(row.Index)] += row.Delta; units[uint16(row.Index)] == 0 {
				delete(units, uint16(row.Index))
			}
			if balances[row.Item] = row.Balance; row.Balance == 0 {
				delete(balances, row.Item)
			}
		}
		var held int64
		for _, n := range wantUnits {
			held += n
		}
		for _, n := range balances {
			held -= n
		}
		if gold != wantGold || !reflect.DeepEqual(units, wantUnits) || held != 0 {
			t.Fatalf("%s: history gold=%d units=%v, account gold=%d units=%v, unexplained=%d",
				account.Name, gold, units, wantGold, wantUnits, held)
		}
	}
}

func economyStore(t *testing.T) (*PostgresStore, context.Context) {
	t.Helper()
	pool, ctx := newSchemaBootstrapPool(t)
	if err := applyPostgresSchema(ctx, pool, 0); err != nil {
		t.Fatal(err)
	}
	return newPostgresStore(pool, PostgresConfig{InstanceChannel: 2}), ctx
}

func economyAccounts(t *testing.T, st *PostgresStore) (owner, peer *model.Account) {
	t.Helper()
	owner = postgresTestAccount("ecoowner", "EcoOwner", model.Item{Index: 412, Eff: [6]byte{61, 10}})
	peer = postgresTestAccount("ecopeer", "EcoPeer", model.Item{Index: 4011})
	owner.Chars[0].Gold, peer.CargoGold = 1000, 50
	for _, account := range []*model.Account{owner, peer} {
		if err := st.CreateAccount(account); err != nil {
			t.Fatal(err)
		}
	}
	return owner, peer
}

func economyContext(reason model.EconomyReason, detail string, accounts ...*model.Account) *model.EconomyOperation {
	operation := &model.EconomyOperation{Reason: reason, Detail: detail, Channel: 1, Actors: map[string]string{}}
	for _, account := range accounts {
		operation.Actors[strings.ToLower(account.Name)] = account.Chars[0].UID
		account.Economy = operation
	}
	return operation
}

func TestEconomyHistoryRecordsOneEventSetPerCommit(t *testing.T) {
	st, ctx := economyStore(t)
	owner, peer := economyAccounts(t, st)
	created := economyRows(t, ctx, st.pool, "true")
	if economyKinds(created) != "create gold create gold" || created[0].Reason != "registration" || created[0].Channel != 2 {
		t.Fatalf("registration recorded %+v", created)
	}
	last := created[len(created)-1].ID

	// A trade moves the stack and gold between two accounts.
	stack := owner.Chars[0].Inv[0]
	owner.Chars[0].Inv[0], peer.Chars[0].Inv[5] = model.Item{}, stack
	owner.Chars[0].Gold, peer.Chars[0].Gold = 700, 300
	economyContext(model.EconomyReasonTrade, "exchange", owner, peer)
	for range 2 { // The repetition changes nothing and records nothing.
		if err := st.SaveCriticalAccounts(owner, peer); err != nil {
			t.Fatal(err)
		}
	}
	trade := economyRows(t, ctx, st.pool, "id>$1", last)
	if economyKinds(trade) != "transfer_out transfer_in gold gold" {
		t.Fatalf("trade recorded %+v", trade)
	}
	for i, row := range trade {
		actor := map[string]string{"ecoowner": owner.Chars[0].UID, "ecopeer": peer.Chars[0].UID}[row.Account]
		if row.Operation != trade[0].Operation || row.Ordinal != i || row.Reason != "trade" || row.Detail != "exchange" ||
			row.Channel != 1 || row.Character != actor || row.Counterpart == "" || row.Counterpart == row.Account {
			t.Fatalf("event %d has the wrong context: %+v", i, row)
		}
	}
	if trade[0].Item != stack.UID || trade[1].Item != stack.UID || trade[0].Delta != -10 || trade[1].Delta != 10 {
		t.Fatalf("transfer of %s recorded %+v", stack.UID, trade[:2])
	}
	last = trade[len(trade)-1].ID

	// A move and an unchanged autosave record nothing.
	peer.Chars[0].Inv[5], peer.Cargo[3] = model.Item{}, stack
	peer.Chars[0].Gold, peer.CargoGold = 0, 350
	economyContext(model.EconomyReasonSession, "autosave", peer)
	if err := st.SavePlayerStateBatch(nil, peer.Chars[0].UID, nil, peer); err != nil {
		t.Fatal(err)
	}
	if rows := economyRows(t, ctx, st.pool, "id>$1", last); len(rows) != 0 {
		t.Fatalf("moves recorded %+v", rows)
	}
	verifyEconomyHistory(t, ctx, st.pool)
}

func TestEconomyHistoryRollsBackWithTheWrite(t *testing.T) {
	st, ctx := economyStore(t)
	owner, peer := economyAccounts(t, st)
	before := economyRows(t, ctx, st.pool, "true")
	owner.Chars[0].Gold = 5
	economyContext(model.EconomyReasonShopPurchase, "", owner)

	// The transaction fails after the events are stored.
	snapshots, err := snapshotAccounts(owner)
	if err != nil {
		t.Fatal(err)
	}
	attempts := 0
	run := func(fail int, cause string) error {
		return st.withCertifiedSerializableTx(func(ctx context.Context, tx pgx.Tx) error {
			attempts++
			if err := st.persistAccountSnapshots(ctx, tx, snapshots, false); err != nil {
				return err
			}
			if attempts <= fail {
				_, err := tx.Exec(ctx, `DO $$ BEGIN RAISE EXCEPTION 'injected' USING ERRCODE = '`+cause+`'; END $$`)
				return err
			}
			return nil
		})
	}
	if err := run(1, "P0001"); !IsWriteRejected(err) {
		t.Fatalf("failed write returned %v", err)
	}
	if rows := economyRows(t, ctx, st.pool, "true"); !reflect.DeepEqual(rows, before) {
		t.Fatalf("a rolled back write recorded %+v", rows)
	}
	// Two serialization failures, then a commit: one event set.
	attempts = 0
	if err := run(2, "40001"); err != nil || attempts != 3 {
		t.Fatalf("retry: attempts=%d err=%v", attempts, err)
	}
	if rows := economyRows(t, ctx, st.pool, "id>$1", before[len(before)-1].ID); economyKinds(rows) != "gold" || rows[0].Delta != -995 || rows[0].Balance != 5 {
		t.Fatalf("retried write recorded %+v", rows)
	}
	verifyEconomyHistory(t, ctx, st.pool)

	// A write that takes an identity of another account is refused whole.
	owner.Chars[0].Gold, owner.Chars[0].Inv[9] = 1, peer.Chars[0].Inv[0]
	if err := st.SaveCriticalAccounts(owner); !IsWriteRejected(err) {
		t.Fatalf("foreign item returned %v", err)
	}
	verifyEconomyHistory(t, ctx, st.pool)
}

// A history that PostgreSQL refuses never commits alone and never lets the
// save commit without it. The caller gets the error, and a repetition of the
// same save succeeds when the cause is gone.
func TestEconomyHistoryFailureFailsTheSave(t *testing.T) {
	st, ctx := economyStore(t)
	owner, _ := economyAccounts(t, st)
	first := economyRows(t, ctx, st.pool, "true")
	for _, failure := range []struct {
		name, inject, repair string
		rejected             bool
	}{
		{"constraint", `ALTER TABLE game_events ADD CONSTRAINT injected CHECK (reason <> 'consumable') NOT VALID`,
			`ALTER TABLE game_events DROP CONSTRAINT injected`, true},
		{"missing table", `ALTER TABLE game_events RENAME TO game_events_lost`,
			`ALTER TABLE game_events_lost RENAME TO game_events`, true},
	} {
		if _, err := st.pool.Exec(ctx, failure.inject); err != nil {
			t.Fatal(err)
		}
		before, err := st.LoadAccount(owner.Name)
		if err != nil {
			t.Fatal(err)
		}
		owner.Chars[0].Gold += 7
		economyContext(model.EconomyReasonConsumable, "potion", owner)
		err = st.SaveCriticalAccounts(owner)
		if err == nil {
			t.Fatalf("%s: the save reported success without its history", failure.name)
		}
		if IsWriteRejected(err) != failure.rejected {
			t.Fatalf("%s: certified rejection = %v: %v", failure.name, !failure.rejected, err)
		}
		after, loadErr := st.LoadAccount(owner.Name)
		if loadErr != nil || after.Chars[0].Gold != before.Chars[0].Gold {
			t.Fatalf("%s: durable gold %d, want %d (%v)", failure.name, after.Chars[0].Gold, before.Chars[0].Gold, loadErr)
		}
		if _, err := st.pool.Exec(ctx, failure.repair); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveCriticalAccounts(owner); err != nil {
			t.Fatalf("%s: repetition: %v", failure.name, err)
		}
		if after, err = st.LoadAccount(owner.Name); err != nil || after.Chars[0].Gold != owner.Chars[0].Gold {
			t.Fatalf("%s: the repetition lost the save: %v", failure.name, err)
		}
	}
	if rows := economyRows(t, ctx, st.pool, "id>$1", first[len(first)-1].ID); economyKinds(rows) != "gold gold" {
		t.Fatalf("history after both failures: %+v", rows)
	}
	verifyEconomyHistory(t, ctx, st.pool)
}

func TestEconomyHistoryAfterUnknownCommit(t *testing.T) {
	for _, committed := range []bool{true, false} {
		st, ctx := economyStore(t)
		owner, _ := economyAccounts(t, st)
		last := economyRows(t, ctx, st.pool, "true")[3].ID
		owner.Chars[0].Gold, owner.Chars[0].Inv[0].Eff[1] = 1250, 9
		economyContext(model.EconomyReasonKill, "mob", owner)
		snapshots, err := snapshotAccounts(owner)
		if err != nil {
			t.Fatal(err)
		}
		begin := func(ctx context.Context, options pgx.TxOptions) (pgx.Tx, error) {
			tx, err := st.pool.BeginTx(ctx, options)
			if err != nil {
				return nil, err
			}
			return &lostAckTx{Tx: tx, commit: committed}, nil
		}
		err = st.certifiedTxWithReconciliation(ctx, begin, func(ctx context.Context, tx pgx.Tx) error {
			return st.persistAccountSnapshots(ctx, tx, snapshots, false)
		}, time.Second)
		if committed && err != nil || !committed && !IsWriteRejected(err) {
			t.Fatalf("committed=%t: %v", committed, err)
		}
		// The game sends the same state again, after either outcome.
		for range 2 {
			if err := st.SaveCriticalAccounts(owner); err != nil {
				t.Fatal(err)
			}
		}
		if rows := economyRows(t, ctx, st.pool, "id>$1", last); economyKinds(rows) != "quantity gold" {
			t.Fatalf("committed=%t recorded %+v", committed, rows)
		}
		verifyEconomyHistory(t, ctx, st.pool)
	}
}

func TestEconomyHistoryFollowsGroundItems(t *testing.T) {
	st, ctx := economyStore(t)
	owner, peer := economyAccounts(t, st)
	drop := func(account *model.Account, slot int) model.Item {
		t.Helper()
		item := account.Chars[0].Inv[slot]
		account.Chars[0].Inv[slot] = model.Item{}
		operation := economyContext(model.EconomyReasonGround, "drop", account)
		operation.Dropped = []model.EconomyGroundItem{{Account: strings.ToLower(account.Name), Item: item}}
		if err := st.SaveCriticalAccounts(account); err != nil {
			t.Fatal(err)
		}
		return item
	}
	stack := drop(owner, 0)
	peer.Chars[0].Inv[1] = stack
	operation := economyContext(model.EconomyReasonGround, "pickup", peer)
	operation.Picked = []model.EconomyGroundItem{{Account: "ecopeer", Item: stack}}
	if err := st.SaveCriticalAccounts(peer); err != nil {
		t.Fatal(err)
	}
	rows := economyRows(t, ctx, st.pool, "item_uid=$1", economyUUID(stack.UID))
	if economyKinds(rows) != "create ground_drop ground_pickup" || rows[1].Counterpart != economyGround || rows[2].Account != "ecopeer" {
		t.Fatalf("stack history %+v", rows)
	}
	verifyEconomyHistory(t, ctx, st.pool)

	// The same object cannot be on the ground and in the account.
	kept := peer.Chars[0].Inv[0]
	peer.Chars[0].Gold = 77
	operation = economyContext(model.EconomyReasonGround, "drop", peer)
	peer.Chars[0].Inv[1].Eff[1] = 3
	operation.Dropped = []model.EconomyGroundItem{{Account: "ecopeer", Item: peer.Chars[0].Inv[1]}}
	if err := st.SaveCriticalAccounts(peer); !IsWriteRejected(err) || !strings.Contains(err.Error(), "duplicate UID") {
		t.Fatalf("duplicated ground item returned %v", err)
	}
	peer.Chars[0].Gold, peer.Chars[0].Inv[1] = 0, stack

	// One dropped object expires. The process ends with the other.
	first, second := drop(peer, 0), drop(peer, 1)
	if first != kept {
		t.Fatal("fixture changed")
	}
	go st.persistLoop()
	for range 2 {
		if err := st.RecordGroundExpiry(1, []string{first.UID, "", owner.Chars[0].UID}); err != nil {
			t.Fatal(err)
		}
	}
	st.Flush()
	for range 2 {
		st.recordLostGroundDrops(ctx, 2) // Another channel has no open drop.
		st.recordLostGroundDrops(ctx, 1)
	}
	for uid, want := range map[string]string{first.UID: "create ground_drop ground_expiry",
		second.UID: "create ground_drop ground_pickup ground_drop ground_lost"} {
		if rows := economyRows(t, ctx, st.pool, "item_uid=$1", economyUUID(uid)); economyKinds(rows) != want {
			t.Fatalf("got %s, want %s", economyKinds(rows), want)
		}
	}
	verifyEconomyHistory(t, ctx, st.pool)
}

func TestEconomyHistoryRemainsAfterAccountDeletion(t *testing.T) {
	st, ctx := economyStore(t)
	owner, _ := economyAccounts(t, st)
	if _, err := st.pool.Exec(ctx, `DELETE FROM accounts WHERE name_key='ecoowner'`); err != nil {
		t.Fatal(err)
	}
	if rows := economyRows(t, ctx, st.pool, "account_key='ecoowner'"); economyKinds(rows) != "create gold" {
		t.Fatalf("deleted account history %+v", rows)
	}
	owner.Economy = nil
	if err := st.CreateAccount(owner); err != nil {
		t.Fatal(err)
	}
	if rows := economyRows(t, ctx, st.pool, "account_key='ecoowner'"); economyKinds(rows) != "create gold create gold" ||
		rows[2].Reason != "registration" {
		t.Fatalf("second account history %+v", rows)
	}
}

// The website stores the starter items in the payload only.
func TestEconomyHistoryRecordsWebsiteRegistration(t *testing.T) {
	st, ctx := economyStore(t)
	account := &model.Account{Name: "webplayer", PasswordHash: "hash", Chars: []model.Char{}}
	account.Cargo[0] = model.Item{Index: 3314, Eff: [6]byte{61, 5, 111, 1}}
	account.Cargo[1] = model.Item{Index: 3980}
	snapshot, err := snapshotAccount(account)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, `INSERT INTO accounts(name_key,payload) VALUES($1,$2)`, snapshot.key, snapshot.payload); err != nil {
		t.Fatal(err)
	}
	// The first write already consumes one unit and deletes the other item.
	account.Cargo[0].Eff[1], account.Cargo[1] = 4, model.Item{}
	economyContextOnly := &model.EconomyOperation{Reason: model.EconomyReasonConsumable, Channel: 1}
	account.Economy = economyContextOnly
	if err := st.SaveCriticalAccounts(account); err != nil {
		t.Fatal(err)
	}
	rows := economyRows(t, ctx, st.pool, "true")
	reasons := make([]string, len(rows))
	for i, row := range rows {
		reasons[i] = row.Reason
	}
	if kinds := economyKinds(rows[:2]); len(rows) != 4 || kinds != "create create" ||
		!slices.Equal(reasons, []string{"registration", "registration", "consumable", "consumable"}) || rows[1].Operation == rows[2].Operation {
		t.Fatalf("registration history %+v", rows)
	}
	verifyEconomyHistory(t, ctx, st.pool)
	account.Cargo[0].Eff[1] = 3
	if err := st.SaveCriticalAccounts(account); err != nil {
		t.Fatal(err)
	}
	if rows := economyRows(t, ctx, st.pool, "true"); len(rows) != 5 {
		t.Fatalf("second write recorded %+v", rows[4:])
	}
}

// An offline edit of the payload stays possible, and the next write shows it.
func TestEconomyHistoryShowsDirectPayloadEdit(t *testing.T) {
	st, ctx := economyStore(t)
	owner, _ := economyAccounts(t, st)
	last := economyRows(t, ctx, st.pool, "true")[3].ID
	if _, err := st.pool.Exec(ctx, `UPDATE accounts SET payload=jsonb_set(payload,'{cargoGold}','900') WHERE name_key='ecoowner'`); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.LoadAccount(owner.Name)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveCriticalAccounts(loaded); err != nil {
		t.Fatal(err)
	}
	unknown := metricEconomyUnknown.Value()
	rows := economyRows(t, ctx, st.pool, "id>$1", last)
	if economyKinds(rows) != "gold" || rows[0].Delta != 900 || rows[0].Reason != "unknown" || unknown == 0 {
		t.Fatalf("payload edit recorded %+v", rows)
	}
	verifyEconomyHistory(t, ctx, st.pool)
}

func TestEconomyContextNeverReachesThePayload(t *testing.T) {
	account := postgresTestAccount("ecopayload", "EcoPayload", model.Item{Index: 4011})
	first, err := snapshotAccount(account)
	if err != nil {
		t.Fatal(err)
	}
	economyContext(model.EconomyReasonTrade, "secret-detail", account)
	second, err := snapshotAccount(account)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.payload, second.payload) || accountSnapshotMark(first) != accountSnapshotMark(second) || second.economy == nil {
		t.Fatal("the history context changed the stored account")
	}
	if err := rejectEconomy(errors.New("invalid")); err == nil {
		t.Fatal("an invalid state was accepted")
	}
}

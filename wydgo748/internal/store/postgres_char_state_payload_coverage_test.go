package store

import (
	"context"
	"encoding/json"
	"testing"
)

func TestPostgresSaveCharStatePayloadRejectsInvalidUIDBeforeDatabase(t *testing.T) {
	if err := (&PostgresStore{}).saveCharStatePayload("../invalid", []byte(`{}`)); err == nil {
		t.Fatal("saveCharStatePayload accepted an invalid character UID")
	}
}

func TestPostgresSaveCharStatePayloadUpsertsAndDeletes(t *testing.T) {
	st, accounts := criticalAccountsPostgresFixture(t)
	uid := accounts[0].Chars[0].UID
	payload := []byte(`{"version":1,"special_coins":{"token":3}}`)
	if err := st.saveCharStatePayload(uid, payload); err != nil {
		t.Fatalf("upsert character state: %v", err)
	}
	var saved []byte
	if err := st.pool.QueryRow(context.Background(), `SELECT payload FROM character_states WHERE character_uid=$1::uuid`, uid).Scan(&saved); err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(saved, &decoded); err != nil || decoded["version"] != float64(1) {
		t.Fatalf("stored payload = %s, want JSON version 1: %v", saved, err)
	}
	coins, ok := decoded["special_coins"].(map[string]any)
	if !ok || coins["token"] != float64(3) {
		t.Fatalf("stored special coins = %v, want token 3", decoded["special_coins"])
	}
	if err := st.saveCharStatePayload(uid, nil); err != nil {
		t.Fatalf("delete empty character state: %v", err)
	}
	var count int
	if err := st.pool.QueryRow(context.Background(), `SELECT count(*) FROM character_states WHERE character_uid=$1::uuid`, uid).Scan(&count); err != nil || count != 0 {
		t.Fatalf("empty character state was not removed: count=%d err=%v", count, err)
	}
	if err := st.saveCharStatePayload(uid, []byte("{")); err == nil {
		t.Fatal("saveCharStatePayload accepted invalid JSON")
	}
}

func TestPostgresLoadCharStateRejectsUnknownFieldsAndWrongVersion(t *testing.T) {
	st, accounts := criticalAccountsPostgresFixture(t)
	uid := accounts[0].Chars[0].UID
	t.Cleanup(func() { _ = st.saveCharStatePayload(uid, nil) })
	for _, tc := range []struct {
		name    string
		payload string
	}{
		{name: "unknown field", payload: `{"version":1,"unexpected":true}`},
		{name: "unsupported version", payload: `{"version":999}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := st.saveCharStatePayload(uid, []byte(tc.payload)); err != nil {
				t.Fatalf("store test payload: %v", err)
			}
			if state, err := st.LoadCharState(uid); err == nil || state != nil {
				t.Fatalf("accepted invalid persisted charstate: state=%+v err=%v", state, err)
			}
		})
	}
}

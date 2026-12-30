package store

import (
	"context"
	"testing"
)

func TestPostgresLoadCharStateRejectsUnknownFieldsAndWrongVersion(t *testing.T) {
	st, accounts := criticalAccountsPostgresFixture(t)
	uid := accounts[0].Chars[0].UID
	for _, tc := range []struct {
		name    string
		payload string
	}{
		{name: "unknown field", payload: `{"version":1,"unexpected":true}`},
		{name: "unsupported version", payload: `{"version":999}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := st.pool.Exec(context.Background(), upsertProgressionSQL, uid, []byte(tc.payload)); err != nil {
				t.Fatalf("store test payload: %v", err)
			}
			if state, err := st.LoadCharState(uid); err == nil || state != nil {
				t.Fatalf("accepted invalid persisted charstate: state=%+v err=%v", state, err)
			}
		})
	}
}

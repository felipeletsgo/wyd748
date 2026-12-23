package store

import (
	"errors"
	"testing"
)

// Only a foreign owner makes a snapshot permanently unacceptable. A stale
// heartbeat recovers after an outage and must keep the unsaved state.
func TestIsAccountLeaseLost(t *testing.T) {
	for _, scenario := range []struct {
		name string
		err  error
		lost bool
	}{
		{"none", nil, false},
		{"database unavailable", errors.New("connection refused"), false},
		{"foreign owner", ErrAccountLeaseFenced, true},
		{"stale heartbeat", errors.Join(ErrAccountLeaseFenced, errGameProcessStale), false},
		{"revoked process", errors.Join(ErrAccountLeaseFenced, ErrGameProcessFenced), false},
	} {
		err := scenario.err
		if err != nil {
			err = rejectWrite(err)
		}
		if IsAccountLeaseLost(err) != scenario.lost {
			t.Errorf("%s: lost=%t", scenario.name, !scenario.lost)
		}
	}
}

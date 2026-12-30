package store

import (
	"errors"
	"strings"
	"testing"
)

func TestPostgresWorkerRunsOverflowFirstAndSurvivesFailures(t *testing.T) {
	var order []string
	step := func(name string, err error) func() error {
		return func() error { order = append(order, name); return err }
	}
	st := &PostgresStore{writeQueue: make(chan postgresWriteJob, 3), overflowRuns: map[string]postgresWriteJob{
		"newer": {seq: 3, label: "newer", run: step("newer", nil)},
		"older": {seq: 2, label: "older", run: step("older", nil)},
	}}
	failures, done := metricPostgresFailures.Value(), make(chan struct{})
	st.closed = true // A closed store does not repeat a failed job.
	st.writeQueue <- postgresWriteJob{seq: 1, label: "failing", run: step("failing", errors.New("derived failure"))}
	st.writeQueue <- postgresWriteJob{seq: 4, label: "last", run: step("last", nil), done: done}
	close(st.writeQueue)
	st.persistLoop()
	select {
	case <-done:
	default:
		t.Fatal("the barrier did not complete")
	}
	if got := strings.Join(order, ","); got != "older,newer,failing,last" || metricPostgresFailures.Value() != failures+1 {
		t.Fatalf("order=%s failures=%d", got, metricPostgresFailures.Value()-failures)
	}
}

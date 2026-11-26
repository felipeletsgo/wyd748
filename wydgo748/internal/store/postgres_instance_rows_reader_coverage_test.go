package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/model"
)

type instanceRowsReaderResult struct {
	rows *instanceRowsReaderRows
	err  error
}

type instanceRowsReaderQuery struct {
	pgx.Rows
	results []instanceRowsReaderResult
	index   int
}

func (q *instanceRowsReaderQuery) Query(context.Context, string, ...any) (pgx.Rows, error) {
	if q.index >= len(q.results) {
		return nil, errors.New("unexpected instance rows query")
	}
	result := q.results[q.index]
	q.index++
	return result.rows, result.err
}

type instanceRowsReaderRows struct {
	pgx.Rows
	values  [][]any
	index   int
	scanErr error
	err     error
	closed  bool
}

func (r *instanceRowsReaderRows) Next() bool {
	if r.index >= len(r.values) {
		return false
	}
	r.index++
	return true
}

func (r *instanceRowsReaderRows) Scan(dest ...any) error {
	if r.scanErr != nil {
		return r.scanErr
	}
	if r.index == 0 || r.index > len(r.values) || len(dest) != len(r.values[r.index-1]) {
		return errors.New("unexpected instance row scan")
	}
	for i, source := range r.values[r.index-1] {
		switch target := dest[i].(type) {
		case *int16:
			value, ok := source.(int16)
			if !ok {
				return errors.New("unexpected int16 source")
			}
			*target = value
		case *string:
			value, ok := source.(string)
			if !ok {
				return errors.New("unexpected string source")
			}
			*target = value
		case *[]byte:
			value, ok := source.([]byte)
			if !ok {
				return errors.New("unexpected byte source")
			}
			*target = append((*target)[:0], value...)
		default:
			return errors.New("unexpected instance row destination")
		}
	}
	return nil
}

func (r *instanceRowsReaderRows) Close()     { r.closed = true }
func (r *instanceRowsReaderRows) Err() error { return r.err }

func TestLoadInstanceRowsRebuildsGlobalAndRuntimeRows(t *testing.T) {
	rootGlobals, err := json.Marshal(instanceChannelGlobals{NightmarePartyRuns: map[string]int{"root": 2}, GamblePool: 3})
	if err != nil {
		t.Fatal(err)
	}
	channelGlobals, err := json.Marshal(instanceChannelGlobals{NightmarePartyRuns: map[string]int{"channel": 4}, GambleJackpot: 5})
	if err != nil {
		t.Fatal(err)
	}
	runtimePayload, err := json.Marshal(instanceRowsRuntime("run-seven", 6))
	if err != nil {
		t.Fatal(err)
	}
	rootRows := &instanceRowsReaderRows{values: [][]any{{int16(1), rootGlobals}, {int16(7), channelGlobals}}}
	runtimeRows := &instanceRowsReaderRows{values: [][]any{{int16(7), "run-seven", runtimePayload}}}
	query := &instanceRowsReaderQuery{results: []instanceRowsReaderResult{{rows: rootRows}, {rows: runtimeRows}}}
	got, err := loadInstanceRows(context.Background(), query)
	if err != nil {
		t.Fatal(err)
	}
	channel := got.Channels[7]
	if got.Version != model.InstanceStateVersion || got.GamblePool != 3 ||
		got.NightmarePartyRuns["root"] != 2 || channel == nil || channel.GambleJackpot != 5 ||
		channel.NightmarePartyRuns["channel"] != 4 || len(channel.Instances) != 1 ||
		channel.Instances[0].RuntimeID != "run-seven" || channel.Instances[0].CurrentStage != 6 {
		t.Fatalf("instance snapshot not reconstructed: %+v", got)
	}
	if !rootRows.closed || !runtimeRows.closed || query.index != 2 {
		t.Fatal("instance query rows were not fully closed and consumed")
	}
}

func TestLoadInstanceRowsPropagatesQueryAndRowFailures(t *testing.T) {
	queryFailure := errors.New("channel query failed")
	rowFailure := errors.New("row read failed")
	for _, test := range []struct {
		name    string
		results []instanceRowsReaderResult
		want    string
	}{
		{name: "first query", results: []instanceRowsReaderResult{{err: queryFailure}}, want: queryFailure.Error()},
		{name: "first scan", results: []instanceRowsReaderResult{{rows: &instanceRowsReaderRows{
			values: [][]any{{int16(1), []byte(`{}`)}}, scanErr: rowFailure,
		}}}, want: rowFailure.Error()},
		{name: "corrupt channel payload", results: []instanceRowsReaderResult{{rows: &instanceRowsReaderRows{
			values: [][]any{{int16(4), []byte(`[]`)}},
		}}}, want: "corrupt instance channel 4"},
		{name: "first rows error", results: []instanceRowsReaderResult{{rows: &instanceRowsReaderRows{err: rowFailure}}}, want: rowFailure.Error()},
		{name: "second query", results: []instanceRowsReaderResult{{rows: &instanceRowsReaderRows{}}, {err: queryFailure}}, want: queryFailure.Error()},
		{name: "runtime scan", results: []instanceRowsReaderResult{{rows: &instanceRowsReaderRows{}}, {rows: &instanceRowsReaderRows{
			values: [][]any{{int16(4), "runtime-4", []byte(`{}`)}}, scanErr: rowFailure,
		}}}, want: rowFailure.Error()},
		{name: "corrupt runtime payload", results: []instanceRowsReaderResult{{rows: &instanceRowsReaderRows{}}, {rows: &instanceRowsReaderRows{
			values: [][]any{{int16(4), "runtime-4", []byte(`[]`)}},
		}}}, want: "corrupt instance 4/runtime-4"},
		{name: "runtime identity mismatch", results: []instanceRowsReaderResult{{rows: &instanceRowsReaderRows{}}, {rows: &instanceRowsReaderRows{
			values: [][]any{{int16(4), "runtime-4", mustJSON(t, instanceRowsRuntime("other", 1))}},
		}}}, want: "holds runtime \"other\""},
		{name: "runtime rows error", results: []instanceRowsReaderResult{{rows: &instanceRowsReaderRows{}}, {rows: &instanceRowsReaderRows{err: rowFailure}}}, want: rowFailure.Error()},
	} {
		t.Run(test.name, func(t *testing.T) {
			query := &instanceRowsReaderQuery{results: test.results}
			if _, err := loadInstanceRows(context.Background(), query); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("loadInstanceRows error=%v, want containing %q", err, test.want)
			}
			for _, result := range test.results {
				if result.rows != nil && !result.rows.closed {
					t.Fatal("failed instance rows were left open")
				}
			}
		})
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

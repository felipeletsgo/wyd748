package store

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

type guildRowsReaderResult struct {
	rows *guildRowsReaderRows
	err  error
}

type guildRowsReaderQuery struct {
	results []guildRowsReaderResult
	index   int
}

func (q *guildRowsReaderQuery) Query(context.Context, string, ...any) (pgx.Rows, error) {
	if q.index >= len(q.results) {
		return nil, errors.New("unexpected guild rows query")
	}
	result := q.results[q.index]
	q.index++
	return result.rows, result.err
}

type guildRowsReaderRows struct {
	pgx.Rows
	values  [][]any
	index   int
	scanErr error
	err     error
	closed  bool
}

func (r *guildRowsReaderRows) Next() bool {
	if r.index >= len(r.values) {
		return false
	}
	r.index++
	return true
}

func (r *guildRowsReaderRows) Scan(dest ...any) error {
	if r.scanErr != nil {
		return r.scanErr
	}
	if r.index == 0 || r.index > len(r.values) || len(dest) != len(r.values[r.index-1]) {
		return errors.New("unexpected guild row scan")
	}
	for index, source := range r.values[r.index-1] {
		switch target := dest[index].(type) {
		case *int64:
			*target = source.(int64)
		case *int32:
			value, ok := source.(int32)
			if !ok {
				return errors.New("unexpected guild ID source")
			}
			*target = value
		case *[]byte:
			value, ok := source.([]byte)
			if !ok {
				return errors.New("unexpected guild payload source")
			}
			*target = append((*target)[:0], value...)
		default:
			return errors.New("unexpected guild row destination")
		}
	}
	return nil
}

func (r *guildRowsReaderRows) Close()     { r.closed = true }
func (r *guildRowsReaderRows) Err() error { return r.err }

func TestLoadGuildRowsHandlesQueryAndRowOutcomes(t *testing.T) {
	queryErr := errors.New("guild query failed")
	rowErr := errors.New("guild rows failed")
	header := func(payload string) *guildRowsReaderRows {
		return &guildRowsReaderRows{values: [][]any{{int32(0), []byte(payload), int64(1)}}}
	}
	guild := func(id int32, payload string) *guildRowsReaderRows {
		return &guildRowsReaderRows{values: [][]any{{id, []byte(payload), int64(1)}}}
	}
	tests := []struct {
		name    string
		results []guildRowsReaderResult
		wantErr string
		wantOK  bool
		wantID  uint16
	}{
		{name: "header query failure", results: []guildRowsReaderResult{{err: queryErr}}, wantErr: queryErr.Error()},
		{name: "header scan failure", results: []guildRowsReaderResult{{rows: &guildRowsReaderRows{
			values: [][]any{{[]byte(`{}`)}}, scanErr: rowErr,
		}}}, wantErr: rowErr.Error()},
		{name: "header rows failure", results: []guildRowsReaderResult{{rows: &guildRowsReaderRows{err: rowErr}}}, wantErr: rowErr.Error()},
		{name: "missing registry row", results: []guildRowsReaderResult{{rows: &guildRowsReaderRows{}}}},
		{name: "corrupt registry", results: []guildRowsReaderResult{{rows: header(`[]`)}}, wantErr: "corrupt guild registry"},
		{name: "guild query failure", results: []guildRowsReaderResult{
			{err: queryErr},
		}, wantErr: queryErr.Error()},
		{name: "guild scan failure", results: []guildRowsReaderResult{
			{rows: &guildRowsReaderRows{values: [][]any{{int32(7), []byte(`{}`)}}, scanErr: rowErr}},
		}, wantErr: rowErr.Error()},
		{name: "corrupt guild payload", results: []guildRowsReaderResult{
			{rows: guild(7, `[]`)},
		}, wantErr: "corrupt guild 7"},
		{name: "guild ID differs from row key", results: []guildRowsReaderResult{
			{rows: guild(7, `{"id":8}`)},
		}, wantErr: "guild row 7 holds guild 8"},
		{name: "guild rows failure", results: []guildRowsReaderResult{
			{rows: &guildRowsReaderRows{values: [][]any{{int32(7), []byte(`{"id":7,"name":"Seven"}`), int64(1)}}, err: rowErr}},
		}, wantErr: rowErr.Error()},
		{name: "valid registry and guild", results: []guildRowsReaderResult{
			{rows: &guildRowsReaderRows{values: [][]any{{int32(0), []byte(`{"version":1,"fameResetDay":"2026-11-01"}`), int64(1)}, {int32(7), []byte(`{"id":7,"name":"Seven"}`), int64(1)}}}},
		}, wantOK: true, wantID: 7},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			query := &guildRowsReaderQuery{results: test.results}
			registry, ok, err := loadGuildRows(context.Background(), query)
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) || registry != nil || ok {
					t.Fatalf("loadGuildRows()=(%+v, %v, %v), want error containing %q", registry, ok, err, test.wantErr)
				}
			} else if test.wantOK {
				if err != nil || !ok || registry == nil || len(registry.Guilds) != 1 || registry.Guilds[0].ID != test.wantID {
					t.Fatalf("loadGuildRows()=(%+v, %v, %v), want one guild %d", registry, ok, err, test.wantID)
				}
			} else if err != nil || ok || registry != nil {
				t.Fatalf("missing header result=(%+v, %v, %v), want absent", registry, ok, err)
			}
			for _, result := range test.results {
				if result.rows != nil && !result.rows.closed {
					t.Fatal("loadGuildRows left a result set open")
				}
			}
		})
	}
}

func TestLoadGuildRowsReturnsHeaderWhenRegistryHasNoGuildRows(t *testing.T) {
	query := &guildRowsReaderQuery{results: []guildRowsReaderResult{
		{rows: &guildRowsReaderRows{values: [][]any{{int32(0), []byte(`{"version":2,"fameResetDay":"2026-11-01"}`), int64(1)}}}},
	}}
	registry, ok, err := loadGuildRows(context.Background(), query)
	if err != nil || !ok || registry == nil || registry.Version != 2 || registry.FameResetDay != "2026-11-01" || len(registry.Guilds) != 0 {
		t.Fatalf("empty registry rows result=(%+v, %v, %v)", registry, ok, err)
	}
}

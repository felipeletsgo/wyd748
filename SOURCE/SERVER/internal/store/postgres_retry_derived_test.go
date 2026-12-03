package store

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPostgresRetryDerivedSkipsEmptyJob(t *testing.T) {
	st := &PostgresStore{writeQueue: make(chan postgresWriteJob, 1)}
	st.retryDerived(postgresWriteJob{})
	if len(st.writeQueue) != 0 {
		t.Fatal("empty derived job was scheduled")
	}
}

func TestPostgresRetryDerivedRequeuesFailedJobWithIncrementedAttempt(t *testing.T) {
	st := &PostgresStore{writeQueue: make(chan postgresWriteJob, 1)}
	job := postgresWriteJob{label: "test derived export", run: func() error { return nil }}
	st.retryDerived(job)
	select {
	case got := <-st.writeQueue:
		if got.label != job.label || got.retry != job.retry+1 || got.run == nil {
			t.Fatalf("retry job=%+v, want same job with attempt %d", got, job.retry+1)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("derived job was not requeued after its backoff")
	}
}

func TestPostgresDerivedRetryPreservesNewerOverflow(t *testing.T) {
	for _, tc := range []struct {
		label    string
		schedule func(*PostgresStore)
	}{

		{"export public guild state", (*PostgresStore).scheduleGuildStateExport},
		{"export Guilds.txt", func(s *PostgresStore) { s.scheduleGuildExport(sampleGuild()) }},
	} {
		t.Run(tc.label, func(t *testing.T) {
			st := &PostgresStore{
				writeQueue:   make(chan postgresWriteJob, 1),
				overflowRuns: make(map[string]postgresWriteJob),
			}
			st.writeQueue <- postgresWriteJob{}
			isFileExport := tc.label == "export Guilds.txt"
			if isFileExport {
				blocked := filepath.Join(t.TempDir(), "file")
				if err := os.WriteFile(blocked, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				st.guildsTxtPath = filepath.Join(blocked, "Guilds.txt")
			}
			tc.schedule(st)
			failed, ok := st.takeOverflow()
			if !ok || failed.label != tc.label {
				t.Fatal("first export did not enter overflow")
			}
			if isFileExport {
				if err := failed.run(); err == nil {
					t.Fatal("first file export should fail")
				}
				st.guildsTxtPath = filepath.Join(t.TempDir(), "Guilds.txt")
			}
			tc.schedule(st)
			newer := st.overflowRuns[tc.label]
			// Exercise the enqueue performed when the old retry timer elapses.
			failed.retry++
			if err := st.enqueue(failed); err != nil {
				t.Fatal(err)
			}
			got, ok := st.takeOverflow()
			if !ok || got.seq <= failed.seq || got.seq != newer.seq || got.retry != 0 {
				t.Fatalf("overflow kept seq=%d retry=%d, want current seq=%d", got.seq, got.retry, newer.seq)
			}
			if isFileExport {
				if err := got.run(); err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(st.guildsTxtPath)
				if err != nil || !bytes.Equal(data, sampleGuild().GuildsTxt(0, 0)) {
					t.Fatalf("current guild artifact was not exported: %v", err)
				}
			}
		})
	}
}

package control

import (
	"context"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type recordingOverviewSource struct {
	mu   sync.Mutex
	last Query
}

func (s *recordingOverviewSource) Overview(_ context.Context, q Query) (Overview, error) {
	s.mu.Lock()
	s.last = q
	s.mu.Unlock()
	return Overview{
		Version: 1,
		AsOf:    time.Now().UTC(),
		State:   "running",
	}, nil
}

func TestAuditReproducerClientOverviewDropsOptionalQueryFilters(t *testing.T) {
	source := &recordingOverviewSource{}
	token := strings.Repeat("k", 32)
	handler, err := NewHandler(source, token)
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	srv := httptest.NewServer(handler)
	defer srv.Close()

	client, err := NewClient(srv.URL, token)
	if err != nil {
		t.Fatalf("NewClient(%q): %v", srv.URL, err)
	}

	want := Query{
		Search:   "knight",
		Offset:   50,
		MinLevel: 100,
		MaxLevel: 300,
		HasClass: true,
		Class:    2,
		GuildID:  77,
		AreaX:    2100,
		AreaY:    2110,
		Radius:   32,
	}
	if _, err := client.Overview(context.Background(), "audit-operator", want); err != nil {
		t.Fatalf("Client.Overview returned unexpected error: %v", err)
	}

	source.mu.Lock()
	got := source.last
	source.mu.Unlock()

	if got.Search != want.Search || got.Offset != want.Offset {
		t.Fatalf("Client.Overview lost base query parameters: got %+v, want Search=%q Offset=%d", got, want.Search, want.Offset)
	}
	if got != want {
		t.Fatalf("Client.Overview dropped filter fields over HTTP: got %+v, want %+v", got, want)
	}
}

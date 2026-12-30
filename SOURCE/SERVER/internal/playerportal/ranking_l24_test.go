package playerportal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type rankingProbe struct {
	*memoryBackend
	calls atomic.Int32
	read  func(context.Context, int32) ([]Character, error)
}

func (p *rankingProbe) Ranking(ctx context.Context) ([]Character, error) {
	return p.read(ctx, p.calls.Add(1))
}

func TestL24RankingFailureBursts(t *testing.T) {
	h, b := testHandler(t)
	start := time.Now().UTC()
	var tick atomic.Int64
	h.now = func() time.Time { return start.Add(time.Duration(tick.Load())) }
	backend := &rankingProbe{memoryBackend: b, read: func(ctx context.Context, n int32) ([]Character, error) {
		if n == 2 {
			return []Character{{Name: "Partial"}}, errors.New("not for public view")
		}
		return []Character{{Name: fmt.Sprintf("Rank%d", n)}}, nil
	}}
	h.cfg.Backend = backend
	for _, step := range []struct {
		elapsed time.Duration
		code    int
		calls   int32
	}{
		{0, 200, 1}, {30*time.Second - time.Nanosecond, 200, 1}, {30 * time.Second, 503, 2},
		{35*time.Second - time.Nanosecond, 503, 2}, {35 * time.Second, 200, 3},
	} {
		tick.Store(int64(step.elapsed))
		var wg sync.WaitGroup
		gate := make(chan struct{})
		for range 16 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-gate
				w := httptest.NewRecorder()
				h.ranking(w, httptest.NewRequest("GET", "/api/player/v1/ranking", nil))
				body := w.Body.String()
				want := fmt.Sprintf("Rank%d", step.calls)
				if step.code == 503 {
					want = "Ranking unavailable"
				}
				if w.Code != step.code || !strings.Contains(body, want) || strings.Contains(body, "Partial") || strings.Contains(body, "not for public view") || step.code == 503 && strings.Contains(body, "characters") {
					t.Errorf("elapsed %v status %d %s", step.elapsed, w.Code, body)
				}
			}()
		}
		close(gate)
		wg.Wait()
		if backend.calls.Load() != step.calls {
			t.Fatalf("at %v got %d backend calls", step.elapsed, backend.calls.Load())
		}
	}
}

type rankingWriter struct {
	*httptest.ResponseRecorder
	started, release chan struct{}
}

func (w *rankingWriter) WriteHeader(status int) {
	close(w.started)
	<-w.release
	w.ResponseRecorder.WriteHeader(status)
}

func TestL24BlockedRankingResponse(t *testing.T) {
	for _, failed := range []bool{true, false} {
		h, b := testHandler(t)
		b.fail = failed
		w := &rankingWriter{httptest.NewRecorder(), make(chan struct{}), make(chan struct{})}
		done := make(chan struct{})
		go func() { defer close(done); h.ranking(w, httptest.NewRequest("GET", "/", nil)) }()
		select {
		case <-w.started:
		case <-time.After(10 * time.Second):
			close(w.release)
			t.Fatal("first writer never started")
		}
		next := make(chan int, 1)
		go func() { next <- request(h, "GET", "/api/player/v1/ranking", "", nil, "").Code }()
		select {
		case status := <-next:
			if failed && status != 503 || !failed && status != 200 {
				t.Errorf("status %d", status)
			}
		case <-time.After(10 * time.Second):
			t.Error("read blocked on response writer")
		}
		close(w.release)
		<-done
	}
}

func TestL24RankingLoopbackProxy(t *testing.T) {
	h, b := testHandler(t)
	started, release := make(chan struct{}), make(chan struct{})
	backend := &rankingProbe{memoryBackend: b, read: func(ctx context.Context, n int32) ([]Character, error) {
		if n == 1 {
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return []Character{{Name: fmt.Sprintf("Entry%d", n)}}, nil
	}}
	h.cfg.Backend = backend
	var offset atomic.Int64
	now := time.Now()
	h.now = func() time.Time { return now.Add(time.Duration(offset.Load())) }
	entered, exited := make(chan struct{}, 8), make(chan struct{}, 8)
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		h.ServeHTTP(w, r)
		exited <- struct{}{}
	}))
	defer app.Close()
	u, err := url.Parse(app.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(u)
	proxy.ErrorLog = log.New(io.Discard, "", 0)
	front := httptest.NewServer(proxy)
	defer front.Close()
	client := front.Client()
	client.Timeout = 4 * time.Second
	get := func(ctx context.Context) string {
		r, err := http.NewRequestWithContext(ctx, "GET", front.URL+"/api/player/v1/ranking", nil)
		if err != nil {
			return err.Error()
		}
		r.Host = h.host
		resp, err := client.Do(r)
		if err != nil {
			return err.Error()
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return string(raw)
	}
	await := func(signal chan struct{}) {
		t.Helper()
		select {
		case <-signal:
		case <-time.After(10 * time.Second):
			t.Fatal("timed out waiting for HTTP lifecycle")
		}
	}
	for i := 0; i < 2; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); get(ctx) }()
		await(entered)
		if i == 0 {
			await(started)
		}
		cancel()
		await(done)
		await(exited)
	}
	close(release)
	for _, step := range []struct {
		elapsed time.Duration
		name    string
	}{{0, "Entry1"}, {29 * time.Second, "Entry1"}, {30 * time.Second, "Entry2"}} {
		offset.Store(int64(step.elapsed))
		if body := get(context.Background()); !strings.Contains(body, step.name) {
			t.Fatalf("elapsed %v body %s", step.elapsed, body)
		}
	}
	if backend.calls.Load() != 2 {
		t.Fatalf("backend calls %d", backend.calls.Load())
	}
}

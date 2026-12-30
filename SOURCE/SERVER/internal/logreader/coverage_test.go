package logreader

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type journalProcessStub struct {
	output   []byte
	pipeErr  error
	startErr error
	waitErr  error
	onWait   func()
	started  bool
	waited   bool
}

func (p *journalProcessStub) StdoutPipe() (io.ReadCloser, error) {
	if p.pipeErr != nil {
		return nil, p.pipeErr
	}
	return io.NopCloser(bytes.NewReader(p.output)), nil
}

func (p *journalProcessStub) Start() error {
	p.started = true
	return p.startErr
}

func (p *journalProcessStub) Wait() error {
	p.waited = true
	if p.onWait != nil {
		p.onWait()
	}
	return p.waitErr
}

func TestJournalctlReadPagesAndDecodesOutput(t *testing.T) {
	r := validRequest()
	r.Cursor = "at-cursor"
	r.Since, r.Until = time.Unix(0, 0), time.Unix(4, 0)
	output := strings.Join([]string{
		"not json",
		`{"__CURSOR":""}`,
		`{"__CURSOR":"at-cursor","__REALTIME_TIMESTAMP":"1","PRIORITY":"1","MESSAGE":"cursor row"}`,
		`{"__CURSOR":"c1","__REALTIME_TIMESTAMP":"bad","PRIORITY":"bad","MESSAGE":[72,105,300,-1]}`,
		`{"__CURSOR":"c2","__REALTIME_TIMESTAMP":"2000000","PRIORITY":"4","MESSAGE":"second"}`,
		`{"__CURSOR":"c3","__REALTIME_TIMESTAMP":"3000000","PRIORITY":"5","MESSAGE":"third"}`,
	}, "\n") + "\n"
	process := &journalProcessStub{output: []byte(output), waitErr: errors.New("killed after scan limit")}
	var gotPath string
	var gotArgs []string
	entries, more, err := (Journalctl{}).read(context.Background(), "wyd-game*.service", r, 2,
		func(_ context.Context, path string, args ...string) journalProcess {
			gotPath, gotArgs = path, args
			return process
		})
	if err != nil || !more || len(entries) != 2 {
		t.Fatalf("entries=%+v more=%t err=%v", entries, more, err)
	}
	if gotPath != "journalctl" || len(gotArgs) == 0 || gotArgs[0] != "--unit=wyd-game*.service" {
		t.Fatalf("command path/args: %q %q", gotPath, gotArgs)
	}
	if entries[0].Cursor != "c1" || entries[0].Message != "Hi" || entries[0].Priority != 0 || !entries[0].Time.Equal(time.Unix(0, 0).UTC()) {
		t.Fatalf("first entry: %+v", entries[0])
	}
	if entries[1].Cursor != "c2" || entries[1].Message != "second" || entries[1].Priority != 4 || !entries[1].Time.Equal(time.Unix(2, 0).UTC()) {
		t.Fatalf("second entry: %+v", entries[1])
	}
	if !process.started || !process.waited {
		t.Fatalf("process lifecycle: started=%t waited=%t", process.started, process.waited)
	}
}

func TestJournalctlReadProcessAndOutputFailures(t *testing.T) {
	r := validRequest()
	newStub := func(process *journalProcessStub) func(context.Context, string, ...string) journalProcess {
		return func(context.Context, string, ...string) journalProcess { return process }
	}
	t.Run("stdout pipe", func(t *testing.T) {
		want := errors.New("pipe failed")
		process := &journalProcessStub{pipeErr: want}
		_, _, err := (Journalctl{}).read(context.Background(), "unit", r, 1, newStub(process))
		if !errors.Is(err, want) || process.started {
			t.Fatalf("err=%v started=%t", err, process.started)
		}
	})
	t.Run("start", func(t *testing.T) {
		want := errors.New("start failed")
		process := &journalProcessStub{startErr: want}
		_, _, err := (Journalctl{}).read(context.Background(), "unit", r, 1, newStub(process))
		if !errors.Is(err, want) || !process.started || process.waited {
			t.Fatalf("err=%v started=%t waited=%t", err, process.started, process.waited)
		}
	})
	t.Run("scanner limit", func(t *testing.T) {
		output := append(bytes.Repeat([]byte{'x'}, 1024*1024+1), '\n')
		process := &journalProcessStub{output: output}
		_, _, err := (Journalctl{}).read(context.Background(), "unit", r, 1, newStub(process))
		if err == nil || !strings.Contains(err.Error(), "token too long") || !process.waited {
			t.Fatalf("err=%v waited=%t", err, process.waited)
		}
	})
	t.Run("cursor no longer resolves", func(t *testing.T) {
		request := r
		request.Cursor = "expired"
		process := &journalProcessStub{output: []byte(`{"__CURSOR":"nearest-older","__REALTIME_TIMESTAMP":"3000000"}`)}
		_, _, err := (Journalctl{}).read(context.Background(), "unit", request, 1, newStub(process))
		if !errors.Is(err, ErrCursorExpired) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("cursor is the last entry", func(t *testing.T) {
		request := r
		request.Cursor = "last"
		process := &journalProcessStub{output: []byte(`{"__CURSOR":"last","__REALTIME_TIMESTAMP":"3000000"}`)}
		entries, more, err := (Journalctl{}).read(context.Background(), "unit", request, 1,
			func(ctx context.Context, _ string, _ ...string) journalProcess {
				process.onWait = func() {
					if ctx.Err() != nil {
						t.Error("reader stopped the command before its natural exit")
					}
				}
				return process
			})
		if err != nil || more || len(entries) != 0 || !process.waited {
			t.Fatalf("entries=%+v more=%t err=%v waited=%t", entries, more, err, process.waited)
		}
	})
	t.Run("cancelled with a cursor", func(t *testing.T) {
		request := r
		request.Cursor = "active"
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		process := &journalProcessStub{waitErr: &exec.ExitError{}, onWait: cancel}
		_, _, err := (Journalctl{}).read(ctx, "unit", request, 1, newStub(process))
		if !errors.Is(err, context.Canceled) || !process.waited {
			t.Fatalf("err=%v waited=%t", err, process.waited)
		}
	})
	t.Run("journal exits unsuccessfully with a cursor", func(t *testing.T) {
		request := r
		request.Cursor = "active"
		want := &exec.ExitError{}
		process := &journalProcessStub{waitErr: want}
		_, _, err := (Journalctl{}).read(context.Background(), "unit", request, 1, newStub(process))
		if !errors.Is(err, want) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("journal command failed", func(t *testing.T) {
		want := errors.New("journalctl failed")
		process := &journalProcessStub{waitErr: want}
		_, _, err := (Journalctl{}).read(context.Background(), "unit", r, 1, newStub(process))
		if !errors.Is(err, want) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("real command cannot start", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing-journalctl")
		_, _, err := (Journalctl{Path: path}).Read(context.Background(), "unit", r, 1)
		if err == nil {
			t.Fatal("expected process start failure")
		}
	})
}

func TestComposeJournalSelectsOnlyKnownSources(t *testing.T) {
	for _, tc := range []struct {
		unit string
		want string
	}{
		{Sources["game"], "CONTAINER_TAG=wyd-compose-game-ch1 CONTAINER_TAG=wyd-compose-game-ch2"},
		{Sources["player"], "CONTAINER_TAG=wyd-compose-player"},
		{Sources["backup"], "--unit=wyd-backup.service"},
		{"docker.service", ""},
	} {
		t.Run(tc.unit, func(t *testing.T) {
			called := false
			_, _, err := (Journalctl{ComposeTags: true}).read(context.Background(), tc.unit, validRequest(), 1,
				func(_ context.Context, _ string, args ...string) journalProcess {
					called = true
					if got := strings.Join(args, " "); !strings.Contains(got, tc.want) ||
						(tc.unit != Sources["backup"] && strings.Contains(got, "--unit=")) {
						t.Fatalf("journal arguments = %q, want %q", got, tc.want)
					}
					return &journalProcessStub{}
				})
			if tc.want == "" {
				if err == nil || called {
					t.Fatalf("unknown source reached the journal: called=%v err=%v", called, err)
				}
			} else if err != nil || !called {
				t.Fatalf("known source did not reach the journal: called=%v err=%v", called, err)
			}
		})
	}
}

func TestJournalctlResumeWindow(t *testing.T) {
	r := validRequest()
	r.Cursor = "anchor"
	r.Since, r.Until = time.Unix(2, 0), time.Unix(4, 0)
	output := strings.Join([]string{
		`{"__CURSOR":"anchor","__REALTIME_TIMESTAMP":"5000000"}`,
		`{"__CURSOR":"too-new","__REALTIME_TIMESTAMP":"4500000"}`,
		`{"__CURSOR":"in-window","__REALTIME_TIMESTAMP":"3500000"}`,
		`{"__CURSOR":"since","__REALTIME_TIMESTAMP":"2000000"}`,
		`{"__CURSOR":"too-old","__REALTIME_TIMESTAMP":"1999999"}`,
	}, "\n")
	entries, more, err := (Journalctl{}).read(context.Background(), "unit", r, 2,
		func(ctx context.Context, _ string, _ ...string) journalProcess {
			return &journalProcessStub{output: []byte(output), waitErr: &exec.ExitError{}, onWait: func() {
				if !errors.Is(ctx.Err(), context.Canceled) {
					t.Error("reader did not stop the command at the lower bound")
				}
			}}
		})
	if err != nil || more || len(entries) != 2 || entries[0].Cursor != "in-window" || entries[1].Cursor != "since" {
		t.Fatalf("entries=%+v more=%t err=%v", entries, more, err)
	}
}

func TestRequestValidationRejectsUnknownKind(t *testing.T) {
	r := validRequest()
	r.Kind = "shell"
	if err := r.Validate(); err == nil || err.Error() != "invalid_request" {
		t.Fatalf("err=%v", err)
	}
}

func TestPeerUIDUnavailableOutsideLinux(t *testing.T) {
	if _, err := PeerUID(nil); err == nil {
		t.Fatal("expected platform limitation")
	}
}

func TestReadReceiptRejectsEmptyAndMalformedStatus(t *testing.T) {
	dir := t.TempDir()
	for name, contents := range map[string]string{
		"malformed": `{`,
		"zero time": `{"at":"0001-01-01T00:00:00Z","archive":"dump"}`,
	} {
		path := filepath.Join(dir, name+".json")
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := readReceipt(path); got != nil {
			t.Fatalf("%s: %+v", name, got)
		}
	}
	if got := readReceipt(""); got != nil {
		t.Fatalf("empty path: %+v", got)
	}
}

func TestServerHandlesMalformedRequestsAndJournalFailures(t *testing.T) {
	client := serveTest(t, &Server{Journal: &fakeJournal{}, Authorize: func(net.Conn) error { return nil }})
	if got := rawLogReaderRequest(t, client.Path, "{]"); got.Error != "invalid_request" {
		t.Fatalf("malformed request: %+v", got)
	}
	if got := rawLogReaderRequest(t, client.Path, `{"version":2,"kind":"logs"}`); got.Error != "invalid_request" {
		t.Fatalf("invalid request: %+v", got)
	}

	unavailable := serveTest(t, &Server{Journal: &fakeJournal{err: errors.New("journal down")}, Authorize: func(net.Conn) error { return nil }})
	response, err := unavailable.Do(context.Background(), validRequest())
	if err != nil || response.Error != "journal_unavailable" {
		t.Fatalf("response=%+v err=%v", response, err)
	}

	forbidden := serveTest(t, &Server{Journal: &fakeJournal{}})
	response, err = forbidden.Do(context.Background(), validRequest())
	if err != nil || response.Error != "forbidden" {
		t.Fatalf("response=%+v err=%v", response, err)
	}
}

func TestServerHandlesReplyWriteFailure(t *testing.T) {
	payload, err := json.Marshal(validRequest())
	if err != nil {
		t.Fatal(err)
	}
	conn := &writeFailConn{
		reader:   bytes.NewReader(append(payload, '\n')),
		writeErr: errors.New("peer closed"),
	}
	server := &Server{Journal: &fakeJournal{}, Authorize: func(net.Conn) error { return nil }}
	server.handle(conn)
	if conn.writes == 0 {
		t.Fatal("server did not attempt to send its response")
	}
}

type writeFailConn struct {
	reader   *bytes.Reader
	writeErr error
	writes   int
}

func (c *writeFailConn) Read(p []byte) (int, error)     { return c.reader.Read(p) }
func (c *writeFailConn) Write([]byte) (int, error)      { c.writes++; return 0, c.writeErr }
func (*writeFailConn) Close() error                     { return nil }
func (*writeFailConn) LocalAddr() net.Addr              { return &net.UnixAddr{Name: "local", Net: "unix"} }
func (*writeFailConn) RemoteAddr() net.Addr             { return &net.UnixAddr{Name: "remote", Net: "unix"} }
func (*writeFailConn) SetDeadline(time.Time) error      { return nil }
func (*writeFailConn) SetReadDeadline(time.Time) error  { return nil }
func (*writeFailConn) SetWriteDeadline(time.Time) error { return nil }

func TestServerContinuesAfterShortScanWithMoreEntries(t *testing.T) {
	journal := shortScanJournal{}
	client := serveTest(t, &Server{Journal: journal, Authorize: func(net.Conn) error { return nil }})
	response, err := client.Do(context.Background(), validRequest())
	if err != nil || len(response.Entries) != 1 || !response.Truncated || response.NextCursor != "last-scanned" {
		t.Fatalf("response=%+v err=%v", response, err)
	}
}

type shortScanJournal struct{}

func (shortScanJournal) Read(context.Context, string, Request, int) ([]Entry, bool, error) {
	return []Entry{{Cursor: "last-scanned", Message: "one"}}, true, nil
}

func TestServeRejectsConcurrentRequestAndReturnsAcceptErrors(t *testing.T) {
	journal := &blockingJournal{started: make(chan struct{}), release: make(chan struct{})}
	client := serveTest(t, &Server{Journal: journal, Authorize: func(net.Conn) error { return nil }, MaxConcurrent: 1})
	first := make(chan error, 1)
	go func() {
		response, err := client.Do(context.Background(), validRequest())
		if err == nil && response.Error != "" {
			err = errors.New(response.Error)
		}
		first <- err
	}()
	select {
	case <-journal.started:
	case <-time.After(10 * time.Second):
		close(journal.release)
		t.Fatal("first request did not enter the journal")
	}
	response, err := client.Do(context.Background(), validRequest())
	if err != nil || response.Error != "busy" {
		close(journal.release)
		t.Fatalf("response=%+v err=%v", response, err)
	}
	close(journal.release)
	select {
	case err := <-first:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("first request did not finish")
	}

	want := errors.New("accept failed")
	if err := (&Server{}).Serve(failingListener{err: want}); !errors.Is(err, want) {
		t.Fatalf("Serve err=%v", err)
	}
	if err := (&Server{}).Serve(failingListener{err: net.ErrClosed}); err != nil {
		t.Fatalf("closed listener: %v", err)
	}
}

type blockingJournal struct {
	started chan struct{}
	release chan struct{}
}

func (j *blockingJournal) Read(context.Context, string, Request, int) ([]Entry, bool, error) {
	close(j.started)
	<-j.release
	return []Entry{}, false, nil
}

type failingListener struct{ err error }

func (l failingListener) Accept() (net.Conn, error) { return nil, l.err }
func (failingListener) Close() error                { return nil }
func (failingListener) Addr() net.Addr              { return &net.UnixAddr{Name: "test", Net: "unix"} }

func TestClientRejectsMissingPathInvalidRequestAndBadResponses(t *testing.T) {
	if _, err := (Client{}).Do(context.Background(), validRequest()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("missing path err=%v", err)
	}
	if _, err := (Client{Path: "unused"}).Do(context.Background(), Request{Version: 2}); err == nil {
		t.Fatal("invalid request reached the socket")
	}
	for _, payload := range []string{"not json\n", `{"version":2}\n`} {
		path := socketTestPath(t, "reply.sock")
		listener, err := net.Listen("unix", path)
		if err != nil {
			t.Skip("unix sockets unavailable:", err)
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer listener.Close()
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			defer conn.Close()
			_, _ = readRequest(conn)
			_, _ = io.WriteString(conn, payload)
		}()
		if _, err := (Client{Path: path}).Do(context.Background(), validRequest()); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("payload %q err=%v", payload, err)
		}
		<-done
	}
}

func TestClientCancelsEstablishedUnixConnection(t *testing.T) {
	path := socketTestPath(t, "cancel.sock")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Skip("unix sockets unavailable:", err)
	}
	defer listener.Close()
	client := Client{Path: path}
	for i := 0; i < 3; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan error, 1)
		go func() {
			_, err := client.Do(ctx, validRequest())
			done <- err
		}()
		_ = listener.SetDeadline(time.Now().Add(10 * time.Second))
		peer, err := listener.AcceptUnix()
		if err != nil {
			t.Fatal(err)
		}
		defer peer.Close()
		_ = peer.SetDeadline(time.Now().Add(10 * time.Second))
		if _, err := readRequest(peer); err != nil {
			t.Fatal(err)
		}
		cancel()
		select {
		case err := <-done:
			if !errors.Is(err, ErrUnavailable) {
				t.Fatalf("cycle %d: err=%v", i, err)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("cycle %d: response read stayed blocked after cancellation", i)
		}
		if _, err := peer.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
			t.Fatalf("cycle %d: connection stayed open: %v", i, err)
		}
	}
}

type notifyWriteConn struct {
	net.Conn
	started chan struct{}
}

func (c *notifyWriteConn) Write(p []byte) (int, error) {
	close(c.started)
	return c.Conn.Write(p)
}

func TestClientCancelsBlockedRequestWrite(t *testing.T) {
	client, peer := net.Pipe()
	defer client.Close()
	defer peer.Close()
	conn := &notifyWriteConn{Conn: client, started: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := exchangeRequest(ctx, conn, validRequest())
		done <- err
	}()
	select {
	case <-conn.started:
	case <-time.After(10 * time.Second):
		t.Fatal("client did not start sending the request")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("err=%v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("request write stayed blocked after cancellation")
	}
}

func rawLogReaderRequest(t *testing.T, path, payload string) Response {
	t.Helper()
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := io.WriteString(conn, payload); err != nil {
		t.Fatal(err)
	}
	var response Response
	if err := json.NewDecoder(conn).Decode(&response); err != nil {
		t.Fatal(err)
	}
	return response
}

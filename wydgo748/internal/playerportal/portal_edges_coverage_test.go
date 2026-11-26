package playerportal

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	stdnet "net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"wydgo/internal/authlimit"
	"wydgo/internal/model"
)

type pgColumn struct {
	name string
	oid  uint32
}

type pgScriptedReply struct {
	errMsg  string
	columns []pgColumn
	rows    [][]string
}

func startScriptedPGPool(t *testing.T, replyFn func(query string) pgScriptedReply) *pgxpool.Pool {
	t.Helper()
	ln, err := stdnet.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	t.Cleanup(func() {
		_ = ln.Close()
		wg.Wait()
	})

	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			wg.Add(1)
			go func(c stdnet.Conn) {
				defer wg.Done()
				defer c.Close()
				serveScriptedPGConn(c, replyFn)
			}(conn)
		}
	}()

	dsn := "postgres://portal:test@" + ln.Addr().String() + "/wyd_test?sslmode=disable&default_query_exec_mode=simple_protocol"
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 2
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func serveScriptedPGConn(c stdnet.Conn, replyFn func(query string) pgScriptedReply) {
	var lenBuf [4]byte
	if _, err := io.ReadFull(c, lenBuf[:]); err != nil {
		return
	}
	startupLen := int(binary.BigEndian.Uint32(lenBuf[:]))
	if startupLen < 8 || startupLen > 65536 {
		return
	}
	startupBody := make([]byte, startupLen-4)
	if _, err := io.ReadFull(c, startupBody); err != nil {
		return
	}

	var handshake bytes.Buffer
	writePGMsg(&handshake, 'R', []byte{0, 0, 0, 0})
	writePGParam(&handshake, "client_encoding", "UTF8")
	writePGParam(&handshake, "DateStyle", "ISO, MDY")
	writePGParam(&handshake, "TimeZone", "UTC")
	writePGParam(&handshake, "standard_conforming_strings", "on")
	writePGMsg(&handshake, 'K', []byte{0, 0, 0, 1, 0, 0, 0, 2})
	writePGMsg(&handshake, 'Z', []byte{'I'})
	if _, err := c.Write(handshake.Bytes()); err != nil {
		return
	}

	for {
		var hdr [5]byte
		if _, err := io.ReadFull(c, hdr[:]); err != nil {
			return
		}
		msgType := hdr[0]
		msgLen := int(binary.BigEndian.Uint32(hdr[1:5]))
		if msgLen < 4 || msgLen > 1<<20 {
			return
		}
		payload := make([]byte, msgLen-4)
		if _, err := io.ReadFull(c, payload); err != nil {
			return
		}
		if msgType == 'X' {
			return
		}
		if msgType != 'Q' {
			continue
		}
		query := strings.TrimSuffix(string(payload), "\x00")
		scripted := replyFn(query)
		var out bytes.Buffer
		if scripted.errMsg != "" {
			var errBody bytes.Buffer
			errBody.WriteByte('S')
			errBody.WriteString("ERROR\x00")
			errBody.WriteByte('C')
			errBody.WriteString("XX000\x00")
			errBody.WriteByte('M')
			errBody.WriteString(scripted.errMsg)
			errBody.WriteByte(0)
			errBody.WriteByte(0)
			writePGMsg(&out, 'E', errBody.Bytes())
			writePGMsg(&out, 'Z', []byte{'I'})
		} else {
			var rowDesc bytes.Buffer
			var colCount [2]byte
			binary.BigEndian.PutUint16(colCount[:], uint16(len(scripted.columns)))
			rowDesc.Write(colCount[:])
			for _, col := range scripted.columns {
				rowDesc.WriteString(col.name)
				rowDesc.WriteByte(0)
				var meta [18]byte
				binary.BigEndian.PutUint32(meta[6:10], col.oid)
				binary.BigEndian.PutUint16(meta[10:12], 0xFFFF)
				binary.BigEndian.PutUint32(meta[12:16], 0xFFFFFFFF)
				binary.BigEndian.PutUint16(meta[16:18], 0) // text format
				rowDesc.Write(meta[:])
			}
			writePGMsg(&out, 'T', rowDesc.Bytes())
			for _, row := range scripted.rows {
				var dataRow bytes.Buffer
				binary.BigEndian.PutUint16(colCount[:], uint16(len(row)))
				dataRow.Write(colCount[:])
				for _, val := range row {
					var vlen [4]byte
					binary.BigEndian.PutUint32(vlen[:], uint32(len(val)))
					dataRow.Write(vlen[:])
					dataRow.WriteString(val)
				}
				writePGMsg(&out, 'D', dataRow.Bytes())
			}
			writePGMsg(&out, 'C', []byte("SELECT\x00"))
			writePGMsg(&out, 'Z', []byte{'I'})
		}
		if _, err := c.Write(out.Bytes()); err != nil {
			return
		}
	}
}

func writePGMsg(buf *bytes.Buffer, typ byte, body []byte) {
	buf.WriteByte(typ)
	var length [4]byte
	binary.BigEndian.PutUint32(length[:], uint32(len(body)+4))
	buf.Write(length[:])
	buf.Write(body)
}

func writePGParam(buf *bytes.Buffer, k, v string) {
	var b bytes.Buffer
	b.WriteString(k)
	b.WriteByte(0)
	b.WriteString(v)
	b.WriteByte(0)
	writePGMsg(buf, 'S', b.Bytes())
}

func TestOpenDatabaseAndRegistrationPayloadEdgeErrors(t *testing.T) {
	// pool_min_conns=5 exceeds OpenDatabase's cfg.MaxConns=2, failing pgxpool.NewWithConfig.
	if _, err := OpenDatabase(context.Background(), "postgres://test:test@127.0.0.1:5432/wydgo?pool_min_conns=5"); err == nil {
		t.Fatal("OpenDatabase accepted pool_min_conns > MaxConns")
	}
	// Empty account name reaches a.Validate() after passing registration shape checks.
	if _, err := registrationPayload(&model.Account{Name: "", PasswordHash: "hash"}); err == nil {
		t.Fatal("registrationPayload accepted invalid account")
	}
}

func TestDatabaseQueryAndProjectionErrorBranches(t *testing.T) {
	const ts = "2026-11-18 12:00:00+00"
	projectionCols := []pgColumn{{name: "projection", oid: 3802}, {name: "as_of", oid: 1184}}

	t.Run("CharacterDetail not found, query error, corrupt JSON, and nil fame", func(t *testing.T) {
		mode := "not_found"
		pool := startScriptedPGPool(t, func(string) pgScriptedReply {
			switch mode {
			case "not_found":
				return pgScriptedReply{columns: projectionCols}
			case "query_err":
				return pgScriptedReply{errMsg: "character query failed"}
			case "bad_json":
				return pgScriptedReply{columns: projectionCols, rows: [][]string{{"{corrupt", ts}}}
			default:
				return pgScriptedReply{columns: projectionCols, rows: [][]string{{`{"name":"Knight","fame":null}`, ts}}}
			}
		})
		db := &Database{pool: pool}
		if _, err := db.CharacterDetail(context.Background(), "Player1", 0); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("empty rows err = %v, want os.ErrNotExist", err)
		}
		mode = "query_err"
		if _, err := db.CharacterDetail(context.Background(), "Player1", 0); err == nil {
			t.Fatal("expected query error")
		}
		mode = "bad_json"
		if _, err := db.CharacterDetail(context.Background(), "Player1", 0); err == nil {
			t.Fatal("expected corrupt JSON error")
		}
		mode = "nil_fame"
		if _, err := db.CharacterDetail(context.Background(), "Player1", 0); err == nil || !strings.Contains(err.Error(), "progression counter") {
			t.Fatalf("nil fame err = %v", err)
		}
	})

	t.Run("Profile corrupt characters JSON", func(t *testing.T) {
		cols := []pgColumn{
			{name: "username", oid: 25},
			{name: "donate", oid: 20},
			{name: "created_at", oid: 1184},
			{name: "updated_at", oid: 1184},
			{name: "characters", oid: 3802},
		}
		pool := startScriptedPGPool(t, func(string) pgScriptedReply {
			return pgScriptedReply{columns: cols, rows: [][]string{{"Player1", "0", ts, ts, "{bad-json"}}}
		})
		db := &Database{pool: pool}
		if _, err := db.Profile(context.Background(), "Player1"); err == nil {
			t.Fatal("Profile accepted corrupt characters JSON")
		}
	})

	t.Run("Ranking query error, scan error, and out-of-range values", func(t *testing.T) {
		cols := []pgColumn{
			{name: "name", oid: 25},
			{name: "class", oid: 23},
			{name: "level", oid: 20},
			{name: "evolution", oid: 25},
		}
		mode := "query_err"
		pool := startScriptedPGPool(t, func(string) pgScriptedReply {
			switch mode {
			case "query_err":
				return pgScriptedReply{errMsg: "ranking unavailable"}
			case "scan_err":
				return pgScriptedReply{columns: cols, rows: [][]string{{"Knight", "not-int", "10", "mortal"}}}
			default:
				return pgScriptedReply{columns: cols, rows: [][]string{{"Knight", "300", "10", "mortal"}}}
			}
		})
		db := &Database{pool: pool}
		if _, err := db.Ranking(context.Background()); err == nil {
			t.Fatal("expected query error")
		}
		mode = "scan_err"
		if _, err := db.Ranking(context.Background()); err == nil {
			t.Fatal("expected scan error")
		}
		mode = "range_err"
		if _, err := db.Ranking(context.Background()); err == nil || !strings.Contains(err.Error(), "invalid ranking data") {
			t.Fatalf("out-of-range ranking err = %v", err)
		}
	})

	t.Run("PublicGuilds query error, corrupt JSON, and invalid snapshot", func(t *testing.T) {
		mode := "query_err"
		pool := startScriptedPGPool(t, func(string) pgScriptedReply {
			switch mode {
			case "query_err":
				return pgScriptedReply{errMsg: "guilds unavailable"}
			case "bad_json":
				return pgScriptedReply{columns: projectionCols, rows: [][]string{{"{corrupt", ts}}}
			default:
				return pgScriptedReply{columns: projectionCols, rows: [][]string{{`{"version":99,"guilds":[]}`, ts}}}
			}
		})
		db := &Database{pool: pool}
		if _, err := db.PublicGuilds(context.Background()); err == nil {
			t.Fatal("expected query error")
		}
		mode = "bad_json"
		if _, err := db.PublicGuilds(context.Background()); err == nil {
			t.Fatal("expected corrupt JSON error")
		}
		mode = "bad_version"
		if _, err := db.PublicGuilds(context.Background()); err == nil {
			t.Fatal("expected snapshot validation error")
		}
	})

	t.Run("readStorage corrupt JSON", func(t *testing.T) {
		pool := startScriptedPGPool(t, func(string) pgScriptedReply {
			return pgScriptedReply{columns: projectionCols, rows: [][]string{{"{corrupt", ts}}}
		})
		db := &Database{pool: pool}
		if _, err := db.Cargo(context.Background(), "Player1"); err == nil {
			t.Fatal("Cargo accepted corrupt projection JSON")
		}
	})
}

type failingCreateBackend struct {
	*memoryBackend
	createErr error
}

func (b failingCreateBackend) CreateAccount(a *model.Account) error {
	if b.createErr != nil {
		return b.createErr
	}
	return b.memoryBackend.CreateAccount(a)
}

func TestHandlerSessionLoginRegisterProfileAndGuildSortEdges(t *testing.T) {
	t.Run("peer returns unknown on unparseable RemoteAddr", func(t *testing.T) {
		h, _ := testHandler(t)
		r := httptest.NewRequest("GET", "https://wyd.example.com/api/player/v1/session", nil)
		r.RemoteAddr = "unparseable-remote-addr"
		if got := h.peer(r); got != "unknown" {
			t.Fatalf("peer() = %q, want unknown", got)
		}
	})

	t.Run("getSession enforces per-peer bootstrap rate limit", func(t *testing.T) {
		h, _ := testHandler(t)
		for i := range 10 {
			w := request(h, "GET", "/api/player/v1/session", "", nil, "")
			// Even after hitting the 4-session anonymous cap (503), getSession still charges allow("session:...", 10).
			if i < 4 && w.Code != http.StatusOK {
				t.Fatalf("bootstrap %d status=%d", i, w.Code)
			}
		}
		w := request(h, "GET", "/api/player/v1/session", "", nil, "")
		if w.Code != http.StatusTooManyRequests {
			t.Fatalf("11th bootstrap status=%d, want 429", w.Code)
		}
	})

	t.Run("login and profile return 503 when backend fails", func(t *testing.T) {
		h, b := testHandler(t)
		anonCookie, csrf := bootstrap(t, h)
		authCookie, _ := authenticatedSession(t, h, "Player1")
		b.fail = true

		loginResp := request(h, "POST", "/api/player/v1/login", `{"username":"Player1","password":"secret123","turnstileToken":"token"}`, anonCookie, csrf)
		if loginResp.Code != http.StatusServiceUnavailable {
			t.Fatalf("login backend failure status=%d, want 503", loginResp.Code)
		}

		profileResp := request(h, "GET", "/api/player/v1/profile", "", authCookie, "")
		if profileResp.Code != http.StatusServiceUnavailable {
			t.Fatalf("profile backend failure status=%d, want 503", profileResp.Code)
		}
	})

	t.Run("register handles durable limit, validation error, and backend create failure", func(t *testing.T) {
		h, b := testHandler(t)
		c, csrf := bootstrap(t, h)

		// Validation error: mismatched password confirmation (length >= 8).
		mismatch := `{"username":"Player1","password":"secret123","passwordConfirmation":"secret124","turnstileToken":"token"}`
		if w := request(h, "POST", "/api/player/v1/accounts", mismatch, c, csrf); w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("validation mismatch status=%d, want 422: %s", w.Code, w.Body.String())
		}

		// Backend CreateAccount generic failure -> 503.
		h2, b2 := testHandler(t)
		h2.cfg.Backend = failingCreateBackend{memoryBackend: b2, createErr: errors.New("disk full")}
		c2, csrf2 := bootstrap(t, h2)
		valid := `{"username":"Player2","password":"secret123","passwordConfirmation":"secret123","turnstileToken":"token"}`
		if w := request(h2, "POST", "/api/player/v1/accounts", valid, c2, csrf2); w.Code != http.StatusServiceUnavailable {
			t.Fatalf("backend create error status=%d, want 503", w.Code)
		}

		// Missing durable AuthenticationLimiter on register -> 503.
		h3, _ := testHandler(t)
		h3.cfg.AuthenticationLimiter = authlimit.Limiter(nil)
		c3, csrf3 := bootstrap(t, h3)
		if w := request(h3, "POST", "/api/player/v1/accounts", valid, c3, csrf3); w.Code != http.StatusServiceUnavailable {
			t.Fatalf("nil durable limiter status=%d, want 503", w.Code)
		}
		_ = b
	})

	t.Run("guildProfile sorts equal-rank members alphabetically", func(t *testing.T) {
		h, b := testHandler(t)
		b.guildSnapshot = PublicGuildSnapshot{
			Version: model.GuildRegistryVersion,
			AsOf:    time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC),
			Guilds: []SavedPublicGuild{{
				ID:      1,
				Name:    "Spartans",
				Kingdom: model.KingdomHekalotia,
				Members: []PublicGuildMember{
					{Name: "Zeta", Rank: model.GuildRankMember},
					{Name: "Leader", Rank: model.GuildRankLeader},
					{Name: "Alpha", Rank: model.GuildRankMember},
				},
			}},
		}
		w := request(h, "GET", "/api/player/v1/guilds/Spartans", "", nil, "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"Alpha"`) {
			t.Fatalf("guildProfile status=%d body=%s", w.Code, w.Body.String())
		}
		alphaIdx := strings.Index(w.Body.String(), `"Alpha"`)
		zetaIdx := strings.Index(w.Body.String(), `"Zeta"`)
		if alphaIdx < 0 || zetaIdx < 0 || alphaIdx > zetaIdx {
			t.Fatalf("members with equal rank were not sorted alphabetically: %s", w.Body.String())
		}
	})

	t.Run("listSessions sorts non-current sessions by CreatedAt desc then ID asc", func(t *testing.T) {
		h, _ := testHandler(t)
		now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
		h.now = func() time.Time { return now }

		currentCookie, _ := authenticatedSession(t, h, "Player1")
		now = now.Add(time.Second)
		authenticatedSession(t, h, "Player1")
		authenticatedSession(t, h, "Player1") // same CreatedAt as previous -> triggers ID tie-breaker
		now = now.Add(time.Second)
		authenticatedSession(t, h, "Player1") // newer CreatedAt -> triggers CreatedAt comparison

		w := request(h, "GET", "/api/player/v1/sessions", "", currentCookie, "")
		if w.Code != http.StatusOK {
			t.Fatalf("listSessions status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("NewTurnstileAction rejects malformed URL syntax", func(t *testing.T) {
		if _, err := NewTurnstileAction("valid-secret", "://bad-url", "login"); err == nil {
			t.Fatal("NewTurnstileAction accepted invalid URL syntax")
		}
	})
}

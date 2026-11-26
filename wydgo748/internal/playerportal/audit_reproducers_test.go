package playerportal

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"wydgo/internal/account"
)

func TestAuditReproducerLoopbackProxyMultiHopForwardedForCollapsesToLoopback(t *testing.T) {
	h, _ := testHandler(t)
	h.cfg.TrustLoopbackProxy = true

	const xff = "198.51.100.10, 203.0.113.5"
	r := httptest.NewRequest(http.MethodGet, "https://wyd.example.com/api/player/v1/session", nil)
	r.RemoteAddr = "127.0.0.1:43120"
	r.Header.Set("X-Forwarded-For", xff)

	got := h.peer(r)
	if got != "203.0.113.5" {
		t.Fatalf("h.peer(r) = %q for multi-hop X-Forwarded-For %q from loopback proxy, want %q", got, xff, "203.0.113.5")
	}
}

func TestAuditReproducerLoginSessionUpgradeFailsAt512CapacityInsteadOfReplacingCallerSlot(t *testing.T) {
	h, backend := testHandler(t)
	if _, err := account.Create(backend, "Player1", "secret123", "secret123"); err != nil {
		t.Fatal(err)
	}

	// Caller holds one valid anonymous session cookie (slot #1 of 512).
	anonCookie, csrf := bootstrap(t, h)

	// Fill the remaining 511 slots with active sessions from other accounts.
	for i := range 511 {
		authenticatedSession(t, h, fmt.Sprintf("Other%d", i))
	}
	if len(h.sessions) != 512 {
		t.Fatalf("len(h.sessions) = %d, want 512", len(h.sessions))
	}

	w := request(
		h,
		http.MethodPost,
		"/api/player/v1/login",
		`{"username":"Player1","password":"secret123","turnstileToken":"test-token"}`,
		anonCookie,
		csrf,
	)
	if w.Code != http.StatusOK {
		t.Fatalf("POST /api/player/v1/login status = %d, want 200: %s", w.Code, w.Body.String())
	}
}

func TestAuditReproducerEncodeGuildMarkRejectsCompressedOversizedPNGDimensions(t *testing.T) {
	// An 8192x8192 paletted PNG compresses under 64 KB, yet full image.Decode allocates >=64 MB.
	img := image.NewPaletted(image.Rect(0, 0, 8192, 8192), color.Palette{color.Black})
	var encoded bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&encoded, img); err != nil {
		t.Fatalf("encode 8192x8192 PNG: %v", err)
	}
	raw := encoded.Bytes()
	if len(raw) == 0 || len(raw) > maxGuildMarkInput {
		t.Fatalf("compressed 8192x8192 PNG size = %d bytes, want within (0, %d]", len(raw), maxGuildMarkInput)
	}

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := EncodeGuildMark(raw)
	runtime.ReadMemStats(&after)
	if !errors.Is(err, errGuildMarkImage) {
		t.Fatalf("EncodeGuildMark(8192x8192 PNG) err = %v, want %v", err, errGuildMarkImage)
	}
	allocated := after.TotalAlloc - before.TotalAlloc
	if allocated > 1<<20 {
		t.Fatalf("EncodeGuildMark(8192x8192 PNG) allocated %d bytes (>1 MiB) before checking header dimensions", allocated)
	}
}

func TestRecycledGuildIDDoesNotInheritOlderOrphanedMarkFile(t *testing.T) {
	h, b := testHandler(t)
	h.cfg.GuildMarkDir = t.TempDir()
	// Old dissolved guild 1 left 0001.bmp on disk at 10:00 UTC.
	markPath := filepath.Join(h.cfg.GuildMarkDir, GuildMarkFileName(1))
	if err := writeGuildMark(h.cfg.GuildMarkDir, 1, nativeMarkFixture()); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	if err := os.Chtimes(markPath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	// New guild 1 was created later at 12:00 UTC on the recycled ID.
	snap := publicGuildFixture()
	snap.Guilds[0].CreatedAt = time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	b.guildSnapshot = snap
	b.characters = map[string][]Character{"owner": {{Slot: 0, Name: "Leader"}}}
	leader, _ := authenticatedSession(t, h, "Owner")

	w := request(h, http.MethodGet, "/api/player/v1/guild", "", leader, "")
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/player/v1/guild status=%d body=%s", w.Code, w.Body.String())
	}
	if bytes.Contains(w.Body.Bytes(), []byte("b00000001.bmp")) {
		t.Fatalf("recycled guild ID 1 inherited stale mark from dissolved guild: %s", w.Body.String())
	}
	if _, err := os.Stat(markPath); !os.IsNotExist(err) {
		t.Fatalf("stale orphaned mark file was not cleaned up: err=%v", err)
	}
}

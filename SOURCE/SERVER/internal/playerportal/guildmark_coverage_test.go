package playerportal

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wydgo/internal/model"
)

type guildMarkBackend struct {
	*memoryBackend
	profileErr bool
	guildErr   bool
}

func (b guildMarkBackend) Profile(ctx context.Context, name string) (Profile, error) {
	if b.profileErr {
		return Profile{}, errors.New("private profile failure")
	}
	return b.memoryBackend.Profile(ctx, name)
}

func (b guildMarkBackend) PublicGuilds(ctx context.Context) (PublicGuildSnapshot, error) {
	if b.guildErr {
		return PublicGuildSnapshot{}, errors.New("private guild failure")
	}
	return b.memoryBackend.PublicGuilds(ctx)
}

func (b guildMarkBackend) MarkGuilds(ctx context.Context, id uint16) (PublicGuildSnapshot, error) {
	if b.guildErr {
		return PublicGuildSnapshot{}, errors.New("guild unavailable")
	}
	return b.memoryBackend.MarkGuilds(ctx, id)
}

func fixtureMarkTarget() string { return markTarget(publicGuildFixture().Guilds[0]) }
func deleteFixtureMark() string { return `{"target":"` + fixtureMarkTarget() + `"}` }

func guildMarkTestSession(t *testing.T, h *Handler, b *memoryBackend, dir string) (*http.Cookie, session) {
	t.Helper()
	h.cfg.GuildMarkDir = dir
	b.guildSnapshot = publicGuildFixture()
	b.characters = map[string][]Character{
		"owner":  {{Slot: 0, Name: "Leader"}},
		"player": {{Slot: 0, Name: "Member"}},
	}
	return authenticatedSession(t, h, "Owner")
}

func guildMarkUpload(raw []byte) string {
	return `{"target":"` + fixtureMarkTarget() + `","image":"` + base64.StdEncoding.EncodeToString(raw) + `"}`
}

func TestGuildMarkLeadershipFailureAndEmptyMembershipResponses(t *testing.T) {
	for _, test := range []struct {
		name       string
		profileErr bool
		guildErr   bool
		want       int
	}{
		{name: "profile failure", profileErr: true, want: http.StatusServiceUnavailable},
		{name: "guild snapshot failure", guildErr: true, want: http.StatusServiceUnavailable},
		{name: "no guild membership", want: http.StatusNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			h, b := testHandler(t)
			cookie, auth := guildMarkTestSession(t, h, b, t.TempDir())
			if test.name == "no guild membership" {
				b.characters["owner"] = []Character{{Slot: 0, Name: "Solo"}}
			}
			h.cfg.Backend = guildMarkBackend{memoryBackend: b, profileErr: test.profileErr, guildErr: test.guildErr}
			w := request(h, "GET", "/api/player/v1/guild", "", cookie, "")
			if w.Code != test.want {
				t.Fatalf("guild management status=%d body=%s, want %d", w.Code, w.Body.String(), test.want)
			}
			if strings.Contains(w.Body.String(), "private") {
				t.Fatalf("private backend error leaked: %s", w.Body.String())
			}
			_ = auth
		})
	}
}

func TestGuildMarkUploadHandlesAuthorizationValidationStorageAndRateLimit(t *testing.T) {
	native := nativeMarkFixture()
	t.Run("invalid JSON before authentication", func(t *testing.T) {
		h, b := testHandler(t)
		cookie, auth := guildMarkTestSession(t, h, b, t.TempDir())
		if w := request(h, "POST", "/api/player/v1/guild/mark", "{", cookie, auth.CSRF); w.Code != http.StatusBadRequest {
			t.Fatalf("invalid JSON status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("disabled and invalid base64", func(t *testing.T) {
		h, b := testHandler(t)
		cookie, auth := guildMarkTestSession(t, h, b, "")
		if w := request(h, "POST", "/api/player/v1/guild/mark", guildMarkUpload(native), cookie, auth.CSRF); w.Code != http.StatusServiceUnavailable {
			t.Fatalf("disabled upload status=%d body=%s", w.Code, w.Body.String())
		}
		h.cfg.GuildMarkDir = t.TempDir()
		if w := request(h, "POST", "/api/player/v1/guild/mark", `{"image":"%%%"}`, cookie, auth.CSRF); w.Code != http.StatusBadRequest {
			t.Fatalf("invalid base64 status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("storage failure", func(t *testing.T) {
		h, b := testHandler(t)
		blocker := filepath.Join(t.TempDir(), "not-a-directory")
		if err := os.WriteFile(blocker, []byte("file"), 0o600); err != nil {
			t.Fatal(err)
		}
		cookie, auth := guildMarkTestSession(t, h, b, blocker)
		if w := request(h, "POST", "/api/player/v1/guild/mark", guildMarkUpload(native), cookie, auth.CSRF); w.Code != http.StatusServiceUnavailable {
			t.Fatalf("failed storage status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("six successful updates per minute", func(t *testing.T) {
		h, b := testHandler(t)
		cookie, auth := guildMarkTestSession(t, h, b, t.TempDir())
		for i := 0; i < 6; i++ {
			if w := request(h, "POST", "/api/player/v1/guild/mark", guildMarkUpload(native), cookie, auth.CSRF); w.Code != http.StatusOK {
				t.Fatalf("upload %d status=%d body=%s", i+1, w.Code, w.Body.String())
			}
		}
		if w := request(h, "POST", "/api/player/v1/guild/mark", guildMarkUpload(native), cookie, auth.CSRF); w.Code != http.StatusTooManyRequests {
			t.Fatalf("seventh upload status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("unavailable guild membership", func(t *testing.T) {
		for _, test := range []struct {
			name       string
			profileErr bool
			guildErr   bool
			noGuild    bool
		}{
			{name: "profile unavailable", profileErr: true},
			{name: "guild snapshot unavailable", guildErr: true},
			{name: "account has no guild", noGuild: true},
		} {
			t.Run(test.name, func(t *testing.T) {
				h, b := testHandler(t)
				cookie, auth := guildMarkTestSession(t, h, b, t.TempDir())
				if test.noGuild {
					b.characters["owner"] = []Character{{Slot: 0, Name: "Solo"}}
				}
				h.cfg.Backend = guildMarkBackend{memoryBackend: b, profileErr: test.profileErr, guildErr: test.guildErr}
				w := request(h, "POST", "/api/player/v1/guild/mark", guildMarkUpload(native), cookie, auth.CSRF)
				if w.Code != http.StatusServiceUnavailable && w.Code != http.StatusConflict {
					t.Fatalf("upload status=%d body=%s", w.Code, w.Body.String())
				}
				if test.noGuild && w.Code != http.StatusConflict || !test.noGuild && w.Code != http.StatusServiceUnavailable {
					t.Fatalf("upload status=%d does not match membership result", w.Code)
				}
			})
		}
	})
}

func TestGuildMarkDeleteAcceptsMissingFilesAndReportsFailures(t *testing.T) {
	t.Run("invalid request", func(t *testing.T) {
		h, b := testHandler(t)
		cookie, auth := guildMarkTestSession(t, h, b, t.TempDir())
		if w := request(h, "POST", "/api/player/v1/guild/mark/delete", `{"unknown":true}`, cookie, auth.CSRF); w.Code != http.StatusBadRequest {
			t.Fatalf("invalid delete request status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("disabled", func(t *testing.T) {
		h, b := testHandler(t)
		cookie, auth := guildMarkTestSession(t, h, b, "")
		if w := request(h, "POST", "/api/player/v1/guild/mark/delete", deleteFixtureMark(), cookie, auth.CSRF); w.Code != http.StatusServiceUnavailable {
			t.Fatalf("disabled delete status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("missing mark is idempotent", func(t *testing.T) {
		h, b := testHandler(t)
		cookie, auth := guildMarkTestSession(t, h, b, t.TempDir())
		if w := request(h, "POST", "/api/player/v1/guild/mark/delete", deleteFixtureMark(), cookie, auth.CSRF); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"mark":null`) {
			t.Fatalf("missing mark delete status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("filesystem failure", func(t *testing.T) {
		h, b := testHandler(t)
		dir := t.TempDir()
		markDir := filepath.Join(dir, fixtureMarkTarget(), "0001.bmp")
		if err := os.MkdirAll(markDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(markDir, "keep.txt"), []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		cookie, auth := guildMarkTestSession(t, h, b, dir)
		if w := request(h, "POST", "/api/player/v1/guild/mark/delete", deleteFixtureMark(), cookie, auth.CSRF); w.Code != http.StatusServiceUnavailable {
			t.Fatalf("failed delete status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("member cannot delete", func(t *testing.T) {
		h, b := testHandler(t)
		guildMarkTestSession(t, h, b, t.TempDir())
		cookie, auth := authenticatedSession(t, h, "Player")
		if w := request(h, "POST", "/api/player/v1/guild/mark/delete", deleteFixtureMark(), cookie, auth.CSRF); w.Code != http.StatusForbidden {
			t.Fatalf("member delete status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("unavailable guild membership", func(t *testing.T) {
		h, b := testHandler(t)
		cookie, auth := guildMarkTestSession(t, h, b, t.TempDir())
		h.cfg.Backend = guildMarkBackend{memoryBackend: b, guildErr: true}
		if w := request(h, "POST", "/api/player/v1/guild/mark/delete", deleteFixtureMark(), cookie, auth.CSRF); w.Code != http.StatusServiceUnavailable {
			t.Fatalf("unavailable guild delete status=%d body=%s", w.Code, w.Body.String())
		}
	})
}

func TestGuildMarkMembershipPrefersLeaderAndImageEncoders(t *testing.T) {
	profile := Profile{Characters: []Character{{Name: "member"}, {Name: "LEADER"}}}
	snapshot := PublicGuildSnapshot{Guilds: []SavedPublicGuild{
		{ID: 1, Name: "First", Members: []PublicGuildMember{{Name: "Member", Rank: 0}}},
		{ID: 2, Name: "Second", Members: []PublicGuildMember{{Name: "Leader", Rank: model.GuildRankLeader}}},
	}}
	got, ok := accountGuild(profile, snapshot)
	if !ok || got.Guild.ID != 2 || got.Character != "LEADER" || got.Rank != model.GuildRankLeader {
		t.Fatalf("leader membership=%+v found=%v", got, ok)
	}
	if _, ok := accountGuild(Profile{}, snapshot); ok {
		t.Fatal("empty account profile unexpectedly belongs to a guild")
	}

	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 240, G: 120, B: 60, A: 255})
	var pngBytes, gifBytes, jpegBytes bytes.Buffer
	if err := png.Encode(&pngBytes, img); err != nil {
		t.Fatal(err)
	}
	if err := gif.Encode(&gifBytes, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpegBytes, img, nil); err != nil {
		t.Fatal(err)
	}
	for name, raw := range map[string][]byte{"PNG": pngBytes.Bytes(), "GIF": gifBytes.Bytes(), "JPEG": jpegBytes.Bytes()} {
		encoded, err := EncodeGuildMark(raw)
		if err != nil || ValidateGuildMark(encoded) != nil {
			t.Errorf("%s conversion failed validation: %v", name, err)
		}
	}
	if encoded, err := EncodeGuildMark(uncompressedBMPFixture(3, 2, 24, false)); err != nil || ValidateGuildMark(encoded) != nil {
		t.Fatalf("uncompressed BMP conversion failed: %v", err)
	}
	transparent := image.NewNRGBA(image.Rect(0, 0, 16, 12))
	var transparentPNG bytes.Buffer
	if err := png.Encode(&transparentPNG, transparent); err != nil {
		t.Fatal(err)
	}
	encoded, err := EncodeGuildMark(transparentPNG.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(encoded[54:], make([]byte, len(encoded)-54)) {
		t.Fatal("transparent pixels must become the black client background")
	}
	if _, err := EncodeGuildMark(pngFixture(t, 1025, 1, color.NRGBA{A: 255})); err == nil {
		t.Fatal("image wider than the decode limit was accepted")
	}
}

func TestGuildMarkFilesystemHelpers(t *testing.T) {
	if guildMarkInfo("", 1) != nil || guildMarkInfo(filepath.Join(t.TempDir(), "missing"), 1) != nil {
		t.Fatal("missing mark metadata should be absent")
	}
	dir := t.TempDir()
	if err := writeGuildMark(dir, 12, nativeMarkFixture()); err != nil {
		t.Fatal(err)
	}
	info := guildMarkInfo(dir, 12)
	if info["url"] != GuildMarkURL(12) || info["updatedAt"] == "" {
		t.Fatalf("stored mark metadata=%v", info)
	}
	blocker := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocker, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeGuildMark(blocker, 12, nativeMarkFixture()); err == nil {
		t.Fatal("mark write through a file path succeeded")
	}
	conflict := filepath.Join(t.TempDir(), "marks")
	if err := os.MkdirAll(filepath.Join(conflict, GuildMarkFileName(7)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(conflict, GuildMarkFileName(7), "keep.txt"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeGuildMark(conflict, 7, nativeMarkFixture()); err == nil {
		t.Fatal("mark write replaced a non-empty directory")
	}
}

type guildMarkTempFileProbe struct {
	name     string
	writeErr error
	chmodErr error
	closeErr error
	closes   int
}

func (f *guildMarkTempFileProbe) Name() string { return f.name }
func (f *guildMarkTempFileProbe) Write(data []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return len(data), nil
}
func (f *guildMarkTempFileProbe) Chmod(os.FileMode) error { return f.chmodErr }
func (f *guildMarkTempFileProbe) Close() error {
	f.closes++
	return f.closeErr
}

func TestWriteGuildMarkCleansTemporaryFileOnEachFailure(t *testing.T) {
	failure := errors.New("injected guild mark filesystem failure")
	for _, stage := range []string{"create", "write", "chmod", "close", "rename"} {
		t.Run(stage, func(t *testing.T) {
			file := &guildMarkTempFileProbe{name: "temporary-mark"}
			switch stage {
			case "write":
				file.writeErr = failure
			case "chmod":
				file.chmodErr = failure
			case "close":
				file.closeErr = failure
			}
			removed, renamed := false, false
			ops := guildMarkFileOps{
				createTemp: func(dir, pattern string) (guildMarkTempFile, error) {
					if dir != "marks" || pattern != ".mark-*" {
						t.Fatalf("unexpected temporary file request: dir=%q pattern=%q", dir, pattern)
					}
					if stage == "create" {
						return nil, failure
					}
					return file, nil
				},
				remove: func(name string) error {
					if name != file.name {
						t.Fatalf("cleanup path=%q, want %q", name, file.name)
					}
					removed = true
					return nil
				},
				rename: func(old, new string) error {
					renamed = true
					if old != file.name || new != filepath.Join("marks", GuildMarkFileName(12)) {
						t.Fatalf("rename paths=%q -> %q", old, new)
					}
					return failure
				},
			}

			err := writeGuildMarkWithOps("marks", 12, nativeMarkFixture(), ops)
			if !errors.Is(err, failure) {
				t.Fatalf("writeGuildMark error=%v, want injected failure", err)
			}
			if removed != (stage != "create") || renamed != (stage == "rename") {
				t.Fatalf("cleanup=%v rename=%v for failure at %s", removed, renamed, stage)
			}
			wantCloses := 0
			if stage == "write" || stage == "chmod" || stage == "close" || stage == "rename" {
				wantCloses = 1
			}
			if file.closes != wantCloses {
				t.Fatalf("temporary file close calls=%d, want %d", file.closes, wantCloses)
			}
		})
	}
}

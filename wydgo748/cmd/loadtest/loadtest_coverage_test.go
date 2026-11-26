package main

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wydgo/internal/loadtest"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func TestValidateLoadtestLocationsChecksGroupCountsEntriesAndTileSpread(t *testing.T) {
	if err := validateLoadtestLocations(nil, 8, 0); err != nil {
		t.Fatalf("disabled location grouping failed validation: %v", err)
	}
	valid := []loadtest.LocationReport{
		{Group: 1, Address: "127.0.0.1:8281", Entered: 2, MinX: 100, MinY: 200, MaxX: 116, MaxY: 216},
		{Group: 2, Address: "127.0.0.1:8281", Entered: 2, MinX: 300, MinY: 400, MaxX: 304, MaxY: 408},
	}
	if err := validateLoadtestLocations(valid, 4, 2); err != nil {
		t.Fatalf("valid location groups failed validation: %v", err)
	}

	for _, tc := range []struct {
		name      string
		locations []loadtest.LocationReport
		bots      int
		size      int
		want      string
	}{
		{
			name:      "missing location group",
			locations: valid[:1],
			bots:      4,
			size:      2,
			want:      "expected 2 spawn locations, observed 1",
		},
		{
			name:      "incomplete group admission",
			locations: []loadtest.LocationReport{{Group: 1, Entered: 1, MinX: 100, MaxX: 100, MinY: 100, MaxY: 100}},
			bots:      2,
			size:      2,
			want:      "spawn group 1: entered=1/2",
		},
		{
			name:      "horizontal spread exceeds radius",
			locations: []loadtest.LocationReport{{Group: 1, Entered: 2, MinX: 100, MaxX: 117, MinY: 200, MaxY: 205}},
			bots:      2,
			size:      2,
			want:      "spread=17 tiles",
		},
		{
			name:      "vertical spread exceeds radius",
			locations: []loadtest.LocationReport{{Group: 1, Entered: 2, MinX: 100, MaxX: 105, MinY: 200, MaxY: 220}},
			bots:      2,
			size:      2,
			want:      "spread=20 tiles",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateLoadtestLocations(tc.locations, tc.bots, tc.size)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("validateLoadtestLocations error=%v, want %q", err, tc.want)
			}
		})
	}
}

func TestBuildTemplateSourceAccountReportsReadDecodeAndMissingClassFailures(t *testing.T) {
	if _, err := buildTemplateSourceAccount("loadseed", "BotLoad1", "unused.json", -1); err == nil ||
		!strings.Contains(err.Error(), "template-class must be between 0 and 3") {
		t.Fatalf("negative class error=%v", err)
	}

	missingPath := filepath.Join(t.TempDir(), "missing-templates.json")
	if _, err := buildTemplateSourceAccount("loadseed", "BotLoad1", missingPath, 0); err == nil ||
		!strings.Contains(err.Error(), "read character template") {
		t.Fatalf("missing template file error=%v", err)
	}

	badJSONPath := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(badJSONPath, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := buildTemplateSourceAccount("loadseed", "BotLoad1", badJSONPath, 0); err == nil ||
		!strings.Contains(err.Error(), "decode character template") {
		t.Fatalf("corrupt template JSON error=%v", err)
	}

	partialPath := filepath.Join(t.TempDir(), "partial.json")
	content := `{"spawn":{"x":2100,"y":2100},"classes":[{"name":"TK","class":0,"score":{"version":2,"level":0,"maxHP":80,"maxMP":45,"curHP":80,"curMP":45},"equip":{}}]}`
	if err := os.WriteFile(partialPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := buildTemplateSourceAccount("loadseed", "BotLoad1", partialPath, 2); err == nil ||
		!strings.Contains(err.Error(), "character template class 2 is missing") {
		t.Fatalf("missing template class error=%v", err)
	}
}

func TestResolveLoadtestDataPathClientIntegrityAndGroundMaskErrors(t *testing.T) {
	absPath := filepath.Join(t.TempDir(), "HeightMap.dat")
	if got := resolveLoadtestDataPath(absPath); got != absPath {
		t.Fatalf("absolute path changed to %q", got)
	}
	if got := resolveLoadtestDataPath("custom/HeightMap.dat"); got != "custom/HeightMap.dat" {
		t.Fatalf("non-data relative path changed to %q", got)
	}
	if got := resolveLoadtestDataPath("data/missing/nonexistent.dat"); got != "data/missing/nonexistent.dat" {
		t.Fatalf("missing data path changed to %q", got)
	}

	t.Run("prefers local data directory when present", func(t *testing.T) {
		workDir := t.TempDir()
		localData := filepath.Join(workDir, "data", "custom")
		if err := os.MkdirAll(localData, 0o755); err != nil {
			t.Fatal(err)
		}
		localFile := filepath.Join(localData, "probe.dat")
		if err := os.WriteFile(localFile, []byte("ok"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Chdir(workDir)
		if got := resolveLoadtestDataPath("data/custom/probe.dat"); got != "data/custom/probe.dat" {
			t.Fatalf("local data path=%q, want data/custom/probe.dat", got)
		}
	})

	if _, err := loadLoadtestClientIntegrity(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatal("missing absolute client integrity path was accepted")
	}
	badIntegrity := filepath.Join(t.TempDir(), "bad-integrity.json")
	if err := os.WriteFile(badIntegrity, []byte("{invalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadLoadtestClientIntegrity(badIntegrity); err == nil {
		t.Fatal("corrupt client integrity file was accepted")
	}
	if _, err := loadLoadtestClientIntegrity("data/config/missing_integrity_manifest.json"); err == nil {
		t.Fatal("missing relative client integrity path was accepted")
	}

	missingCatalog := filepath.Join(t.TempDir(), "missing.csv")
	if _, err := loadLoadtestGroundMasks(missingCatalog, missingCatalog, missingCatalog, missingCatalog); err == nil {
		t.Fatal("missing item catalog was accepted by loadLoadtestGroundMasks")
	}
}

func TestRunLoadtestRejectsAdditionalFlagAndAssetConfigurations(t *testing.T) {
	missingFile := filepath.Join(t.TempDir(), "missing.file")
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{
			name: "negative location size",
			args: []string{"-location-size=-1"},
			want: "location-size must be zero or divide bots",
		},
		{
			name: "location size above maximum",
			args: []string{"-bots=32", "-location-size=17"},
			want: "location-size must be zero or divide bots",
		},
		{
			name: "location size does not divide bots",
			args: []string{"-bots=5", "-location-size=2"},
			want: "location-size must be zero or divide bots",
		},
		{
			name: "location size splits player cohort",
			args: []string{"-bots=6", "-windows-per-player=4", "-location-size=3"},
			want: "location-size must be zero or divide bots",
		},
		{
			name: "unknown combat profile",
			args: []string{"-combat-profile=archer"},
			want: "foema combat profile requires provisioning",
		},
		{
			name: "foema profile with fixed skill",
			args: []string{"-combat-profile=foema", "-template-source", "-template-class=1", "-provision", "-skill=0"},
			want: "foema combat profile requires provisioning",
		},
		{
			name: "grouped locations require loopback server",
			args: []string{"-bots=2", "-location-size=2", "-server=192.0.2.1:8281"},
			want: "grouped locations and combat profiles require literal loopback addresses",
		},
		{
			name: "source IP base overflows IPv4",
			args: []string{"-bots=2", "-source-ip-base=255.255.255.255"},
			want: "source-ip-base range exceeds IPv4 address space",
		},
		{
			name: "nonpositive attack interval",
			args: []string{"-attack-interval=0s"},
			want: "attack-interval must be positive",
		},
		{
			name: "route max steps below minimum",
			args: []string{"-route-max-steps=0"},
			want: "route-max-steps must be between 1 and 24",
		},
		{
			name: "route max steps above maximum",
			args: []string{"-route-max-steps=25"},
			want: "route-max-steps must be between 1 and 24",
		},
		{
			name: "missing ground mask catalog",
			args: []string{"-items=" + missingFile},
			want: "load ground collision masks for load test movement",
		},
		{
			name: "missing client integrity manifest",
			args: []string{"-client-integrity=" + missingFile},
			want: "load client integrity probes for load test",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append(loadtestTerrainArgs(t), tc.args...)
			err := runLoadtest(args)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("runLoadtest(%s) error=%v, want %q", tc.name, err, tc.want)
			}
		})
	}
}

func TestSeedTemplateSourceAndRunLoadtestEndToEnd(t *testing.T) {
	databaseURL := os.Getenv("WYD_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("requires the isolated PostgreSQL test database")
	}

	templatePath := filepath.Join(t.TempDir(), "characters.json")
	templateJSON := `{"spawn":{"x":2100,"y":2100},"classes":[` +
		`{"name":"TK","class":0,"score":{"version":2,"level":0,"maxHP":80,"maxMP":45,"curHP":80,"curMP":45},"equip":{}},` +
		`{"name":"FM","class":1,"score":{"version":2,"level":0,"maxHP":75,"maxMP":65,"curHP":75,"curMP":65},"equip":{}}` +
		`]}`
	if err := os.WriteFile(templatePath, []byte(templateJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	closedStore, err := store.NewPostgresReadOnlyStore(ctx, store.PostgresConfig{URL: databaseURL, MaxConns: 2})
	if err != nil {
		t.Fatal("open read-only store for closed-pool test")
	}
	closedStore.Close()
	if err := seedTemplateSource(closedStore, "botclosed9999", "BotLoad1", templatePath, 0); err == nil {
		t.Fatal("closed store succeeded in seedTemplateSource")
	}

	roStore, err := store.NewPostgresReadOnlyStore(ctx, store.PostgresConfig{URL: databaseURL, MaxConns: 2})
	if err != nil {
		t.Fatal("open read-only store")
	}
	defer roStore.Close()

	seedPrefix := uniqueLoadtestTestPrefix()
	targetPrefix := uniqueLoadtestTestPrefix()
	for targetPrefix == seedPrefix {
		targetPrefix = uniqueLoadtestTestPrefix()
	}

	if err := seedTemplateSource(roStore, seedPrefix+"9997", "BotLoad1", filepath.Join(t.TempDir(), "missing.json"), 0); err == nil ||
		!strings.Contains(err.Error(), "read character template") {
		t.Fatalf("missing template error=%v", err)
	}
	if err := seedTemplateSource(roStore, seedPrefix+"9997", "BotLoad1", templatePath, 0); err == nil ||
		!strings.Contains(err.Error(), "create synthetic source account") {
		t.Fatalf("read-only create error=%v", err)
	}

	rwStore, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: databaseURL, MaxConns: 4})
	if err != nil {
		t.Fatal("open writable test store")
	}
	t.Cleanup(func() {
		cleanup, openErr := store.NewPostgresStore(context.Background(), store.PostgresConfig{URL: databaseURL, MaxConns: 4})
		if openErr != nil {
			t.Errorf("open cleanup store: %v", openErr)
			return
		}
		defer cleanup.Close()
		for _, prefix := range []string{seedPrefix, targetPrefix} {
			if _, resetErr := cleanup.ResetLoadtestAccounts(context.Background(), prefix); resetErr != nil {
				t.Errorf("cleanup prefix %q: %v", prefix, resetErr)
			}
		}
	})

	directSeedAccount := seedPrefix + "9998"
	if err := seedTemplateSource(rwStore, directSeedAccount, "BotLoad1", templatePath, 1); err != nil {
		rwStore.Close()
		t.Fatalf("seed synthetic source: %v", err)
	}
	if err := seedTemplateSource(rwStore, directSeedAccount, "BotLoad1", filepath.Join(t.TempDir(), "unused-on-existing.json"), 1); err != nil {
		rwStore.Close()
		t.Fatalf("idempotent seed synthetic source: %v", err)
	}
	if _, err := rwStore.ResetLoadtestAccounts(ctx, seedPrefix); err != nil {
		rwStore.Close()
		t.Fatalf("reset direct seed prefix before end-to-end run: %v", err)
	}
	rwStore.Close()

	parsed, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal("parse test database URL")
	}
	query := parsed.Query()
	query.Set("application_name", "wyd-loadtest-template-conflict")
	parsed.RawQuery = query.Encode()

	t.Setenv("WYD_TEST_LOAD_TARGET", databaseURL)
	t.Setenv("WYD_TEST_LOAD_SOURCE", parsed.String())
	t.Setenv("WYD_TEST_LOAD_PASSWORD", "BotLoad1")

	conflictArgs := append(loadtestTerrainArgs(t),
		"-database-url-env=WYD_TEST_LOAD_TARGET",
		"-source-database-url-env=WYD_TEST_LOAD_SOURCE",
		"-bot-password-env=WYD_TEST_LOAD_PASSWORD",
		"-template-source", "-provision-only")
	if err := runLoadtest(conflictArgs); err == nil ||
		!strings.Contains(err.Error(), "template-source cannot be combined with a separate source database") {
		t.Fatalf("separate source conflict error=%v", err)
	}

	missingSeedArgs := append(loadtestTerrainArgs(t),
		"-database-url-env=WYD_TEST_LOAD_TARGET",
		"-bot-password-env=WYD_TEST_LOAD_PASSWORD",
		"-source-account="+seedPrefix+"9996",
		"-template-source",
		"-template-path="+filepath.Join(t.TempDir(), "missing.json"),
		"-provision-only")
	if err := runLoadtest(missingSeedArgs); err == nil ||
		!strings.Contains(err.Error(), "seed synthetic load-test source") {
		t.Fatalf("seed failure error=%v", err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	serverDone := make(chan error, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			serverDone <- acceptErr
			return
		}
		defer conn.Close()
		var init [4]byte
		if _, readErr := io.ReadFull(conn, init[:]); readErr != nil {
			serverDone <- readErr
			return
		}
		if binary.LittleEndian.Uint32(init[:]) != uint32(wire.InitCode) {
			serverDone <- errors.New("unexpected InitCode")
			return
		}
		if _, ok, readErr := wire.ReadPacket(conn); readErr != nil || !ok {
			serverDone <- errors.New("invalid login packet")
			return
		}
		charList := wire.Build(wire.OpCharList, wire.SceneCharList, 12)
		wire.FinishPacket(charList, 1)
		if _, writeErr := conn.Write(charList); writeErr != nil {
			serverDone <- writeErr
			return
		}
		if _, ok, readErr := wire.ReadPacket(conn); readErr != nil || !ok {
			serverDone <- errors.New("invalid character selection packet")
			return
		}
		enter := wire.Build(wire.OpEnterWorld, 7, 16)
		binary.LittleEndian.PutUint16(enter[12:14], 2100)
		binary.LittleEndian.PutUint16(enter[14:16], 2100)
		wire.FinishPacket(enter, 1)
		if _, writeErr := conn.Write(enter); writeErr != nil {
			serverDone <- writeErr
			return
		}
		_, _ = io.Copy(io.Discard, conn)
		serverDone <- nil
	}()

	runArgs := append(loadtestTerrainArgs(t),
		"-database-url-env=WYD_TEST_LOAD_TARGET",
		"-bot-password-env=WYD_TEST_LOAD_PASSWORD",
		"-server="+listener.Addr().String(),
		"-source-account="+seedPrefix+"9999",
		"-source-slot=0",
		"-account-prefix="+targetPrefix,
		"-character-prefix=Seed",
		"-template-source",
		"-template-path="+templatePath,
		"-template-class=1",
		"-provision",
		"-bots=1",
		"-location-size=1",
		"-ramp=1ms",
		"-duration=50ms",
	)
	if err := runLoadtest(runArgs); err != nil {
		t.Fatalf("end-to-end runLoadtest failed: %v", err)
	}
	if err := <-serverDone; err != nil && !errors.Is(err, net.ErrClosed) {
		t.Fatalf("loopback server error: %v", err)
	}
}

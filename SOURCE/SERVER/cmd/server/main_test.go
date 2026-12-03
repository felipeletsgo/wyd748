package main

import (
	"context"
	"encoding/json"
	"flag"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/data"
	"wydgo/internal/model"
)

func TestServerMainUsesParsedConfig(t *testing.T) {
	root := t.TempDir()
	const defaultConfig = "data/config/server.txt"
	const customConfig = "selected.txt"
	if err := os.MkdirAll(filepath.Join(root, "data", "config"), 0o700); err != nil {
		t.Fatal(err)
	}
	for path, npcPath := range map[string]string{defaultConfig: "default-npcs", customConfig: "selected-npcs"} {
		if err := os.WriteFile(filepath.Join(root, path), []byte("npcs="+npcPath+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "default", want: "load NPCs (default-npcs)"},
		{name: "short separate", args: []string{"-config", customConfig}, want: "load NPCs (selected-npcs)"},
		{name: "long separate", args: []string{"--config", customConfig}, want: "load NPCs (selected-npcs)"},
		{name: "short equals", args: []string{"-config=" + customConfig}, want: "load NPCs (selected-npcs)"},
		{name: "long equals", args: []string{"--config=" + customConfig}, want: "load NPCs (selected-npcs)"},
		{name: "last config wins", args: []string{"-config=missing.txt", "--config", customConfig}, want: "load NPCs (selected-npcs)"},
		{name: "repeated with override", args: []string{"-config=missing.txt", "-npcs", "override-npcs", "--config=" + customConfig}, want: "load NPCs (override-npcs)"},
		{name: "after terminator", args: []string{"--", "-config=" + customConfig}, want: "load NPCs (default-npcs)"},
		{name: "after positional", args: []string{"positional", "-config=" + customConfig}, want: "load NPCs (default-npcs)"},
		{name: "missing value", args: []string{"-config"}, want: "flag needs an argument: -config"},
		{name: "flag syntax before configuration", args: []string{"-config=missing.txt", "-unknown"}, want: "flag provided but not defined: -unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestServerMainHelperProcess$")
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "WYD_SERVER_MAIN_HELPER=1", "WYD_SERVER_MAIN_CONFIG=",
				"WYD_SERVER_MAIN_ARGS="+strings.Join(tt.args, "\x1f"))
			output, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(output), tt.want) {
				t.Fatalf("want %q: err=%v output=%s", tt.want, err, output)
			}
		})
	}
}

func TestGeneratorExtraDisabledByDefault(t *testing.T) {
	if defaultGeneratorExtraPath != "" {
		t.Fatalf("gener-extra default=%q; test fixtures must require opt-in", defaultGeneratorExtraPath)
	}
}

func TestChannelProcessSelectsStandaloneOrConfiguredChannel(t *testing.T) {
	if got := channelProcess(data.ServerConfig{}); got != 0 {
		t.Fatalf("standalone process channel=%d, want zero", got)
	}
	cfg := data.ServerConfig{ChannelID: 3, ChannelPeers: []byte{1, 2}}
	if got := channelProcess(cfg); got != 3 {
		t.Fatalf("channel process=%d, want configured channel 3", got)
	}
}

func TestServerMainRejectsMissingConfiguration(t *testing.T) {
	config := filepath.Join(t.TempDir(), "missing-server-config.txt")
	cmd := exec.Command(os.Args[0], "-test.run=^TestServerMainHelperProcess$")
	cmd.Env = append(os.Environ(), "WYD_SERVER_MAIN_HELPER=1", "WYD_SERVER_MAIN_CONFIG="+config)
	output, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), filepath.Base(config)) {
		t.Fatalf("server continued without configuration: err=%v output=%s", err, output)
	}
}

func TestServerMainRejectsUnsafeListenerOverrides(t *testing.T) {
	config, err := filepath.Abs(filepath.Join("..", "..", "data", "config", "server.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{name: "public diagnostics", args: []string{"-debug_address", "0.0.0.0:6060"}, want: "debug_address"},
		{name: "public control listener", args: []string{"-control-address", "0.0.0.0:9090"}, want: "control-address requires literal loopback"},
		{name: "control listener without token", args: []string{"-control-address", "127.0.0.1:9090"}, want: "control-address requires literal loopback"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestServerMainHelperProcess$")
			cmd.Env = append(os.Environ(), "WYD_SERVER_MAIN_HELPER=1",
				"WYD_SERVER_MAIN_CONFIG="+config,
				"WYD_SERVER_MAIN_ARGS="+strings.Join(tc.args, "\x1f"))
			output, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(output), tc.want) {
				t.Fatalf("server accepted unsafe %s override: err=%v output=%s", tc.name, err, output)
			}
		})
	}
}

func TestServerMainRejectsOccupiedControlListener(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	config, err := filepath.Abs(filepath.Join("..", "..", "data", "config", "server.txt"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestServerMainHelperProcess$")
	cmd.Env = append(os.Environ(), "WYD_SERVER_MAIN_HELPER=1",
		"WYD_SERVER_MAIN_CONFIG="+config,
		"WYD_SERVER_MAIN_ARGS="+strings.Join([]string{"-control-address", listener.Addr().String()}, "\x1f"),
		"WYD_CONTROL_TOKEN=0123456789abcdef0123456789abcdef")
	output, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "could not open the private control listener") {
		t.Fatalf("server accepted occupied control address: err=%v output=%s", err, output)
	}
}

func TestServerMainGroupedSpawnsUseEffectiveListeners(t *testing.T) {
	for _, tc := range []struct {
		name, primary, second, override, want string
	}{
		{name: "overridden primary", primary: "127.0.0.1:8281", second: "127.0.0.1:8282", override: "0.0.0.0:8281", want: "grouped load-test spawns require loopback game listeners"},
		{name: "configured secondary", primary: "127.0.0.1:8281", second: "0.0.0.0:8282", want: "grouped load-test spawns require loopback game listeners"},
		{name: "valid pair", primary: "127.0.0.1:8281", second: "127.0.0.1:8282", override: "[::1]:8281", want: "load NPCs (missing-npcs)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			config := filepath.Join(root, "server.txt")
			contents := "npcs=missing-npcs\nloadtest_account_prefix=bota\nloadtest_spawn=2100,2100\nloadtest_spawn_group_size=4\n" +
				"listen_address=" + tc.primary + "\nchannel2_enabled=true\nchannel2_address=" + tc.second + "\n"
			if err := os.WriteFile(config, []byte(contents), 0o600); err != nil {
				t.Fatal(err)
			}
			var extra string
			if tc.override != "" {
				extra = "-addr=" + tc.override
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestServerMainHelperProcess$")
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "WYD_SERVER_MAIN_HELPER=1", "WYD_SERVER_MAIN_CONFIG="+config, "WYD_SERVER_MAIN_ARGS="+extra)
			output, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(output), tc.want) {
				t.Fatalf("want %q: err=%v output=%s", tc.want, err, output)
			}
		})
	}
}

func TestServerMainRejectsInvalidCandidateBeforeFencing(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, failure := range []string{"secondary listener", "invalid NPC roles"} {
		t.Run(failure, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			previous := openIncumbentGameBackend(t)
			occupied, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer occupied.Close()
			primary := reserveServerTestAddress(t)
			config := "database_url_env=WYD_TEST_POSTGRES_URL\nlisten_address=" + primary + "\n"
			var extra, want string
			switch failure {
			case "secondary listener":
				config += "channel2_enabled=true\nchannel2_address=" + occupied.Addr().String() + "\n"
				want = "bind channel 2"
			case "invalid NPC roles":
				roles := filepath.Join(t.TempDir(), "npc-roles.json")
				if err := os.WriteFile(roles, []byte(`{}`), 0o600); err != nil {
					t.Fatal(err)
				}
				extra = "-npc-roles=" + roles
				want = "NPC roles: hellGateMage has an invalid template reference"
			}
			configPath := filepath.Join(t.TempDir(), "candidate.txt")
			if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestServerMainHelperProcess$")
			cmd.Dir = repoRoot
			cmd.Env = append(os.Environ(), "WYD_SERVER_MAIN_HELPER=1", "WYD_SERVER_MAIN_CONFIG="+configPath, "WYD_SERVER_MAIN_ARGS="+extra)
			output, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(output), want) {
				t.Fatalf("want %q: err=%v output=%s", want, err, output)
			}
			if _, err := previous.Exec(ctx, "SELECT 1"); err != nil {
				t.Fatalf("candidate ended the incumbent PostgreSQL connection: %v", err)
			}
			reopened, err := net.Listen("tcp", primary)
			if err != nil {
				t.Fatalf("failed candidate retained the primary listener: %v", err)
			}
			reopened.Close()
		})
	}
}

func openIncumbentGameBackend(t *testing.T) *pgx.Conn {
	t.Helper()
	databaseURL := os.Getenv("WYD_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated database")
	}
	config, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal("invalid test PostgreSQL configuration")
	}
	config.RuntimeParams["application_name"] = "wydgo-game/abcdefabcdefabcd"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	previous, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		t.Fatalf("connect incumbent test backend: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = previous.Close(ctx)
	})
	return previous
}

func TestServerMainStopsAtInvalidRequiredDataInputs(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	invalidJSON := filepath.Join(t.TempDir(), "invalid.json")
	if err := os.WriteFile(invalidJSON, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	invalidBosses := t.TempDir()
	if err := os.WriteFile(filepath.Join(invalidBosses, "broken.lua"), []byte("return {"), 0o600); err != nil {
		t.Fatal(err)
	}
	validNPCBytes, err := os.ReadFile(filepath.Join("..", "..", "data", "npcs", "AkeMerchant.json"))
	if err != nil {
		t.Fatal(err)
	}
	var invalidNPC model.NPCDef
	if err := json.Unmarshal(validNPCBytes, &invalidNPC); err != nil {
		t.Fatal(err)
	}
	if len(invalidNPC.Vende) == 0 {
		t.Fatal("NPC fixture has no shop stock to invalidate")
	}
	invalidNPC.Vende[0].Index = model.ItemListSize - 1
	invalidNPCBytes, err := json.Marshal(invalidNPC)
	if err != nil {
		t.Fatal(err)
	}
	invalidNPCPath := filepath.Join(t.TempDir(), "unsupported-npc-item.json")
	if err := os.WriteFile(invalidNPCPath, invalidNPCBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	invalidColosseumGenerators := t.TempDir()
	instanceGeneratorSource := filepath.Join("..", "..", "data", "spawns", "instances")
	instanceGeneratorFiles, err := os.ReadDir(instanceGeneratorSource)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range instanceGeneratorFiles {
		if entry.IsDir() {
			continue
		}
		contents, err := os.ReadFile(filepath.Join(instanceGeneratorSource, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if entry.Name() == "ColiseuN.txt" {
			contents = []byte("invalid generator record\n")
		}
		if err := os.WriteFile(filepath.Join(invalidColosseumGenerators, entry.Name()), contents, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, config, want string
		key, value         string
		args, env          []string
	}{
		{name: "NPC directory", key: "npcs", value: "missing", want: "load NPCs"},
		{name: "NPC references unsupported catalog item", key: "npcs", value: invalidNPCPath, want: "validate NPC items"},
		{name: "base generators", key: "npcgener", value: "missing", want: "load NPCGener"},
		{name: "additional generators", key: "npcgener", value: "data/spawns/NPCGener.txt",
			args: []string{"-gener-extra", "missing"}, want: "load additional NPCGener"},
		{name: "teleports", key: "teleports", value: "missing", want: "load teleports"},
		{name: "network admission", key: "network_admission", value: "missing", want: "load network admission"},
		{name: "client integrity", key: "client_integrity", value: "missing", want: "load client integrity"},
		{name: "server messages", key: "language_dir", value: "missing", want: "load server messages"},
		{name: "item list", key: "items", value: "missing", want: "load catalog"},
		{name: "item names", key: "itemnames", value: "missing", want: "load catalog"},
		{name: "item effects", key: "itemeffects", value: "missing", want: "load catalog"},
		{name: "skills", key: "skills", value: "missing", want: "load catalog"},
		{name: "drop rates", key: "droprates", value: "missing", want: "load drop rates"},
		{name: "volatile items", key: "volatiles", value: "missing", want: "load volatile items/instances"},
		{name: "instance definitions", key: "instances", value: "missing", want: "load volatile items/instances"},
		{name: "Repliction", key: "repliction", value: "missing", want: "load Repliction"},
		{name: "mounts", key: "mounts", value: invalidJSON, want: "load mounts"},
		{name: "character templates", key: "character_templates", value: "missing", want: "load character templates"},
		{name: "height map", key: "heightmap", value: "missing", want: "load terrain"},
		{name: "attribute map", key: "attributemap", value: "missing", want: "load terrain"},
		{name: "quests", key: "quests", value: invalidJSON, want: "load quests"},
		{name: "quest zones", key: "quest_zones", value: invalidJSON, want: "load quest zones"},
		{name: "boss catalog", key: "boss", value: invalidBosses, want: "load bosses"},
		{name: "corrupted crystal", args: []string{"-corrupted_crystal", invalidJSON}, want: "load corrupted crystal"},
		{name: "Colosseum generators", config: "colosseum_enabled=true\ninstance_generators=" + invalidColosseumGenerators + "\n", want: "load Colosseum"},
		{name: "Colosseum enabled startup", config: "colosseum_enabled=true\ndatabase_driver=postgres\ndatabase_url_env=WYD_TEST_EMPTY_DATABASE_URL\n",
			env: []string{"WYD_TEST_EMPTY_DATABASE_URL="}, want: "is empty"},
		{name: "initial world items", key: "init_items", value: "missing", want: "load world objects"},
		{name: "database URL missing", config: "database_driver=postgres\ndatabase_url_env=WYD_TEST_EMPTY_DATABASE_URL\n",
			env: []string{"WYD_TEST_EMPTY_DATABASE_URL="}, want: "is empty"},
		{name: "database URL invalid", config: "database_driver=postgres\ndatabase_url=invalid://database\n", want: "open PostgreSQL"},
		{name: "additional generators load successfully before database startup",
			config: "database_driver=postgres\ndatabase_url=invalid://database\n",
			args:   []string{"-gener-extra", "data/spawns/NPCGener.txt"}, want: "open PostgreSQL"},
		{name: "valid diagnostics override reaches database startup",
			config: "database_driver=postgres\ndatabase_url=invalid://database\n",
			args:   []string{"-debug_address", "127.0.0.1:6060"}, want: "open PostgreSQL"},
		{name: "private control listener binds with a valid token before database startup",
			config: "database_driver=postgres\ndatabase_url=invalid://database\n",
			args:   []string{"-control-address", "127.0.0.1:0"},
			env:    []string{"WYD_CONTROL_TOKEN=0123456789abcdef0123456789abcdef"}, want: "open PostgreSQL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string(nil), tc.args...)
			for i := 0; i+1 < len(args); i++ {
				if args[i] != "-control-address" || args[i+1] != "127.0.0.1:0" {
					continue
				}
				probe, err := net.Listen("tcp", args[i+1])
				if err != nil {
					t.Fatal(err)
				}
				args[i+1] = probe.Addr().String()
				if err := probe.Close(); err != nil {
					t.Fatal(err)
				}
			}
			config := filepath.Join(t.TempDir(), "server.txt")
			configContents := tc.config
			if configContents == "" && tc.key != "" {
				value := tc.value
				if value == "missing" {
					value = filepath.Join(t.TempDir(), "missing-input")
				}
				configContents = tc.key + "=" + value + "\n"
			}
			if err := os.WriteFile(config, []byte(configContents), 0o600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestServerMainHelperProcess$")
			cmd.Dir = repoRoot
			cmd.Env = append(os.Environ(), tc.env...)
			cmd.Env = append(cmd.Env, "WYD_SERVER_MAIN_HELPER=1", "WYD_SERVER_MAIN_CONFIG="+config)
			if len(args) > 0 {
				cmd.Env = append(cmd.Env, "WYD_SERVER_MAIN_ARGS="+strings.Join(args, "\x1f"))
			}
			output, err := cmd.CombinedOutput()
			if ctx.Err() != nil {
				t.Fatalf("server helper did not stop within its startup bound: %v; output=%s", ctx.Err(), output)
			}
			if err == nil || !strings.Contains(string(output), tc.want) {
				t.Fatalf("server did not fail at invalid %s input: err=%v output=%s", tc.name, err, output)
			}
		})
	}
}

func TestServerMainHelperProcess(t *testing.T) {
	if os.Getenv("WYD_SERVER_MAIN_HELPER") != "1" {
		return
	}
	args := []string{"server"}
	if config := os.Getenv("WYD_SERVER_MAIN_CONFIG"); config != "" {
		args = append(args, "-config", config)
	}
	if extra := os.Getenv("WYD_SERVER_MAIN_ARGS"); extra != "" {
		args = append(args, strings.Split(extra, "\x1f")...)
	}
	os.Args = args
	flag.CommandLine = flag.NewFlagSet("server", flag.ExitOnError)
	main()
}

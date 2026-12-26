package data

import (
	"bufio"
	"errors"
	"fmt"
	stdnet "net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"

	"wydgo/internal/lang"
	"wydgo/internal/model"
)

// DefaultWebAdminStaticPath is relative to the local server working directory.
const DefaultWebAdminStaticPath = "../../build/temporary/server-portal/dist"

// ServerConfig holds operational configuration and global balance parameters.
// Specific data stays in NPCGener, SkillData, NPC files and similar sources.
type ServerConfig struct {
	ListenAddress      string
	AdminAccessPIN     string
	WebAdminEnabled    bool
	WebAdminAddress    string
	WebAdminStaffPath  string
	WebAdminStaticPath string
	// WebAdminOrigin publishes the integrated panel behind a reverse proxy at
	// an exact HTTPS origin; empty keeps the local http://<address> origin.
	WebAdminOrigin string
	// WebAdminTrustedProxies lists proxy CIDRs allowed to supply X-Forwarded-For.
	WebAdminTrustedProxies string
	// WebAdminLogReaderSocket is the wyd-log-reader Unix socket; empty
	// disables the server log and backup status views.
	WebAdminLogReaderSocket string
	// AdminAccessPINEnv names an environment variable holding the PIN, so a
	// published deployment keeps the secret out of the versioned server.txt.
	AdminAccessPINEnv string
	DatabaseDriver    string
	DatabaseURL       string
	DatabaseURLEnv    string
	DatabaseMaxConns  uint32
	// CriticalPersistenceWorkers/Capacity size the nonblocking coordinator
	// that persists every gameplay write off the World goroutine (PostgreSQL).
	CriticalPersistenceWorkers   uint32
	CriticalPersistenceCapacity  uint32
	SessionQueueCapacity         uint32
	OutputBatchWindowMicros      uint32
	WorldCommandQueueCapacity    uint32
	AuthHashConcurrency          uint32
	MaxConnections               uint32
	MaxConnectionsPerIP          uint32
	HandshakeTimeoutSecs         uint32
	SessionIdleTimeoutSecs       uint32
	FrameReadTimeoutSecs         uint32
	TCPUserTimeoutSecs           uint32 // 0 disables TCP_USER_TIMEOUT
	TCPKeepAliveIdleSecs         uint32
	TCPKeepAliveIntervalSecs     uint32
	TCPKeepAliveCount            uint32
	InboundPacketsPerSec         uint32
	InboundBytesPerSec           uint32
	AuthAttemptsPerMinIP         uint32
	AuthAttemptsPerMinAccount    uint32
	MaxAuthenticatedClientsPerIP uint32
	ChatLocalPer10Secs           uint32
	ChatWhisperPer10Secs         uint32
	ChatGlobalPer10Secs          uint32
	CriticalPersistenceTimeoutMS uint32
	DatabaseReadTimeoutMS        uint32 // reads incl. pool wait; apart from write deadlines
	ChannelID                    uint32
	Channel2Enabled              bool
	Channel2Address              string
	// ChannelPeers names the channels that other game processes serve. When
	// set, this process serves only channel_id (W9 phase 5).
	ChannelPeers []byte
	// LanguageDir holds en.txt and pt.txt; ChannelLanguage and
	// Channel2Language select the message language of each channel.
	LanguageDir            string
	ChannelLanguage        string
	Channel2Language       string
	NPCPath                string
	GeneratorPath          string
	GuildsTxtPath          string
	QuestsPath             string
	QuestZonesPath         string
	InitItemsPath          string
	BossPath               string
	ItemPath               string
	ItemNamePath           string
	ItemEffectPath         string
	SkillPath              string
	DropRatePath           string
	VolatilePath           string
	InstancesPath          string
	InstanceGeneratorsPath string
	ReplictionPath         string
	MountPath              string
	CharacterTemplatePath  string
	HeightMapPath          string
	AttributeMapPath       string
	TeleportPath           string
	NetworkAdmissionPath   string
	ClientIntegrityPath    string
	NPCGenerLog            string
	// GameplayLog controls hot-path diagnostics (skills, attacks, deaths and
	// drops): quiet, summary or verbose. Summary avoids per-event I/O on World.
	GameplayLog string
	// DebugAddress is the diagnostics server address (expvar at /debug/vars
	// and pprof at /debug/pprof). Empty disables it, which is the default.
	// The host MUST be loopback: these endpoints expose internal state and
	// process profiling. Use an SSH tunnel for remote access.
	DebugAddress string
	// LoadtestSpawn/LoadtestAccountPrefix are disabled by default. In staging
	// they place bots directly on the test map without changing the spawn
	// coordinate of real players.
	LoadtestSpawn          model.CharacterSpawn
	LoadtestAccountPrefix  string
	LoadtestSpawnGroupSize uint32
	Gameplay               model.GameplayConfig
	GuildWars              model.GuildWarConfig
	Colosseum              model.ColosseumConfig
}

func DefaultServerConfig() ServerConfig {
	return ServerConfig{
		ListenAddress:                "0.0.0.0:8281",
		WebAdminAddress:              "127.0.0.1:8082",
		WebAdminStaffPath:            "data/config/staff.json",
		WebAdminStaticPath:           DefaultWebAdminStaticPath,
		DatabaseDriver:               "postgres",
		DatabaseURLEnv:               "WYD_DATABASE_URL",
		DatabaseMaxConns:             8,
		CriticalPersistenceWorkers:   4,
		CriticalPersistenceCapacity:  1024,
		SessionQueueCapacity:         256,
		WorldCommandQueueCapacity:    1024,
		AuthHashConcurrency:          4,
		MaxConnections:               400,
		MaxConnectionsPerIP:          4,
		HandshakeTimeoutSecs:         5,
		SessionIdleTimeoutSecs:       600,
		FrameReadTimeoutSecs:         10,
		TCPUserTimeoutSecs:           30,
		TCPKeepAliveIdleSecs:         15,
		TCPKeepAliveIntervalSecs:     5,
		TCPKeepAliveCount:            4,
		InboundPacketsPerSec:         256,
		InboundBytesPerSec:           512 * 1024,
		AuthAttemptsPerMinIP:         30,
		AuthAttemptsPerMinAccount:    10,
		MaxAuthenticatedClientsPerIP: 4,
		ChatLocalPer10Secs:           8,
		ChatWhisperPer10Secs:         8,
		ChatGlobalPer10Secs:          2,
		CriticalPersistenceTimeoutMS: 500,
		DatabaseReadTimeoutMS:        3000,
		ChannelID:                    1,
		Channel2Address:              "0.0.0.0:8282",
		LanguageDir:                  "data/content/language",
		ChannelLanguage:              "pt",
		Channel2Language:             "en",
		NPCPath:                      "data/npcs",
		GeneratorPath:                "data/spawns/NPCGener.txt",
		GuildsTxtPath:                "runtime/Guilds.txt",
		QuestsPath:                   "data/content/quests.json",
		QuestZonesPath:               "data/content/quest_zones.json",
		InitItemsPath:                "data/world/init_items.csv",
		ItemPath:                     "data/catalog/itemlist.csv",
		ItemNamePath:                 "data/catalog/Itemname.csv",
		ItemEffectPath:               "data/catalog/ItemEffect.h",
		SkillPath:                    "data/catalog/SkillData.csv",
		DropRatePath:                 "data/content/droprate.json",
		VolatilePath:                 "data/content/volatiles.json",
		InstancesPath:                "data/content/instances.json",
		InstanceGeneratorsPath:       "data/spawns/instances",
		ReplictionPath:               "data/content/repliction.json",
		MountPath:                    "data/content/mounts.json",
		CharacterTemplatePath:        "data/content/character_templates.json",
		HeightMapPath:                "data/world/maps/HeightMap.dat",
		AttributeMapPath:             "data/world/maps/AttributeMap.dat",
		TeleportPath:                 "data/world/teleports.ini",
		NetworkAdmissionPath:         "data/config/network_admission.json",
		ClientIntegrityPath:          "data/config/client_integrity.json",
		NPCGenerLog:                  "summary",
		GameplayLog:                  "summary",
		DebugAddress:                 "", // diagnostics disabled by default
		LoadtestAccountPrefix:        "",
		Gameplay:                     model.DefaultGameplayConfig(),
		GuildWars:                    model.DefaultGuildWarConfig(),
		Colosseum:                    model.DefaultColosseumConfig(),
	}
}

func LoadServerConfig(path string) (ServerConfig, error) {
	cfg := DefaultServerConfig()
	file, err := os.Open(path)
	if err != nil {
		return ServerConfig{}, fmt.Errorf("open configuration %q: %w", path, err)
	}
	defer file.Close()

	setUint32 := func(target *uint32) func(string) error {
		return func(value string) error {
			parsed, err := strconv.ParseUint(value, 10, 32)
			if err != nil {
				return fmt.Errorf("expected an unsigned integer: %w", err)
			}
			*target = uint32(parsed)
			return nil
		}
	}
	setSpawn := func(target *model.CharacterSpawn) func(string) error {
		return func(value string) error {
			parts := strings.Split(value, ",")
			if len(parts) != 2 {
				return fmt.Errorf("expected x,y")
			}
			x, err := strconv.ParseUint(strings.TrimSpace(parts[0]), 10, 16)
			if err != nil {
				return fmt.Errorf("invalid x: %w", err)
			}
			y, err := strconv.ParseUint(strings.TrimSpace(parts[1]), 10, 16)
			if err != nil {
				return fmt.Errorf("invalid y: %w", err)
			}
			target.X, target.Y = uint16(x), uint16(y)
			return nil
		}
	}
	setters := map[string]func(string) error{
		"web_admin_enabled": func(v string) error { b, err := strconv.ParseBool(v); cfg.WebAdminEnabled = b; return err },
		"web_admin_address": func(v string) error { cfg.WebAdminAddress = v; return nil },
		"web_admin_staff":   func(v string) error { cfg.WebAdminStaffPath = v; return nil },
		"web_admin_static":  func(v string) error { cfg.WebAdminStaticPath = v; return nil },
		"web_admin_log_reader_socket": func(v string) error {
			if v != "" && !strings.HasPrefix(v, "/") {
				return errors.New("web_admin_log_reader_socket must be an absolute path")
			}
			cfg.WebAdminLogReaderSocket = v
			return nil
		},
		"web_admin_origin": func(v string) error {
			if err := ValidateWebAdminOrigin(v); err != nil {
				return err
			}
			cfg.WebAdminOrigin = v
			return nil
		},
		"web_admin_trusted_proxies": func(v string) error {
			if _, err := ParseTrustedProxies(v); err != nil {
				return err
			}
			cfg.WebAdminTrustedProxies = v
			return nil
		},
		"admin_access_pin_env": func(v string) error { cfg.AdminAccessPINEnv = v; return nil },
		"admin_access_pin": func(v string) error {
			if err := ValidateAdminAccessPIN(v); err != nil {
				return err
			}
			cfg.AdminAccessPIN = v
			return nil
		},
		"guild_wars_enabled":               func(v string) error { b, err := strconv.ParseBool(v); cfg.GuildWars.Enabled = b; return err },
		"guild_wars_timezone":              func(v string) error { cfg.GuildWars.Timezone = v; return nil },
		"tower_war_hour":                   setUint32(&cfg.GuildWars.TowerHour),
		"city_war_hour":                    setUint32(&cfg.GuildWars.CityHour),
		"castle_war_hour":                  setUint32(&cfg.GuildWars.CastleHour),
		"colosseum_enabled":                func(v string) error { b, err := strconv.ParseBool(v); cfg.Colosseum.Enabled = b; return err },
		"colosseum_event_hour":             setUint32(&cfg.Colosseum.EventHour),
		"listen_address":                   func(v string) error { cfg.ListenAddress = v; return nil },
		"database_driver":                  func(v string) error { cfg.DatabaseDriver = strings.ToLower(v); return nil },
		"database_url":                     func(v string) error { cfg.DatabaseURL = v; return nil },
		"database_url_env":                 func(v string) error { cfg.DatabaseURLEnv = v; return nil },
		"database_max_conns":               setUint32(&cfg.DatabaseMaxConns),
		"critical_persistence_workers":     setUint32(&cfg.CriticalPersistenceWorkers),
		"critical_persistence_capacity":    setUint32(&cfg.CriticalPersistenceCapacity),
		"session_queue_capacity":           setUint32(&cfg.SessionQueueCapacity),
		"output_batch_window_us":           setUint32(&cfg.OutputBatchWindowMicros),
		"world_command_queue_capacity":     setUint32(&cfg.WorldCommandQueueCapacity),
		"auth_hash_concurrency":            setUint32(&cfg.AuthHashConcurrency),
		"max_connections":                  setUint32(&cfg.MaxConnections),
		"max_connections_per_ip":           setUint32(&cfg.MaxConnectionsPerIP),
		"handshake_timeout_seconds":        setUint32(&cfg.HandshakeTimeoutSecs),
		"session_idle_timeout_seconds":     setUint32(&cfg.SessionIdleTimeoutSecs),
		"frame_read_timeout_seconds":       setUint32(&cfg.FrameReadTimeoutSecs),
		"tcp_user_timeout_seconds":         setUint32(&cfg.TCPUserTimeoutSecs),
		"tcp_keepalive_idle_seconds":       setUint32(&cfg.TCPKeepAliveIdleSecs),
		"tcp_keepalive_interval_seconds":   setUint32(&cfg.TCPKeepAliveIntervalSecs),
		"tcp_keepalive_count":              setUint32(&cfg.TCPKeepAliveCount),
		"inbound_packets_per_second":       setUint32(&cfg.InboundPacketsPerSec),
		"inbound_bytes_per_second":         setUint32(&cfg.InboundBytesPerSec),
		"auth_attempts_per_minute_ip":      setUint32(&cfg.AuthAttemptsPerMinIP),
		"auth_attempts_per_minute_account": setUint32(&cfg.AuthAttemptsPerMinAccount),
		"max_authenticated_clients_per_ip": setUint32(&cfg.MaxAuthenticatedClientsPerIP),
		"chat_local_per_10_seconds":        setUint32(&cfg.ChatLocalPer10Secs),
		"chat_whisper_per_10_seconds":      setUint32(&cfg.ChatWhisperPer10Secs),
		"chat_global_per_10_seconds":       setUint32(&cfg.ChatGlobalPer10Secs),
		"critical_persistence_timeout_ms":  setUint32(&cfg.CriticalPersistenceTimeoutMS),
		"database_read_timeout_ms":         setUint32(&cfg.DatabaseReadTimeoutMS),
		"channel_id":                       setUint32(&cfg.ChannelID),
		"channel2_enabled":                 func(v string) error { b, err := strconv.ParseBool(v); cfg.Channel2Enabled = b; return err },
		"channel2_address":                 func(v string) error { cfg.Channel2Address = v; return nil },
		"channel_peers":                    func(v string) error { return parseChannelPeers(v, &cfg.ChannelPeers) },
		"language_dir":                     func(v string) error { cfg.LanguageDir = v; return nil },
		"channel_language":                 func(v string) error { cfg.ChannelLanguage = v; return nil },
		"channel2_language":                func(v string) error { cfg.Channel2Language = v; return nil },
		"npcs":                             func(v string) error { cfg.NPCPath = v; return nil },
		"npcgener":                         func(v string) error { cfg.GeneratorPath = v; return nil },
		"guilds_txt":                       func(v string) error { cfg.GuildsTxtPath = v; return nil },
		"quests":                           func(v string) error { cfg.QuestsPath = v; return nil },
		"quest_zones":                      func(v string) error { cfg.QuestZonesPath = v; return nil },
		"init_items":                       func(v string) error { cfg.InitItemsPath = v; return nil },
		"boss":                             func(v string) error { cfg.BossPath = v; return nil },
		"items":                            func(v string) error { cfg.ItemPath = v; return nil },
		"itemnames":                        func(v string) error { cfg.ItemNamePath = v; return nil },
		"itemeffects":                      func(v string) error { cfg.ItemEffectPath = v; return nil },
		"skills":                           func(v string) error { cfg.SkillPath = v; return nil },
		"droprates":                        func(v string) error { cfg.DropRatePath = v; return nil },
		"volatiles":                        func(v string) error { cfg.VolatilePath = v; return nil },
		"instances":                        func(v string) error { cfg.InstancesPath = v; return nil },
		"instance_generators":              func(v string) error { cfg.InstanceGeneratorsPath = v; return nil },
		"repliction":                       func(v string) error { cfg.ReplictionPath = v; return nil },
		"mounts":                           func(v string) error { cfg.MountPath = v; return nil },
		"character_templates":              func(v string) error { cfg.CharacterTemplatePath = v; return nil },
		"heightmap":                        func(v string) error { cfg.HeightMapPath = v; return nil },
		"attributemap":                     func(v string) error { cfg.AttributeMapPath = v; return nil },
		"teleports":                        func(v string) error { cfg.TeleportPath = v; return nil },
		"network_admission":                func(v string) error { cfg.NetworkAdmissionPath = v; return nil },
		"client_integrity":                 func(v string) error { cfg.ClientIntegrityPath = v; return nil },
		"npcgener_log":                     func(v string) error { cfg.NPCGenerLog = strings.ToLower(v); return nil },
		"gameplay_log":                     func(v string) error { cfg.GameplayLog = strings.ToLower(v); return nil },
		"debug_address":                    func(v string) error { cfg.DebugAddress = v; return nil },
		"loadtest_spawn":                   setSpawn(&cfg.LoadtestSpawn),
		"loadtest_spawn_group_size":        setUint32(&cfg.LoadtestSpawnGroupSize),
		"loadtest_account_prefix": func(v string) error {
			cfg.LoadtestAccountPrefix = strings.ToLower(strings.TrimSpace(v))
			return nil
		},
		"exp_minimum":         setUint32(&cfg.Gameplay.EXPMinimum),
		"exp_rate":            setUint32(&cfg.Gameplay.EXPRatePercent),
		"drop_rate":           setUint32(&cfg.Gameplay.DropRatePercent),
		"party_exp_bonus":     setUint32(&cfg.Gameplay.PartyEXPBonusPercent),
		"compositor_base":     setUint32(&cfg.Gameplay.CompositorBaseChance),
		"compositor_refine_7": setUint32(&cfg.Gameplay.CompositorRefineChance[0]),
		"compositor_refine_8": setUint32(&cfg.Gameplay.CompositorRefineChance[1]),
		"compositor_refine_9": setUint32(&cfg.Gameplay.CompositorRefineChance[2]),
	}

	scanner := bufio.NewScanner(file)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return ServerConfig{}, fmt.Errorf("%s:%d: expected key=value", path, lineNumber)
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.Trim(strings.TrimSpace(value), "\"")
		if value == "" {
			return ServerConfig{}, fmt.Errorf("%s:%d: empty value for %q", path, lineNumber, key)
		}
		set, known := setters[key]
		if !known {
			return ServerConfig{}, fmt.Errorf("%s:%d: unknown key %q", path, lineNumber, key)
		}
		if err := set(value); err != nil {
			return ServerConfig{}, fmt.Errorf("%s:%d: %s: %w", path, lineNumber, key, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return ServerConfig{}, fmt.Errorf("read configuration %q: %w", path, err)
	}
	if err := validateListenAddress(cfg.ListenAddress); err != nil {
		return ServerConfig{}, fmt.Errorf("%s: listen_address: %w", path, err)
	}
	switch cfg.NPCGenerLog {
	case "quiet", "summary", "verbose":
	default:
		return ServerConfig{}, fmt.Errorf("%s: invalid npcgener_log %q (use quiet, summary or verbose)",
			path, cfg.NPCGenerLog)
	}
	switch cfg.GameplayLog {
	case "quiet", "summary", "verbose":
	default:
		return ServerConfig{}, fmt.Errorf("%s: invalid gameplay_log %q (use quiet, summary or verbose)",
			path, cfg.GameplayLog)
	}
	// The JSON store is a test adapter only; the server always uses PostgreSQL.
	if cfg.DatabaseDriver != "postgres" {
		return ServerConfig{}, fmt.Errorf("%s: invalid database_driver %q (use postgres)",
			path, cfg.DatabaseDriver)
	}
	if cfg.DatabaseURL == "" && cfg.DatabaseURLEnv == "" {
		return ServerConfig{}, fmt.Errorf("%s: PostgreSQL requires database_url or database_url_env", path)
	}
	if cfg.DatabaseMaxConns == 0 || cfg.DatabaseMaxConns > 64 {
		return ServerConfig{}, fmt.Errorf("%s: database_max_conns must be between 1 and 64", path)
	}
	// Leave one pool connection for logins and the legacy async queue.
	if cfg.CriticalPersistenceWorkers == 0 || cfg.CriticalPersistenceWorkers >= cfg.DatabaseMaxConns {
		return ServerConfig{}, fmt.Errorf("%s: critical_persistence_workers must be between 1 and database_max_conns-1", path)
	}
	if cfg.CriticalPersistenceCapacity < cfg.CriticalPersistenceWorkers || cfg.CriticalPersistenceCapacity > 65536 {
		return ServerConfig{}, fmt.Errorf("%s: critical_persistence_capacity must be between critical_persistence_workers and 65536", path)
	}
	if cfg.SessionQueueCapacity == 0 || cfg.SessionQueueCapacity > 8192 {
		return ServerConfig{}, fmt.Errorf("%s: session_queue_capacity must be between 1 and 8192", path)
	}
	if cfg.OutputBatchWindowMicros > 1000 {
		return ServerConfig{}, fmt.Errorf("%s: output_batch_window_us must be between 0 and 1000", path)
	}
	if cfg.WorldCommandQueueCapacity < 64 || cfg.WorldCommandQueueCapacity > 65536 {
		return ServerConfig{}, fmt.Errorf("%s: world_command_queue_capacity must be between 64 and 65536", path)
	}
	if cfg.AuthHashConcurrency == 0 || cfg.AuthHashConcurrency > 64 {
		return ServerConfig{}, fmt.Errorf("%s: auth_hash_concurrency must be between 1 and 64", path)
	}
	if cfg.MaxConnections == 0 || cfg.MaxConnections > 10000 {
		return ServerConfig{}, fmt.Errorf("%s: max_connections must be between 1 and 10000", path)
	}
	if cfg.MaxConnectionsPerIP == 0 || cfg.MaxConnectionsPerIP > cfg.MaxConnections {
		return ServerConfig{}, fmt.Errorf("%s: max_connections_per_ip must be between 1 and max_connections", path)
	}
	if cfg.MaxAuthenticatedClientsPerIP == 0 || cfg.MaxAuthenticatedClientsPerIP > cfg.MaxConnectionsPerIP {
		return ServerConfig{}, fmt.Errorf("%s: max_authenticated_clients_per_ip must be between 1 and max_connections_per_ip", path)
	}
	if cfg.HandshakeTimeoutSecs == 0 || cfg.HandshakeTimeoutSecs > 60 {
		return ServerConfig{}, fmt.Errorf("%s: handshake_timeout_seconds must be between 1 and 60", path)
	}
	// The 7.48 client may space heartbeats about 250 s apart. A value below
	// 300 would disconnect idle native clients, so it is not a safe operational
	// setting for this ABI.
	if cfg.SessionIdleTimeoutSecs < 300 || cfg.SessionIdleTimeoutSecs > 3600 {
		return ServerConfig{}, fmt.Errorf("%s: session_idle_timeout_seconds must be between 300 and 3600", path)
	}
	if cfg.FrameReadTimeoutSecs == 0 || cfg.FrameReadTimeoutSecs > 60 {
		return ServerConfig{}, fmt.Errorf("%s: frame_read_timeout_seconds must be between 1 and 60", path)
	}
	if cfg.TCPUserTimeoutSecs > 600 || cfg.TCPKeepAliveIdleSecs < 5 || cfg.TCPKeepAliveIdleSecs > 600 ||
		cfg.TCPKeepAliveIntervalSecs == 0 || cfg.TCPKeepAliveIntervalSecs > 120 ||
		cfg.TCPKeepAliveCount == 0 || cfg.TCPKeepAliveCount > 20 {
		return ServerConfig{}, fmt.Errorf("%s: TCP keepalive or user timeout outside its supported range", path)
	}
	if cfg.InboundPacketsPerSec < 16 || cfg.InboundPacketsPerSec > 4096 {
		return ServerConfig{}, fmt.Errorf("%s: inbound_packets_per_second must be between 16 and 4096", path)
	}
	if cfg.InboundBytesPerSec < 16*1024 || cfg.InboundBytesPerSec > 16*1024*1024 {
		return ServerConfig{}, fmt.Errorf("%s: inbound_bytes_per_second must be between 16384 and 16777216", path)
	}
	if cfg.AuthAttemptsPerMinIP == 0 || cfg.AuthAttemptsPerMinIP > 1000 ||
		cfg.AuthAttemptsPerMinAccount == 0 || cfg.AuthAttemptsPerMinAccount > 1000 {
		return ServerConfig{}, fmt.Errorf("%s: authentication limits must be between 1 and 1000", path)
	}
	if cfg.ChatLocalPer10Secs == 0 || cfg.ChatLocalPer10Secs > 100 ||
		cfg.ChatWhisperPer10Secs == 0 || cfg.ChatWhisperPer10Secs > 100 ||
		cfg.ChatGlobalPer10Secs == 0 || cfg.ChatGlobalPer10Secs > 100 {
		return ServerConfig{}, fmt.Errorf("%s: chat limits must be between 1 and 100", path)
	}
	if cfg.CriticalPersistenceTimeoutMS < 100 || cfg.CriticalPersistenceTimeoutMS > 10000 {
		return ServerConfig{}, fmt.Errorf("%s: critical_persistence_timeout_ms must be between 100 and 10000", path)
	}
	if cfg.DatabaseReadTimeoutMS < 100 || cfg.DatabaseReadTimeoutMS > 30000 {
		return ServerConfig{}, fmt.Errorf("%s: database_read_timeout_ms must be between 100 and 30000", path)
	}
	if cfg.ChannelID == 0 || cfg.ChannelID > 255 {
		return ServerConfig{}, fmt.Errorf("%s: channel_id must be between 1 and 255", path)
	}
	if _, err := lang.Parse(cfg.ChannelLanguage); err != nil {
		return ServerConfig{}, fmt.Errorf("%s: channel_language: %w", path, err)
	}
	if _, err := lang.Parse(cfg.Channel2Language); err != nil {
		return ServerConfig{}, fmt.Errorf("%s: channel2_language: %w", path, err)
	}
	if cfg.Channel2Enabled {
		if cfg.ChannelID != 1 || cfg.Channel2Address == cfg.ListenAddress {
			return ServerConfig{}, fmt.Errorf("%s: channel 2 requires channel_id=1 and a distinct listener", path)
		}
		if err := validateListenAddress(cfg.Channel2Address); err != nil {
			return ServerConfig{}, fmt.Errorf("%s: channel2_address: %w", path, err)
		}
	}
	if len(cfg.ChannelPeers) > 0 {
		if cfg.Channel2Enabled {
			return ServerConfig{}, fmt.Errorf("%s: channel_peers and channel2_enabled exclude each other", path)
		}
		for _, peer := range cfg.ChannelPeers {
			if uint32(peer) == cfg.ChannelID {
				return ServerConfig{}, fmt.Errorf("%s: channel_peers must not name channel_id %d", path, cfg.ChannelID)
			}
		}
	}
	if cfg.DebugAddress != "" {
		if err := ValidateDebugAddress(cfg.DebugAddress); err != nil {
			return ServerConfig{}, fmt.Errorf("%s: debug_address: %w", path, err)
		}
	}
	if cfg.LoadtestSpawnGroupSize > 16 ||
		(cfg.LoadtestSpawnGroupSize > 0 && cfg.LoadtestAccountPrefix == "") {
		return ServerConfig{}, fmt.Errorf("%s: loadtest_spawn_group_size requires a bot prefix and a value up to 16", path)
	}
	if err := cfg.ValidateGroupedLoadtestListeners(); err != nil {
		return ServerConfig{}, fmt.Errorf("%s: %w", path, err)
	}
	if cfg.LoadtestAccountPrefix != "" {
		if cfg.LoadtestSpawn.X == 0 || cfg.LoadtestSpawn.Y == 0 {
			return ServerConfig{}, fmt.Errorf("%s: loadtest_account_prefix requires loadtest_spawn", path)
		}
		if !strings.HasPrefix(cfg.LoadtestAccountPrefix, "bot") || len(cfg.LoadtestAccountPrefix) > 8 {
			return ServerConfig{}, fmt.Errorf("%s: invalid loadtest_account_prefix", path)
		}
		for _, ch := range cfg.LoadtestAccountPrefix {
			if ch < 'a' || ch > 'z' {
				return ServerConfig{}, fmt.Errorf("%s: loadtest_account_prefix must contain only lowercase letters", path)
			}
		}
	}
	if err := cfg.Gameplay.Validate(); err != nil {
		return ServerConfig{}, fmt.Errorf("%s: gameplay: %w", path, err)
	}
	if err := cfg.GuildWars.Validate(); err != nil {
		return ServerConfig{}, fmt.Errorf("%s: guild wars: %w", path, err)
	}
	if err := cfg.Colosseum.Validate(); err != nil {
		return ServerConfig{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// ValidateWebAdminOrigin accepts only an exact HTTPS origin without path,
// query, fragment or credentials, such as https://example.com.
func ValidateWebAdminOrigin(origin string) error {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || strings.HasSuffix(origin, "/") {
		return errors.New("expected an exact https:// origin without a trailing slash")
	}
	return nil
}

// ParseTrustedProxies parses a comma-separated CIDR list; empty means none.
func ParseTrustedProxies(raw string) ([]netip.Prefix, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	prefixes := make([]netip.Prefix, 0, len(parts))
	for _, part := range parts {
		value := strings.TrimSpace(part)
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy CIDR %q: %w", value, err)
		}
		prefixes = append(prefixes, prefix.Masked())
	}
	return prefixes, nil
}

func ValidateAdminAccessPIN(pin string) error {
	if len(pin) != 6 {
		return errors.New("expected a numeric PIN with exactly 6 digits")
	}
	for i := 0; i < len(pin); i++ {
		if pin[i] < '0' || pin[i] > '9' {
			return errors.New("expected a numeric PIN with exactly 6 digits")
		}
	}
	return nil
}

// ValidateDebugAddress requires loopback. /debug/vars and /debug/pprof expose
// internal state and trigger profiling; exposing them to the internet risks
// leaks and DoS. Startup fails rather than opening diagnostics: a wrong
// setting here is silent and too dangerous to tolerate.
//
// It is exported because the command-line flag overrides the file and must
// pass the SAME check; otherwise `-debug_address 0.0.0.0:6060` would bypass
// startup validation.
func ValidateDebugAddress(address string) error {
	host, portText, err := stdnet.SplitHostPort(address)
	if err != nil {
		return err
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("invalid port %q", portText)
	}
	if host == "" {
		return fmt.Errorf("an empty host exposes diagnostics on every interface; use 127.0.0.1")
	}
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	ip := stdnet.ParseIP(host)
	if ip == nil {
		return fmt.Errorf("host %q is not a loopback IP; use 127.0.0.1", host)
	}
	if !ip.IsLoopback() {
		return fmt.Errorf("host %q is not loopback; diagnostics may only listen on 127.0.0.1 (use an SSH tunnel)", host)
	}
	return nil
}

// GameListenAddresses returns enabled listeners in world order.
func (cfg ServerConfig) GameListenAddresses() []string {
	addresses := []string{cfg.ListenAddress}
	if cfg.Channel2Enabled {
		addresses = append(addresses, cfg.Channel2Address)
	}
	return addresses
}

// ValidateGroupedLoadtestListeners restricts grouped spawns to local staging.
func (cfg ServerConfig) ValidateGroupedLoadtestListeners() error {
	if cfg.LoadtestSpawnGroupSize == 0 {
		return nil
	}
	for _, address := range cfg.GameListenAddresses() {
		if ValidateDebugAddress(address) != nil {
			return fmt.Errorf("grouped load-test spawns require loopback game listeners")
		}
	}
	return nil
}

func validateListenAddress(address string) error {
	_, portText, err := stdnet.SplitHostPort(address)
	if err != nil {
		return err
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("invalid port %q", portText)
	}
	return nil
}

// parseChannelPeers reads a comma-separated list of distinct channels 1..255.
func parseChannelPeers(value string, peers *[]byte) error {
	*peers = nil
	seen := map[byte]bool{}
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		channel, err := strconv.ParseUint(part, 10, 8)
		if err != nil || channel == 0 {
			return fmt.Errorf("channel_peers: invalid channel %q", part)
		}
		if seen[byte(channel)] {
			return fmt.Errorf("channel_peers: channel %d repeats", channel)
		}
		seen[byte(channel)] = true
		*peers = append(*peers, byte(channel))
	}
	return nil
}

// Command server runs the native WYD 7.48 server in Go.
//
// This entry point loads static data and storage, starts the World game loop,
// and serves incoming connections through the listener.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	stdnet "net"
	stdhttp "net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	// Register /debug/pprof on the default mux. It is reachable only when
	// debug_address is configured, which requires a loopback address.
	_ "net/http/pprof"

	"wydgo/internal/control"
	"wydgo/internal/data"
	"wydgo/internal/game"
	"wydgo/internal/lang"
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/staffcontent"
	"wydgo/internal/store"
	"wydgo/internal/webadmin"
)

// shutdownTimeout bounds final persistence. It allows hundreds of accounts to
// be saved while remaining below systemd's default 90-second TimeoutStopSec.
const shutdownTimeout = 20 * time.Second

// defaultGeneratorExtraPath excludes test content from normal startup.
// The overlay remains available by explicitly passing -gener-extra.
const defaultGeneratorExtraPath = ""

// serveDebug exposes expvar (/debug/vars) and pprof (/debug/pprof) on loopback.
// LoadServerConfig rejects public addresses rather than exposing diagnostics.
func serveDebug(address string) {
	log.Printf("diagnostics at http://%s/debug/vars and /debug/pprof (loopback only)", address)
	server := &stdhttp.Server{
		Addr:              address,
		ReadHeaderTimeout: 5 * time.Second,
	}
	if err := server.ListenAndServe(); err != nil {
		log.Printf("diagnostics: %v", err)
	}
}

func main() {
	cfg := data.DefaultServerConfig()
	// Keep explicit overrides separate until parsing selects the config file.
	configFields := make(map[string]*string)
	configFlag := func(name string, field *string, usage string) *string {
		flag.String(name, *field, usage)
		configFields[name] = field
		return field
	}
	configPath := flag.String("config", "data/config/server.txt", "text configuration file")
	configFlag("addr", &cfg.ListenAddress, "listen address (host:port)")
	npcPath := configFlag("npcs", &cfg.NPCPath, "NPC directory (one .json file per NPC)")
	npcRolesPath := flag.String("npc-roles", "data/content/npc-roles.json", "Gameplay NPC role configuration")
	generPath := configFlag("gener", &cfg.GeneratorPath, "default NPCGener.txt spawn file")
	generExtraPath := flag.String("gener-extra", defaultGeneratorExtraPath,
		"additional generator file (e.g. data/spawns/NPCGenerTest.txt); empty disables it")
	teleportPath := configFlag("teleports", &cfg.TeleportPath, "server-side portal file")
	networkAdmissionPath := configFlag("network-admission", &cfg.NetworkAdmissionPath,
		"server-side VPS/VPN/datacenter network admission policy")
	clientIntegrityPath := configFlag("client-integrity", &cfg.ClientIntegrityPath,
		"server-side client integrity probe manifest")
	guildsTxtPath := configFlag("guilds-txt", &cfg.GuildsTxtPath, "Guilds.txt exported for the 7.48 client")
	questsPath := configFlag("quests", &cfg.QuestsPath, "quest definitions (quests.json)")
	questZonesPath := configFlag("quest_zones", &cfg.QuestZonesPath, "area reset zones (quest_zones.json)")
	initItemsPath := configFlag("init_items", &cfg.InitItemsPath, "persistent world objects (init_items.csv)")
	bossPath := configFlag("boss", &cfg.BossPath, "optional world boss directory (data/content/boss)")
	crystalPath := flag.String("corrupted_crystal", "data/content/corrupted_crystal.json", "public crystal encounter configuration (empty disables it)")
	itemPath := configFlag("items", &cfg.ItemPath, "authoritative itemlist.csv")
	itemNamePath := configFlag("itemnames", &cfg.ItemNamePath, "authoritative Itemname.csv")
	itemEffectPath := configFlag("itemeffects", &cfg.ItemEffectPath, "authoritative ItemEffect.h")
	skillPath := configFlag("skills", &cfg.SkillPath, "authoritative SkillData.csv")
	dropRatePath := configFlag("droprates", &cfg.DropRatePath, "per-slot drop-rate table")
	volatilePath := configFlag("volatiles", &cfg.VolatilePath, "server-side volatile item functions")
	instancesPath := configFlag("instances", &cfg.InstancesPath, "server-side instance configuration")
	instanceGeneratorsPath := configFlag("instance-generators", &cfg.InstanceGeneratorsPath,
		"instance and event generator directory (data/spawns/instances)")
	replictionPath := configFlag("repliction", &cfg.ReplictionPath, "native Repliction tables")
	mountPath := configFlag("mounts", &cfg.MountPath, "mount attributes by type")
	characterTemplatePath := configFlag("characters", &cfg.CharacterTemplatePath, "server-side character creation templates")
	heightMapPath := configFlag("heightmap", &cfg.HeightMapPath, "native map HeightMap.dat")
	attributeMapPath := configFlag("attributemap", &cfg.AttributeMapPath, "native map AttributeMap.dat")
	debugAddr := configFlag("debug_address", &cfg.DebugAddress,
		"loopback diagnostics address (expvar/pprof); empty disables it")
	controlAddr := flag.String("control-address", "", "loopback-only Control API; empty disables it")
	flag.Parse()
	loadedConfig, err := data.LoadServerConfig(*configPath)
	if err != nil {
		log.Fatal(err)
	}
	cfg = loadedConfig
	flag.Visit(func(option *flag.Flag) {
		if field := configFields[option.Name]; field != nil {
			*field = option.Value.String()
		}
	})
	if err := cfg.ValidateGroupedLoadtestListeners(); err != nil {
		log.Fatalf("%s: %v", *configPath, err)
	}
	// Bind before loading the World: a bad private listener must fail at boot.
	var controlListener stdnet.Listener
	controlToken := os.Getenv("WYD_CONTROL_TOKEN")
	if *controlAddr != "" {
		if err := control.LoopbackAddress(*controlAddr); err != nil || len(controlToken) < 32 {
			log.Fatal("control-address requires literal loopback and WYD_CONTROL_TOKEN with at least 32 characters")
		}
		controlListener, err = stdnet.Listen("tcp", *controlAddr)
		if err != nil {
			log.Fatal("could not open the private control listener")
		}
		defer controlListener.Close()
	}
	// The flag overrides the file, so repeat the loopback check; otherwise
	// -debug_address 0.0.0.0:6060 would expose pprof publicly.
	if *debugAddr != "" {
		if err := data.ValidateDebugAddress(*debugAddr); err != nil {
			log.Fatalf("debug_address: %v", err)
		}
	}
	log.Printf("configuration loaded from %s", *configPath)
	log.Printf("global balance: exp_minimum=%d exp_rate=%d%% drop_rate=%d%% party_exp_bonus=%d%%/member",
		cfg.Gameplay.EXPMinimum, cfg.Gameplay.EXPRatePercent, cfg.Gameplay.DropRatePercent,
		cfg.Gameplay.PartyEXPBonusPercent)

	npcs, err := data.LoadNPCs(*npcPath)
	if err != nil {
		log.Fatalf("load NPCs (%s): %v", *npcPath, err)
	}
	log.Printf("%d NPCs loaded from %s", len(npcs), *npcPath)
	npcRoles, err := game.LoadNPCRoles(*npcRolesPath)
	if err != nil {
		log.Fatalf("load NPC roles (%s): %v", *npcRolesPath, err)
	}

	geners, err := data.LoadChannelNPCGener(*generPath)
	if err != nil {
		log.Fatalf("load NPCGener (%s): %v", *generPath, err)
	}
	log.Printf("%d generators loaded from %s", len(geners), *generPath)
	if extraPath := strings.TrimSpace(*generExtraPath); extraPath != "" {
		extraGeners, err := data.LoadNPCGener(extraPath)
		if err != nil {
			log.Fatalf("load additional NPCGener (%s): %v", extraPath, err)
		}
		// LoadNPCGener numbers each file from zero, like the native table.
		// Combining two files creates one effective order; reindexing avoids
		// GenerIndex collisions with generators from the base file.
		baseIndex := len(geners)
		for i := range extraGeners {
			extraGeners[i].Index = baseIndex + i
		}
		geners = append(geners, extraGeners...)
		log.Printf("%d additional generators loaded from %s", len(extraGeners), extraPath)
	}

	teleports, err := data.LoadTeleports(*teleportPath)
	if err != nil {
		log.Fatalf("load teleports (%s): %v", *teleportPath, err)
	}
	log.Printf("%d teleports loaded from %s", len(teleports), *teleportPath)

	networkAdmission, err := data.LoadNetworkAdmission(*networkAdmissionPath)
	if err != nil {
		log.Fatalf("load network admission policy (%s): %v", *networkAdmissionPath, err)
	}
	log.Printf("network admission policy: %d ranges loaded", len(networkAdmission.Rules))

	clientIntegrity, err := data.LoadClientIntegrity(*clientIntegrityPath)
	if err != nil {
		log.Fatalf("load client integrity manifest (%s): %v", *clientIntegrityPath, err)
	}
	log.Printf("client integrity: %d probes loaded", len(clientIntegrity.Probes))

	messages, err := lang.Load(cfg.LanguageDir)
	if err != nil {
		log.Fatalf("load server messages (%s): %v", cfg.LanguageDir, err)
	}
	// LoadServerConfig already validated both language codes.
	channelLanguage, _ := lang.Parse(cfg.ChannelLanguage)
	channel2Language, _ := lang.Parse(cfg.Channel2Language)
	log.Printf("server messages: %d keys; channel 1 %s, channel 2 %s",
		len(messages.Keys(lang.English)), channelLanguage.Code(), channel2Language.Code())

	catalog, err := data.LoadCatalog(*itemPath, *itemNamePath, *itemEffectPath, *skillPath)
	if err != nil {
		log.Fatalf("load catalog: %v", err)
	}
	if err := data.ValidateNPCItems(npcs, catalog.Items); err != nil {
		log.Fatalf("validate NPC items: %v", err)
	}
	log.Printf("server-side catalog: %d items, %d effects, and %d skills loaded",
		len(catalog.Items), len(catalog.ItemEffects), len(catalog.Skills))

	dropRates, err := data.LoadDropRates(*dropRatePath)
	if err != nil {
		log.Fatalf("load drop rates (%s): %v", *dropRatePath, err)
	}
	log.Printf("per-slot drop table loaded from %s", *dropRatePath)

	volatiles, err := data.LoadVolatilesWithInstances(
		*volatilePath, *instancesPath, *instanceGeneratorsPath, catalog.Items, catalog.Skills)
	if err != nil {
		log.Fatalf("load volatile items/instances (%s, %s): %v",
			*volatilePath, *instancesPath, err)
	}
	repliction, err := data.LoadRepliction(*replictionPath, catalog.Items)
	if err != nil {
		log.Fatalf("load Repliction (%s): %v", *replictionPath, err)
	}
	volatiles.Repliction = repliction
	active := 0
	for id := range volatiles.ItemCodes {
		rule, _, _ := volatiles.Rule(id)
		// "generic" has no behavior yet; any other registered action is a
		// gameplay function (restore/gold/teleport/buff/grant_exp/...).
		if rule.Action != "" && rule.Action != "generic" {
			active++
		}
	}
	log.Printf("server-side volatile items: %d items, %d codes, %d items with active functions",
		len(volatiles.ItemCodes), len(volatiles.Codes), active)

	mounts, err := data.LoadMounts(*mountPath)
	if err != nil {
		log.Fatalf("load mounts (%s): %v", *mountPath, err)
	}
	log.Printf("mounts: %d types with stat bonuses (matching g_pMountBonus)", len(mounts.Types))

	characterTemplates, err := data.LoadCharacterTemplates(*characterTemplatePath, catalog.Items)
	if err != nil {
		log.Fatalf("load character templates (%s): %v", *characterTemplatePath, err)
	}
	log.Printf("%d character templates loaded; spawn at (%d,%d)",
		len(characterTemplates.Classes), characterTemplates.Spawn.X, characterTemplates.Spawn.Y)

	terrain, err := data.LoadTerrain(*heightMapPath, *attributeMapPath)
	if err != nil {
		log.Fatalf("load terrain: %v", err)
	}
	log.Printf("terrain maps loaded: %dx%d heights and %dx%d attributes",
		4096, 4096, 1024, 1024)

	quests, err := data.LoadQuests(*questsPath)
	if err != nil {
		log.Fatalf("load quests: %v", err)
	}

	questZones, err := data.LoadQuestZones(*questZonesPath)
	if err != nil {
		log.Fatalf("load quest zones: %v", err)
	}

	bosses, err := data.LoadBossCatalog(*bossPath)
	if err != nil {
		log.Fatalf("load bosses: %v", err)
	}
	if *bossPath != "" {
		log.Printf("%d world bosses loaded from %s", len(bosses.Bosses), *bossPath)
	}
	crystal, err := game.ReadCorruptedCrystal(*crystalPath)
	if err != nil {
		log.Fatalf("load corrupted crystal: %v", err)
	}

	initItems, err := data.LoadInitItems(*initItemsPath, catalog.Items)
	if err != nil {
		log.Fatalf("load world objects: %v", err)
	}

	// The Colosseum generators are only required while the event is enabled.
	var colosseum model.ColosseumGenerators
	if cfg.Colosseum.Enabled {
		colosseum, err = data.LoadColosseum(*instanceGeneratorsPath)
		if err != nil {
			log.Fatalf("load Colosseum: %v", err)
		}
	}

	maintenance := make(chan string, 1)
	distributedMaintenance := make(chan game.MaintenanceRequest, 1)
	operational := game.OperationalConfig{
		AuthAttemptsPerMinuteIP:      int(cfg.AuthAttemptsPerMinIP),
		AuthAttemptsPerMinuteAccount: int(cfg.AuthAttemptsPerMinAccount),
		MaxAuthenticatedClientsPerIP: int(cfg.MaxAuthenticatedClientsPerIP),
		AuthHashConcurrency:          int(cfg.AuthHashConcurrency),
		WorldCommandQueueCapacity:    int(cfg.WorldCommandQueueCapacity),
		ChatLocalPer10Seconds:        int(cfg.ChatLocalPer10Secs),
		ChatWhisperPer10Seconds:      int(cfg.ChatWhisperPer10Secs),
		ChatGlobalPer10Seconds:       int(cfg.ChatGlobalPer10Secs),
		ChannelID:                    byte(cfg.ChannelID),
	}
	worldOptions := []game.WorldOption{
		game.WithNPCRoles(npcRoles),
		game.WithNPCGenerLog(cfg.NPCGenerLog),
		game.WithGameplayLog(cfg.GameplayLog),
		game.WithTeleports(teleports), game.WithGameplayConfig(cfg.Gameplay),
		game.WithGuildWars(cfg.GuildWars),
		game.WithNetworkAdmission(networkAdmission),
		game.WithClientIntegrity(clientIntegrity),
		game.WithOperationalConfig(operational),
		game.WithMessages(messages), game.WithLanguage(channelLanguage),
		game.WithQuests(quests), game.WithQuestZones(questZones), game.WithMounts(mounts),
		game.WithBossCatalog(bosses), game.WithInitItems(initItems), game.WithCorruptedCrystal(crystal),
		game.WithColosseum(cfg.Colosseum, colosseum),
		game.WithLoadtestSpawn(cfg.LoadtestSpawn, cfg.LoadtestAccountPrefix),
		game.WithLoadtestSpawnGroupSize(int(cfg.LoadtestSpawnGroupSize)),
		// In-game staff commands use the panel's staff file, re-read per use.
		game.WithCommandAuthorizer(func(account, capability string) bool {
			return webadmin.StaffPermits(cfg.WebAdminStaffPath, account, capability)
		}),
		// A staff-scheduled shutdown ends here, on the same path as SIGTERM.
		game.WithShutdownRequest(func(mode string) {
			select {
			case maintenance <- mode:
			default:
			}
		}),
	}
	if uxmal, ok := volatiles.Instances["uxmal"]; ok && uxmal.Uxmal != nil {
		worldOptions = append(worldOptions, game.WithUxmal(uxmal))
		log.Printf("Uxmal loaded: %d rooms, ticket=%d", len(uxmal.Stages), uxmal.Uxmal.TicketItem)
	}
	prepared, err := game.PrepareWorld(npcs, geners, catalog, dropRates, volatiles,
		characterTemplates, terrain, worldOptions...)
	if err != nil {
		log.Fatalf("prepare world: %v", err)
	}
	preparedWorlds := []*game.PreparedWorld{prepared}
	if cfg.Channel2Enabled {
		secondOptions := append([]game.WorldOption(nil), worldOptions...)
		secondOperational := operational
		secondOperational.ChannelID = 2
		secondOptions = append(secondOptions, game.WithOperationalConfig(secondOperational),
			game.WithLanguage(channel2Language))
		second, createErr := game.PrepareWorld(npcs, geners, catalog, dropRates, volatiles,
			characterTemplates, terrain, secondOptions...)
		if createErr != nil {
			log.Fatalf("prepare channel 2: %v", createErr)
		}
		preparedWorlds = append(preparedWorlds, second)
		log.Printf("channel 2: %d templates, %d shared source groups", len(npcs), len(geners))
	}
	listeners, err := bindGameListeners(cfg)
	if err != nil {
		log.Fatal(err)
	}
	for _, listener := range listeners {
		defer listener.Close()
	}

	// Take ownership only after this candidate has valid content and all game
	// sockets. Fence before restoring any authoritative state.
	var st store.Store
	var postgresStore *store.PostgresStore
	switch cfg.DatabaseDriver {
	case "postgres":
		databaseURL := cfg.DatabaseURL
		if databaseURL == "" {
			databaseURL = os.Getenv(cfg.DatabaseURLEnv)
		}
		if databaseURL == "" {
			log.Fatalf("PostgreSQL is configured, but %s is empty", cfg.DatabaseURLEnv)
		}
		var instanceChannel byte
		if !cfg.Channel2Enabled {
			instanceChannel = byte(cfg.ChannelID)
		}
		upgradeFrom, err := schemaUpgradeFrom(os.Getenv(schemaUpgradeEnv))
		if err != nil {
			log.Fatal(err)
		}
		postgresStore, err = store.NewPostgresStore(context.Background(), store.PostgresConfig{
			URL: databaseURL, MaxConns: int32(cfg.DatabaseMaxConns), GuildsTxtPath: *guildsTxtPath,
			OperationTimeout:  time.Duration(cfg.CriticalPersistenceTimeoutMS) * time.Millisecond,
			ReadTimeout:       time.Duration(cfg.DatabaseReadTimeoutMS) * time.Millisecond,
			FenceGameInstance: true,
			UpgradeSchemaFrom: upgradeFrom,
			FenceChannel:      channelProcess(cfg),
			InstanceChannel:   instanceChannel,
		})
		if err != nil {
			log.Fatalf("open PostgreSQL: %v", err)
		}
		defer postgresStore.Close()
		st = postgresStore
		log.Printf("authoritative persistence: PostgreSQL (maximum pool size=%d)", cfg.DatabaseMaxConns)
	default:
		log.Fatalf("unknown database_driver %q", cfg.DatabaseDriver)
	}
	var storageOptions []game.WorldOption
	var leases *game.AccountLeases
	var outbox *game.ChannelOutbox
	leaseCtx, stopLeaseHeartbeat := context.WithCancel(context.Background())
	defer stopLeaseHeartbeat()
	leaseHeartbeatDone := make(chan error, 1)
	if postgresStore != nil {
		// W9 phase 1: login claims a process lease in PostgreSQL, so an
		// account is owned by one game process at a time.
		leases, err = game.NewAccountLeases(postgresStore)
		if err != nil {
			log.Fatalf("register game process for account leases: %v", err)
		}
		go func() { leaseHeartbeatDone <- leases.Run(leaseCtx) }()
		storageOptions = append(storageOptions, game.WithAccountLeases(leases))
		if len(cfg.ChannelPeers) > 0 {
			// W9 phase 5: this process serves one channel; the peers serve
			// the others. Guild rows carry versions, transfers use durable
			// tickets, and chat and staff messages use the channel outbox.
			postgresStore.EnableGuildRowSync()
			postgresStore.EnableSharedGuildExports()
			outbox = game.NewChannelOutbox(postgresStore, leases.Process(), byte(cfg.ChannelID))
			storageOptions = append(storageOptions, game.WithRemoteChannels(cfg.ChannelPeers...),
				game.WithGuildRowVersions(), game.WithChannelOutbox(outbox),
				game.WithDistributedMaintenance(func(request game.MaintenanceRequest) { distributedMaintenance <- request }))
			log.Printf("channel process: channel %d, peers %v", cfg.ChannelID, cfg.ChannelPeers)
		}
		// Production persistence never blocks the World goroutine: gameplay
		// writes run on a bounded worker pool, and an unknown account-only
		// outcome isolates its participants instead of stopping the world.
		storageOptions = append(storageOptions,
			game.WithCriticalPersistence(int(cfg.CriticalPersistenceWorkers), int(cfg.CriticalPersistenceCapacity)),
			game.WithCriticalAccountContainment(), game.WithAsyncEntryReads(),
			game.WithShutdownSaveWorkers(int(cfg.CriticalPersistenceWorkers)), game.WithPanicRestart())
	}
	var cluster *game.ChannelCluster
	if cfg.Channel2Enabled {
		cluster, err = game.NewChannelCluster(st)
		if err != nil {
			log.Fatalf("create channel cluster: %v", err)
		}
		storageOptions = append(storageOptions, game.WithChannelCluster(cluster))
	}
	worlds := make([]*game.World, 0, len(preparedWorlds))
	for i, prepared := range preparedWorlds {
		channelWorld, openErr := prepared.Open(st, storageOptions...)
		if openErr != nil {
			log.Fatalf("restore channel %d: %v", i+1, openErr)
		}
		worlds = append(worlds, channelWorld)
	}
	world := worlds[0]
	if outbox == nil {
		if err := postgresStore.RefreshGuildExport(); err != nil {
			log.Printf("refresh guild export: %v", err)
		}
	}
	// The staff content index and zone diagnostics are built once from the
	// same inputs as the World, plus the generators it reserved at boot, and
	// never change afterwards.
	feed := &channelFeed{}
	panelInputs := adminInputs{
		channels: feed,
		content:  staffcontent.Build(npcs, geners, catalog, quests, questZones, dropRates, cfg.Gameplay.DropPercent(), world.ReservedGenerators(), time.Now()),
		zones:    staffcontent.NewZones(terrain, append([]model.Teleport(nil), teleports...), questZones, volatiles),
	}
	for _, channelWorld := range worlds {
		channel, definitions, spawned := channelWorld.BootNPCSources()
		projection := staffcontent.Build(definitions, geners, catalog, quests, questZones, dropRates, cfg.Gameplay.DropPercent(), channelWorld.ReservedGenerators(), panelInputs.content.BuiltAt)
		panelInputs.content.AttachBootChannel(channel, definitions, spawned, projection)
	}
	log.Printf("staff content index: %d unresolved references", len(panelInputs.content.Issues))
	if cluster != nil {
		go cluster.Run()
	} else {
		go world.Run()
	}
	peerCtx, stopPeers := context.WithCancel(context.Background())
	defer stopPeers()
	startMonitors(peerCtx, postgresStore, byte(cfg.ChannelID), os.Getenv)
	if outbox != nil {
		if cfg.WebAdminEnabled {
			go postgresStore.ListenChannelCapacity(peerCtx, func(payload string) { feed.receive(cfg.ChannelPeers, payload, time.Now()) })
		}
		go outbox.Run(peerCtx, world)
		go postgresStore.RunSharedGuildExports(peerCtx)
		go postgresStore.ListenGuildRows(peerCtx, leases.Process(), func(ids []uint16) {
			postgresStore.WakeSharedGuildExport()
			world.NotifyGuildRows(ids)
		})
	}
	stopWebAdmin, webErr := startWebAdmin(cfg, world, postgresStore, panelInputs)
	if webErr != nil {
		log.Printf("staff panel failed to start: %v; game server remains active", webErr)
		stopWebAdmin = func() {}
	}
	defer stopWebAdmin()
	if controlListener != nil {
		handler, err := control.NewHandler(world, controlToken)
		if err != nil {
			log.Fatal("invalid Control API configuration")
		}
		controlServer := &stdhttp.Server{Handler: handler, ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 3 * time.Second, WriteTimeout: 4 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
		go func() {
			log.Printf("private Control API at %s (read-only)", *controlAddr)
			if err := controlServer.Serve(controlListener); err != nil && err != stdhttp.ErrServerClosed {
				log.Print("Control API unavailable")
			}
		}()
	}

	if *debugAddr != "" {
		go serveDebug(*debugAddr)
	}

	// SIGTERM (systemd/deploy) and SIGINT (Ctrl+C) persist state before exit.
	// Otherwise queued autosaves are discarded and players return to stale state.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		exitCode := 0
		var mode string
		var planID int64
		select {
		case sig := <-signals:
			log.Printf("received signal %v: persisting state before exit", sig)
		case mode = <-maintenance:
		case request := <-distributedMaintenance:
			mode, planID = request.Mode, request.PlanID
		case err := <-leaseHeartbeatDone:
			log.Printf("account leases: server stopped after process revocation: %v", err)
			// The replacement owns this scope. A successful exit avoids a restart
			// by supervisors configured to restart on failure.
			os.Exit(0)
		}
		if mode != "" {
			log.Printf("scheduled %s: persisting state before exit", mode)
			if mode == control.ShutdownModeRestart {
				exitCode = game.RestartExitCode
			}
		}
		stopWebAdmin()
		shutdown := world.Shutdown
		if cluster != nil {
			shutdown = cluster.Shutdown
		}
		drained := shutdown(shutdownTimeout)
		stopLeaseHeartbeat()
		if leases != nil && errors.Is(<-leaseHeartbeatDone, store.ErrGameProcessFenced) {
			log.Print("account leases: server stopped after process revocation during drain")
			os.Exit(0)
		}
		if drained {
			// Every account is saved: end this process's leases. After an
			// incomplete drain they stay until the process is stale.
			leases.Close()
			if planID != 0 {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				err := world.CompleteScheduledMaintenance(ctx, planID)
				cancel()
				if err != nil {
					log.Printf("shutdown: record completed maintenance drain: %v", err)
					exitCode = 1
				}
			}
			if postgresStore != nil {
				stopPeers()
				postgresStore.Close()
			}
			log.Print("shutdown complete")
			os.Exit(exitCode)
		}
		// Shutdown already logged the incomplete drain; a nonzero exit status
		// makes the failure visible to systemd.
		os.Exit(1)
	}()

	listenerConfig := net.ListenerConfig{
		OutputQueueSize:      int(cfg.SessionQueueCapacity),
		OutputBatchWindow:    time.Duration(cfg.OutputBatchWindowMicros) * time.Microsecond,
		MaxConnections:       int(cfg.MaxConnections),
		MaxConnectionsPerIP:  int(cfg.MaxConnectionsPerIP),
		HandshakeTimeout:     time.Duration(cfg.HandshakeTimeoutSecs) * time.Second,
		SessionIdleTimeout:   time.Duration(cfg.SessionIdleTimeoutSecs) * time.Second,
		FrameReadTimeout:     time.Duration(cfg.FrameReadTimeoutSecs) * time.Second,
		InboundPacketsPerSec: int(cfg.InboundPacketsPerSec),
		InboundBytesPerSec:   int(cfg.InboundBytesPerSec),
		KeepAliveIdle:        time.Duration(cfg.TCPKeepAliveIdleSecs) * time.Second,
		KeepAliveInterval:    time.Duration(cfg.TCPKeepAliveIntervalSecs) * time.Second,
		KeepAliveCount:       int(cfg.TCPKeepAliveCount),
		TCPUserTimeout:       time.Duration(cfg.TCPUserTimeoutSecs) * time.Second,
	}
	listenerErrors := make(chan error, len(worlds))
	for i, channelWorld := range worlds {
		ln := listeners[i]
		config := listenerConfig
		config.OnCapacityReady = func(read func() (int, int)) {
			channel := int(cfg.ChannelID) + i
			go feed.sample(peerCtx, channel, read, postgresStore, len(cfg.ChannelPeers) > 0)
		}
		go func() {
			listenerErrors <- net.ServeListenerWithConfig(ln, config, func(s *net.Session) { s.Serve(channelWorld.Enqueue) })
		}()
	}
	if err := <-listenerErrors; err != nil {
		log.Fatalf("channel listener: %v", err)
	}
}

func bindGameListeners(cfg data.ServerConfig) ([]stdnet.Listener, error) {
	addresses := cfg.GameListenAddresses()
	listeners := make([]stdnet.Listener, 0, len(addresses))
	for i, address := range addresses {
		listener, err := stdnet.Listen("tcp", address)
		if err == nil && cfg.LoadtestSpawnGroupSize > 0 && !listener.Addr().(*stdnet.TCPAddr).IP.IsLoopback() {
			listener.Close()
			err = fmt.Errorf("grouped load-test spawns require loopback game listeners")
		}
		if err != nil {
			for _, opened := range listeners {
				opened.Close()
			}
			return nil, fmt.Errorf("bind channel %d (%s): %w", i+1, address, err)
		}
		listeners = append(listeners, listener)
	}
	return listeners, nil
}

// channelProcess returns the channel that this process serves alone, or 0
// when it serves the whole server.
func channelProcess(cfg data.ServerConfig) byte {
	if len(cfg.ChannelPeers) == 0 {
		return 0
	}
	return byte(cfg.ChannelID)
}

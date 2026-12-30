// loadtest prepares a disposable PostgreSQL database and starts WYD 7.48 sessions.
// It never uses the source account as a bot, leaving felipe available for observation.
package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"wydgo/internal/account"
	"wydgo/internal/data"
	"wydgo/internal/disposabledb"
	"wydgo/internal/loadtest"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

func main() {
	if err := runLoadtest(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

var marshalLoadtestReport = json.MarshalIndent

func runLoadtest(args []string) error {
	flags := flag.NewFlagSet("loadtest", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	databaseEnv := flags.String("database-url-env", "WYD_LOADTEST_DATABASE_URL",
		"environment variable containing the disposable PostgreSQL database URL")
	sourceDatabaseEnv := flags.String("source-database-url-env", "",
		"optional environment variable for the database containing the source account")
	server := flags.String("server", "127.0.0.1:8281", "TMSrv address")
	servers := flags.String("servers", "", "comma-separated TMSrv addresses; each player cohort stays on one address")
	worldDebug := flags.String("world-debug", "", "optional loopback debug address of the isolated game process")
	windowsPerPlayer := flags.Int("windows-per-player", 1, "client windows grouped into one player cohort")
	locationSize := flags.Int("location-size", 0, "bots per spawn location and channel; match loadtest_spawn_group_size")
	combatProfile := flags.String("combat-profile", "", "scripted profile for a disposable loopback server (foema or town)")
	sourceIPBase := flags.String("source-ip-base", "", "optional IPv4 base; bind each player cohort to the next address")
	sourceAccount := flags.String("source-account", "felipe", "source account")
	templateSource := flags.Bool("template-source", false, "seed the disposable target with a synthetic source account if missing")
	templatePath := flags.String("template-path", "data/content/character_templates.json", "character template used by --template-source")
	templateClass := flags.Int("template-class", 0, "class index used by --template-source (0..3)")
	sourceCharacter := flags.String("source-character", "", "source character; empty selects any name")
	sourceSlot := flags.Int("source-slot", 1,
		"exact source character slot; 1 = second character (Arch), -1 = legacy selection")
	accountPrefix := flags.String("account-prefix", "bot", "bot account prefix (bot0001)")
	characterPrefix := flags.String("character-prefix", "Bot", "alphabetic prefix for character names")
	botPasswordEnv := flags.String("bot-password-env", "WYD_LOADTEST_BOT_PASSWORD",
		"environment variable containing the shared bot password")
	bots := flags.Int("bots", 990, "number of bots (maximum 990)")
	ramp := flags.Duration("ramp", time.Minute, "time to connect all bots")
	duration := flags.Duration("duration", 5*time.Minute, "test duration")
	skill := flags.Int("skill", -1, "local skill index; -1 = physical attack")
	attackInterval := flags.Duration("attack-interval", loadtest.DefaultAttackInterval, "time between bot attack attempts")
	movePercent := flags.Int("move-percent", 50,
		"percentage of cycles attempting movement; attacks are still sent")
	routeMaxSteps := flags.Int("route-max-steps", 24,
		"maximum client-computed steps in each movement plan (1..24)")
	heightMap := flags.String("heightmap", "data/world/maps/HeightMap.dat", "height map used to choose valid steps")
	attributeMap := flags.String("attributemap", "data/world/maps/AttributeMap.dat", "attribute map used to choose valid steps")
	itemListPath := flags.String("items", "data/catalog/itemlist.csv", "item catalog used to model ground collision masks")
	itemNamePath := flags.String("itemnames", "data/catalog/Itemname.csv", "item names catalog")
	itemEffectPath := flags.String("itemeffects", "data/catalog/ItemEffect.h", "item effect definitions")
	skillPath := flags.String("skills", "data/catalog/SkillData.csv", "skill catalog required by item data")
	clientIntegrityPath := flags.String("client-integrity", "data/config/client_integrity.json",
		"client integrity manifest used to answer server probes")
	provision := flags.Bool("provision", false, "create accounts in the test database")
	reset := flags.Bool("reset", false, "delete only bot0001..bot0990 before provisioning")
	provisionOnly := flags.Bool("provision-only", false, "provision without opening sessions")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *bots < 1 || *bots > 990 {
		return fmt.Errorf("bots must be between 1 and 990")
	}
	if *windowsPerPlayer < 1 || *windowsPerPlayer > *bots {
		return fmt.Errorf("windows-per-player must be between 1 and bots")
	}
	serverAddresses, err := parseLoadtestServerAddresses(*servers, *server)
	if err != nil {
		return err
	}
	if *worldDebug != "" {
		if err := loadtest.ValidateWorldDebugAddress(*worldDebug); err != nil {
			return err
		}
		for _, address := range serverAddresses {
			host, _, _ := net.SplitHostPort(address)
			if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
				return fmt.Errorf("world-debug requires literal loopback game addresses")
			}
		}
	}
	if *locationSize < 0 || *locationSize > 16 || (*locationSize > 0 &&
		(*bots%*locationSize != 0 || *locationSize%*windowsPerPlayer != 0)) {
		return fmt.Errorf("location-size must be zero or divide bots and contain whole player cohorts (maximum 16)")
	}
	if *combatProfile != "" && (*combatProfile != loadtest.CombatProfileFoema && *combatProfile != loadtest.CombatProfileTown ||
		*skill != -1 || !*templateSource || !*provision || *sourceDatabaseEnv != "" ||
		*combatProfile == loadtest.CombatProfileFoema && *templateClass != 1) {
		return fmt.Errorf("town or foema combat profile requires provisioning from a local template and no fixed skill; foema requires class 1")
	}
	if *combatProfile == loadtest.CombatProfileTown && (*locationSize != 0 || *bots%10 != 0) {
		return fmt.Errorf("the town profile requires a multiple of ten bots and no location-size")
	}
	if *locationSize > 0 || *combatProfile != "" {
		for _, endpoint := range serverAddresses {
			host, _, _ := net.SplitHostPort(endpoint)
			if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
				return fmt.Errorf("grouped locations and combat profiles require literal loopback addresses")
			}
		}
	}
	if *sourceIPBase != "" {
		baseIP := net.ParseIP(strings.TrimSpace(*sourceIPBase)).To4()
		if baseIP == nil {
			return fmt.Errorf("source-ip-base must be an IPv4 address")
		}
		cohorts := (*bots + *windowsPerPlayer - 1) / *windowsPerPlayer
		last := uint64(binary.BigEndian.Uint32(baseIP)) + uint64(cohorts-1)
		if last > 1<<32-1 {
			return fmt.Errorf("source-ip-base range exceeds IPv4 address space")
		}
	}
	if *ramp <= 0 || *duration <= 0 {
		return fmt.Errorf("ramp and duration must be positive")
	}
	if *attackInterval <= 0 {
		return fmt.Errorf("attack-interval must be positive")
	}
	if *routeMaxSteps < 1 || *routeMaxSteps > 24 {
		return fmt.Errorf("route-max-steps must be between 1 and 24")
	}
	if *sourceSlot < -1 {
		return fmt.Errorf("source-slot must be -1 or a nonnegative slot")
	}
	terrain, err := data.LoadTerrain(resolveLoadtestDataPath(*heightMap), resolveLoadtestDataPath(*attributeMap))
	if err != nil {
		return fmt.Errorf("load terrain maps for load test movement: %w", err)
	}
	groundMasks, err := loadLoadtestGroundMasks(resolveLoadtestDataPath(*itemListPath),
		resolveLoadtestDataPath(*itemNamePath), resolveLoadtestDataPath(*itemEffectPath),
		resolveLoadtestDataPath(*skillPath))
	if err != nil {
		return fmt.Errorf("load ground collision masks for load test movement: %w", err)
	}
	clientIntegrity, err := loadLoadtestClientIntegrity(*clientIntegrityPath)
	if err != nil {
		return fmt.Errorf("load client integrity probes for load test: %w", err)
	}

	password := os.Getenv(*botPasswordEnv)
	if *provision || !*provisionOnly {
		if password == "" {
			return fmt.Errorf("environment variable %s is empty", *botPasswordEnv)
		}
		if !account.ValidPassword(password) {
			return fmt.Errorf("environment variable %s must contain 4 to 10 visible ASCII characters", *botPasswordEnv)
		}
	}
	databaseURL := os.Getenv(*databaseEnv)
	if databaseURL == "" {
		return fmt.Errorf("environment variable %s is empty", *databaseEnv)
	}
	sourceDatabaseURL := databaseURL
	if *sourceDatabaseEnv != "" {
		sourceDatabaseURL = os.Getenv(*sourceDatabaseEnv)
		if sourceDatabaseURL == "" {
			return fmt.Errorf("environment variable %s is empty", *sourceDatabaseEnv)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	// This command creates and deletes accounts in the target.
	if err := disposabledb.Check(databaseURL); err != nil {
		return fmt.Errorf("open load-test PostgreSQL database: %w", err)
	}
	st, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: databaseURL, MaxConns: 32})
	if err != nil {
		return fmt.Errorf("open load-test PostgreSQL database: %w", err)
	}
	var sourceStore *store.PostgresStore
	closeStores := func() {
		if sourceStore != nil {
			sourceStore.Close()
			sourceStore = nil
		}
		if st != nil {
			st.Close()
			st = nil
		}
	}
	defer closeStores()
	if sourceDatabaseURL != databaseURL {
		sourceStore, err = store.NewPostgresReadOnlyStore(ctx, store.PostgresConfig{URL: sourceDatabaseURL, MaxConns: 4})
		if err != nil {
			return fmt.Errorf("open source PostgreSQL database: %w", err)
		}
	}
	if *templateSource {
		if sourceStore != nil {
			return fmt.Errorf("template-source cannot be combined with a separate source database")
		}
		if err := seedTemplateSource(st, *sourceAccount, password, *templatePath, *templateClass); err != nil {
			return fmt.Errorf("seed synthetic load-test source: %w", err)
		}
	}
	if *reset {
		removed, err := st.ResetLoadtestAccounts(ctx, *accountPrefix)
		if err != nil {
			return fmt.Errorf("reset bot accounts: %w", err)
		}
		log.Printf("loadtest: %d accounts with prefix %q removed", removed, *accountPrefix)
	}
	if *provision {
		source := loadtest.AccountStore(st)
		if sourceStore != nil {
			source = sourceStore
		}
		result, err := loadtest.ProvisionBotsFromSource(st, source, loadtest.ProvisionConfig{
			SourceAccount: *sourceAccount, SourceCharacter: *sourceCharacter,
			SourceSlot: sourceSlot,
			BotCount:   *bots, AccountPrefix: *accountPrefix,
			CharacterPrefix: *characterPrefix, BotPassword: password,
			CombatProfile: *combatProfile,
		})
		if err != nil {
			return fmt.Errorf("provision bots: %w", err)
		}
		log.Printf("loadtest: source_created=%t created=%d skipped=%d",
			result.SourceCreated, result.Created, result.Skipped)
	}
	closeStores()
	if *provisionOnly {
		return nil
	}
	cfg := loadtest.RunConfig{
		Address: *server, ServerAddresses: serverAddresses,
		WindowsPerPlayer: *windowsPerPlayer, SourceIPBase: *sourceIPBase,
		LocationSize: *locationSize, CombatProfile: *combatProfile,
		BotCount: *bots, AccountPrefix: *accountPrefix, CharacterPrefix: *characterPrefix,
		Password: password, Ramp: *ramp, Duration: *duration, Skill: *skill,
		MovePercent: *movePercent, RouteMaxSteps: *routeMaxSteps, AttackInterval: *attackInterval,
		IntegrityProbes: clientIntegrity.Probes, GroundMasks: groundMasks,
		Terrain: terrain,
	}
	run := func() loadtest.RunReport { return loadtest.RunBots(context.Background(), cfg, log.Default()) }
	var report loadtest.RunReport
	if *worldDebug == "" {
		report = run()
	} else {
		report = loadtest.CollectWorldLatency(*worldDebug, *bots, run)
	}
	encoded, err := marshalLoadtestReport(report, "", "  ")
	if err != nil {
		return fmt.Errorf("encode load-test report: %w", err)
	}
	fmt.Println(string(encoded))
	if err := validateLoadtestReport(report, *bots); err != nil {
		return err
	}
	return validateLoadtestLocations(report.Locations, *bots, *locationSize)
}

func validateLoadtestLocations(locations []loadtest.LocationReport, bots, size int) error {
	if size == 0 {
		return nil
	}
	if len(locations) != bots/size {
		return fmt.Errorf("expected %d spawn locations, observed %d", bots/size, len(locations))
	}
	for _, group := range locations {
		spread := max(int(group.MaxX)-int(group.MinX), int(group.MaxY)-int(group.MinY))
		if group.Entered != size || spread > 16 {
			return fmt.Errorf("spawn group %d: entered=%d/%d, spread=%d tiles", group.Group, group.Entered, size, spread)
		}
	}
	return nil
}

func validateLoadtestReport(report loadtest.RunReport, expected int) error {
	if report.Started != int64(expected) || report.Connected != int64(expected) ||
		report.Entered != int64(expected) || report.Errors != 0 || report.UnexpectedDisconnects != 0 {
		return fmt.Errorf("load test incomplete: expected=%d started=%d connected=%d entered=%d errors=%d unexpected_disconnects=%d",
			expected, report.Started, report.Connected, report.Entered, report.Errors, report.UnexpectedDisconnects)
	}
	return nil
}

func loadLoadtestGroundMasks(itemListPath, itemNamePath, itemEffectPath, skillPath string) (map[uint16]byte, error) {
	catalog, err := data.LoadCatalog(itemListPath, itemNamePath, itemEffectPath, skillPath)
	if err != nil {
		return nil, err
	}
	masks := make(map[uint16]byte)
	for index, item := range catalog.Items {
		for _, effect := range item.StaticEffects {
			if effect.Name != "EF_GROUND" {
				continue
			}
			if effect.Value > 0 && effect.Value < 10 {
				masks[index] = byte(effect.Value)
			}
			break
		}
	}
	return masks, nil
}

func resolveLoadtestDataPath(path string) string {
	if filepath.IsAbs(path) || !strings.HasPrefix(filepath.ToSlash(path), "data/") {
		return path
	}
	if _, err := os.Stat(path); err == nil {
		return path
	}
	fallback := filepath.Join("..", "..", path)
	if _, err := os.Stat(fallback); err == nil {
		return fallback
	}
	return path
}

func parseLoadtestServerAddresses(value, fallback string) ([]string, error) {
	if strings.TrimSpace(value) == "" {
		value = fallback
	}
	parts := strings.Split(value, ",")
	addresses := make([]string, 0, len(parts))
	for _, part := range parts {
		address := strings.TrimSpace(part)
		if address == "" {
			return nil, fmt.Errorf("servers must not contain an empty address")
		}
		if _, _, err := net.SplitHostPort(address); err != nil {
			return nil, fmt.Errorf("invalid TMSrv address %q: %w", address, err)
		}
		addresses = append(addresses, address)
	}
	return addresses, nil
}

func loadLoadtestClientIntegrity(path string) (model.ClientIntegrityFile, error) {
	file, err := data.LoadClientIntegrity(path)
	if err == nil || filepath.IsAbs(path) || !errors.Is(err, os.ErrNotExist) {
		return file, err
	}
	// `go test ./cmd/loadtest` runs from this package directory, while the
	// executable runs from SOURCE/SERVER/. Resolve the repository-relative default
	// from either working directory without changing custom absolute paths.
	fallback := filepath.Join("..", "..", path)
	if _, statErr := os.Stat(fallback); statErr == nil {
		return data.LoadClientIntegrity(fallback)
	}
	return file, err
}

func seedTemplateSource(target *store.PostgresStore, accountName, password, templatePath string, class int) error {
	if existing, err := target.LoadAccount(accountName); err == nil && existing != nil {
		return nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	source, err := buildTemplateSourceAccount(accountName, password, templatePath, class)
	if err != nil {
		return err
	}
	if err := target.CreateAccount(source); err != nil {
		return fmt.Errorf("create synthetic source account: %w", err)
	}
	log.Printf("loadtest: seeded synthetic source from template class=%d", class)
	return nil
}

func buildTemplateSourceAccount(accountName, password, templatePath string, class int) (*model.Account, error) {
	if class < 0 || class > 3 {
		return nil, fmt.Errorf("template-class must be between 0 and 3")
	}
	payload, err := os.ReadFile(templatePath)
	if err != nil {
		return nil, fmt.Errorf("read character template: %w", err)
	}
	var templates model.CharacterTemplateFile
	if err := json.Unmarshal(payload, &templates); err != nil {
		return nil, fmt.Errorf("decode character template: %w", err)
	}
	var template *model.CharacterTemplate
	for i := range templates.Classes {
		if int(templates.Classes[i].Class) == class {
			template = &templates.Classes[i]
			break
		}
	}
	if template == nil {
		return nil, fmt.Errorf("character template class %d is missing", class)
	}
	hash, err := account.HashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("hash synthetic source password: %w", err)
	}
	return &model.Account{
		Name: accountName, PasswordHash: hash,
		Chars: []model.Char{template.NewCharacter("LoadSeed", templates.Spawn)},
	}, nil
}

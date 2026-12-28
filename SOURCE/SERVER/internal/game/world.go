// Package game owns the game state: one World runs in a single goroutine
// (actor model, no mutexes). Session commands and game ticks are processed
// sequentially by its loop.
package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/data"
	"wydgo/internal/lang"
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

// command is a packet received from a session (nil pkt means disconnect).
type command struct {
	kick            *kickRequest
	teleport        *teleportRequest
	bosses          *bossesRequest
	globalDrop      *globalDropRequest
	quiz            *quizRequest
	pvpDoor         *pvpDoorRequest
	recovery        *persistenceRecoveryRequest
	oxEvent         *oxEventRequest
	colosseum       *colosseumRequest
	premium         *premiumEvent
	npcDefinitions  *npcDefinitionEvent
	control         *controlRequest
	accountPresence *accountPresenceRequest
	staff           *staffRequest
	s               *net.Session
	pkt             []byte
	login           *loginResult
	quarantine      []quarantineStatus
	loginReload     *loginReloadResult
	channelTicket   *channelTicketReserved
	guildSync       *guildSyncEvent
	channelMessage  *store.ChannelMessage
	// apply runs on the actor; it carries a worker's result back.
	apply     func()
	entryRead *entryReadResult
	queuedAt  time.Time
	// replayDeferred marks an inbound packet that already passed validation and
	// waited behind its player's persistence reservation.
	replayDeferred bool
	// A shutdown request runs on the World goroutine like any other command.
	// This lets the final drain observe consistent state without racing a handler.
	shutdown chan error
}

type commandBatchQueue struct {
	head int16
	tail int16
}

const commandBatchEnd = int16(-1)

type loginResult struct {
	transfer *channelTicket
	// durableTicket is the hash of a durable channel ticket (W9 phase 2);
	// durableSlot is its character slot once the lease claim consumed it.
	durableTicket []byte
	durableSlot   int
	accountName   string
	account       *model.Account
	err           error
	// sanctions is the durable state read with authentication; sanctionErr
	// rejects the login because a ban cannot be ruled out.
	sanctions   store.SanctionState
	sanctionErr error
	// Captured by the World before asynchronous authentication starts.
	sanctionVersion uint64
}

const (
	playerEntryX = uint16(2100)
	playerEntryY = uint16(2100)
)

func pinAccountEntryPositions(account *model.Account) {
	if account == nil {
		return
	}
	for i := range account.Chars {
		if account.Chars[i].Name != "" {
			account.Chars[i].X = playerEntryX
			account.Chars[i].Y = playerEntryY
		}
	}
}

// saveAccount is the world's sole persistence boundary. Current position is
// session state: saves project Char.X/Y to a legacy neutral point in a copy,
// leaving the live session intact. Reentry city comes from the hometown bits
// persisted in Score.Merchant.
func (w *World) saveAccount(account *model.Account) error {
	save, err := w.prepareAccountSave(account)
	if err != nil {
		return err
	}
	if err := save(); err != nil {
		return err
	}
	refreshArchMortalLevel(account)
	return nil
}

// prepareAccountSave checks ownership and detaches the snapshot on the actor.
func (w *World) prepareAccountSave(account *model.Account) (func() error, error) {
	if conflict := w.criticalAccountStateConflict(account); conflict != noConflict {
		return nil, conflict.busy()
	}
	if err := w.syncPersistenceAllowed("account"); err != nil {
		return nil, err
	}
	snapshot := w.durableAccount(account)
	w.stampDirectEconomy(snapshot, "", economy(model.EconomyReasonSession, "account save"))
	return func() error { return w.store.SaveAccount(snapshot) }, nil
}

// asyncSaveStore exposes asynchronous saves for autosave. Stores without this
// interface fall back to synchronous saves, leaving fsync on the game loop.
type asyncSaveStore interface {
	SaveAccountAsync(acc *model.Account) error
}

// saveAccountAsync is the legacy nil-owner autosave adapter. Staged autosave
// submits through queueAccountAutoSave instead of this fallback.
func (w *World) saveAccountAsync(account *model.Account) error {
	if conflict := w.criticalAccountStateConflict(account); conflict != noConflict {
		return conflict.busy()
	}
	if err := w.syncPersistenceAllowed("legacy account autosave"); err != nil {
		return err
	}
	snapshot := accountPersistenceSnapshot(account)
	pauseDurableLifetimes([]*model.Account{snapshot}, w.now().Truncate(autosavePauseStep))
	if as, ok := w.store.(asyncSaveStore); ok {
		return as.SaveAccountAsync(snapshot)
	}
	return w.store.SaveAccount(snapshot)
}

// Player holds a session, account, selected character, and world ID in memory.
type Player struct {
	hellGateRetry, medalRetry claimRetry
	runeTrackRetry            claimRetry
	pendingPoison             *poisonReplacement
	formRevision              uint32
	guardTimers               [2]time.Time
	Session                   *net.Session
	Account                   *model.Account
	Char                      *model.Char
	CharSlot                  int
	ID                        uint16
	InWorld                   bool
	// Character-session labels; never persisted or shared by account slots.
	TabText       string
	TabColor      byte
	StatusMessage string
	// PersistencePoisoned excludes uncertain or partially mutated RAM from
	// disconnect/autosave persistence after a handler or transaction failure.
	PersistencePoisoned bool
	// Actor-only token invalidated by character reset, even when the same
	// Player, character slot and numeric ID are reused.
	criticalLifecycle *criticalPlayerLifecycle
	// Consecutive certified autosave rejections and the next eligible slice.
	autoSaveRejections uint8
	autoSaveRetryAt    time.Time
	sysQuitSavedAt     time.Time // last write that the client requested
	// persistenceRetryAt delays timer-driven writes after a certified rejection.
	persistenceRetryAt time.Time
	// Keep the visible expiry separate from a reserved account snapshot.
	expiredMountDeadline int64
	expiredMountScore    *model.Score
	// entryRead is the pending sidecar read of this character selection.
	entryRead     *entryRead
	deleteRequest *characterDeleteRequest
	// sceneIncomplete marks a view whose creations waited for queue room.
	sceneIncomplete  bool
	sceneRepairs     map[uint16]bool
	sceneFollowups   int
	groundSceneSpace string // Last runtime used for permanent slate projections.
	X, Y             uint16 // current position tracked from movement packets 0x366
	// QuestZoneEntry is the native QuestFlag: the quest zone this player was
	// teleported into by its NPC. Runtime only; cleared by the zone reset.
	QuestZoneEntry string
	// QuestZoneTimer records that this client shows an area countdown (quest
	// zone, clear area or Hidden Valley access); AreaTimerDeadline is the end
	// it was sent for, so a changed deadline is resent once.
	QuestZoneTimer    bool
	AreaTimerDeadline time.Time
	// A reset recall remains due until the player leaves this public area.
	questZoneResetArea   *model.QuestZone
	questZoneRecallAfter time.Time
	// SentWeather is the weather this client last received (0x114 or 0x18B).
	SentWeather      int
	AirMoveActive    bool
	AirMoveRoute     int
	AirMoveStartedAt time.Time
	AirMoveSourceX   uint16
	AirMoveSourceY   uint16
	// NPC whose shop is open. The 7.48 buy packet has TargetID=0, so the
	// server uses this authoritative ID rather than trusting the packet.
	shopGeneration uint32
	shopQuote      *merchantQuote
	sealSelection  sealSelection
	ShopNPC        uint16
	ShopTax        uint32
	CraftNPC       uint16
	CargoNPC       uint16
	// PremiumNPC is the premium shop opened by this player and PremiumVersion
	// the catalog version it showed (premium_shop.go).
	PremiumNPC     uint16
	premiumReceipt premiumPurchaseReceipt
	PremiumVersion uint32
	// Ephemeral tax/war collector context. Confirmation 0x28F may reuse only
	// the NPC the player actually opened, for a few seconds.
	CityWarNPC          uint16
	CityWarCity         int
	CityWarGuild        uint16
	CityWarUntil        time.Time
	LastDropList        time.Time
	lastPartyManagerID  uint32
	lastGuildBoardID    uint32
	nextGuildBoard      time.Time
	guildBoardRead      *wire.GuildBoardRequest
	nextPartyManager    time.Time
	nextPartyPassword   time.Time
	LastCraft           time.Time
	pendingComposition  bool
	pendingGamble       bool
	DeadAt              time.Time
	PotionReadyAt       time.Time
	LastPremiumFirework time.Time
	SkillReady          map[int]time.Time
	NextRegen           time.Time
	NextCPRecovery      time.Time
	NextMountTick       time.Time
	// Remaining whole hours live on the egg (EF_INCUDELAY). These fields track
	// only the current online hour for that equipped egg; it resets on unequip,
	// character switch, or disconnect, as in the native client.
	EggIncubationUID      string
	NextEggIncubationTick time.Time
	// Cooldown shared by the /kingdom and /king commands.
	NextKingdomTeleport time.Time
	Visible             map[uint16]struct{} // entities currently materialized for this client
	Party               *Party
	InviteFrom          uint16
	InviteUntil         time.Time
	challengeEncounter  uint64
	ChallengeID         uint64
	ChallengeFrom       uint16
	ChallengeSession    *net.Session
	ChallengeMode       uint32
	ChallengeUntil      time.Time
	// Pending guild invitation. Bind it to the guild incarnation until expiry.
	GuildInviteFrom     uint16
	GuildInviteUntil    time.Time
	guildInviteInstance guildIncarnation
	// Native recruitment cooldown (0x3D5). It is ephemeral, resets on character
	// switch, and is never accepted as client-supplied state.
	NextGuildInvite time.Time
	// Authoritative summon targets: the owner's target first, or their attacker.
	CombatTargetID uint16
	LastAttackerID uint16
	LastAttackAt   time.Time
	LastAttackTick uint32
	// Skills use the native per-skill SkillData.Delay and must not share the
	// physical swing gate with a normal attack. A shared gate made an auto
	// attack arriving just before a spell silently discard the spell packet.
	// Keep a small per-skill tick history for replay/order checks and a global
	// timestamp only as a packet-flood floor.
	LastSkillAt    time.Time
	LastSkillTicks map[int]uint32
	AttackProgress uint16
	// The 7.48 client may repeat Action while walking. These fields retain the
	// last published destination to suppress only repetitions of the same plan;
	// a changed destination retains the validated new origin and Route[24] for
	// observer interpolation.
	MovePublished        bool
	MovePublishedStartX  uint16
	MovePublishedStartY  uint16
	MovePublishedTargetX uint16
	MovePublishedTargetY uint16
	MovePublishedRoute   [maxMovementRouteBytes]byte
	// A published route animates the client immediately, but authoritative
	// position advances only on the World clock. A valid 24-tile intention
	// cannot grant range, pickup, or interaction at its future destination.
	MoveAuthorityRoute        []byte
	MoveAuthorityStep         int
	MoveAuthorityCatchupSteps int
	MoveAuthorityX            uint16
	MoveAuthorityY            uint16
	MoveAuthorityStartedAt    time.Time
	MoveAuthorityStepInterval time.Duration
	Trade                     *TradeState
	GhostShop                 *GhostShop
	// Ghost shop open in this client, used to close affected buyers when the
	// clone disappears.
	BrowsingGhostShopID uint16
	browseSerial        uint64
	PKMode              bool
	// GuildDisable masks public guild affiliation for this live character;
	// the authoritative Char guild fields remain unchanged and this flag is
	// cleared on character/session reset.
	GuildDisable bool
	// SpecialCoins are named counters persisted by character UID alongside buffs
	// in the session-state sidecar.
	SpecialCoins map[string]uint32
	// Ephemeral active-character probe. Cleared on success, rejection, timeout,
	// logout, and relogin; it is never part of the persisted aggregate.
	clientIntegrityPending *clientIntegrityPending
	// One-time quotes bind the current character and transaction inputs.
	celestialQuote *pendingCelestialQuote
	kibitaQuote    *pendingKibitaQuote
	incomingTrade  *TradeState
	lastInvitation uint64
	// Session-owned evidence for staff. Character selection does not clear it.
	activity activityMonitor
}

// Party is World-owned state, never persisted in the account. Members always
// contains the leader first, followed by members in joining order.
type Party struct {
	Members  []*Player
	closed   bool // Explicit dissolution invalidates pending Nightmare reconnects.
	group    uint32
	view     uint32
	managed  bool
	mode     byte
	password [32]byte
}

// Mob is a live NPC/monster instance of an NPCDef in the world.
type Mob struct {
	formation        *generatorFormation
	formationSlot    int
	crystalRole      crystalPhase
	GuildWarTower    bool
	noatumActor      uint8
	ID               uint16
	Def              *model.NPCDef
	X, Y             uint16
	HP               uint32
	Dead             bool
	GenerIndex       int
	LeaderID         uint16
	Segments         [model.MaxGenerSegments]model.GenerSegment
	RouteType        int
	SegmentProgress  int
	SegmentDirection int
	WaitUntil        time.Time
	NextMove         time.Time
	// trail holds the tiles of the published walk for attack validation.
	trail       *mobTrail
	TargetID    uint16
	NextAttack  time.Time
	Affects     [16]model.Affect
	SummonerID  uint16
	SummonKind  byte
	SummonRange int
	guardKind   guardKind
	ExpiresAt   time.Time
	Awake       bool
	InstanceID  string

	pendingDefeat       bool
	waitingForTile      bool
	periodicKillRetryAt time.Time
	pendingPoison       *poisonReplacement

	// Thorn wall lifetime pauses while the wall takes damage (native peace-only
	// countdown). wallHP is the HP seen at the previous Sephira tick.
	wallHP          uint32
	wallCombatUntil time.Time

	// generator is the NPCGener entry that spawned this mob. NPCGener.txt reuses
	// some indexes (3856 is both Kefra and a Grim_Lock group), so the index
	// alone cannot identify the counter to lower when the mob dies.
	generator *generState
	// Keep an unpublished Colosseum death indexed until its reward settles.
	colosseumRetiring bool
	// Keep an unpublished add death indexed after its boss encounter ends.
	bossAddRetiring bool
}

const (
	summonKindBM byte = iota + 1
	summonKindContract
	summonKindMount
	summonKindThornWall
)

type generState struct {
	colosseum    bool
	def          model.NPCGener
	leader       *model.NPCDef
	follower     *model.NPCDef
	current      int
	nextGenerate time.Time
	respawns     []generatorRespawn
}

type GroundItem struct {
	ID     uint16
	Item   model.Item
	X, Y   uint16
	Expire time.Time
	// Rotate is the object's map orientation. Ordinary drops use 0; permanent
	// objects load their rotation from data/world/init_items.csv.
	Rotate byte
	// Permanent marks world fixtures (gate, door, cannon, tower). They neither
	// expire nor permit pickup. The native server keeps them below g_dwInitItem,
	// a range never swept by decay.
	Permanent bool
	// InstanceID temporarily restricts loot from a runtime to its members.
	// Cleanup may release it to the public world when that run ends, according
	// to the event's rules.
	InstanceID string
	// waterRewardRuntime remains set after the room releases the scroll publicly.
	waterRewardRuntime  string
	waterRewardRestored bool
	// State is 0 for closed or 1 for open. Only doors use it. The native server
	// changes it with MSG_UpdateItem rather than recreating the object.
	State byte
	// OwnerUID and the owner's current party may pick the item up until
	// ProtectedUntil; afterwards it is public (ground_rules.go). Empty OwnerUID
	// is public.
	OwnerUID             string
	ProtectedUntil       time.Time
	deferProtectionStart bool
	// Actor-owned claim retained through persistence completion delivery.
	criticalPickup uint64
	// Pending source removals reserve an ID but must not expose ground loot.
	criticalDrop uint64
	// A closed permanent gate has one pending key consumption at a time.
	criticalGate bool
}

func (g *GroundItem) criticalReserved() bool {
	return g != nil && (g.criticalPickup != 0 || g.criticalDrop != 0 || g.criticalGate)
}

// TMSrv calls this counter "MinuteGenerate", but TIMER_MIN runs every 12000 ms.
// Keeping this tick preserves existing NPCGener.txt values.
const npcGenerMinute = 12 * time.Second
const accountAutoSaveInterval = 3 * time.Second
const accountAutoSaveBuckets = 6
const accountAutoSaveSliceInterval = accountAutoSaveInterval / accountAutoSaveBuckets

// The native server restores one point of negative CP every 450 second cycles
// (Server.cpp/RegenMob.cpp). The session counter resets on world entry; CP
// itself remains persisted on the character.
const chaosRecoveryInterval = 450 * time.Second

// questZoneResetInterval ports the WYD 7.48 quest-zone reset: SecCounter%1200
// with TIMER_SEC=500ms, or ten real minutes.
const questZoneResetInterval = 10 * time.Minute
const npcGenerSummaryInterval = time.Minute

type npcGenerLogMode byte

const (
	npcGenerLogQuiet npcGenerLogMode = iota
	npcGenerLogSummary
	npcGenerLogVerbose
)

type npcGenerLogStats struct {
	groups      int
	mobs        int
	relocations int
}

type WorldOption func(*World)

// WithQuests supplies parsed quests.json. NewWorld validates each NPC against
// the quest entries (existence and reserved type) once both sides are present;
// invalid configuration fails startup instead of being silently ignored.
func WithQuests(file model.QuestFile) WorldOption {
	return func(w *World) { w.questFile = file }
}

func WithQuestZones(file model.QuestZoneFile) WorldOption {
	return func(w *World) { w.questZones, w.clearAreas = file.Zones, file.ClearAreas }
}

// WithUxmal supplies the authoritative Rune Track template. An NPC starts the
// event, so no artificial EF_VOLATILE rule is needed.
func WithUxmal(instance model.VolatileInstance) WorldOption {
	return func(w *World) {
		copy := cfgCopy(instance)
		w.uxmal = &copy
	}
}

// WithInitItems supplies permanent world fixtures (gates, doors, cannons,
// towers). They enter the map at startup and remain there.
func WithInitItems(objetos []model.InitItem) WorldOption {
	return func(w *World) { w.initItems = objetos }
}

func WithNPCGenerLog(mode string) WorldOption {
	return func(w *World) {
		switch strings.ToLower(strings.TrimSpace(mode)) {
		case "quiet":
			w.npcGenerLogMode = npcGenerLogQuiet
		case "verbose":
			w.npcGenerLogMode = npcGenerLogVerbose
		default:
			w.npcGenerLogMode = npcGenerLogSummary
		}
	}
}

func WithTeleports(teleports []model.Teleport) WorldOption {
	return func(w *World) {
		w.teleports = append([]model.Teleport(nil), teleports...)
	}
}

func WithGameplayConfig(config model.GameplayConfig) WorldOption {
	return func(w *World) {
		w.gameplay = config
	}
}

// WithLoadtestSpawn enables an alternate spawn only for accounts whose login
// starts with the configured prefix. An empty prefix disables it and keeps
// 2100,2100 for real players.
func WithLoadtestSpawn(spawn model.CharacterSpawn, accountPrefix string) WorldOption {
	return func(w *World) {
		w.loadtestSpawn = spawn
		w.loadtestAccountPrefix = strings.ToLower(strings.TrimSpace(accountPrefix))
	}
}

func WithLoadtestSpawnGroupSize(size int) WorldOption {
	return func(w *World) { w.loadtestSpawnGroupSize = size }
}

// WithMounts supplies mount stat bonuses by type. Without it, the mount slot
// adds no attributes.
func WithMounts(catalog model.MountCatalog) WorldOption {
	return func(w *World) {
		w.mounts = catalog
	}
}

// World exclusively owns game state.
type World struct {
	hellGateTurn, medalTurn int
	reactionOutput          *combatReactions
	poisonDeadlines         map[*Mob]time.Time
	nextFormRevision        uint32
	rosterDepth             int
	rosterDirty             map[*Party]int
	cluster                 *ChannelCluster
	bossesPending           atomic.Bool
	pvpDoorPending          atomic.Bool
	recoveryPending         atomic.Bool
	oxEventPending          atomic.Bool
	colosseumPending        atomic.Bool
	kickPending             atomic.Bool
	kickEpoch               string
	staffOps                staffOpsState
	loginHistory            loginHistoryWorker
	kickReceipts            map[string]kickReceipt
	teleportPending         atomic.Bool
	teleportReceipts        map[string]teleportReceipt
	bossesEpoch             string
	bossesReceipts          map[string]bossesReceipt
	globalDropPending       atomic.Bool
	globalDropEpoch         string
	globalDrop              *globalDropState
	globalDropReceipts      map[string]globalDropReceipt
	quizPending             atomic.Bool
	quizEpoch               string
	quiz                    *quizState
	quizReceipts            map[string]quizReceipt
	controlPending          atomic.Bool
	commands                chan command
	// Dormant S2 owner: enabled only after reservation/lifecycle integration.
	criticalWrites *criticalPersistenceOwner
	// Prepared summons and instance mobs hold IDs before entering live indexes.
	criticalSummonIDs   map[uint16]*Mob
	criticalSummonTiles map[criticalTeleportTile]*Mob
	// Destination tiles remain unavailable until a teleport settles.
	criticalTeleportTiles map[criticalTeleportTile]*Player
	// At most one retained disconnect per live Player; no packet queue is kept.
	criticalDisconnects map[*net.Session]*criticalDisconnect
	// criticalDeferred preserves per-session packet order while a player's
	// account or character write is reserved. Packets are never discarded.
	criticalDeferred      map[*net.Session][]deferredCommand
	criticalDeferredCount int
	// terminalPersistence permits inline writes only for the final shutdown
	// snapshot; syncPersistenceRejected logs each unmigrated operation once.
	terminalPersistence     bool
	syncPersistenceRejected map[string]bool
	// criticalAccountContainment isolates failed operations and participants.
	// Quarantine retains their fences without stopping unrelated admission.
	criticalAccountContainment bool
	criticalQuarantine         map[uint64]time.Time
	// Exact transactions of account-only quarantines and their status checks
	// (critical_persistence_quarantine.go).
	criticalQuarantineXID map[uint64]string
	// Last final or unknown status read for each quarantine, for staff.
	quarantineLastStatus map[uint64]string
	// Logins waiting for a closed previous owner to settle (W4/D4).
	waitingLogins          map[string]*waitingLogin
	quarantineCheckAt      time.Time
	quarantineCheckRunning bool
	quarantineRemaining    int
	quarantineCancel       func()
	// criticalPersistenceWorkers > 0 enables the coordinator in NewWorld.
	criticalPersistenceWorkers  int
	criticalPersistenceCapacity int
	// pendingCommands retains the remainder of a batch when the tick deadline
	// arrives. World remains the sole writer of this queue.
	pendingCommands          []command
	pendingCommandHead       int
	commandBatchScratch      []command
	commandBatchOrderScratch []*net.Session
	commandBatchQueues       map[*net.Session]commandBatchQueue
	commandBatchNext         [worldCommandBatchLimit]int16
	players                  map[*net.Session]*Player
	playersByID              map[uint16]*Player
	playersByCharacterUID    map[string]*Player
	playersByName            map[string]*Player
	accountSessions          map[string]*net.Session
	authClientsByIP          map[string]map[*net.Session]struct{}
	authClientsByNetwork     map[string]map[*net.Session]struct{}
	authPending              map[*net.Session]bool
	authSlots                chan struct{}
	// hashSlots bound PBKDF2 work only (auth_hash.go); authSlots bound the
	// authentication goroutines in flight, including their storage reads.
	hashSlots           chan struct{}
	operational         OperationalConfig
	networkAdmission    compiledNetworkAdmission
	networkAdmissionErr error
	authRateByIP        map[string]*fixedWindowRate
	authRateByAccount   map[string]*fixedWindowRate
	chatRateByAccount   map[string]*fixedWindowRate
	// security aggregates violations per connection at every phase (including
	// before login), without trusting packet-supplied identity fields.
	security map[*net.Session]*securityState
	// charNames is an in-memory lowercase character-name index populated at
	// startup for legacy non-transactional stores (JSONStore). Transactional
	// stores (PostgreSQL) enforce uniqueness in the database and leave this nil.
	charNames map[string]struct{}
	// charNameClaims tracks temporary in-flight character-name mutations
	// (create, extract, delete, seal) until each operation reaches a final
	// outcome, including verified quarantine recovery.
	charNameClaims         map[string]*characterNameClaim
	store                  store.Store
	npcs                   []model.NPCDef
	npcDefsByName          map[string]*model.NPCDef
	npcRoles               NPCRoles
	validateNPCRolesAtBoot bool
	mobs                   []*Mob
	mobsByID               map[uint16]*Mob
	mobListIndex           map[uint16]int
	mobCells               map[uint32]map[uint16]*Mob
	playerCells            map[uint32]map[uint16]*Player
	mobCell                map[uint16]uint32
	playerCell             map[uint16]uint32
	activeMobs             map[uint16]*Mob
	mobActivationScratch   map[uint16]*Mob
	summons                map[uint16]*Mob
	hatchlings             map[uint16]*Mob // owner ID within this channel
	sephiraObjects         map[uint16]*Mob
	sephiraTickAt          time.Time
	generators             []generState
	generatorByIndex       map[int]int
	reservedGenerators     map[int]string
	nextMobID              uint16
	items                  map[uint16]model.ItemDef
	hellStorePools         [hellStoreAmulet + 1][]uint16
	skills                 map[int]model.SkillDef
	groundItems            map[uint16]*GroundItem
	shopSerial             uint64
	ghostShops             map[uint16]*GhostShop
	ghostShopHonorAt       map[*GhostShop]time.Time           // next honor point per listing
	ghostShopHonorState    map[*GhostShop]*ghostShopHonorMeta // per-World closing and overcap log state
	magicChamberRunes      map[string]magicChamberRun         // rune colors and bonus, by run
	gateRelockAt           map[uint16]time.Time               // key-opened gate -> relock time
	colosseum              *colosseumRuntime
	oxQuizMode             bool // Automatic OX event is active.
	ox                     *oxRuntime
	groundItemCells        map[uint32]map[uint16]*GroundItem
	groundItemCell         map[uint16]uint32
	groundExpiry           groundItemExpiryHeap
	groundExpiryByID       map[uint16]time.Time
	ghostShopCells         map[uint32]map[uint16]*GhostShop
	ghostShopCell          map[uint16]uint32
	nextItemID             uint16
	nextPartyGroup         uint32
	nextAutoSave           time.Time // Startup deadline. Zero lets each delivered tick run a slice.
	autoSaveBucket         uint8
	autoSaveScratch        []*Player
	activationScratch      activationNeighborhood // one recomputeMobsNearCell pass
	nextTimedItemSweep     time.Time
	mountDeadlines         map[*Player]int64
	nextMountDeadline      int64
	dropListIndex          *dropListData
	dropListEventIndex     *dropListData
	dropListGeneration     uint32
	dropListEvent          *globalDropState
	dropRates              [model.MaxCarry]int // native drop rate by carry slot
	volatiles              model.VolatileCatalog
	mounts                 model.MountCatalog
	charSpawn              model.CharacterSpawn
	loadtestSpawn          model.CharacterSpawn
	loadtestAccountPrefix  string
	loadtestSpawnGroupSize int
	loadtestSpawnPoints    []model.CharacterSpawn
	loadtestSpawnReady     bool
	charTemplates          [4]model.CharacterTemplate
	terrain                model.TerrainMap
	npcGenerLogMode        npcGenerLogMode
	npcGenerLog            npcGenerLogStats
	nextGenerLog           time.Time
	gameplayLogMode        gameplayLogMode
	gameplayLog            gameplayLogStats
	nextGameplayLog        time.Time
	teleports              []model.Teleport
	gameplay               model.GameplayConfig
	clientIntegrity        model.ClientIntegrityFile
	// guilds is the canonical registry loaded from guilds.json. Char.GuildID
	// is only a denormalized copy repaired at login.
	guilds              *model.GuildRegistry
	warConfig           model.GuildWarConfig
	warLocation         *time.Location
	warNextTick         time.Time
	warInitialized      bool
	warMedalSweep       warMedalSweep
	noatumNextSeal      time.Time
	noatumSeals         map[*Player]model.CastleSealProgress
	noatumActors        [7]*Mob
	noatumEvictions     map[*Player]time.Time
	playerChallenge     *playerChallengeMatch
	waitingChallenge    *challengeDecision
	cityWarRunning      bool
	cityFighters        map[*Player]cityFighter
	cityWarScores       [4]map[uint16]uint64 // frozen at deadline across persistence retries
	warNotices          []scheduledWarNotice
	cityAdmission       cityOpening
	pendingGuildRepairs map[*Player]*model.Char
	towerDeadline       towerCutoff
	warNoticeNext       time.Time
	// questsByNPC is the quest allowlist; NPCs absent here never offer quests.
	questFile   model.QuestFile
	initItems   []model.InitItem
	questsByNPC map[string]*model.QuestDef
	// questZones are rectangles that return every player inside to town each
	// reset cycle (WYD 7.48 ClearArea). nextQuestZoneReset uses wall-clock time,
	// not tick count, to preserve ten real minutes even after delayed ticks.
	questZones []model.QuestZone
	// clearAreas are emptied by the same cycle without an NPC entry guard
	// (native ClearArea, such as the Game Room territories).
	clearAreas []model.QuestZone
	// commandAuthorizer checks staff capabilities for in-game commands such
	// as /goto (staff_goto.go); nil disables every privileged command.
	commandAuthorizer  func(account, capability string) bool
	nextQuestZoneReset time.Time
	nextQuestZoneGuard time.Time
	// weather is the world weather sent in 0x114 and 0x18B (weather.go).
	weather           int
	nextWeatherChange time.Time
	nextWeatherSync   time.Time
	weatherRNG        RNG
	// Premium shop state (premium_shop.go): the staff catalog, the background
	// poll of catalog/credits, and credits whose write is still in flight.
	premiumCatalog      store.PremiumCatalog
	premiumNextPoll     time.Time
	premiumPolling      atomic.Bool
	premiumCreditCursor store.DonateCreditCursor
	premiumInFlight     map[int64]bool
	npcDefinitionState  *npcDefinitionRuntime
	mountBlueprints     map[*model.NPCDef]map[int]model.Item
	uxmal               *model.VolatileInstance
	// channel is the native ServerIndex+1. Citizenship is per channel; another
	// channel's citizens receive no bonus here. A single instance uses channel 1.
	channel byte
	// metrics and lastTickStart are this channel's actor diagnostics (metrics.go).
	metrics       *channelMetrics
	lastTickStart time.Time
	// Entry reads off the actor (entry_reads.go): pending login reloads and
	// the bounded worker slots shared by reloads and sidecar reads.
	asyncEntryReads bool
	loginReloads    map[*net.Session]*loginReload
	entryReadSlots  chan struct{}
	// leases is this process's account lease client (account_leases.go, W9).
	leases           *AccountLeases
	leaseReconcileAt time.Time
	// leaseHolders maps an account key to the admitted session that holds
	// its lease; leaseReleases holds ended sessions whose account writes
	// have not settled: account key to session ID.
	leaseHolders  map[string]*net.Session
	leaseReleases map[string]int64
	// remoteChannels are served by other processes; remoteTransfers holds
	// durable ticket issues in flight (channel_migration.go, W9 phase 2).
	remoteChannels      map[byte]bool
	inboundReservations map[[32]byte]arrivalReservation
	remoteTransfers     map[*net.Session]*remoteTransfer
	// Guild row versions between processes (guild_sync.go, W9 phase 3).
	// outbox carries messages to channels of other processes
	// (channel_outbox.go, W9 phase 4).
	outbox                *ChannelOutbox
	guildVersioning       bool
	guildVersions         map[uint16]int64
	guildRefreshPending   map[uint16]bool
	guildRefreshAll       bool
	guildRefreshInFlight  bool
	guildRefreshCommitted map[uint16]bool
	// Only the initiating World owns each pending kingdom change.
	pendingGuildKingdomChanges map[uint16]struct{}
	// shutdownSaveWorkers bounds concurrent terminal saves (shutdown.go).
	shutdownSaveWorkers int
	// panicRestart requests a supervised restart after a contained panic.
	panicRestart bool
	// messages and language select the text of server messages (messages.go).
	messages *lang.Catalog
	language lang.Language
	// Prevents informational packets not yet materialized from flooding logs
	// when clients send them every frame.
	lastProtocolNotice map[uint16]time.Time
	mobTickCounter     uint64
	// clock and rng provide time and randomness (clock.go). Production uses
	// real sources; tests inject controlled versions for deadlines and draws.
	clock Clock
	rng   RNG
	// shuttingDown blocks mutations during final draining and after maintenance.
	shuttingDown bool
	// shutdownErr preserves the first drain result. Repeated requests cannot
	// turn a real persistence failure into apparent success.
	shutdownErr      error
	shutdownStarted  bool
	shutdownFinished bool
	shutdownWaiters  []chan error
	// bosses holds extra boss behavior indexed by mob ID (boss.go). Every boss
	// also exists in mobs/mobsByID and participates in normal grid, visibility,
	// and combat handling. An empty map costs nothing for non-boss paths.
	bosses map[uint16]*BossRuntime
	// bossCatalog is loaded from data/content/boss/*.lua; bossSpawns holds live encounter
	// state (current instance and respawn deadline).
	bossCatalog      model.BossCatalog
	bossSpawns       []*bossSpawnState
	corruptedCrystal *corruptedCrystal
	// itemInstances are temporary rooms created by consumables. One World map
	// replaces per-room tickers and goroutines.
	itemInstances               map[string]*ItemInstance
	pendingRuneTrackLeaders     []pendingRuneTrackLeader
	pendingRoomDeaths           []pendingRoomDeath
	waterGroundRewards          map[string]waterGroundReward
	pendingWaterGroundRewards   map[string]struct{}
	pendingPublicGroundReleases map[uint16]pendingPublicGroundRelease
	nextWaterRewardRestore      time.Time
	instanceQuizAnswers         map[*ItemInstance]instanceQuizAnswers
	nextInstanceQuizCutoff      time.Time
	// playerInstance is the O(1) index of the current private gameplay space.
	// RuntimeIDs are server-only state and never enter the wire protocol. Lookup
	// retains a fallback for fixtures that construct instances directly.
	playerInstance map[uint16]string
	// Stable character identities detached from a private Water instance while
	// their sockets are offline. World IDs are deliberately not persisted.
	pendingInstanceMembers map[string]map[string]struct{}
	pendingInstanceLeaders map[string]string
	nightmarePartyRuns     map[string]int
	nextNightmareRunPrune  time.Time
	nightmarePartyReturns  map[string]nightmarePartyReturn
	hellGateRewards        []model.HellGateRewardClaim
	runeTrackRewards       map[string][]*runeTrackReward
	// GambleJackpot/Pool are durable global aggregates owned by World so bets,
	// accounts, and pools share one writer and transaction.
	gambleJackpot      uint32
	gamblePool         uint64
	instanceStateDirty bool
	// Per-runtime dirt (W8): runtime ID, or "" for channel globals, to the
	// version that last changed it. A keyed flush persists only these rows.
	instanceDirtyRuntimes map[string]uint64
	instanceDirtySeq      uint64
	// Dirty generations are actor-only tokens, never persisted or sent. An older
	// instance completion must not erase a mutation made after its snapshot.
	criticalInstanceGeneration   *criticalInstanceGeneration
	criticalInstanceAdmissionErr error
	criticalInstanceRetry        criticalRetry
	criticalInstanceRetryRow     string // last runtime saved alone after a rejection
}

// firstMobID starts the mob range; lower IDs belong to players.
const firstMobID = uint16(1000)

func isReservedNonPlayerEntityID(id uint16) bool {
	return (id >= 15001 && id <= 15100) ||
		(id > ghostShopIDBase && id < ghostShopIDBase+firstMobID)
}

// allocMobID reserves the next free mob ID.
//
// Two guards prevent previously observed failures:
//
//  1. Clamp before reservation so a zeroed counter never returns ID 0.
//  2. Skip live IDs after uint16 wraparound so respawns cannot overwrite mobs.
//
// Ground objects share the client's entity-ID namespace with mobs. Cannon IDs
// and virtual ghost-shop IDs stay reserved before those entities are spawned.
func (w *World) allocMobID() uint16 {
	if w.nextMobID < firstMobID {
		w.nextMobID = firstMobID
	}
	// Probe the mob range at most once.
	for attempts := 0; attempts <= int(^uint16(0)-firstMobID); attempts++ {
		id := w.nextMobID
		if w.nextMobID == ^uint16(0) {
			w.nextMobID = firstMobID
		} else {
			w.nextMobID++
		}
		if isReservedNonPlayerEntityID(id) {
			continue
		}
		if _, used := w.mobsByID[id]; used {
			continue
		}
		if _, reserved := w.criticalSummonIDs[id]; reserved {
			continue
		}
		if _, used := w.groundItems[id]; !used {
			return id
		}
	}
	log.Printf("ERROR: mob ID range exhausted (%d live mobs, %d ground objects)", len(w.mobsByID), len(w.groundItems))
	return 0
}

// NewWorld creates the world and materializes static NPCs as live mobs.
// NPC ClientIds start at 1000; player IDs start at 1.
func NewWorld(st store.Store, npcs []model.NPCDef, geners []model.NPCGener, catalog model.Catalog, dropRates [model.MaxCarry]int, volatiles model.VolatileCatalog, characterTemplates model.CharacterTemplateFile, terrain model.TerrainMap, options ...WorldOption) (*World, error) {
	prepared, err := PrepareWorld(npcs, geners, catalog, dropRates, volatiles, characterTemplates, terrain, options...)
	if err != nil {
		return nil, err
	}
	return prepared.Open(st)
}

// PreparedWorld contains validated local content. Only Open uses the store.
type PreparedWorld struct {
	world    *World
	npcSeeds []store.NPCDefinitionSeed
	bosses   []*bossSpawnState
}

// PrepareWorld validates local content and builds a world without store I/O.
func PrepareWorld(npcs []model.NPCDef, geners []model.NPCGener, catalog model.Catalog, dropRates [model.MaxCarry]int, volatiles model.VolatileCatalog, characterTemplates model.CharacterTemplateFile, terrain model.TerrainMap, options ...WorldOption) (*PreparedWorld, error) {
	if err := validateHuntingLandings(volatiles, terrain); err != nil {
		return nil, err
	}
	npcs = data.CloneNPCs(npcs)
	w := &World{
		players:                make(map[*net.Session]*Player),
		playersByID:            make(map[uint16]*Player),
		playersByCharacterUID:  make(map[string]*Player),
		playersByName:          make(map[string]*Player),
		accountSessions:        make(map[string]*net.Session),
		authClientsByIP:        make(map[string]map[*net.Session]struct{}),
		authClientsByNetwork:   make(map[string]map[*net.Session]struct{}),
		authPending:            make(map[*net.Session]bool),
		operational:            DefaultOperationalConfig(),
		authRateByIP:           make(map[string]*fixedWindowRate),
		authRateByAccount:      make(map[string]*fixedWindowRate),
		chatRateByAccount:      make(map[string]*fixedWindowRate),
		security:               make(map[*net.Session]*securityState),
		charNameClaims:         make(map[string]*characterNameClaim),
		npcs:                   npcs,
		npcDefsByName:          indexNPCDefinitionsByName(npcs),
		mobsByID:               make(map[uint16]*Mob),
		mobListIndex:           make(map[uint16]int),
		mobCells:               make(map[uint32]map[uint16]*Mob),
		playerCells:            make(map[uint32]map[uint16]*Player),
		mobCell:                make(map[uint16]uint32),
		playerCell:             make(map[uint16]uint32),
		activeMobs:             make(map[uint16]*Mob),
		summons:                make(map[uint16]*Mob),
		sephiraObjects:         make(map[uint16]*Mob),
		generatorByIndex:       make(map[int]int),
		reservedGenerators:     make(map[int]string),
		nextMobID:              1000,
		items:                  catalog.Items,
		skills:                 catalog.Skills,
		groundItems:            make(map[uint16]*GroundItem),
		ghostShops:             make(map[uint16]*GhostShop),
		groundItemCells:        make(map[uint32]map[uint16]*GroundItem),
		groundItemCell:         make(map[uint16]uint32),
		groundExpiryByID:       make(map[uint16]time.Time),
		ghostShopCells:         make(map[uint32]map[uint16]*GhostShop),
		ghostShopCell:          make(map[uint16]uint32),
		nextItemID:             10000,
		dropRates:              dropRates,
		volatiles:              volatiles,
		charSpawn:              characterTemplates.Spawn,
		terrain:                terrain,
		npcGenerLogMode:        npcGenerLogSummary,
		gameplayLogMode:        gameplayLogSummary,
		channel:                1, // a single instance uses channel 1
		gameplay:               model.DefaultGameplayConfig(),
		lastProtocolNotice:     make(map[uint16]time.Time),
		clock:                  realClock{},
		rng:                    realRNG{},
		weatherRNG:             realRNG{},
		itemInstances:          make(map[string]*ItemInstance),
		playerInstance:         make(map[uint16]string),
		pendingInstanceMembers: make(map[string]map[string]struct{}),
		pendingInstanceLeaders: make(map[string]string),
		nightmarePartyRuns:     make(map[string]int),
	}
	for _, option := range options {
		option(w)
	}
	if w.colosseum != nil {
		if err := w.colosseum.config.Validate(); err != nil {
			return nil, fmt.Errorf("colosseum configuration: %w", err)
		}
	}
	if w.warConfig.Enabled {
		if err := w.warConfig.Validate(); err != nil {
			return nil, fmt.Errorf("guild wars: %w", err)
		}
		w.warLocation, _ = time.LoadLocation(w.warConfig.Timezone)
	}
	if err := w.operational.Validate(); err != nil {
		return nil, fmt.Errorf("operational configuration: %w", err)
	}
	if w.networkAdmissionErr != nil {
		return nil, w.networkAdmissionErr
	}
	// No producer knows World before NewWorld returns. Instantiate the selected
	// operational capacities here instead of retaining hidden 1024/4 defaults.
	w.commands = make(chan command, w.operational.WorldCommandQueueCapacity)
	w.authSlots = make(chan struct{}, authInFlightCapacity(w.operational.AuthHashConcurrency))
	w.hashSlots = make(chan struct{}, w.operational.AuthHashConcurrency)
	w.channel = w.operational.ChannelID
	if err := w.gameplay.Validate(); err != nil {
		return nil, fmt.Errorf("global configuration: %w", err)
	}
	if w.uxmal != nil {
		if err := w.validateUxmalConfig(); err != nil {
			return nil, fmt.Errorf("Uxmal configuration: %w", err)
		}
	}
	// NPC Inventory is a STRUCT_ITEM blueprint. Fill quantities omitted in
	// converted JSON from itemlist before sending the first ShopList, so display
	// and purchase use the same state.
	if err := w.initShopItemDefaults(); err != nil {
		return nil, fmt.Errorf("initialize NPC stock: %w", err)
	}
	seeds, err := w.prepareNPCDefinitions(geners)
	if err != nil {
		return nil, fmt.Errorf("prepare NPC definitions: %w", err)
	}
	if err := w.validateWorldNPCReferences(); err != nil {
		return nil, err
	}
	if err := w.spawnInitItems(); err != nil {
		return nil, fmt.Errorf("world objects: %w", err)
	}
	if err := w.spawnServerFixtures(); err != nil {
		return nil, fmt.Errorf("server fixtures: %w", err)
	}
	for _, template := range characterTemplates.Classes {
		if template.Class < 4 {
			w.charTemplates[template.Class] = template
		}
	}
	templates := make(map[string]*model.NPCDef, len(w.npcs)*2)
	for i := range w.npcs {
		n := &w.npcs[i]
		templates[n.Name] = n
		templates[generName(n.Name)] = n
	}
	if err := w.bindColosseumTemplates(templates); err != nil {
		return nil, err
	}
	for _, g := range geners {
		if !g.Enabled {
			continue
		}
		// Item-activated rooms cannot share the permanent NPCGener population.
		// The WYD 7.48 file also contains Water generators with MinuteGenerate=-1
		// (one spawn at startup); retaining them would spawn monsters before the
		// ticket and duplicate them when the instance opens. Reserve generators
		// from authoritative item configuration, not a decorative NPCGener index.
		if owner := w.npcGeneratorReservation(g); owner != "" {
			w.reservedGenerators[g.Index] = owner
			continue
		}
		leaderName, followerName := g.Leader, g.Follower
		leader := templates[leaderName]
		if leader == nil {
			leader = templates[generName(leaderName)]
		}
		follower := templates[followerName]
		if follower == nil {
			follower = templates[generName(followerName)]
		}
		if leader == nil || follower == nil {
			return nil, fmt.Errorf("NPCGener[%d]: missing template (Leader=%q Follower=%q)", g.Index, g.Leader, g.Follower)
		}
		w.generatorByIndex[g.Index] = len(w.generators)
		w.generators = append(w.generators, generState{def: g, leader: leader, follower: follower})
	}
	bosses, err := w.prepareBosses()
	if err != nil {
		return nil, err
	}
	if err := w.prepareCorruptedCrystal(); err != nil {
		return nil, err
	}
	// Gameplay reads the item catalog and derived pools after preparation.
	if len(w.items) != 0 {
		w.hellStorePools = compileHellStorePools(w.items)
	}
	return &PreparedWorld{world: w, npcSeeds: seeds, bosses: bosses}, nil
}

func (w *World) validateWorldNPCReferences() error {
	if w.validateNPCRolesAtBoot {
		if err := w.validateNPCRoles(); err != nil {
			return fmt.Errorf("NPC roles: %w", err)
		}
	}
	if w.terrain.RequireClientFields {
		for _, route := range w.teleports {
			if !model.ClientFieldAvailable(route.SourceX, route.SourceY) || !model.ClientFieldAvailable(route.DestX, route.DestY) {
				return fmt.Errorf("teleport %q requires an unavailable client field", route.Name)
			}
		}
		for _, quest := range w.questFile.Quests {
			if dest := quest.Rewards.Teleport; dest != nil && !model.ClientFieldAvailable(dest.X, dest.Y) {
				return fmt.Errorf("quest %d requires an unavailable client field", quest.ID)
			}
		}
	}
	questIndex, err := indexQuests(w.questFile, w.npcs)
	if err != nil {
		return fmt.Errorf("quests: %w", err)
	}
	for _, quest := range w.questFile.Quests {
		for source, target := range quest.Rewards.WeaponExchange {
			if !isQuestWeapon(w.items[source]) || !isQuestWeapon(w.items[target]) {
				return fmt.Errorf("quest %d exchange %d -> %d requires known weapons", quest.ID, source, target)
			}
		}
		for _, reward := range quest.Rewards.Items {
			if !reward.AccountBound {
				continue
			}
			def, exists := w.items[reward.Index]
			if !exists {
				return fmt.Errorf("quest %d references unknown account-bound item %d", quest.ID, reward.Index)
			}
			if reward.FairyDays > 0 && timedItemDuration(def, reward.Index, fairySlot) <= 0 {
				return fmt.Errorf("quest %d item %d has no timed fairy configuration", quest.ID, reward.Index)
			}
		}
	}
	w.questsByNPC = questIndex
	return w.validateItemInstanceTemplates()
}

// Open attaches the prepared world to authoritative storage after fencing.
// Options passed here configure storage, peers and the shared channel actor.
func (prepared *PreparedWorld) Open(st store.Store, options ...WorldOption) (*World, error) {
	w := prepared.world
	if w == nil {
		return nil, fmt.Errorf("world preparation already opened")
	}
	seeds, bosses := prepared.npcSeeds, prepared.bosses
	*prepared = PreparedWorld{}
	w.store = st
	for _, option := range options {
		option(w)
	}
	if err := w.loadMaintenanceAtBoot(); err != nil {
		return nil, fmt.Errorf("load scheduled maintenance: %w", err)
	}
	start := w.now()
	w.nextAutoSave = start.Add(accountAutoSaveSliceInterval)
	w.nextQuestZoneReset = start.Add(questZoneResetInterval)
	w.nextGameplayLog = start.Add(gameplayLogSummaryInterval)
	if err := w.loadStoredNPCDefinitions(seeds); err != nil {
		return nil, fmt.Errorf("load PostgreSQL NPC definitions: %w", err)
	}
	if len(w.npcDefinitionState.versions) > 0 {
		// Installed definitions retain their addresses in all generator bindings.
		if err := w.validateWorldNPCReferences(); err != nil {
			return nil, err
		}
	}
	if err := w.bindBossTemplates(bosses); err != nil {
		return nil, err
	}
	// Shop mounts start alive (HP, food, lifespan) so they are not sold dead.
	w.initShopMounts()
	w.guilds = &model.GuildRegistry{Version: model.GuildRegistryVersion}
	if gs, ok := st.(guildStore); ok {
		registry, err := gs.LoadGuilds()
		if err != nil {
			return nil, fmt.Errorf("load guilds: %w", err)
		}
		w.guilds = registry
	}
	w.guilds.BindStoredWars(w.channel)
	// A cluster shares one registry in one process; versions are for separate processes.
	w.guildVersioning = w.guildVersioning && w.cluster == nil
	if w.guildVersioning {
		if err := w.loadGuildRowVersions(); err != nil {
			return nil, fmt.Errorf("load guild row versions: %w", err)
		}
	}
	// Transactional stores (PostgreSQL) enforce cross-account character-name
	// uniqueness inside each account commit. Only legacy stores without
	// transactional reservations populate a startup name index.
	if _, transactional := st.(criticalAccountStore); !transactional {
		if namer, ok := st.(interface {
			CharacterNames() (map[string]struct{}, error)
		}); ok {
			names, err := namer.CharacterNames()
			if err != nil {
				return nil, fmt.Errorf("index character names: %w", err)
			}
			w.charNames = names
		}
	}
	if w.cluster != nil {
		if err := w.cluster.attach(w); err != nil {
			return nil, err
		}
	}
	now := w.now()
	for i := range w.generators {
		w.spawnGroup(&w.generators[i]) // first call matches GenerateMob at startup
		w.scheduleGenerator(&w.generators[i], now)
	}
	w.flushNPCGenerLog(now, true)
	w.flushGameplayLog(now, true)
	// Bosses do not adopt NPCGener mobs: they spawn from their own catalog
	// (data/content/boss/*.lua), with separate positions and respawn behavior.
	if err := w.spawnPreparedBosses(bosses); err != nil {
		return nil, err
	}
	if err := w.restoreInstanceState(); err != nil {
		return nil, fmt.Errorf("restore instance state: %w", err)
	}
	// Start the coordinator last: startup restoration above may still write
	// inline, while every later command and tick write must not block World.
	if err := w.startCriticalPersistence(); err != nil {
		return nil, err
	}
	w.startLoginHistory()
	w.rebuildDropListData()
	return w, nil
}

func generName(s string) string { return strings.ReplaceAll(s, "_", " ") }

// allocPlayerID returns the lowest free ClientId from 1. Players use IDs below
// 1000; mobs start at 1000. Reusing a slot matches native TMSrv connection
// indexing, allowing a 7.48 relog to retain the same ID. If all 999 slots are
// occupied, it returns false instead of overwriting a visible player.
func (w *World) allocPlayerID() (uint16, bool) {
	var used [1000]bool
	// playersByID is authoritative for combat/visibility lookups. Check both
	// maps so a disconnect record awaiting cleanup cannot cause a collision.
	for id := range w.playersByID {
		if id > 0 && id < uint16(len(used)) {
			used[id] = true
		}
	}
	for _, p := range w.players {
		if p != nil && p.ID > 0 && p.ID < uint16(len(used)) {
			used[p.ID] = true
		}
	}
	for id := uint16(1); id < 1000; id++ {
		if !used[id] {
			return id, true
		}
	}
	return 0, false // world full (player limit)
}

func (w *World) scheduleGenerator(g *generState, now time.Time) {
	if w.generatorReservedForGuildWar(g.def) {
		return
	}
	if g.def.RespawnSeconds > 0 {
		g.nextGenerate = time.Time{}
		return
	}
	if g.def.MinuteGenerate > 0 {
		g.nextGenerate = now.Add(time.Duration(g.def.MinuteGenerate) * npcGenerMinute)
	}
}

// spawnGroup ports GenerateMob: a leader and MinGroup..MaxGroup followers,
// capped by MaxNumMob. StartRange scatters them around Start.
func (w *World) spawnGroup(g *generState) {
	if w.generatorReservedForGuildWar(g.def) || w.generatorBlockedByKefra(g) {
		return
	}
	remaining := g.def.MaxNumMob - g.current
	if remaining <= 0 {
		return
	}
	followers := g.def.MinGroup
	if d := g.def.MaxGroup - g.def.MinGroup + 1; d > 1 {
		followers += w.intn(d)
	}
	total := 1 + followers
	if total > remaining {
		total = remaining
	}
	var formation *generatorFormation
	if total > 1 && g.def.RespawnSeconds > 0 {
		formation = &generatorFormation{live: make([]*Mob, total)}
	}
	leaderID := uint16(0)
	spawned := 0
	for i := 0; i < total; i++ {
		def := g.leader
		if i > 0 {
			def = g.follower
		}
		m := w.spawnGeneratorMob(g, def, leaderID)
		if m == nil {
			break
		}
		if formation != nil {
			formation.bind(i, m)
		}
		if i == 0 {
			leaderID = m.ID
		}
		spawned++
	}
	if spawned == 0 {
		return
	}
	w.npcGenerLog.groups++
	w.npcGenerLog.mobs += spawned
	if w.npcGenerLogMode == npcGenerLogVerbose {
		log.Printf("NPCGener[%d]: group spawned (%d mobs, alive=%d/%d)",
			g.def.Index, spawned, g.current, g.def.MaxNumMob)
	}
}

func (w *World) flushNPCGenerLog(now time.Time, initial bool) {
	if w.npcGenerLogMode != npcGenerLogSummary {
		w.npcGenerLog = npcGenerLogStats{}
		w.nextGenerLog = now.Add(npcGenerSummaryInterval)
		return
	}
	if !initial && now.Before(w.nextGenerLog) {
		return
	}
	if initial || w.npcGenerLog.groups != 0 || w.npcGenerLog.relocations != 0 {
		phase := "periodic"
		if initial {
			phase = "initial"
		}
		log.Printf("NPCGener %s summary: generators=%d groups=%d mobs=%d relocated=%d alive=%d",
			phase, len(w.generators), w.npcGenerLog.groups, w.npcGenerLog.mobs,
			w.npcGenerLog.relocations, len(w.mobs))
	}
	w.npcGenerLog = npcGenerLogStats{}
	w.nextGenerLog = now.Add(npcGenerSummaryInterval)
}

func (w *World) positionOccupied(x, y uint16, except *Mob) bool {
	return w.positionOccupiedExcept(x, y, except, nil)
}

func (w *World) mobStepBlockedFrom(m *Mob, fromX, fromY, toX, toY uint16) bool {
	if m == nil || !w.terrain.RouteHeightCompatible(fromX, fromY, toX, toY) {
		return true
	}
	if w.positionOccupiedInGameplaySpace(toX, toY, mobGameplaySpace(m), m, nil, nil) {
		return true
	}
	if m.SummonerID != 0 && !isThornWall(m) {
		return !w.followerArea(w.playerByID(m.SummonerID), m.InstanceID, toX, toY)
	}
	// Instances are physically close to other map regions. Without this guard,
	// a mob could pursue an external player and escape a private room.
	if m.InstanceID != "" && !w.instanceMobStepAllowed(m, toX, toY) {
		// If an earlier version left the entity outside the boundary, allow only
		// steps toward the center so it can return; lateral/outward steps cannot
		// be used to pursue another player.
		areaX, areaY, _, ok := instanceMobArea(w.instanceForMob(m), m)
		if !ok || chebyshev(toX, toY, areaX, areaY) >=
			chebyshev(fromX, fromY, areaX, areaY) {
			return true
		}
	}
	return false
}

func (w *World) positionOccupiedExcept(x, y uint16, exceptMob *Mob, exceptPlayer *Player) bool {
	return w.positionOccupiedExceptPlayers(x, y, exceptMob, exceptPlayer, nil)
}

// positionOccupiedInGameplaySpace is the single collision boundary for all
// dynamic gameplay entities. Terrain and global/static NPCs are shared by all
// spaces; players, hostile mobs and summons reserve tiles only in their own
// GameplaySpace. This is intentionally independent of Water/Cube mechanics.
func (w *World) positionOccupiedInGameplaySpace(x, y uint16, space string,
	exceptMob *Mob, exceptPlayer *Player, ignored map[*Player]struct{},
) bool {
	if !w.terrain.Walkable(x, y) {
		return true
	}
	space = strings.TrimSpace(space)
	key := spatialKey(x, y)
	if held := w.criticalSummonTiles[criticalTile(x, y, space)]; held != nil && held != exceptMob {
		return true
	}
	if reserved := w.criticalTeleportTiles[criticalTile(x, y, space)]; reserved != nil && reserved != exceptPlayer {
		return true
	}
	for _, m := range w.mobCells[key] {
		if m == exceptMob || (m.Dead && !m.pendingDefeat) {
			continue
		}
		if m.X != x || m.Y != y {
			continue
		}
		dynamic := m.Def == nil || strings.TrimSpace(m.InstanceID) != "" ||
			m.SummonerID != 0 || m.Def.IsMonster()
		if dynamic && mobGameplaySpace(m) == space {
			return true
		}
		if !dynamic && strings.TrimSpace(m.InstanceID) == "" {
			return true
		}
	}
	for _, p := range w.playerCells[key] {
		if p == exceptPlayer {
			continue
		}
		if _, skip := ignored[p]; skip {
			continue
		}
		if p == nil || !p.InWorld || p.Char == nil || playerCurHP(p.Char) == 0 ||
			p.X != x || p.Y != y {
			continue
		}
		if w.gameplaySpaceForPlayer(p) != space {
			continue
		}
		return true
	}
	for _, shop := range w.ghostShopCells[key] {
		if shop.X == x && shop.Y == y {
			return true
		}
	}
	return false
}

// setPlayerInstanceIndex records the current server-side runtime membership.
// A player belongs to at most one runtime; replacing the value is intentional
// during a committed Water chain transition.
func (w *World) setPlayerInstanceIndex(playerID uint16, runtimeID string) {
	if w == nil || playerID == 0 {
		return
	}
	if w.playerInstance == nil {
		w.playerInstance = make(map[uint16]string)
	}
	if strings.TrimSpace(runtimeID) == "" {
		delete(w.playerInstance, playerID)
		return
	}
	w.playerInstance[playerID] = runtimeID
}

func (w *World) clearPlayerInstanceIndex(playerID uint16, runtimeID string) {
	if w == nil || w.playerInstance == nil || playerID == 0 {
		return
	}
	if runtimeID == "" || w.playerInstance[playerID] == runtimeID {
		delete(w.playerInstance, playerID)
	}
}

// rebuildPlayerInstanceIndex repairs the index after restore and is also used
// by rollback paths. It keeps the map derived from the authoritative instance
// membership rather than trusting process-local player IDs from a snapshot.
func (w *World) rebuildPlayerInstanceIndex() {
	if w == nil {
		return
	}
	if w.playerInstance == nil {
		w.playerInstance = make(map[uint16]string)
	}
	for id := range w.playerInstance {
		delete(w.playerInstance, id)
	}
	now := w.now()
	// Prefer an active runtime if a legacy/failed snapshot temporarily contains
	// a duplicate membership; exit-grace records are only fallback candidates.
	grace := make(map[uint16]string)
	for runtimeID, inst := range w.itemInstances {
		if inst == nil {
			continue
		}
		for _, playerID := range inst.MemberIDs {
			if !itemInstanceInExitGraceAt(inst, now) {
				w.playerInstance[playerID] = runtimeID
			} else if _, active := w.playerInstance[playerID]; !active {
				grace[playerID] = runtimeID
			}
		}
	}
	for playerID, runtimeID := range grace {
		if _, active := w.playerInstance[playerID]; !active {
			w.playerInstance[playerID] = runtimeID
		}
	}
}

// playerRuntimeInstanceID returns the live ownership record for collision
// filtering. Check indexed live rooms first. During exit grace, prefer a newer
// active room before falling back to the latest grace deadline.
// Exit-grace membership remains visible to collision allocation until a chain
// transition removes it atomically.
func (w *World) playerRuntimeInstanceID(playerID uint16) string {
	if w == nil || playerID == 0 {
		return ""
	}
	if w.playerChallenge != nil {
		if _, ok := w.challengeSeat(w.playersByID[playerID]); ok {
			return challengeSpace
		}
	}
	now := w.now()
	if w.playerInstance != nil {
		if runtimeID := w.playerInstance[playerID]; runtimeID != "" {
			if inst := w.itemInstances[runtimeID]; inst != nil && itemInstanceHasMember(inst, playerID) && !itemInstanceInExitGraceAt(inst, now) {
				return runtimeID
			}
			delete(w.playerInstance, playerID)
		}
	}
	var graceRuntime string
	var latest time.Time
	for runtimeID, inst := range w.itemInstances {
		if inst == nil || !itemInstanceHasMember(inst, playerID) {
			continue
		}
		if !itemInstanceInExitGraceAt(inst, now) {
			w.setPlayerInstanceIndex(playerID, runtimeID)
			return runtimeID
		}
		if graceRuntime == "" || inst.ExitAt.After(latest) || (inst.ExitAt.Equal(latest) && runtimeID > graceRuntime) {
			latest = inst.ExitAt
			graceRuntime = runtimeID
		}
	}
	if graceRuntime != "" {
		w.setPlayerInstanceIndex(playerID, graceRuntime)
	}
	return graceRuntime
}

// positionOccupiedExceptPlayers handles atomic party movement. All ignored
// players may leave their old tiles together without ignoring nonparticipants.
func (w *World) positionOccupiedExceptPlayers(x, y uint16, exceptMob *Mob,
	exceptPlayer *Player, ignored map[*Player]struct{}) bool {
	return w.positionOccupiedInGameplaySpace(x, y, "", exceptMob, exceptPlayer, ignored)
}

// findFreePlayerPosition tries adjacent tiles first, then expands in rings.
// It ignores the player, who may already occupy the recall tile while reviving.
func (w *World) findFreePlayerPosition(x, y uint16, radius int, player *Player) (uint16, uint16) {
	nx, ny, ok := w.searchLanding(x, y, radius, func(px, py uint16) bool {
		return w.publicPlayerLandingAllowed(player, px, py)
	})
	if !ok {
		return x, y
	}
	return nx, ny
}

func (w *World) publicPlayerLandingAllowed(p *Player, x, y uint16) bool {
	var ch *model.Char
	if p != nil {
		ch = p.Char
	}
	return !w.positionOccupiedExcept(x, y, nil, p) && w.guildCityAreaAllowed(ch, x, y) &&
		w.newbieZoneDestinationAllowed(p, x, y)
}

func (w *World) searchLanding(x, y uint16, radius int, allowed func(uint16, uint16) bool) (uint16, uint16, bool) {
	if allowed(x, y) {
		return x, y, true
	}
	if radius < 1 {
		radius = 1
	}
	for distance := 1; distance <= radius; distance++ {
		// Prefer cardinal directions, then diagonals and the rest of the ring.
		offsets := [][2]int{{distance, 0}, {-distance, 0}, {0, distance}, {0, -distance}}
		for dy := -distance; dy <= distance; dy++ {
			for dx := -distance; dx <= distance; dx++ {
				if (dx == 0 && absInt(dy) == distance) || (dy == 0 && absInt(dx) == distance) ||
					(absInt(dx) != distance && absInt(dy) != distance) {
					continue
				}
				offsets = append(offsets, [2]int{dx, dy})
			}
		}
		for _, offset := range offsets {
			nx, ny := int(x)+offset[0], int(y)+offset[1]
			if nx <= 0 || ny <= 0 || nx > 65535 || ny > 65535 {
				continue
			}
			if w.terrain.HeightCompatible(x, y, uint16(nx), uint16(ny)) &&
				allowed(uint16(nx), uint16(ny)) {
				return uint16(nx), uint16(ny), true
			}
		}
	}
	return 0, 0, false
}

// findFreePlayerPositionInInstance allocates a reconnect/recall tile against
// the occupancy of the same private runtime. Players and mobs from another
// phased runtime are not physical blockers, while terrain and global shops
// remain authoritative blockers.
func (w *World) findFreePlayerPositionInInstance(x, y uint16, radius int,
	player *Player, instanceID string) (uint16, uint16) {
	occupied := func(px, py uint16) bool {
		return w.positionOccupiedInGameplaySpace(px, py, instanceID, nil, player, nil)
	}
	if !occupied(x, y) {
		return x, y
	}
	if radius < 1 {
		radius = 1
	}
	for distance := 1; distance <= radius; distance++ {
		offsets := [][2]int{{distance, 0}, {-distance, 0}, {0, distance}, {0, -distance}}
		for dy := -distance; dy <= distance; dy++ {
			for dx := -distance; dx <= distance; dx++ {
				if (dx == 0 && absInt(dy) == distance) ||
					(dy == 0 && absInt(dx) == distance) ||
					(absInt(dx) != distance && absInt(dy) != distance) {
					continue
				}
				offsets = append(offsets, [2]int{dx, dy})
			}
		}
		for _, offset := range offsets {
			nx, ny := int(x)+offset[0], int(y)+offset[1]
			if nx <= 0 || ny <= 0 || nx > 65535 || ny > 65535 {
				continue
			}
			ux, uy := uint16(nx), uint16(ny)
			if w.terrain.HeightCompatible(x, y, ux, uy) && !occupied(ux, uy) {
				return ux, uy
			}
		}
	}
	return x, y
}

func (w *World) findFreeGameplayPosition(spaceOwner, exceptPlayer *Player,
	x, y uint16, radius uint16) (uint16, uint16) {
	if spaceOwner != nil {
		// Summons and player pulls also occur in shared instances. Use the
		// complete server-side membership here, not only private gameplay
		// spaces, so one shared runtime cannot collide with another runtime.
		if runtimeID := w.playerRuntimeInstanceID(spaceOwner.ID); runtimeID != "" {
			return w.findFreePlayerPositionInInstance(x, y, int(radius), exceptPlayer, runtimeID)
		}
	}
	// Pulls and combat jumps use the displaced player's access, not the caster's.
	if exceptPlayer != nil && !w.guildCityAreaAllowed(exceptPlayer.Char, x, y) {
		return exceptPlayer.X, exceptPlayer.Y
	}
	x, y = w.findFreePositionExcept(x, y, radius, exceptPlayer)
	if exceptPlayer != nil && !w.guildCityAreaAllowed(exceptPlayer.Char, x, y) {
		return exceptPlayer.X, exceptPlayer.Y
	}
	return x, y
}

// findFreeMobPosition allocates a tile in the mob's gameplay space before the
// new entity is registered in the spatial index.
func (w *World) findFreeMobPosition(instanceID string, x, y uint16, radius uint16) (uint16, uint16) {
	instanceID = strings.TrimSpace(instanceID)
	occupied := func(px, py uint16) bool {
		return w.positionOccupiedInGameplaySpace(px, py, instanceID, nil, nil, nil)
	}
	if !occupied(x, y) {
		return x, y
	}
	r := int(radius)
	if r < 2 {
		r = 2
	}
	for distance := 1; distance <= r+4; distance++ {
		for dy := -distance; dy <= distance; dy++ {
			for dx := -distance; dx <= distance; dx++ {
				if absInt(dx) != distance && absInt(dy) != distance {
					continue
				}
				nx, ny := int(x)+dx, int(y)+dy
				if nx <= 0 || ny <= 0 || nx >= model.TerrainWidth || ny >= model.TerrainHeight {
					continue
				}
				ux, uy := uint16(nx), uint16(ny)
				if w.terrain.HeightCompatible(x, y, ux, uy) && !occupied(ux, uy) {
					return ux, uy
				}
			}
		}
	}
	return x, y
}

// removeMobInstance drops a dead mob from the active list after RemoveMob was
// sent. Retaining it would increase linear scans and leave old groups present
// after many respawns.
func (w *World) removeMobInstance(dead *Mob) {
	if w.criticalGuildMobReserved(dead) {
		return
	}
	if dead == nil {
		return
	}
	if w.colosseum != nil {
		delete(w.colosseum.runMobs, dead)
	}
	if w.mobListIndex == nil {
		w.mobListIndex = make(map[uint16]int)
	}
	index, found := w.mobListIndex[dead.ID]
	if !found || index < 0 || index >= len(w.mobs) || w.mobs[index] != dead {
		// Compatibility with old fixtures/imports that construct the list
		// directly. Live spawns use appendMobInstance and remain O(1).
		for i, mob := range w.mobs {
			if mob == dead {
				index, found = i, true
				break
			}
		}
	}
	w.unregisterMobSpatial(dead)
	w.clearGuardTimer(dead)
	delete(w.mobListIndex, dead.ID)
	if !found {
		return
	}
	last := len(w.mobs) - 1
	if index != last {
		moved := w.mobs[last]
		w.mobs[index] = moved
		if moved != nil {
			w.mobListIndex[moved.ID] = index
		}
	}
	w.mobs[last] = nil
	w.mobs = w.mobs[:last]
}

func (w *World) appendMobInstance(mob *Mob) {
	if mob == nil {
		return
	}
	if w.mobListIndex == nil {
		w.mobListIndex = make(map[uint16]int)
	}
	w.mobListIndex[mob.ID] = len(w.mobs)
	w.mobs = append(w.mobs, mob)
}

func (w *World) findFreePosition(x, y, radius uint16) (uint16, uint16) {
	return w.findFreePositionExcept(x, y, radius, nil)
}

func (w *World) findFreePositionExcept(x, y, radius uint16, exceptPlayer *Player) (uint16, uint16) {
	if !w.positionOccupiedExcept(x, y, nil, exceptPlayer) {
		return x, y
	}
	r := int(radius)
	if r < 2 {
		r = 2
	}
	for d := 1; d <= r+4; d++ {
		for dy := -d; dy <= d; dy++ {
			for dx := -d; dx <= d; dx++ {
				if absInt(dx) != d && absInt(dy) != d {
					continue
				}
				nx, ny := int(x)+dx, int(y)+dy
				if nx > 0 && ny > 0 && nx <= 65535 && ny <= 65535 &&
					w.terrain.HeightCompatible(x, y, uint16(nx), uint16(ny)) &&
					!w.positionOccupiedExcept(uint16(nx), uint16(ny), nil, exceptPlayer) {
					return uint16(nx), uint16(ny)
				}
			}
		}
	}
	return x, y
}

// findWalkablePosition corrects NPCGener destinations without occupancy checks:
// multiple mobs may share a segment, but never a blocked terrain cell (127).
func (w *World) findWalkablePosition(x, y, radius uint16) (uint16, uint16) {
	if w.terrain.Walkable(x, y) {
		return x, y
	}
	r := int(radius)
	if r < 2 {
		r = 2
	}
	for d := 1; d <= r+8; d++ {
		for dy := -d; dy <= d; dy++ {
			for dx := -d; dx <= d; dx++ {
				if absInt(dx) != d && absInt(dy) != d {
					continue
				}
				nx, ny := int(x)+dx, int(y)+dy
				if nx > 0 && ny > 0 && nx < model.TerrainWidth && ny < model.TerrainHeight &&
					w.terrain.Walkable(uint16(nx), uint16(ny)) {
					return uint16(nx), uint16(ny)
				}
			}
		}
	}
	return x, y
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (w *World) scatter(x, y, radius uint16) (uint16, uint16) {
	if radius == 0 {
		return x, y
	}
	r := int(radius)
	dx, dy := w.intn(2*r+1)-r, w.intn(2*r+1)-r
	nx, ny := int(x)+dx, int(y)+dy
	if nx < 1 {
		nx = 1
	}
	if ny < 1 {
		ny = 1
	}
	return uint16(nx), uint16(ny)
}

// Enqueue sends a packet (or disconnect) to the loop from a session goroutine.
// It blocks only if the buffer fills, applying backpressure to that client.
func (w *World) Enqueue(s *net.Session, pkt []byte) {
	w.commands <- command{s: s, pkt: pkt, queuedAt: time.Now()}
	if w.cluster != nil {
		w.cluster.notify()
	}
}

// worldTickInterval is native TIMER_SEC. Heavy AI work is sharded inside tick()
// like TMSrv (combat %4; idle/routes/affects %6), avoiding five full mob scans
// per second.
const worldTickInterval = 500 * time.Millisecond

const (
	// Short batches prevent one session burst from delaying a tick. Round-robin
	// processing advances commands from all clients without dropping valid packets.
	worldCommandBatchLimit = 256
	worldCommandBudget     = 5 * time.Millisecond
)

// Run processes client commands and game ticks sequentially.
func (w *World) Run() {
	if w.cluster != nil {
		panic("cluster worlds must run through ChannelCluster.Run")
	}
	ticker := time.NewTicker(worldTickInterval)
	defer ticker.Stop()
	w.run(ticker.C, nil)
}

// run owns the same actor loop as Run. Explicit ticks and a stop signal allow
// deterministic integration tests without leaving a World goroutine behind.
// Run never supplies a stop signal: production shutdown still drains accepted
// persistence through shutdown commands, not by cancelling this loop.
func (w *World) run(ticks <-chan time.Time, stop <-chan struct{}) {
	defer w.loginHistory.abort()
	for {
		select {
		case <-stop:
			return
		default:
		}
		w.processCriticalCompletions(criticalCompletionBatchLimit)
		w.resumeCriticalDeferredCommands(criticalDeferredReplayLimit)
		w.finishShutdownIfReady()
		cmd, ok := w.popPendingCommand()
		if !ok {
			select {
			case <-stop:
				return
			case result := <-w.criticalCompletionChannel():
				w.applyCriticalCompletion(result)
				continue
			case <-w.loginHistory.done:
				continue
			case cmd = <-w.commands:
			case <-ticks:
				w.tick()
				continue
			}
		}
		w.processCommandBatch(cmd, ticks)
	}
}

func (w *World) pendingCommandCount() int {
	if w.pendingCommandHead >= len(w.pendingCommands) {
		return 0
	}
	return len(w.pendingCommands) - w.pendingCommandHead
}

func (w *World) commandQueueDepth() int {
	return len(w.commands) + w.pendingCommandCount()
}

func (w *World) popPendingCommand() (command, bool) {
	if w.pendingCommandHead >= len(w.pendingCommands) {
		if len(w.pendingCommands) != 0 || w.pendingCommandHead != 0 {
			clear(w.pendingCommands)
			w.pendingCommands = w.pendingCommands[:0]
			w.pendingCommandHead = 0
		}
		return command{}, false
	}
	idx := w.pendingCommandHead
	cmd := w.pendingCommands[idx]
	w.pendingCommands[idx] = command{}
	w.pendingCommandHead++
	if w.pendingCommandHead == len(w.pendingCommands) {
		w.pendingCommands = w.pendingCommands[:0]
		w.pendingCommandHead = 0
	}
	return cmd, true
}

func (w *World) compactPendingCommands() {
	if w.pendingCommandHead == 0 {
		return
	}
	if w.pendingCommandHead >= len(w.pendingCommands) {
		clear(w.pendingCommands)
		w.pendingCommands = w.pendingCommands[:0]
		w.pendingCommandHead = 0
		return
	}
	live := copy(w.pendingCommands, w.pendingCommands[w.pendingCommandHead:])
	clear(w.pendingCommands[live:])
	w.pendingCommands = w.pendingCommands[:live]
	w.pendingCommandHead = 0
}

func (w *World) reservePendingCommandFront(count int) []command {
	if count <= 0 {
		return nil
	}
	w.compactPendingCommands()
	oldLen := len(w.pendingCommands)
	total := oldLen + count
	if cap(w.pendingCommands) < total {
		next := make([]command, total, total+worldCommandBatchLimit)
		copy(next[count:], w.pendingCommands)
		clear(w.pendingCommands)
		w.pendingCommands = next
	} else {
		w.pendingCommands = w.pendingCommands[:total]
		copy(w.pendingCommands[count:], w.pendingCommands[:oldLen])
	}
	return w.pendingCommands[:count]
}

func (w *World) prependPendingCommands(commands []command) {
	if len(commands) == 0 {
		return
	}
	front := w.reservePendingCommandFront(len(commands))
	copy(front, commands)
}

func (w *World) prepareCommandBatchQueues(batch []command) []*net.Session {
	if w.commandBatchQueues == nil {
		w.commandBatchQueues = make(map[*net.Session]commandBatchQueue)
	} else {
		clear(w.commandBatchQueues)
	}
	order := w.commandBatchOrderScratch[:0]
	for i := range batch {
		idx := int16(i)
		w.commandBatchNext[i] = commandBatchEnd
		queue, exists := w.commandBatchQueues[batch[i].s]
		if !exists {
			order = append(order, batch[i].s)
			queue = commandBatchQueue{head: idx, tail: idx}
		} else {
			w.commandBatchNext[queue.tail] = idx
			queue.tail = idx
		}
		w.commandBatchQueues[batch[i].s] = queue
	}
	w.commandBatchOrderScratch = order
	return order
}

func (w *World) popPreparedCommand(batch []command, session *net.Session) (command, bool) {
	queue, exists := w.commandBatchQueues[session]
	if !exists || queue.head == commandBatchEnd {
		return command{}, false
	}
	idx := queue.head
	queue.head = w.commandBatchNext[idx]
	if queue.head == commandBatchEnd {
		queue.tail = commandBatchEnd
	}
	w.commandBatchQueues[session] = queue
	cmd := batch[idx]
	batch[idx] = command{}
	return cmd, true
}

func (w *World) requeuePreparedCommandBatch(batch []command, order []*net.Session) {
	remaining := 0
	for _, session := range order {
		queue := w.commandBatchQueues[session]
		for idx := queue.head; idx != commandBatchEnd; idx = w.commandBatchNext[idx] {
			remaining++
		}
	}
	if remaining == 0 {
		return
	}
	front := w.reservePendingCommandFront(remaining)
	pos := 0
	for _, session := range order {
		queue := w.commandBatchQueues[session]
		for idx := queue.head; idx != commandBatchEnd; idx = w.commandBatchNext[idx] {
			front[pos] = batch[idx]
			pos++
		}
	}
}

func (w *World) releaseCommandBatchScratch(batch []command, order []*net.Session) {
	clear(batch)
	w.commandBatchScratch = batch[:0]
	for i := range order {
		order[i] = nil
	}
	w.commandBatchOrderScratch = order[:0]
	clear(w.commandBatchQueues)
}

// processCommandBatch drains a small command window in per-session round-robin
// order. One connection cannot monopolize World with movements, and a tick
// can interrupt the batch without losing remaining commands.
func (w *World) processCommandBatch(first command, ticks <-chan time.Time) {
	deadline := time.Now().Add(worldCommandBudget)
	defer func() { w.observeHeartbeat(time.Now()) }()
	w.processCriticalCompletions(criticalCompletionBatchLimit)
	w.resumeCriticalDisconnects(criticalCompletionBatchLimit)
	w.resumeCriticalDeferredCommands(criticalDeferredReplayLimit)
	batch := w.commandBatchScratch[:0]
	batch = append(batch, first)
	for len(batch) < worldCommandBatchLimit && time.Now().Before(deadline) {
		// Deferred commands predate those still in the channel. Drain them first;
		// otherwise sustained load advances the old backlog only one command per
		// batch and favors the client still flooding the channel.
		if pending, ok := w.popPendingCommand(); ok {
			batch = append(batch, pending)
			continue
		}
		select {
		case <-ticks:
			w.prependPendingCommands(batch)
			observeCommandBatch(len(batch), true)
			w.releaseCommandBatchScratch(batch, nil)
			w.tick()
			return
		case cmd := <-w.commands:
			batch = append(batch, cmd)
		default:
			// No more ready commands; execute the collected batch.
			goto execute
		}
	}

execute:
	// Each session is an index chain inside the batch. World reuses map/order/next
	// across batches without materializing a separate []command per session.
	order := w.prepareCommandBatchQueues(batch)
	for {
		progress := false
		for _, session := range order {
			w.processCriticalCompletions(1)
			select {
			case <-ticks:
				w.requeuePreparedCommandBatch(batch, order)
				observeCommandBatch(len(batch), true)
				w.releaseCommandBatchScratch(batch, order)
				w.tick()
				return
			default:
			}
			cmd, ok := w.popPreparedCommand(batch, session)
			if !ok {
				continue
			}
			w.safeHandle(cmd)
			progress = true
			if time.Now().After(deadline) {
				w.requeuePreparedCommandBatch(batch, order)
				observeCommandBatch(len(batch), true)
				w.releaseCommandBatchScratch(batch, order)
				return
			}
		}
		if !progress {
			break
		}
	}
	observeCommandBatch(len(batch), false)
	w.releaseCommandBatchScratch(batch, order)
}

// commandLabel returns a bounded metric label: the opcode, never a session or
// player identifier that would explode cardinality.
//
// It checks bounds because wire.ParseHeader indexes 12 bytes without a length
// check, and this label is calculated outside safeHandle's recovery. A short
// packet must not crash the game loop's error-containment path.
func commandLabel(cmd command) string {
	if cmd.bosses != nil {
		return "control.bosses"
	}
	if cmd.kick != nil {
		return "control.kick"
	}
	if cmd.staff != nil {
		return cmd.staff.label
	}
	if cmd.teleport != nil {
		return "control.teleport"
	}
	if cmd.quiz != nil {
		return "control.quiz"
	}
	if cmd.pvpDoor != nil {
		return "control.pvp-door"
	}
	if cmd.recovery != nil {
		return "control.persistence-recovery"
	}
	if cmd.oxEvent != nil {
		return "control.ox-event"
	}
	if cmd.colosseum != nil {
		return "control.colosseum"
	}
	if cmd.premium != nil {
		return "premium.poll"
	}
	if cmd.npcDefinitions != nil {
		return "npc-definitions.poll"
	}
	if cmd.globalDrop != nil {
		return "control.global-drop"
	}
	if cmd.control != nil {
		return "control.read"
	}
	if cmd.loginReload != nil {
		return "login.reload"
	}
	if cmd.channelTicket != nil {
		return "channel.ticket"
	}
	if cmd.guildSync != nil {
		return "guild.sync"
	}
	if cmd.channelMessage != nil {
		return "channel.message"
	}
	if cmd.apply != nil {
		return "actor.apply"
	}
	if cmd.quarantine != nil {
		return "quarantine.status"
	}
	if cmd.entryRead != nil {
		return "entry.read"
	}
	if cmd.pkt == nil {
		return "login" // internal authentication-result command
	}
	if len(cmd.pkt) < wire.HeaderSize {
		return "malformed"
	}
	opcode := wire.ParseHeader(cmd.pkt).Type
	if label, ok := inboundCommandMetricLabel(opcode); ok {
		return label
	}
	return "unknown"
}

// safeHandle isolates handler panics. World runs in one goroutine, so an
// unhandled panic would terminate the process. Recovery logs stack/opcode and
// enters fail-closed maintenance; potentially partial state is never saved.
func (w *World) safeHandle(cmd command) {
	label := commandLabel(cmd)
	start := time.Now()
	if !cmd.replayDeferred && !cmd.queuedAt.IsZero() {
		age := start.Sub(cmd.queuedAt)
		w.observeCommandQueueAge(age)
		switch {
		case cmd.login != nil:
			loginLatency.authToWorld.record(age)
		case cmd.loginReload != nil:
			loginLatency.reloadToWorld.record(age)
		case cmd.entryRead != nil:
			loginLatency.entryToWorld.record(age)
		}
	}
	defer func() {
		if r := recover(); r != nil {
			var id int64
			if cmd.s != nil {
				id = cmd.s.ID
			}
			metricPanicsTotal.Add(1)
			log.Printf("[#%d] handler PANIC (Type=%s): %v\n%s", id, label, r, debug.Stack())
			w.failClosedAfterHandlerPanic()
		}
		// Measure in defer so a panicking command also appears in duration data.
		w.observeCommand(label, time.Since(start))
	}()
	w.handle(cmd)
}

// failClosedAfterHandlerPanic protects persistence. A handler can affect
// multiple players (trade, party, PvP), so poisoning only its source session
// is insufficient. All online snapshots become unsavable and sockets close;
// the process remains in maintenance for restart from the last sound commit.
// With WithPanicRestart the process then requests a supervised restart.
func (w *World) failClosedAfterHandlerPanic() {
	if w == nil {
		return
	}
	w.stopGameplay()
	log.Printf("CRITICAL: world entered maintenance after panic; RAM snapshots will not be persisted")
	for _, p := range w.players {
		if p == nil {
			continue
		}
		p.PersistencePoisoned = true
		if p.Session != nil {
			p.Session.CloseWithCause(net.CloseCausePanic, nil)
		}
	}
	w.requestPanicRestart()
}

// panicRestartRequested is process-wide: both channels share one process, so
// one supervised restart covers every World (W5/D5).
var panicRestartRequested atomic.Bool

// WithPanicRestart makes a contained panic request the same supervised
// restart as a staff restart: final saves skip poisoned RAM, the process exits
// with RestartExitCode and systemd starts it again within its start limit.
func WithPanicRestart() WorldOption {
	return func(w *World) { w.panicRestart = true }
}

func (w *World) requestPanicRestart() {
	if !w.panicRestart || w.staffOps.request == nil || !panicRestartRequested.CompareAndSwap(false, true) {
		return
	}
	log.Printf("CRITICAL: requesting a supervised restart after a contained panic")
	go w.staffOps.request(control.ShutdownModeRestart)
}

// poisonAccountsAfterPersistenceFailure prevents a later save from partially
// committing a failed economic operation. The database stays authoritative;
// affected clients reconnect at the last valid commit.
func (w *World) poisonAccountsAfterPersistenceFailure(accounts []*model.Account, operation string, err error) {
	if w == nil || len(accounts) == 0 {
		return
	}
	affected := make(map[*model.Account]struct{}, len(accounts))
	for _, account := range accounts {
		if account != nil {
			affected[account] = struct{}{}
		}
	}
	for _, p := range w.players {
		if p == nil {
			continue
		}
		if _, ok := affected[p.Account]; !ok {
			continue
		}
		p.PersistencePoisoned = true
		if p.Session != nil {
			p.Session.CloseWithCause(net.CloseCausePersistence, nil)
		}
	}
	log.Printf("CRITICAL: %s was not persisted (%v); %d account(s) isolated", operation, err, len(affected))
}

// tick replenishes NPCGener groups at MinuteGenerate intervals (12-second
// ticks) while MaxNumMob allows. Values -1/0 are startup/manual spawns only.
func (w *World) tick() {
	now := w.now()
	// Instrumentation uses real time to measure execution cost, not game time;
	// a fake test clock must not distort observed duration.
	tickStart := time.Now()
	// A tick panic used to end the whole process, both channels included. It
	// now fails this World closed exactly like a handler panic (W5/D5).
	defer func() {
		if r := recover(); r != nil {
			metricPanicsTotal.Add(1)
			log.Printf("tick PANIC on channel %d: %v\n%s", w.channel, r, debug.Stack())
			w.failClosedAfterHandlerPanic()
		}
	}()
	defer func() {
		w.observeTick(tickStart, time.Since(tickStart))
		w.observeWorldGauges(len(w.players), len(w.activeMobs), w.commandQueueDepth())
		if w.criticalWrites != nil {
			observeCriticalQueue(w.criticalWrites.queue, time.Now())
		}
	}()
	w.processCriticalCompletions(criticalCompletionBatchLimit)
	// Completion delivery remains active while draining, but no tick may mutate
	// state or enqueue an autosave after shutdown/maintenance has started.
	if w.shuttingDown {
		return
	}
	// A retained disconnect waits for its retry time. No command or completion
	// arrives on an idle channel to resume it.
	w.resumeCriticalDisconnects(criticalCompletionBatchLimit)
	if match := w.playerChallenge; match != nil && !match.terminal && !w.now().Before(match.endsAt) {
		w.freezeChallengeResult(w.now())
	}
	w.captureWarCutoffs(w.now())
	w.captureDueQuizAnswers()
	w.expireTimedMountBonuses(now)
	w.mobTickCounter++
	w.reconcileAccountLeases(time.Now())
	if w.guildVersioning {
		w.startGuildRefresh() // retry rows whose writes were in flight
	}
	// Server position follows the visual route, but only due steps become
	// authoritative for AI and interactions.
	w.advanceAllPlayerMovement(now)
	w.continueIncompleteScenes()
	w.tickGlobalDrop(now)
	w.tickGuildWars(now)
	w.tickPlayerChallenge(now)
	w.tickColosseum(now)
	w.tickKefra(now)
	// The grid limits this list to mobs near players. An active mob senses a
	// target every second. Pursuit and patrol start new legs every two seconds
	// to avoid chaining animations at maximum speed; execution stays at 500 ms
	// to honor the 1.5-second cooldown.
	if w.mobTickCounter%2 == 0 {
		allowMovement := w.mobTickCounter%4 == 0
		w.tickMobCombat(now, 0, 1, allowMovement)
		if allowMovement {
			w.tickMobRoutes(now, 0, 1)
		}
	}
	w.tickActiveMobActions(now)
	// Boss actions use the world clock, with no per-boss ticker.
	w.tickBossActions(now)
	w.tickBossRespawns(now)
	w.tickCorruptedCrystal(now)
	w.tickSummonCombat(now)
	w.tickSephiraObjects(now)
	// Durable cleanup can run on its own interval after score expiry.
	w.tickTimedItems(now)
	func() {
		defer w.batchRoster()()
		w.tickPlayerAffects(now)
		w.tickMobAffects(now, int(w.mobTickCounter%6), 6)
		w.tickPlayerRegen(now)
	}()
	w.tickChaosRecovery(now)
	w.tickPlayerMounts(now)
	w.tickGroundItems(now)
	if !w.criticalInstanceWholeReserved() {
		w.tickItemInstances(now)
		if err := w.deliverDeferredHellGateExperience(now); err != nil &&
			!errors.Is(err, errCriticalPersistenceBusy) && !errors.Is(err, errCriticalPersistenceFull) {
			log.Printf("deferred Hell Gate EXP: %v", err)
		}
		w.tickNightmarePartyReturns()
	} else {
		// The ratio to world ticks estimates how often instance operations
		// meet a reserved aggregate (P10 measurement for W8).
		metricInstanceTickSkipped.Add(1)
	}
	w.drainPendingRuneTrackLeaders()
	w.drainPendingRoomDeaths()
	w.deliverRuneTrackRewards(now)
	w.tickTrades(now)
	w.tickGhostShopHonor(now)
	w.tickGateRelock(now)
	w.tickClientIntegrity(now)
	w.tickQuiz(now)
	w.tickOXEvent(now)
	w.tickStaffOps(now)
	w.checkQuarantinedCommits(now)
	w.resumeWaitingLogins(now)
	w.tickWeather(now)
	w.tickPremium(now)
	w.tickNPCDefinitionChanges(now)
	if !now.Before(w.nextQuestZoneReset) {
		w.tickQuestZoneReset(now)
		w.nextQuestZoneReset = now.Add(questZoneResetInterval)
	}
	if !now.Before(w.nextQuestZoneGuard) {
		w.tickQuestZoneGuard(now)
		w.tickHiddenValleyAccess(now)
		w.tickNewbieZone(now)
		w.tickGuildCityAreas(now)
		w.nextQuestZoneGuard = now.Add(questZoneGuardInterval)
	}
	if !now.Before(w.nextAutoSave) {
		w.nextAutoSave = time.Time{}
		w.autoSaveAccounts(now)
	}
	for i := range w.generators {
		g := &w.generators[i]
		if g.def.RespawnSeconds > 0 {
			w.tickGeneratorRespawns(g, now)
			continue
		}
		if !g.nextGenerate.IsZero() && !now.Before(g.nextGenerate) {
			w.spawnGroup(g)
			w.scheduleGenerator(g, now)
		}
	}
	w.flushNPCGenerLog(now, false)
	w.flushGameplayLog(now, false)
}

// tickQuestZoneReset expires entries and marks the public-area occupants
// that must return to town at the shared deadline.
func (w *World) tickQuestZoneReset(now time.Time) {
	if len(w.questZones) == 0 && len(w.clearAreas) == 0 {
		return
	}
	for _, p := range w.players {
		if p == nil || !p.InWorld || p.Char == nil {
			continue
		}
		p.QuestZoneEntry = ""
		w.clearQuestZoneRecallOnExit(p)
		if w.gameplaySpaceForPlayer(p) != "" {
			w.hideQuestZoneTimer(p)
			continue
		}
		area := w.questZoneAt(p.X, p.Y)
		if area == nil {
			area = w.clearAreaAt(p.X, p.Y)
		}
		if area == nil {
			w.hideQuestZoneTimer(p)
			continue
		}
		p.questZoneResetArea = area
		w.tryQuestZoneResetRecall(p, now)
	}
}

// accountAutoSaveBucket assigns accounts to one of six 500 ms slices. Its
// case-insensitive hash allocates nothing and is neither persisted nor sent.
func accountAutoSaveBucket(name string) uint8 {
	const (
		offset32 = uint32(2166136261)
		prime32  = uint32(16777619)
	)
	hash := offset32
	for i := 0; i < len(name); i++ {
		b := name[i]
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		hash ^= uint32(b)
		hash *= prime32
	}
	return uint8(hash % uint32(accountAutoSaveBuckets))
}

func (w *World) autoSaveAccounts(now time.Time) {
	if w.shuttingDown {
		return
	}
	bucket := w.autoSaveBucket
	w.autoSaveBucket++
	if w.autoSaveBucket >= uint8(accountAutoSaveBuckets) {
		w.autoSaveBucket = 0
	}
	// World reuses this slice after its first growth instead of allocating a
	// new []Player for every slice.
	active := w.autoSaveScratch[:0]
	for _, p := range w.players {
		if !p.InWorld || p.Account == nil || p.Char == nil || p.PersistencePoisoned ||
			accountAutoSaveBucket(p.Account.Name) != bucket || now.Before(p.autoSaveRetryAt) ||
			w.criticalPlayerReserved(p) || w.criticalPlayerWriteReserved(p) {
			continue
		}
		if w.criticalWrites != nil {
			if err := w.queueAccountAutoSave(p, now); err != nil &&
				!errors.Is(err, errCriticalPersistenceFull) && !errors.Is(err, errCriticalPersistenceBusy) {
				log.Printf("[#%d] ERROR submitting autosave for account %q: %v", p.Session.ID, p.Account.Name, err)
			}
			continue
		}
		active = append(active, p)
		// Legacy nil-owner autosave uses the adapter's asynchronous path or
		// synchronous fallback until production S2 activation is safe.
		if err := w.saveAccountAsync(p.Account); err != nil {
			log.Printf("[#%d] ERROR autosaving account %q: %v", p.Session.ID, p.Account.Name, err)
		}
	}
	// Queue character states after accounts in the same slice so the worker
	// consolidates adjacent snapshots without putting all players on one tick.
	for _, p := range active {
		w.saveCharStateAsync(p)
	}
	for i := range active {
		active[i] = nil
	}
	w.autoSaveScratch = active[:0]

	// Global instance state retains its previous three-second cadence.
	if w.autoSaveBucket == 0 {
		w.pruneNightmarePartyRuns(now)
		w.flushInstanceStateIfDirty()
	}
}

// broadcast sends a packet to each world player. Call the builder per player
// because Send encrypts in place and requires a distinct []byte.
func (w *World) broadcast(build func() []byte) {
	for _, p := range w.players {
		if p.InWorld {
			p.Session.Send(build())
		}
	}
}

// handle dispatches a command by header Type.
func (w *World) handle(cmd command) {
	defer w.batchRoster()()
	if match := w.playerChallenge; match != nil && !match.terminal && !w.now().Before(match.endsAt) {
		w.freezeChallengeResult(w.now())
	}
	w.captureWarCutoffs(w.now())
	w.captureDueQuizAnswers()
	if w.nextMountDeadline != 0 {
		w.expireTimedMountBonuses(w.now())
	}
	if cmd.kick != nil {
		w.handleKick(cmd.kick)
		return
	}
	if cmd.staff != nil {
		w.handleStaff(cmd.staff)
		return
	}
	if cmd.teleport != nil {
		w.handleTeleport(cmd.teleport)
		return
	}
	if cmd.bosses != nil {
		w.handleBosses(cmd.bosses)
		return
	}
	if cmd.quiz != nil {
		w.handleQuiz(cmd.quiz)
		return
	}
	if cmd.oxEvent != nil {
		w.handleOXEvent(cmd.oxEvent)
		return
	}
	if cmd.colosseum != nil {
		w.handleColosseum(cmd.colosseum)
		return
	}
	if cmd.pvpDoor != nil {
		w.handlePvPDoor(cmd.pvpDoor)
		return
	}
	if cmd.recovery != nil {
		w.handlePersistenceRecovery(cmd.recovery)
		return
	}
	if cmd.premium != nil {
		w.handlePremiumEvent(cmd.premium)
		return
	}
	if cmd.npcDefinitions != nil {
		w.handleNPCDefinitionEvent(cmd.npcDefinitions)
		return
	}
	if cmd.globalDrop != nil {
		w.handleGlobalDrop(cmd.globalDrop)
		return
	}
	if cmd.control != nil {
		w.handleControl(cmd.control)
		return
	}
	if cmd.accountPresence != nil {
		w.handleAccountPresence(cmd.accountPresence)
		return
	}
	if cmd.shutdown != nil {
		w.runShutdown(cmd.shutdown)
		return
	}
	// No packet may change the world after the final snapshot or a fail-closed
	// panic. A round-robin batch may contain more commands after Shutdown;
	// without this barrier they would run after the final commit and vanish.
	if w.shuttingDown {
		if cmd.s != nil {
			cmd.s.CloseWithCause(net.CloseCauseShutdown, nil)
			if cmd.loginReload != nil {
				w.cancelLoginReload(cmd.s)
			} else if cmd.channelTicket != nil {
				w.discardChannelTransfer(cmd.s, cmd.channelTicket.transfer)
			} else if cmd.pkt == nil && cmd.login == nil && cmd.entryRead == nil && cmd.apply == nil && !w.shutdownStarted {
				w.onDisconnect(cmd.s)
			} else if cmd.login != nil {
				delete(w.authPending, cmd.s)
			}
		}
		// During/following an explicit shutdown, keep live aggregates for final
		// persistence. Disconnect cleanup could overwrite a pending commit or
		// perform a redundant save after the final snapshot. The process exits
		// with these already-closed transports; there is no reconnect admission.
		return
	}
	if cmd.login != nil {
		w.onLoginResult(cmd.s, cmd.login)
		return
	}
	if cmd.loginReload != nil {
		w.onLoginReload(cmd.s, cmd.loginReload)
		return
	}
	if cmd.channelTicket != nil {
		w.onChannelTicketReserved(cmd.s, cmd.channelTicket)
		return
	}
	if cmd.quarantine != nil {
		w.onQuarantineStatus(cmd.quarantine)
		return
	}
	if cmd.guildSync != nil {
		w.onGuildSync(cmd.guildSync)
		return
	}
	if cmd.channelMessage != nil {
		w.onChannelMessage(cmd.channelMessage)
		return
	}
	if cmd.apply != nil {
		cmd.apply()
		return
	}
	if cmd.entryRead != nil {
		w.onEntryRead(cmd.s, cmd.entryRead)
		return
	}
	if cmd.pkt == nil {
		w.onDisconnect(cmd.s)
		return
	}
	// Deferred disconnects retain Player for owner completion, not for queued
	// packets that arrived before transport closure.
	if cmd.s != nil && cmd.s.IsClosed() {
		return
	}
	if !cmd.replayDeferred {
		if !w.validateInboundCommand(cmd.s, cmd.pkt) {
			return
		}
		if p := w.players[cmd.s]; p != nil && (p.pendingComposition || p.pendingGamble) {
			opcode := wire.ParseHeader(cmd.pkt).Type
			if (p.pendingComposition && isArtisanComposition(opcode)) || (p.pendingGamble && opcode == wire.OpDoJackpotBet) {
				// A repeat received during the original operation must not replay as a new action.
				return
			}
		}
		// Do not advance movement or dispatch another intention into a reserved
		// participant. Defer it in arrival order until World acknowledges the
		// write; a later packet waits behind earlier deferred packets.
		if w.deferCriticalCommand(cmd) {
			return
		}
	}
	if p := w.players[cmd.s]; p != nil && p.InWorld && p.Char != nil {
		w.advancePlayerMovement(p, w.now())
	}
	h := wire.ParseHeader(cmd.pkt)
	if p := w.players[cmd.s]; p != nil && p.AirMoveActive {
		if p.Char == nil || playerCurHP(p.Char) == 0 {
			// Death ends travel before any gameplay gate. The client may still
			// emit animation completion after taking damage.
			clearAirMove(p)
		}
	}
	if p := w.players[cmd.s]; p != nil && p.AirMoveActive {
		// Flight remains visual until confirmation 0xAD9/mode=2. No other
		// intention may move or mutate the character in that interval.
		switch h.Type {
		case wire.OpAirMove, wire.OpPing, wire.OpSysQuit, wire.OpCharacterLogout,
			wire.OpClientIntegrityResponse:
		default:
			if isArtisanComposition(h.Type) {
				w.sendCombineRejection(p, "_WG_Composition_Unavailable_Please_Try_Again_Later")
			} else if h.Type == wire.OpDoJackpotBet {
				w.sendGambleRejection(p, "_WG_Gamble_Temporarily_Unavailable")
			}
			return
		}
	}
	w.observeActivity(w.players[cmd.s], h.Type, cmd.pkt, cmd.queuedAt)
	switch int(h.Type) {
	case wire.OpConnectAccount:
		w.onLogin(cmd.s, cmd.pkt)
	case wire.OpCreateCharacter:
		w.onCreateCharacter(cmd.s, cmd.pkt)
	case wire.OpCharacterLogin:
		w.onEnterWorld(cmd.s, cmd.pkt)
	case wire.OpCharacterLogout:
		w.onCharacterLogout(cmd.s, cmd.pkt)
	case wire.OpClientIntegrityResponse:
		w.onClientIntegrityResponse(cmd.s, cmd.pkt)
	case wire.OpQuizAnswer:
		w.onQuizAnswer(cmd.s, cmd.pkt)
	case wire.OpDeleteCharacter:
		w.onDeleteCharacter(cmd.s, cmd.pkt)
	case wire.OpCharacterTransfer:
		w.onCharacterTransferUnavailable(cmd.s, cmd.pkt)
	case wire.OpDeclareServerWar, wire.OpRefuseServerWar:
		w.onServerWarLetterUnavailable(cmd.s, cmd.pkt)
	case wire.OpBuyLotteryTicket:
		w.onLotteryTicketUnavailable(cmd.s, cmd.pkt)
	case wire.OpHellStoreBuy:
		w.onHellStoreBuy(cmd.s, cmd.pkt)
	case wire.OpStoreGoldRequest:
		w.onStoreGoldRequestUnavailable(cmd.s, cmd.pkt)
	case wire.OpSwapItem:
		w.onSwapItem(cmd.s, cmd.pkt)
	case wire.OpDeposit:
		w.onCargoGold(cmd.s, cmd.pkt, true)
	case wire.OpWithdraw:
		w.onCargoGold(cmd.s, cmd.pkt, false)
	case wire.OpCelestialDecision:
		w.onCelestialDecision(cmd.s, cmd.pkt)
	case wire.OpUseItem:
		w.onUnquotedItem(cmd.s, cmd.pkt)
	case wire.OpUsePremiumFirework:
		w.onUsePremiumFirework(cmd.s, cmd.pkt)
	case wire.OpCapsuleInfo:
		w.onCapsuleInfo(cmd.s, cmd.pkt)
	case wire.OpSealSelectionV1:
		w.selectSeal(cmd.s, cmd.pkt)
	case wire.OpSealExtractV1:
		if p := w.players[cmd.s]; p != nil {
			selection := p.sealSelection
			if p.consumeSealSelection(cmd.pkt) {
				w.extractSelectedSeal(cmd.s, cmd.pkt[:52], selection)
			} else {
				cmd.s.Send(wire.MessagePanel(w.msgFor(p, "_WG_Spirits_Seal_Empty_Or_Invalid")))
			}
		}
	case wire.OpMerchantRequestV1:
		w.onUseNPC(cmd.s, cmd.pkt)
	case wire.OpUseNPC, wire.OpReqShopList:
		w.onUseNPC(cmd.s, cmd.pkt)
	case wire.OpKibitaConfirm:
		w.onKibitaConfirm(cmd.s, cmd.pkt)
	case wire.OpMerchantBuyV1:
		w.onQuotedBuy(cmd.s, cmd.pkt)
	case wire.OpPremiumBuy:
		w.onPremiumBuy(cmd.s, cmd.pkt)
	case wire.OpBuyToto:
		w.onBuyToto(cmd.s, cmd.pkt)
	case wire.OpDoJackpotBet:
		w.onDoJackpotBet(cmd.s, cmd.pkt)
	case wire.OpDropListQuery:
		w.onDropListQuery(cmd.s, cmd.pkt)
	case wire.OpPartyManagerRequest:
		w.onPartyManagerRequest(cmd.s, cmd.pkt)
	case wire.OpGuildBoardRequest:
		w.onGuildBoardRequest(cmd.s, cmd.pkt)
	case wire.OpQuotedSellItem:
		w.onQuotedSellItem(cmd.s, cmd.pkt)
	case wire.OpApplyBonus:
		// Lessons require the versioned master quote. Other bonus types retain 0x277.
		if len(cmd.pkt) >= 14 && binary.LittleEndian.Uint16(cmd.pkt[12:]) != 2 {
			w.onApplyBonus(cmd.s, cmd.pkt)
		}
	case wire.OpPartyRequest:
		w.onPartyRequest(cmd.s, cmd.pkt)
	case wire.OpPartyAccept:
		w.onPartyAccept(cmd.s, cmd.pkt)
	case wire.OpPartyRemove:
		w.onPartyRemove(cmd.s, cmd.pkt)
	case wire.OpTradeDecision:
		w.onTradeDecision(cmd.s, cmd.pkt)
	case wire.OpShopControl:
		w.onShopControl(cmd.s, cmd.pkt)
	case wire.OpAutoTrade:
		w.onAutoTrade(cmd.s, cmd.pkt)
	case wire.OpReqTradeList:
		w.onReqTradeList(cmd.s, cmd.pkt)
	case wire.OpReqBuyAutoTrade:
		w.onReqBuyAutoTrade(cmd.s, cmd.pkt)
	case wire.OpDropItem:
		w.onDropItem(cmd.s, cmd.pkt)
	case wire.OpGetItem:
		w.onGetItem(cmd.s, cmd.pkt)
	case wire.OpDeleteItem:
		w.onDeleteItem(cmd.s, cmd.pkt)
	case wire.OpSplitItem:
		w.onSplitItem(cmd.s, cmd.pkt)
	case wire.OpUpdateItem:
		w.onUpdateGroundItem(cmd.s, cmd.pkt)
	case wire.OpMessageChat:
		w.onMessageChat(cmd.s, cmd.pkt, cmd.queuedAt)
	case wire.OpMessageWhisper:
		w.onMessageWhisper(cmd.s, cmd.pkt, cmd.queuedAt)
	case wire.OpFormBarV1:
		w.onSetShortSkill(cmd.s, cmd.pkt)
	case wire.OpChangeCity:
		w.onChangeCity(cmd.s, cmd.pkt)
	case wire.OpReqTeleport:
		w.onReqTeleport(cmd.s, cmd.pkt)
	case wire.OpAirMove:
		w.onAirMove(cmd.s, cmd.pkt)
	case wire.OpPKMode:
		w.onPKMode(cmd.s, cmd.pkt)
	case wire.OpGuildDeprivate:
		w.onGuildDeprivate(cmd.s, cmd.pkt)
	case wire.OpRecruitFee:
		w.onRecruitFee(cmd.s, cmd.pkt)
	case wire.OpInviteGuild:
		w.onInviteGuild(cmd.s, cmd.pkt)
	case wire.OpGuildAlly:
		w.onGuildAlly(cmd.s, cmd.pkt)
	case wire.OpGuildWar:
		w.onGuildWar(cmd.s, cmd.pkt)
	case wire.OpChallenge, wire.OpChallengeConfirm:
		w.onGuildChallenge(cmd.s, cmd.pkt)
	case wire.OpMoveStop:
		w.onMoveStop(cmd.s, cmd.pkt)
	case wire.OpRestart:
		w.onRestart(cmd.s)
	case wire.OpPing:
		w.onPing(cmd.s, cmd.pkt)
	case wire.OpUpdateScore:
		// The native client may emit 0x336, but WYD 7.48 discards it. Score
		// and affects remain exclusively server-authoritative.
	case wire.OpSysQuit:
		w.onSysQuit(cmd.s)
	case wire.OpAction, wire.OpIllusion:
		w.onMove(cmd.s, cmd.pkt)
	case wire.OpActionStop:
		w.onActionStop(cmd.s, cmd.pkt)
	case wire.OpREQMobByID:
		w.onREQMobByID(cmd.s, cmd.pkt)
	case wire.OpMotion:
		w.onMotion(cmd.s, cmd.pkt)
	case wire.OpClientUnknown2BC:
		w.onClientUnknown2BC(cmd.s, cmd.pkt)
	case wire.OpAttackOne, wire.OpAttackMulti, wire.OpAttackTwo:
		// 0x39D is 7.48 melee (confirmed in game: repeats about once per second).
		w.onAttack(cmd.s, cmd.pkt)
	case wire.OpChallengeDecision:
		w.onChallengeDecision(cmd.s, cmd.pkt)
	case wire.OpPlayerChallenge:
		w.onPlayerChallenge(cmd.s, cmd.pkt)
	case wire.OpCombineTiny:
		w.onCombineTiny(cmd.s, cmd.pkt)
	case wire.OpCombineLindy:
		w.onCombineLindy(cmd.s, cmd.pkt)
	case wire.OpCombineCompositor:
		w.onCombineCompositor(cmd.s, cmd.pkt)
	case wire.OpCombineAgatha:
		w.onCombineAgatha(cmd.s, cmd.pkt)
	case wire.OpCombineAylin:
		w.onCombineAylin(cmd.s, cmd.pkt)
	case wire.OpCombineEhre:
		w.onCombineEhre(cmd.s, cmd.pkt)
	case wire.OpCombineOdin:
		w.onCombineOdin(cmd.s, cmd.pkt)
	case wire.OpCombineExtracao:
		// This later-version command has no action on 7.48.
	case wire.OpCombineAlquimia:
		w.onCombineAlquimia(cmd.s, cmd.pkt)
	default:
		// validateInboundCommand makes this unreachable for network packets.
		// Fail closed for internally constructed/test commands without unbounded
		// per-opcode logging.
		w.recordSecurityViolation(cmd.s, h.Type, "registered opcode has no handler")
	}
}

func (w *World) createGroundDrop(x, y uint16, item model.Item, publish bool) *GroundItem {
	return w.createGroundDropForInstance(x, y, item, publish, "")
}

func (w *World) createGroundDropForInstance(x, y uint16, item model.Item,
	publish bool, instanceID string) *GroundItem {
	return w.createGroundDropCell(x, y, item, publish, instanceID, groundOwner{})
}

// createGroundDropCell places a ground item on its origin cell or, when an
// item already occupies it, on the first free cell around it (legacy
// GetEmptyItemGrid). A non-empty owner protects it for groundItemProtection.
func (w *World) createGroundDropCell(x, y uint16, item model.Item,
	publish bool, instanceID string, owner groundOwner) *GroundItem {
	gItem, _ := w.createGroundDropCellWithResult(x, y, item, publish, instanceID, owner)
	return gItem
}

type groundDropResult uint8

const (
	groundDropCreated groundDropResult = iota
	groundDropNoSpace
	groundDropFailed
)

func (w *World) createGroundDropCellWithResult(x, y uint16, item model.Item,
	publish bool, instanceID string, owner groundOwner) (*GroundItem, groundDropResult) {
	itemIndex := item.Index
	item, err := materializeItem(item)
	if err != nil {
		log.Printf("materialize drop item=%d: %v", itemIndex, err)
		return nil, groundDropFailed
	}
	// The client searches for Cannon (746) exactly under the player and only
	// at IDs 15001..15100.
	dropX, dropY := x, y
	if item.Index != 746 {
		var free bool
		dropX, dropY, free = w.emptyGroundCell(x, y, instanceID)
		if !free {
			log.Printf("no free ground cell around (%d,%d) for item %d", x, y, item.Index)
			return nil, groundDropNoSpace
		}
	}

	if _, ok := w.items[item.Index]; !ok {
		log.Printf("attempted to drop unknown item: %d", item.Index)
		return nil, groundDropFailed
	}
	if w.groundItems == nil {
		w.groundItems = make(map[uint16]*GroundItem)
	}

	id, ok := w.allocGroundItemID(item.Index)
	if !ok {
		log.Printf("no free ID for drop item=%d", item.Index)
		return nil, groundDropFailed
	}

	now := w.now()
	gItem := &GroundItem{
		ID:         id,
		Item:       item,
		X:          dropX,
		Y:          dropY,
		Expire:     now.Add(groundItemLifetime),
		InstanceID: instanceID,
	}
	if owner.uid != "" {
		gItem.OwnerUID = owner.uid
		gItem.ProtectedUntil = now.Add(groundItemProtection)
		gItem.deferProtectionStart = !publish
	}
	w.registerGroundItem(gItem)

	if publish {
		w.publishItemSpawn(gItem)
	}
	return gItem, groundDropCreated
}

// spawnInitItems places map fixtures before the world accepts connections.
// No player is connected yet; AOI publishes each object when a player arrives.
//
// Reuse allocGroundItemID so cannons (746) receive client-required IDs in
// 15001..15100. Permanent objects stay registered and cannot be overwritten
// by later drops.
func (w *World) spawnInitItems() error {
	if len(w.initItems) > 0 && w.terrain.Loaded() {
		w.terrain.Height = append([]byte(nil), w.terrain.Height...)
	}
	for _, obj := range w.initItems {
		id, ok := w.allocGroundItemID(obj.Index)
		if !ok {
			return fmt.Errorf("no free ID for object %d at (%d,%d)",
				obj.Index, obj.X, obj.Y)
		}
		item := &GroundItem{
			ID:        id,
			Item:      model.Item{Index: obj.Index},
			X:         obj.X,
			Y:         obj.Y,
			Rotate:    obj.Rotate,
			Permanent: true,
			State:     initialFixtureState(w.items[obj.Index]),
		}
		w.registerGroundItem(item)
		// Open fixtures leave the base terrain untouched, as TMSrv CreateItem
		// does; only a locked gate stamps its collision height.
		if item.State == gateClosed {
			w.applyGroundItemHeight(item)
		}
	}
	if len(w.initItems) > 0 {
		log.Printf("world objects: %d placed on the map", len(w.initItems))
	}
	return nil
}

// initialFixtureState follows TMSrv: every map fixture is created open and
// only keyed gates with EF_KEYID 1..14 are locked at start, except the
// Colosseum Steel_Window pair that W2PP reopens (SetColoseumDoor(1)). Castle gates
// (15/16), towers, cannons, rune slates and machines stay open; the Noatum
// castle gates close only during a castle war (syncNoatumActors).
// Objects without EF_GROUND (cannons) keep state 0, which their CreateItem
// already carried.
func initialFixtureState(def model.ItemDef) byte {
	if staticEffect(def, "EF_GROUND") <= 0 {
		return 0
	}
	if openFixtureAtStartup(def) {
		return gateOpen
	}
	if key := staticEffect(def, "EF_KEYID"); key > 0 && key < 15 {
		return gateClosed
	}
	return gateOpen
}

func (w *World) allocGroundItemID(itemIndex uint16) (uint16, bool) {
	if itemIndex == 746 {
		for id := uint16(15001); id <= 15100; id++ {
			if _, used := w.groundItems[id]; used {
				continue
			}
			if w.criticalSummonIDs[id] != nil {
				continue
			}
			if _, used := w.mobsByID[id]; !used {
				return id, true
			}
		}
		return 0, false
	}
	// IDs below 1000 belong to players; 15001..15100 belong to cannons;
	// 25001..25999 are virtual ghost shops (25000 + player ID).
	// Probe the range at most once so exhaustion cannot spin forever.
	for attempts := 0; attempts < int(^uint16(0)); attempts++ {
		id := w.nextItemID
		if id == 0 {
			id = 1
		}
		if id == ^uint16(0) {
			w.nextItemID = 1
		} else {
			w.nextItemID = id + 1
		}
		if id < firstMobID || isReservedNonPlayerEntityID(id) {
			continue
		}
		if _, used := w.groundItems[id]; used {
			continue
		}
		if w.criticalSummonIDs[id] != nil {
			continue
		}
		if _, used := w.mobsByID[id]; !used {
			return id, true
		}
	}
	return 0, false
}

func (w *World) tickGroundItems(now time.Time) {
	w.expireGroundItems(now)
	w.retryPendingPublicGroundReleases(now)
	w.restoreWaterGroundItems(now)
}

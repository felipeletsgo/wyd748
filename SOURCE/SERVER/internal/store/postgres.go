package store

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"expvar"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"wydgo/internal/control"
	"wydgo/internal/model"
)

//go:embed postgres_schema.sql
var postgresSchema string

//go:embed postgres_progression.sql
var postgresProgressionSchema string

//go:embed postgres_guild_public.sql
var postgresGuildPublicSchema string

//go:embed postgres_staff_ops.sql
var postgresStaffOpsSchema string

//go:embed postgres_account_history.sql
var postgresAccountHistorySchema string

//go:embed postgres_account_notes.sql
var postgresAccountNotesSchema string

//go:embed postgres_npc_definitions.sql
var postgresNPCDefinitionsSchema string

//go:embed postgres_account_password.sql
var postgresAccountPasswordFunction string

//go:embed postgres_payment_order.sql
var postgresPaymentOrderFunction string

//go:embed postgres_account_email.sql
var postgresAccountEmailFunctions string

const postgresWriteQueueSize = 2048
const postgresSchemaVersion = 27
const postgresOperationTimeout = 10 * time.Second
const postgresStartupTimeout = 30 * time.Second

// An authorized upgrade rewrites every account, so its time grows with the
// players. The operator stopped both channels, and nothing else waits for it.
const postgresUpgradeTimeout = 30 * time.Minute
const postgresAutosaveBatchSize = 64
const postgresCharStateBatchSize = 128
const postgresAutosaveCollectWindow = 2 * time.Millisecond

var (
	metricPostgresQueueDepth     = expvar.NewInt("postgres_async_queue_depth")
	metricPostgresPending        = expvar.NewInt("postgres_async_pending_coalesced")
	metricPostgresCoalesced      = expvar.NewInt("postgres_async_snapshots_coalesced_total")
	metricPostgresFailures       = expvar.NewInt("postgres_async_failures_total")
	metricPostgresTxDuration     = expvar.NewInt("postgres_transaction_duration_micros")
	metricPostgresTxDurationMax  = expvar.NewInt("postgres_transaction_duration_max_micros")
	metricPostgresTxRetries      = expvar.NewInt("postgres_transaction_retries_total")
	metricPostgresFenceWaitTotal = expvar.NewInt("postgres_fence_wait_total_micros")
	metricPostgresFenceWaitMax   = expvar.NewInt("postgres_fence_wait_max_micros")
	metricPostgresFenceWaitCount = expvar.NewInt("postgres_fence_wait_count")
	metricPostgresReadFailures   = expvar.NewMap("postgres_read_failures_total")
	// Unknown COMMIT outcomes resolved by exact transaction ID (W4).
	metricPostgresCommitReconciled = expvar.NewMap("postgres_commit_reconciled_total")
	postgresMetricMaxMu            sync.Mutex
)

// Private value of this project. The session lock stops the server and the
// account API from applying DDL at the same time on first boot.
const postgresSchemaAdvisoryLock int64 = 0x575944474F

// PostgresConfig configures persistence only. In production the URL must come
// from an environment variable so the password stays out of the repository and
// the process command line.
type PostgresConfig struct {
	URL              string
	MaxConns         int32
	GuildsTxtPath    string
	OperationTimeout time.Duration
	// ReadTimeout bounds reads, including pool acquisition. Zero uses the
	// operation timeout, so read budgets never shrink below writes by default.
	ReadTimeout time.Duration
	// FenceGameInstance marks this pool as the authoritative game server and
	// ends a previous instance's backends before use (postgres_instance_fence.go).
	FenceGameInstance bool
	// FenceChannel limits the fence to one channel's previous process when
	// each channel runs in its own process (W9 phase 5). 0 fences every game
	// process.
	FenceChannel byte
	// InstanceChannel scopes instance reads and writes for a single-channel
	// game process. Zero allows the full aggregate.
	InstanceChannel byte
	// UpgradeSchemaFrom authorizes the upgrade of this installed version. Zero
	// refuses every older version. Only the game server sets it.
	UpgradeSchemaFrom int
}

type postgresItem struct {
	uid           string
	dbUID         pgtype.UUID
	location      string
	index         uint16
	effects       [6]byte
	activatedUnix int64
	expiresUnix   int64
}

type postgresCharacter struct {
	uid       string
	dbUID     pgtype.UUID
	slot      int
	nameKey   string
	evolution string
	mortalUID *pgtype.UUID
}

// accountSnapshot is immutable once created. This lets autosave leave the game
// loop without observing pointers the World keeps changing.
type accountSnapshot struct {
	key          string
	display      string
	payload      []byte
	characters   []postgresCharacter
	items        []postgresItem
	leaseSession int64
	// gold is the total of all characters, sealed characters and Cargo.
	gold uint64
	// economy states why this write happens. It never changes the payload.
	economy *model.EconomyOperation
}

type postgresCharStateSnapshot struct {
	uid     string
	payload []byte
}

type postgresWriteJob struct {
	label string
	// seq keeps the logical order between the FIFO queue and the coalesced
	// overflow. Without this generation an old snapshot that fell into the
	// overflow could drain after a newer snapshot or a critical barrier.
	seq uint64
	// account marks an account autosave and lets the worker merge several
	// snapshots into one transaction. run is for charstate and other jobs.
	account          *accountSnapshot
	charState        *postgresCharStateSnapshot
	run              func() error
	done             chan struct{}
	retry            uint8
	latestDerivedSeq *atomic.Uint64
}

func (job postgresWriteJob) supersededDerived() bool {
	return job.latestDerivedSeq != nil && job.latestDerivedSeq.Load() != job.seq
}

// PostgresStore is the authoritative production persistence. The account lives
// in JSONB, but names and item instances are also written to constrained
// tables. The JSONB is never committed without the anti-dupe indexes.
type PostgresStore struct {
	pool             *pgxpool.Pool
	guildsTxtPath    string
	writeQueue       chan postgresWriteJob
	mu               sync.RWMutex
	accountFences    postgresFenceSet
	stateFences      postgresFenceSet
	overflowMu       sync.Mutex
	overflowAcc      map[string]postgresWriteJob
	overflowState    map[string]postgresWriteJob
	overflowRuns     map[string]postgresWriteJob
	orderMu          sync.Mutex
	latestAccountSeq map[string]uint64
	latestStateSeq   map[string]uint64
	writeSeq         atomic.Uint64
	coalesced        atomic.Uint64
	guildExportSeq   atomic.Uint64

	// Shared exports reread committed guild rows after local or peer writes.
	sharedGuildExportWake chan struct{}

	// guildStateExportSeq coalesces exports of the guild rows (W8).
	guildStateExportSeq atomic.Uint64
	// gameInstance names this process for instance fencing and account
	// leases (W9). It is empty for tools and panels. leaseProcess is set once
	// the process registers for leases; account writes are then fenced.
	gameInstance     string
	leaseProcess     atomic.Pointer[string]
	fenceChannel     byte
	criticalGate     postgresCriticalGate
	instanceChannel  byte
	guildSync        atomic.Bool
	closeOnce        sync.Once
	closed           bool
	readOnly         bool
	operationTimeout time.Duration
	readTimeout      time.Duration
	unchanged        unchangedMarks
	// originKey hides network addresses in account leases (postgres_lease_origin.go).
	originKey [32]byte
}

// PersistentPlayerSnapshot is the narrow read model exposed to the staff web
// process. It intentionally contains no password hash, inventory or cargo.
type PersistentPlayerSnapshot struct {
	Account       string
	UID           string
	Name          string
	Class         byte
	Level         uint32
	Evolution     string
	HP            uint32
	MaxHP         uint32
	MP            uint32
	MaxMP         uint32
	Attack        uint32
	MagicAttack   uint32
	Defense       uint32
	Str           uint32
	Int           uint32
	Dex           uint32
	Con           uint32
	StatusPoints  uint32
	MasteryPoints uint32
	SkillPoints   uint32
	X             uint16
	Y             uint16
	Gold          uint32
	Exp           uint32
	Hold          uint32
	CP            int16
}

// AccountDirectorySnapshot is the narrow account projection used by the
// administrative directory. Credentials and item payloads never leave SQL.
type AccountDirectorySnapshot struct {
	Key        string
	Name       string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	Characters []AccountDirectoryCharacterSnapshot
}

type AccountDirectoryCharacterSnapshot struct {
	UID       string
	Slot      int
	Name      string
	Class     byte
	Level     uint32
	Evolution string
}

type AccountDirectoryPageSnapshot struct {
	Accounts   []AccountDirectorySnapshot
	NextCursor string
}

// Ping exposes only the light check needed by HTTP readiness. The caller fully
// controls deadline/cancellation through the given context.
func (s *PostgresStore) Ping(ctx context.Context) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("postgres store closed")
	}
	return s.pool.Ping(ctx)
}

func NewPostgresStore(ctx context.Context, cfg PostgresConfig) (*PostgresStore, error) {
	instance := ""
	if cfg.FenceGameInstance {
		name, err := newGameInstanceName(cfg.FenceChannel)
		if err != nil {
			return nil, fmt.Errorf("store: game instance name: %w", err)
		}
		instance = name
	}
	pool, err := openPostgresPoolNamed(ctx, cfg, instance)
	if err != nil {
		return nil, err
	}
	var fence func() error
	if instance != "" {
		fence = func() error {
			_, err := fencePreviousGameInstances(ctx, pool, instance, cfg.FenceChannel)
			return err
		}
	}
	var s *PostgresStore
	if err := runPostgresStoreStartup(
		func() error { return applyPostgresSchema(ctx, pool, cfg.UpgradeSchemaFrom) },
		fence,
		func() {
			s = newPostgresStore(pool, cfg)
			s.gameInstance, s.fenceChannel = instance, cfg.FenceChannel
			publishPrimaryPool(pool)
			if instance != "" {
				startupContext, cancelStartup := context.WithTimeout(ctx, postgresStartupTimeout)
				defer cancelStartup()
				s.recordLostGroundDrops(startupContext, cfg.FenceChannel)
			}
			go s.persistLoop()
		},
	); err != nil {
		pool.Close()
		return nil, err
	}
	return s, nil
}

// NewPostgresReadOnlyStore opens only the read path used to import a template
// account from another database. It installs no schema, starts no
// persistence worker and cannot lock or change the source database.
func NewPostgresReadOnlyStore(ctx context.Context, cfg PostgresConfig) (*PostgresStore, error) {
	pool, err := openPostgresPool(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &PostgresStore{pool: pool, readOnly: true, operationTimeout: operationTimeout(cfg), readTimeout: readTimeout(cfg)}, nil
}

func openPostgresPool(ctx context.Context, cfg PostgresConfig) (*pgxpool.Pool, error) {
	return openPostgresPoolNamed(ctx, cfg, "")
}

// openPostgresPoolNamed sets application_name when name is not empty, so a
// later game instance can recognize this one's backends.
func openPostgresPoolNamed(ctx context.Context, cfg PostgresConfig, name string) (*pgxpool.Pool, error) {
	if strings.TrimSpace(cfg.URL) == "" {
		return nil, errors.New("store: database URL is missing")
	}
	poolConfig, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("store: parse database URL: %w", err)
	}
	if cfg.MaxConns > 0 {
		poolConfig.MaxConns = cfg.MaxConns
	}
	if name != "" {
		poolConfig.ConnConfig.RuntimeParams["application_name"] = name
	}
	if poolConfig.ConnConfig.ConnectTimeout == 0 {
		poolConfig.ConnConfig.ConnectTimeout = postgresOperationTimeout
	}
	startupContext, cancelStartup := context.WithTimeout(ctx, postgresStartupTimeout)
	defer cancelStartup()
	pool, err := pgxpool.NewWithConfig(startupContext, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("store: create PostgreSQL pool: %w", err)
	}
	if err := pool.Ping(startupContext); err != nil {
		pool.Close()
		return nil, fmt.Errorf("store: connect to PostgreSQL: %w", err)
	}
	return pool, nil
}

func newPostgresStore(pool *pgxpool.Pool, cfg PostgresConfig) *PostgresStore {
	return &PostgresStore{
		pool:             pool,
		originKey:        leaseOriginKey(pool),
		guildsTxtPath:    cfg.GuildsTxtPath,
		writeQueue:       make(chan postgresWriteJob, postgresWriteQueueSize),
		overflowAcc:      make(map[string]postgresWriteJob),
		overflowState:    make(map[string]postgresWriteJob),
		overflowRuns:     make(map[string]postgresWriteJob),
		operationTimeout: operationTimeout(cfg),
		readTimeout:      readTimeout(cfg),
		instanceChannel:  cfg.InstanceChannel,
	}
}

func operationTimeout(cfg PostgresConfig) time.Duration {
	if cfg.OperationTimeout > 0 {
		return cfg.OperationTimeout
	}
	return postgresOperationTimeout
}

func readTimeout(cfg PostgresConfig) time.Duration {
	if cfg.ReadTimeout > 0 {
		return cfg.ReadTimeout
	}
	return operationTimeout(cfg)
}

func applyPostgresSchema(ctx context.Context, pool *pgxpool.Pool, upgradeFrom int) error {
	begin, cancel := context.WithTimeout(ctx, postgresStartupTimeout)
	defer cancel()
	tx, err := pool.Begin(begin)
	if err != nil {
		return err
	}
	return applyPostgresSchemaTx(ctx, tx, upgradeFrom)
}

func (s *PostgresStore) persistLoop() {
	var pending *postgresWriteJob
	for {
		var job postgresWriteJob
		var ok bool
		if pending != nil {
			// The batch may have taken a barrier from the queue while older
			// snapshots were still in the overflow. Drain only the earlier jobs
			// before confirming the barrier/pending job.
			if overflow, exists := s.takeOverflowBefore(pending.seq); exists {
				job, ok = overflow, true
			} else {
				job, pending = *pending, nil
				ok = true
			}
		} else if overflow, exists := s.takeOverflow(); exists {
			job, ok = overflow, true
		} else {
			job, ok = <-s.writeQueue
		}
		if !ok {
			return
		}
		metricPostgresQueueDepth.Set(int64(len(s.writeQueue)))
		if job.account != nil {
			latest := map[string]postgresWriteJob{job.account.key: job}
			timer := time.NewTimer(postgresAutosaveCollectWindow)
			collecting := true
			for collecting && len(latest) < postgresAutosaveBatchSize {
				select {
				case next, open := <-s.writeQueue:
					if !open {
						collecting = false
						break
					}
					if next.account == nil {
						pending = &next
						collecting = false
						break
					}
					// If the database fell behind and there are two autosaves
					// of the same account, only the newest snapshot is written.
					if current, exists := latest[next.account.key]; !exists || next.seq > current.seq {
						latest[next.account.key] = next
					}
				case <-timer.C:
					collecting = false
				}
			}
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			keys := make([]string, 0, len(latest))
			for key := range latest {
				keys = append(keys, key)
			}
			unlockFences := s.accountFences.lock(keys...)
			snapshots := make([]*accountSnapshot, 0, len(latest))
			for _, candidate := range latest {
				if s.isLatestAccountJob(candidate) {
					snapshots = append(snapshots, candidate.account)
				}
			}
			if len(snapshots) == 0 {
				unlockFences()
				continue
			}
			err := s.saveSnapshots(snapshots)
			unlockFences()
			if err != nil {
				metricPostgresFailures.Add(1)
				log.Printf("store PostgreSQL: autosave batch (%d account(s)): %v",
					len(snapshots), err)
			}
			continue
		}
		if job.charState != nil {
			latest := map[string]postgresWriteJob{
				job.charState.uid: job,
			}
			timer := time.NewTimer(postgresAutosaveCollectWindow)
			collecting := true
			for collecting && len(latest) < postgresCharStateBatchSize {
				select {
				case next, open := <-s.writeQueue:
					if !open {
						collecting = false
						break
					}
					if next.charState == nil {
						pending = &next
						collecting = false
						break
					}
					if current, exists := latest[next.charState.uid]; !exists || next.seq > current.seq {
						latest[next.charState.uid] = next
					}
				case <-timer.C:
					collecting = false
				}
			}
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			keys := make([]string, 0, len(latest))
			for key := range latest {
				keys = append(keys, key)
			}
			unlockFences := s.stateFences.lock(keys...)
			snapshots := make([]*postgresCharStateSnapshot, 0, len(latest))
			for _, candidate := range latest {
				if s.isLatestCharStateJob(candidate) {
					snapshots = append(snapshots, candidate.charState)
				}
			}
			if len(snapshots) == 0 {
				unlockFences()
				continue
			}
			err := s.saveCharStateSnapshots(snapshots)
			unlockFences()
			if err != nil {
				metricPostgresFailures.Add(1)
				log.Printf("store PostgreSQL: charstate batch (%d character(s)): %v",
					len(snapshots), err)
			}
			continue
		}
		if job.run != nil && !job.supersededDerived() {
			if err := job.run(); err != nil {
				metricPostgresFailures.Add(1)
				log.Printf("store PostgreSQL: %s: %v", job.label, err)
				s.retryDerived(job)
			}
		}
		if job.done != nil {
			close(job.done)
		}
	}
}

func (s *PostgresStore) enqueue(job postgresWriteJob) error {
	if s.closed {
		return errors.New("store: PostgreSQL closed")
	}
	job = s.stampWriteJob(job)
	if job.supersededDerived() {
		return nil
	}
	select {
	case s.writeQueue <- job:
		s.updateAsyncMetrics()
		return nil
	default:
	}
	// A full queue never blocks the World. Only the newest snapshot of each
	// account/character is kept; derived tasks coalesce by label.
	s.overflowMu.Lock()
	switch {
	case job.account != nil:
		if _, replaced := s.overflowAcc[job.account.key]; replaced {
			s.coalesced.Add(1)
			metricPostgresCoalesced.Add(1)
		}
		s.overflowAcc[job.account.key] = job
	case job.charState != nil:
		if _, replaced := s.overflowState[job.charState.uid]; replaced {
			s.coalesced.Add(1)
			metricPostgresCoalesced.Add(1)
		}
		s.overflowState[job.charState.uid] = job
	case job.run != nil:
		if pending := s.overflowRuns[job.label]; job.seq > pending.seq {
			s.overflowRuns[job.label] = job
		}
	default:
		s.overflowMu.Unlock()
		return errors.New("store: queue full for a persistence barrier")
	}
	s.overflowMu.Unlock()
	s.updateAsyncMetrics()
	return nil
}

func (s *PostgresStore) stampWriteJob(job postgresWriteJob) postgresWriteJob {
	s.orderMu.Lock()
	defer s.orderMu.Unlock()
	if job.seq == 0 {
		job.seq = s.writeSeq.Add(1)
		if job.latestDerivedSeq != nil {
			job.latestDerivedSeq.Store(job.seq)
		}
	}
	if job.account != nil {
		if s.latestAccountSeq == nil {
			s.latestAccountSeq = make(map[string]uint64)
		}
		if job.seq > s.latestAccountSeq[job.account.key] {
			s.latestAccountSeq[job.account.key] = job.seq
		}
	}
	if job.charState != nil {
		if s.latestStateSeq == nil {
			s.latestStateSeq = make(map[string]uint64)
		}
		if job.seq > s.latestStateSeq[job.charState.uid] {
			s.latestStateSeq[job.charState.uid] = job.seq
		}
	}
	return job
}

func (s *PostgresStore) isLatestAccountJob(job postgresWriteJob) bool {
	if job.account == nil {
		return false
	}
	s.orderMu.Lock()
	defer s.orderMu.Unlock()
	return s.latestAccountSeq[job.account.key] == job.seq
}

func (s *PostgresStore) isLatestCharStateJob(job postgresWriteJob) bool {
	if job.charState == nil {
		return false
	}
	s.orderMu.Lock()
	defer s.orderMu.Unlock()
	return s.latestStateSeq[job.charState.uid] == job.seq
}

func (s *PostgresStore) takeOverflow() (postgresWriteJob, bool) {
	return s.takeOverflowBefore(0)
}

// takeOverflowBefore removes the oldest coalesced job before the cutoff. A zero
// cutoff means any generation. Picking the smallest seq keeps the order
// deterministic even though the overflow maps are iterated randomly.
func (s *PostgresStore) takeOverflowBefore(cutoff uint64) (postgresWriteJob, bool) {
	s.overflowMu.Lock()
	defer s.overflowMu.Unlock()
	type selectedJob struct {
		kind byte
		key  string
		job  postgresWriteJob
	}
	var selected selectedJob
	found := false
	consider := func(kind byte, key string, job postgresWriteJob) {
		if cutoff != 0 && job.seq >= cutoff {
			return
		}
		if !found || job.seq < selected.job.seq {
			selected = selectedJob{kind: kind, key: key, job: job}
			found = true
		}
	}
	for key, job := range s.overflowAcc {
		consider('a', key, job)
	}
	for key, job := range s.overflowState {
		consider('s', key, job)
	}
	for key, job := range s.overflowRuns {
		consider('r', key, job)
	}
	if !found {
		return postgresWriteJob{}, false
	}
	switch selected.kind {
	case 'a':
		delete(s.overflowAcc, selected.key)
	case 's':
		delete(s.overflowState, selected.key)
	case 'r':
		delete(s.overflowRuns, selected.key)
	}
	metricPostgresPending.Set(int64(len(s.overflowAcc) + len(s.overflowState) + len(s.overflowRuns)))
	return selected.job, true
}

func (s *PostgresStore) updateAsyncMetrics() {
	metricPostgresQueueDepth.Set(int64(len(s.writeQueue)))
	s.overflowMu.Lock()
	metricPostgresPending.Set(int64(len(s.overflowAcc) + len(s.overflowState) + len(s.overflowRuns)))
	s.overflowMu.Unlock()
}

func (s *PostgresStore) retryDerived(job postgresWriteJob) {
	if job.run == nil || job.supersededDerived() {
		return
	}
	if job.retry < 6 {
		job.retry++
	}
	delay := time.Second << job.retry
	if delay > time.Minute {
		delay = time.Minute
	}
	time.AfterFunc(delay, func() {
		s.mu.RLock()
		defer s.mu.RUnlock()
		if !s.closed {
			_ = s.enqueue(job)
		}
	})
}

func (s *PostgresStore) scheduleGuildExport(guilds *model.GuildRegistry) {
	if s.sharedGuildExportWake != nil {
		s.WakeSharedGuildExport()
		return
	}
	if guilds == nil || s.guildsTxtPath == "" {
		return
	}
	path := s.guildsTxtPath
	payload := append([]byte(nil), guilds.GuildsTxt(0, 0)...)
	_ = s.enqueue(postgresWriteJob{
		label:            "export Guilds.txt",
		latestDerivedSeq: &s.guildExportSeq,
		run: func() error {
			if err := writeFileAtomic(path, payload); err != nil {
				return fmt.Errorf("store: exportar Guilds.txt: %w", err)
			}
			return nil
		},
	})
}

// PostgresAsyncStats exposes backpressure without per-player cardinality.
// Pending measures only the coalesced overflow; len(writeQueue) is the FIFO queue.
func (s *PostgresStore) PostgresAsyncStats() (queued, pending int, coalesced uint64) {
	s.overflowMu.Lock()
	pending = len(s.overflowAcc) + len(s.overflowState) + len(s.overflowRuns)
	s.overflowMu.Unlock()
	return len(s.writeQueue), pending, s.coalesced.Load()
}

func (s *PostgresStore) flushLocked() {
	if s.readOnly || s.writeQueue == nil {
		return
	}
	done := make(chan struct{})
	barrier := s.stampWriteJob(postgresWriteJob{done: done})
	s.writeQueue <- barrier
	<-done
}

func (s *PostgresStore) Flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed && !s.readOnly {
		s.flushLocked()
	}
}

func (s *PostgresStore) Close() {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		if s.readOnly {
			s.closed = true
			s.mu.Unlock()
			s.pool.Close()
			return
		}
		s.flushLocked()
		s.closed = true
		close(s.writeQueue)
		s.mu.Unlock()
		unpublishPrimaryPool(s.pool)
		s.pool.Close()
	})
}

func snapshotAccount(acc *model.Account) (*accountSnapshot, error) {
	if acc == nil {
		return nil, errors.New("store: missing account")
	}
	seenCharacters := make(map[string]int, len(acc.Chars))
	for i := range acc.Chars {
		character := &acc.Chars[i]
		if character.Name == "" {
			continue
		}
		uid, err := model.NormalizeCharacterUID(character.UID)
		if err != nil {
			return nil, fmt.Errorf("store: account %q character[%d]: %w", acc.Name, i, err)
		}
		if uid == "" {
			uid, err = model.NewCharacterUID()
			if err != nil {
				return nil, err
			}
		}
		if previous, exists := seenCharacters[uid]; exists {
			return nil, fmt.Errorf("store: character UID %s repeated in slots %d and %d",
				uid, previous, i)
		}
		character.UID = uid
		seenCharacters[uid] = i
	}
	acc.NormalizeArchOrigins()
	if err := acc.Validate(); err != nil {
		return nil, fmt.Errorf("store: invalid account %q: %w", acc.Name, err)
	}
	snapshot := &accountSnapshot{
		key:          strings.ToLower(acc.Name),
		display:      acc.Name,
		leaseSession: acc.PersistenceLeaseSession,
		gold:         accountGold(acc),
		economy:      acc.Economy,
	}
	repairLegacyAlternateFaceUIDs(acc)
	seenUID := make(map[string]string)
	created := make(map[uint16]int)
	defer func() {
		if len(created) != 0 {
			// Each producer must name its items. A line here identifies one that did not.
			log.Printf("store: account %q saved items without a UID, new identities by item: %v", acc.Name, created)
		}
	}()
	for ref := range accountItemRefs(acc) {
		item := ref.item
		if item.Index == 0 {
			if item.UID != "" || item.ActivatedUnix != 0 || item.ExpiresUnix != 0 || item.PausedUnix != 0 {
				return nil, fmt.Errorf("store: account %q empty %s has identity/expiry", acc.Name, ref.location)
			}
			continue
		}
		uid, err := model.NormalizeItemUID(item.UID)
		if err != nil {
			return nil, fmt.Errorf("store: account %q %s: %w", acc.Name, ref.location, err)
		}
		if uid == "" {
			uid, err = model.NewItemUID()
			if err != nil {
				return nil, err
			}
			created[item.Index]++
		}
		item.UID = uid
		if previous, duplicate := seenUID[uid]; duplicate {
			return nil, fmt.Errorf("store: duplicate UID %s at %s and %s", uid, previous, ref.location)
		}
		seenUID[uid] = ref.location
		rawUID, err := hex.DecodeString(uid)
		if err != nil {
			return nil, err // NormalizeItemUID already makes this path defensive.
		}
		var databaseUID [16]byte
		copy(databaseUID[:], rawUID)
		snapshot.items = append(snapshot.items, postgresItem{
			uid: uid, dbUID: pgtype.UUID{Bytes: databaseUID, Valid: true},
			location: ref.location, index: item.Index, effects: item.Eff,
			activatedUnix: item.ActivatedUnix, expiresUnix: item.ExpiresUnix,
		})
	}
	for i := range acc.Chars {
		character := &acc.Chars[i]
		if character.Name == "" {
			continue
		}
		dbUID, err := postgresUUID(character.UID)
		if err != nil {
			return nil, err
		}
		var mortalUID *pgtype.UUID
		if character.ArchMortalUID != "" {
			value, err := postgresUUID(character.ArchMortalUID)
			if err != nil {
				return nil, err
			}
			mortalUID = &value
		}
		snapshot.characters = append(snapshot.characters, postgresCharacter{
			uid: character.UID, dbUID: dbUID, slot: i,
			nameKey: strings.ToLower(character.Name), evolution: character.Evolution,
			mortalUID: mortalUID,
		})
	}
	payload, err := json.Marshal(acc)
	if err != nil {
		return nil, err
	}
	snapshot.payload = payload
	return snapshot, nil
}

func postgresUUID(uid string) (pgtype.UUID, error) {
	normalized, err := model.NormalizeCharacterUID(uid)
	if err != nil || normalized == "" {
		if err == nil {
			err = errors.New("UID is empty")
		}
		return pgtype.UUID{}, err
	}
	raw, err := hex.DecodeString(normalized)
	if err != nil {
		return pgtype.UUID{}, err
	}
	var databaseUID [16]byte
	copy(databaseUID[:], raw)
	return pgtype.UUID{Bytes: databaseUID, Valid: true}, nil
}

func snapshotAccounts(accounts ...*model.Account) ([]*accountSnapshot, error) {
	result := make([]*accountSnapshot, 0, len(accounts))
	seenAccounts := make(map[string]struct{}, len(accounts))
	seenUID := make(map[string]string)
	for _, acc := range accounts {
		snapshot, err := snapshotAccount(acc)
		if err != nil {
			return nil, err
		}
		if _, duplicate := seenAccounts[snapshot.key]; duplicate {
			return nil, fmt.Errorf("store: account %q repeated in the transaction", snapshot.display)
		}
		seenAccounts[snapshot.key] = struct{}{}
		for _, item := range snapshot.items {
			if previous, duplicate := seenUID[item.uid]; duplicate {
				return nil, fmt.Errorf("store: duplicate UID %s at %s and %s/%s",
					item.uid, previous, snapshot.key, item.location)
			}
			seenUID[item.uid] = snapshot.key + "/" + item.location
		}
		result = append(result, snapshot)
	}
	return result, nil
}

func isRetryablePostgres(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "40001" || pgErr.Code == "40P01")
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (s *PostgresStore) postgresContext() (context.Context, context.CancelFunc) {
	return s.postgresOperationContext(context.Background())
}

func (s *PostgresStore) postgresOperationContext(parent context.Context) (context.Context, context.CancelFunc) {
	timeout := s.operationTimeout
	if timeout <= 0 {
		timeout = postgresOperationTimeout
	}
	return context.WithTimeout(parent, timeout)
}

// postgresReadContext bounds a read, including pool acquisition, with the read
// budget. A slow read must not inherit the shorter critical write deadline.
func (s *PostgresStore) postgresReadContext() (context.Context, context.CancelFunc) {
	return s.postgresReadOperationContext(context.Background())
}

func (s *PostgresStore) postgresReadOperationContext(parent context.Context) (context.Context, context.CancelFunc) {
	timeout := s.readTimeout
	if timeout <= 0 {
		timeout = s.operationTimeout
	}
	if timeout <= 0 {
		timeout = postgresOperationTimeout
	}
	return context.WithTimeout(parent, timeout)
}

// observePostgresRead counts read timeouts apart from other read failures.
func observePostgresRead(err error) {
	switch {
	case err == nil, errors.Is(err, pgx.ErrNoRows):
	case errors.Is(err, context.DeadlineExceeded):
		metricPostgresReadFailures.Add("timeout", 1)
	default:
		metricPostgresReadFailures.Add("error", 1)
	}
}

func setPostgresMetricMax(metric *expvar.Int, value int64) {
	postgresMetricMaxMu.Lock()
	if value > metric.Value() {
		metric.Set(value)
	}
	postgresMetricMaxMu.Unlock()
}

func durationMicros(d time.Duration) int64 {
	micros := d.Microseconds()
	if micros < 0 {
		return 0
	}
	return micros
}

func observePostgresTransaction(started time.Time) {
	micros := durationMicros(time.Since(started))
	metricPostgresTxDuration.Set(micros)
	setPostgresMetricMax(metricPostgresTxDurationMax, micros)
}

func observePostgresFenceWait(wait time.Duration) {
	micros := durationMicros(wait)
	metricPostgresFenceWaitTotal.Add(micros)
	metricPostgresFenceWaitCount.Add(1)
	setPostgresMetricMax(metricPostgresFenceWaitMax, micros)
}

func (s *PostgresStore) withSerializableTx(run func(context.Context, pgx.Tx) error) error {
	started := time.Now()
	defer observePostgresTransaction(started)
	// One deadline covers begin, callback, commit and every retry. Previously
	// each attempt got ten more seconds and a critical operation could freeze
	// the single World goroutine for tens of seconds.
	ctx, cancel := s.postgresContext()
	defer cancel()
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
		if err != nil {
			return err
		}
		err = run(ctx, tx)
		if err == nil {
			err = tx.Commit(ctx)
		} else {
			_ = tx.Rollback(ctx)
		}
		if !isRetryablePostgres(err) {
			return err
		}
		metricPostgresTxRetries.Add(1)
		last = err
		delay := time.NewTimer(time.Duration(attempt+1) * 10 * time.Millisecond)
		select {
		case <-delay.C:
		case <-ctx.Done():
			if !delay.Stop() {
				select {
				case <-delay.C:
				default:
				}
			}
			return fmt.Errorf("store: PostgreSQL transaction total deadline: %w", ctx.Err())
		}
	}
	return fmt.Errorf("store: concurrent PostgreSQL transaction exceeded retries: %w", last)
}

func writeAccountSnapshots(ctx context.Context, tx pgx.Tx, snapshots []*accountSnapshot, createOnly bool) error {
	return writeAccountSnapshotsForChannel(ctx, tx, snapshots, createOnly, 0)
}

func writeAccountSnapshotsForChannel(ctx context.Context, tx pgx.Tx, snapshots []*accountSnapshot, createOnly bool, ownedChannel byte) error {
	history := newEconomyHistory(snapshots, ownedChannel)
	for i, snapshot := range snapshots {
		var err error
		if createOnly {
			history.gold[i] = 0
			_, err = tx.Exec(ctx, `
				INSERT INTO accounts(name_key, payload, history_gold)
				VALUES ($1,$2,$3)`,
				snapshot.key, snapshot.payload, int64(snapshot.gold))
		} else {
			err = history.upsertAccount(ctx, tx, i, snapshot)
		}
		if err != nil {
			return err
		}
	}
	if !createOnly && len(snapshots) > 1 {
		same, err := storedRostersMatch(ctx, tx, snapshots)
		if err != nil {
			return err
		}
		if same {
			return reconcileSnapshotItems(ctx, tx, snapshots, history, createOnly)
		}
	}
	// Reconcile characters first. Removing missing UIDs fires the charstate
	// ON DELETE CASCADE; the rest are updated by UID without depending on the
	// nickname or the current position on the selection screen.
	var retiredUIDs []string
	for _, snapshot := range snapshots {
		desiredUIDs := make([]pgtype.UUID, 0, len(snapshot.characters))
		for _, character := range snapshot.characters {
			desiredUIDs = append(desiredUIDs, character.dbUID)
		}
		deleted, err := deleteRetiredAccountCharacters(ctx, tx, snapshot.key, desiredUIDs, ownedChannel != 0)
		if err != nil {
			return err
		}
		retiredUIDs = append(retiredUIDs, deleted...)
	}
	if ownedChannel != 0 && len(retiredUIDs) > 0 {
		if err := rejectOtherChannelHellGateClaims(ctx, tx, ownedChannel, retiredUIDs); err != nil {
			return err
		}
	}
	rosters := make([]snapshotRoster, len(snapshots))
	for i, snapshot := range snapshots {
		rosters[i] = rosterForSnapshot(snapshot)
		if err := rosters[i].writeCharacters(ctx, tx); err != nil {
			return err
		}
	}
	// All character rows must exist before resolving Mortal references.
	for _, roster := range rosters {
		if len(roster.ids) == 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE characters SET mortal_uid=r.mortal
			FROM unnest($1::uuid[],$2::uuid[]) AS r(uid,mortal)
			WHERE character_uid=r.uid AND account_key=$3 AND mortal_uid IS DISTINCT FROM r.mortal`,
			roster.ids, roster.mortals, roster.account); err != nil {
			return err
		}
	}
	for _, roster := range rosters {
		if err := roster.reserveNames(ctx, tx); err != nil {
			return err
		}
	}

	return reconcileSnapshotItems(ctx, tx, snapshots, history, createOnly)
}

func reconcileSnapshotItems(ctx context.Context, tx pgx.Tx, snapshots []*accountSnapshot,
	history *economyHistory, createOnly bool) error {
	// Compare the entire owned set in PostgreSQL. Only changed slots cross
	// back to Go. A UID outside the fenced accounts stays in the database
	// and fails the guarded insert below.
	if len(snapshots) == 0 {
		return nil
	}
	n := 0
	for _, s := range snapshots {
		n += len(s.items)
	}
	keys := make([]string, len(snapshots))
	uids := make([]pgtype.UUID, 0, n)
	// Match the SQL byte sequence in network order. The integer and effect
	// prefix has fixed width. PostgreSQL text cannot contain a NUL byte.
	values := make(pgtype.FlatArray[[]byte], 0, n)
	buffer := make([]byte, 0, n*56)
	for i, s := range snapshots {
		keys[i] = s.key
		for j := range s.items {
			item := &s.items[j]
			uids = append(uids, item.dbUID)
			start := len(buffer)
			buffer = binary.BigEndian.AppendUint32(buffer, uint32(item.index))
			buffer = append(buffer, item.effects[:]...)
			buffer = binary.BigEndian.AppendUint64(buffer, uint64(item.activatedUnix))
			buffer = binary.BigEndian.AppendUint64(buffer, uint64(item.expiresUnix))
			buffer = append(buffer, s.key...)
			buffer = append(buffer, 0)
			buffer = append(buffer, item.location...)
			values = append(values, buffer[start:])
		}
	}
	rows, err := tx.Query(ctx, `
	WITH delta AS MATERIALIZED (
	SELECT old.uid, w.pos, old.account_key, old.location, old.item_index, old.effects,
		old.activated_unix, old.expires_unix
	FROM (SELECT * FROM item_instances WHERE account_key=ANY($1::text[])) old
	FULL JOIN unnest($2::uuid[], $3::bytea[]) WITH ORDINALITY AS w(uid, value, pos) ON w.uid=old.uid
	WHERE old.uid IS NULL OR w.uid IS NULL OR
	    int4send(old.item_index) || old.effects || int8send(old.activated_unix) ||
	    int8send(old.expires_unix) || textsend(old.account_key) || '\x00'::bytea ||
	    textsend(old.location) <> w.value
	), removed AS (
		DELETE FROM item_instances stored USING delta
		WHERE stored.uid=delta.uid AND stored.account_key=ANY($1::text[])
	)
	SELECT COALESCE(pos,0), uid, COALESCE(account_key,''), COALESCE(location,''), COALESCE(item_index,0),
		effects, COALESCE(activated_unix,0), COALESCE(expires_unix,0)
	FROM delta ORDER BY pos NULLS FIRST`, keys, pgtype.FlatArray[pgtype.UUID](uids), values)
	if err != nil {
		return err
	}
	var accounts, locations []string
	var indices []int32
	var effects [][]byte
	var activated, expires []int64
	// Walk ordered positions across the original account boundaries.
	owner, offset, previous := 0, 0, 0
	uids = uids[:0]
	var removed, stored map[string][]economyItem
	for rows.Next() {
		var pos, wasActivated, wasExpires int64
		var wasUID pgtype.UUID
		var wasAccount, wasLocation string
		var wasIndex int32
		var wasEffects []byte
		if err := rows.Scan(&pos, &wasUID, &wasAccount, &wasLocation, &wasIndex, &wasEffects,
			&wasActivated, &wasExpires); err != nil {
			rows.Close()
			return err
		}
		if wasUID.Valid {
			if removed == nil {
				removed = make(map[string][]economyItem)
			}
			was := economyItem{UID: hex.EncodeToString(wasUID.Bytes[:]), Index: uint16(wasIndex),
				ActivatedUnix: wasActivated, ExpiresUnix: wasExpires, Location: wasLocation}
			copy(was.Effects[:], wasEffects)
			removed[wasAccount] = append(removed[wasAccount], was)
			if pos == 0 {
				continue // The write no longer holds this item.
			}
		}
		if pos <= int64(previous) || pos > int64(n) {
			rows.Close()
			return fmt.Errorf("store: invalid ledger position %d", pos)
		}
		previous = int(pos)
		for previous > offset+len(snapshots[owner].items) {
			offset += len(snapshots[owner].items)
			owner++
		}
		item := &snapshots[owner].items[previous-offset-1]
		uids = append(uids, item.dbUID)
		accounts = append(accounts, keys[owner])
		locations = append(locations, item.location)
		indices = append(indices, int32(item.index))
		effects = append(effects, item.effects[:])
		activated = append(activated, item.activatedUnix)
		expires = append(expires, item.expiresUnix)
		if stored == nil {
			stored = make(map[string][]economyItem)
		}
		stored[keys[owner]] = append(stored[keys[owner]], item.economy())
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(uids) != 0 {
		if err := insertLedgerItems(ctx, tx, uids, accounts, locations, indices, effects, activated, expires); err != nil {
			return err
		}
	}
	return history.record(ctx, tx, snapshots, removed, stored, createOnly)
}

func insertLedgerItems(ctx context.Context, tx pgx.Tx, uids []pgtype.UUID, accounts, locations []string,
	indices []int32, effects [][]byte, activated, expires []int64) error {
	var singleUID string
	if len(uids) == 1 {
		singleUID = hex.EncodeToString(uids[0].Bytes[:])
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO item_instances(uid,account_key,location,item_index,effects,activated_unix,expires_unix)
		SELECT u.uid,u.account_key,u.location,u.item_index,u.effects,u.activated_unix,u.expires_unix
		FROM unnest($1::uuid[],$2::text[],$3::text[],$4::integer[],$5::bytea[],$6::bigint[],$7::bigint[])
			AS u(uid,account_key,location,item_index,effects,activated_unix,expires_unix)
		ON CONFLICT(uid) DO UPDATE SET
			location=EXCLUDED.location,
			item_index=EXCLUDED.item_index,
			effects=EXCLUDED.effects,
			activated_unix=EXCLUDED.activated_unix,
			expires_unix=EXCLUDED.expires_unix
		WHERE item_instances.account_key=EXCLUDED.account_key`,
		uids, accounts, locations, indices, effects, activated, expires)
	if err != nil {
		if isUniqueViolation(err) {
			if len(uids) == 1 {
				return fmt.Errorf("store: duplicate item UID %s: %w", singleUID, err)
			}
			return fmt.Errorf("store: duplicate item UID in batch (%d items): %w", len(uids), err)
		}
		return err
	}
	if tag.RowsAffected() != int64(len(uids)) {
		if len(uids) == 1 {
			return fmt.Errorf("store: duplicate item UID %s belongs to another account", singleUID)
		}
		return fmt.Errorf("store: duplicate item UID belongs to another account (%d of %d rows)", tag.RowsAffected(), len(uids))
	}
	return nil
}

func currentUID(uid string) pgtype.UUID {
	raw, _ := hex.DecodeString(uid)
	var value [16]byte
	copy(value[:], raw)
	return pgtype.UUID{Bytes: value, Valid: true}
}

func (s *PostgresStore) LoadAccount(name string) (*model.Account, error) {
	ctx, cancel := s.postgresReadContext()
	defer cancel()
	var payload []byte
	err := s.pool.QueryRow(ctx,
		`SELECT payload FROM accounts WHERE name_key=$1`, strings.ToLower(name)).Scan(&payload)
	observePostgresRead(err)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%w: account %q", os.ErrNotExist, name)
	}
	if err != nil {
		return nil, err
	}
	var acc model.Account
	if err := decodeAccountJSON(payload, &acc); err != nil {
		return nil, fmt.Errorf("store: corrupted account %q: %w", name, err)
	}
	if err := acc.Validate(); err != nil {
		return nil, fmt.Errorf("store: invalid account %q: %w", name, err)
	}
	return &acc, nil
}

const postgresPersistentPlayerQuery = `
SELECT
    COALESCE(picked.account_name, ''),
    picked.character->>'uid',
    picked.character->>'name',
    COALESCE((picked.character->>'class')::bigint, 0),
    COALESCE((picked.character->'score'->>'level')::bigint, 0),
    COALESCE(picked.character->>'evolution', ''),
    COALESCE((picked.character->'score'->>'curHP')::bigint, 0),
    COALESCE((picked.character->'score'->>'maxHP')::bigint, 0),
    COALESCE((picked.character->'score'->>'curMP')::bigint, 0),
    COALESCE((picked.character->'score'->>'maxMP')::bigint, 0),
    COALESCE((picked.character->'score'->>'attack')::bigint, 0),
    COALESCE((picked.character->'score'->>'magicAttack')::bigint, 0),
    COALESCE((picked.character->'score'->>'defense')::bigint, 0),
    COALESCE((picked.character->'score'->>'str')::bigint, 0),
    COALESCE((picked.character->'score'->>'int')::bigint, 0),
    COALESCE((picked.character->'score'->>'dex')::bigint, 0),
    COALESCE((picked.character->'score'->>'con')::bigint, 0),
    COALESCE((picked.character->'score'->>'statusPoints')::bigint, 0),
    COALESCE((picked.character->'score'->>'masteryPoints')::bigint, 0),
    COALESCE((picked.character->'score'->>'skillPoints')::bigint, 0),
    COALESCE((picked.character->>'x')::bigint, 0),
    COALESCE((picked.character->>'y')::bigint, 0),
    COALESCE((picked.character->>'gold')::bigint, 0),
    COALESCE((picked.character->>'exp')::bigint, 0),
    COALESCE((picked.character->>'hold')::bigint, 0),
    COALESCE((picked.character->>'cp')::bigint, 0)
FROM (
    SELECT
        a.payload->>'name' AS account_name,
        a.payload->'chars'->c.slot AS character
    FROM characters c
    JOIN accounts a ON a.name_key = c.account_key
    WHERE c.account_key=$1 AND c.character_uid=$2
) AS picked
WHERE picked.character->>'uid'=$3
  AND COALESCE(picked.character->>'name', '') <> ''
  AND picked.character->'score' IS NOT NULL
LIMIT 1`

const postgresAccountDirectoryQuery = `
WITH account_page AS (
    SELECT
        a.name_key,
        COALESCE(NULLIF(a.payload->>'name', ''), a.name_key) AS account_name,
        a.created_at,
        a.updated_at
    FROM accounts a
    WHERE a.name_key > $1
      AND (
          $2 = ''
          OR a.name_key LIKE $2 || '%'
          OR EXISTS (
              SELECT 1
              FROM character_names n
              WHERE n.account_key = a.name_key
                AND n.name_key LIKE $2 || '%'
          )
      )
    ORDER BY a.name_key
    LIMIT $3
)
SELECT
    page.name_key,
    page.account_name,
    page.created_at,
    page.updated_at,
    c.slot,
    COALESCE(REPLACE(c.character_uid::text, '-', ''), ''),
    COALESCE(NULLIF(a.payload->'chars'->c.slot->>'name', ''), c.name_key, ''),
    COALESCE((a.payload->'chars'->c.slot->>'class')::bigint, 0),
    COALESCE((a.payload->'chars'->c.slot->'score'->>'level')::bigint, 0),
    COALESCE(NULLIF(a.payload->'chars'->c.slot->>'evolution', ''), c.evolution, '')
FROM account_page page
JOIN accounts a ON a.name_key = page.name_key
LEFT JOIN characters c ON c.account_key = page.name_key
ORDER BY page.name_key, c.slot`

// ReadPersistentPlayer reads only the fields required by the read-only staff
// console. PostgreSQL projects the matching character before any data reaches
// the web process, so account credentials and item payloads are not decoded.
func (s *PostgresStore) ReadPersistentPlayer(ctx context.Context, accountName, uid string) (PersistentPlayerSnapshot, error) {
	if ctx == nil {
		return PersistentPlayerSnapshot{}, errors.New("store: missing context")
	}
	accountName = strings.TrimSpace(accountName)
	if accountName == "" || len(accountName) > 12 {
		return PersistentPlayerSnapshot{}, errors.New("store: invalid account")
	}
	normalizedUID, err := model.NormalizeCharacterUID(uid)
	if err != nil || normalizedUID == "" {
		return PersistentPlayerSnapshot{}, errors.New("store: invalid character UID")
	}
	if s == nil || s.pool == nil {
		return PersistentPlayerSnapshot{}, errors.New("store: PostgreSQL closed")
	}
	timeout := s.operationTimeout
	if timeout <= 0 {
		timeout = postgresOperationTimeout
	}
	queryCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var out PersistentPlayerSnapshot
	err = s.pool.QueryRow(queryCtx, postgresPersistentPlayerQuery,
		strings.ToLower(accountName), currentUID(normalizedUID), normalizedUID).Scan(
		&out.Account, &out.UID, &out.Name, &out.Class, &out.Level, &out.Evolution,
		&out.HP, &out.MaxHP, &out.MP, &out.MaxMP, &out.Attack, &out.MagicAttack,
		&out.Defense, &out.Str, &out.Int, &out.Dex, &out.Con, &out.StatusPoints,
		&out.MasteryPoints, &out.SkillPoints, &out.X, &out.Y, &out.Gold, &out.Exp,
		&out.Hold, &out.CP)
	if errors.Is(err, pgx.ErrNoRows) {
		return PersistentPlayerSnapshot{}, fmt.Errorf("%w: character %q of account %q", os.ErrNotExist, normalizedUID, accountName)
	}
	if err != nil {
		return PersistentPlayerSnapshot{}, err
	}
	return out, nil
}

// ReadAccountDirectory returns at most limit accounts plus a keyset cursor.
// The query projects only display metadata and character summaries; it never
// materializes the account JSON, password hash, inventory or cargo in Go.
func (s *PostgresStore) ReadAccountDirectory(ctx context.Context, search, cursor string, limit int) (AccountDirectoryPageSnapshot, error) {
	if ctx == nil {
		return AccountDirectoryPageSnapshot{}, errors.New("store: context is missing")
	}
	search = strings.ToLower(strings.TrimSpace(search))
	cursor = strings.ToLower(strings.TrimSpace(cursor))
	if !ValidAccountDirectoryQuery(search, cursor, limit) {
		return AccountDirectoryPageSnapshot{}, errors.New("store: invalid account query")
	}
	if s == nil || s.pool == nil {
		return AccountDirectoryPageSnapshot{}, errors.New("store: PostgreSQL closed")
	}
	timeout := s.operationTimeout
	if timeout <= 0 {
		timeout = postgresOperationTimeout
	}
	queryCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	rows, err := s.pool.Query(queryCtx, postgresAccountDirectoryQuery, cursor, search, limit+1)
	if err != nil {
		return AccountDirectoryPageSnapshot{}, err
	}
	defer rows.Close()

	page := AccountDirectoryPageSnapshot{Accounts: make([]AccountDirectorySnapshot, 0, limit+1)}
	byKey := make(map[string]int, limit+1)
	for rows.Next() {
		var key, name, uid, characterName, evolution string
		var createdAt, updatedAt time.Time
		var slot pgtype.Int2
		var classValue, levelValue int64
		if err := rows.Scan(&key, &name, &createdAt, &updatedAt, &slot, &uid,
			&characterName, &classValue, &levelValue, &evolution); err != nil {
			return AccountDirectoryPageSnapshot{}, err
		}
		index, exists := byKey[key]
		if !exists {
			index = len(page.Accounts)
			byKey[key] = index
			page.Accounts = append(page.Accounts, AccountDirectorySnapshot{
				Key: key, Name: name, CreatedAt: createdAt, UpdatedAt: updatedAt,
				Characters: make([]AccountDirectoryCharacterSnapshot, 0, 4),
			})
		}
		if !slot.Valid {
			continue
		}
		if classValue < 0 || classValue > 255 || levelValue < 0 || levelValue > int64(^uint32(0)) {
			return AccountDirectoryPageSnapshot{}, errors.New("store: character summary out of range")
		}
		page.Accounts[index].Characters = append(page.Accounts[index].Characters, AccountDirectoryCharacterSnapshot{
			UID: uid, Slot: int(slot.Int16), Name: characterName, Class: byte(classValue),
			Level: uint32(levelValue), Evolution: evolution,
		})
	}
	if err := rows.Err(); err != nil {
		return AccountDirectoryPageSnapshot{}, err
	}
	if len(page.Accounts) > limit {
		page.Accounts = page.Accounts[:limit]
		page.NextCursor = page.Accounts[len(page.Accounts)-1].Key
	}
	return page, nil
}

// ValidAccountDirectoryQuery checks normalized search and cursor values.
// Search can contain a full character name. The cursor is an account key.
func ValidAccountDirectoryQuery(search, cursor string, limit int) bool {
	if len(search) > model.CharacterNameMaxLength || (cursor != "" && !control.ValidAccountKey(cursor)) ||
		limit < 1 || limit > 50 {
		return false
	}
	return strings.IndexFunc(search, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) < 0
}

func (s *PostgresStore) saveSnapshots(snapshots []*accountSnapshot) error {
	s.forgetUnchanged(accountSnapshotKeys(snapshots), nil)
	return s.withSerializableTx(func(ctx context.Context, tx pgx.Tx) error {
		return s.persistAccountSnapshots(ctx, tx, snapshots, false)
	})
}

func (s *PostgresStore) SaveAccount(acc *model.Account) error {
	if s.readOnly {
		return errors.New("store: PostgreSQL is read-only")
	}
	seq := s.writeSeq.Add(1)
	release, err := s.beginPostgresWrite()
	if err != nil {
		return err
	}
	defer release()
	unlockFences := s.accountFences.lock(accountModelKeys(acc)...)
	defer unlockFences()
	snapshot, err := snapshotAccount(acc)
	if err != nil {
		return err
	}
	s.fenceAccountSnapshots(seq, []*accountSnapshot{snapshot})
	return s.saveSnapshots([]*accountSnapshot{snapshot})
}

func (s *PostgresStore) SaveAccountAsync(acc *model.Account) error {
	if s.readOnly {
		return errors.New("store: PostgreSQL is read-only")
	}
	seq := s.writeSeq.Add(1)
	release, err := s.beginPostgresWrite()
	if err != nil {
		return err
	}
	defer release()
	unlockFences := s.accountFences.lock(accountModelKeys(acc)...)
	defer unlockFences()
	snapshot, err := snapshotAccount(acc)
	if err != nil {
		return err
	}
	return s.enqueue(postgresWriteJob{
		label:   "account autosave " + snapshot.display,
		seq:     seq,
		account: snapshot,
	})
}

func (s *PostgresStore) SaveAccounts(accounts ...*model.Account) error {
	return s.SaveGameState(nil, accounts...)
}

func (s *PostgresStore) CreateAccount(acc *model.Account) error {
	if s.readOnly {
		return errors.New("store: PostgreSQL is read-only")
	}
	seq := s.writeSeq.Add(1)
	release, err := s.beginPostgresWrite()
	if err != nil {
		return err
	}
	defer release()
	unlockFences := s.accountFences.lock(accountModelKeys(acc)...)
	defer unlockFences()
	snapshot, err := snapshotAccount(acc)
	if err != nil {
		return err
	}
	s.fenceAccountSnapshots(seq, []*accountSnapshot{snapshot})
	err = s.withSerializableTx(func(ctx context.Context, tx pgx.Tx) error {
		return s.persistAccountSnapshots(ctx, tx, []*accountSnapshot{snapshot}, true)
	})
	if isUniqueViolation(err) {
		return ErrAccountExists
	}
	return err
}

func (s *PostgresStore) AccountNameExists(name string) (bool, error) {
	ctx, cancel := s.postgresReadContext()
	defer cancel()
	var exists bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM accounts WHERE name_key=$1)`,
		strings.ToLower(name)).Scan(&exists)
	return exists, err
}

func (s *PostgresStore) CharacterNameExists(name string) (bool, error) {
	ctx, cancel := s.postgresReadContext()
	defer cancel()
	var exists bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM character_names WHERE name_key=$1)`,
		strings.ToLower(name)).Scan(&exists)
	return exists, err
}

func (s *PostgresStore) CharacterNames() (map[string]struct{}, error) {
	ctx, cancel := s.postgresReadContext()
	defer cancel()
	rows, err := s.pool.Query(ctx, `SELECT name_key FROM character_names`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := make(map[string]struct{})
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names[name] = struct{}{}
	}
	return names, rows.Err()
}

func (s *PostgresStore) LoadGuilds() (*model.GuildRegistry, error) {
	ctx, cancel := s.postgresReadContext()
	defer cancel()
	// Participant rows are authoritative since schema v16 (W8).
	registry, ok, err := loadGuildRows(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	if !ok {
		return &model.GuildRegistry{Version: model.GuildRegistryVersion}, nil
	}
	if err := registry.Validate(); err != nil {
		return nil, err
	}
	return registry, nil
}

func (s *PostgresStore) LoadInstanceState() (*model.InstanceStateSnapshot, error) {
	ctx, cancel := s.postgresReadContext()
	defer cancel()
	// A settlement can move a reward from a runtime row to a channel row.
	// Read both sets of participant rows from the same snapshot.
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	state, err := loadInstanceRowsForChannel(ctx, tx, s.instanceChannel)
	if err != nil {
		return nil, err
	}
	return state, tx.Commit(ctx)
}

func (s *PostgresStore) SaveInstanceState(state *model.InstanceStateSnapshot) error {
	if s.readOnly {
		return errors.New("store: PostgreSQL is read-only")
	}
	if state == nil {
		state = &model.InstanceStateSnapshot{Version: model.InstanceStateVersion}
	}
	if state.Version != model.InstanceStateVersion {
		return fmt.Errorf("store: instance state version %d; expected %d",
			state.Version, model.InstanceStateVersion)
	}
	release, err := s.beginPostgresWrite()
	if err != nil {
		return err
	}
	defer release()
	if err := s.withSerializableTx(func(ctx context.Context, tx pgx.Tx) error {
		return s.writeOwnedInstanceRows(ctx, tx, state, nil, false)
	}); err != nil {
		return err
	}
	return nil
}

func (s *PostgresStore) SaveGameState(guilds *model.GuildRegistry, accounts ...*model.Account) error {
	return s.saveGameStateWithInstanceState(nil, guilds, accounts...)
}

func (s *PostgresStore) SaveGameStateWithInstanceState(guilds *model.GuildRegistry,
	state *model.InstanceStateSnapshot, accounts ...*model.Account) error {
	return s.saveGameStateWithInstanceState(state, guilds, accounts...)
}

func (s *PostgresStore) saveGameStateWithInstanceState(state *model.InstanceStateSnapshot,
	guilds *model.GuildRegistry, accounts ...*model.Account) error {
	if s.readOnly {
		return errors.New("store: PostgreSQL is read-only")
	}
	seq := s.writeSeq.Add(1)
	release, err := s.beginPostgresWrite()
	if err != nil {
		return err
	}
	defer release()
	if state == nil && guilds == nil && len(accounts) == 0 {
		return nil
	}
	if state != nil && state.Version != model.InstanceStateVersion {
		return fmt.Errorf("store: instance state version %d; expected %d",
			state.Version, model.InstanceStateVersion)
	}
	if guilds != nil {
		if err := guilds.Validate(); err != nil {
			return fmt.Errorf("store: invalid guilds: %w", err)
		}
	}
	unlockFences := s.accountFences.lock(accountModelKeys(accounts...)...)
	defer unlockFences()
	snapshots, err := snapshotAccounts(accounts...)
	if err != nil {
		return err
	}
	s.fenceAccountSnapshots(seq, snapshots)
	err = s.withSerializableTx(func(ctx context.Context, tx pgx.Tx) error {
		if err := s.persistAccountSnapshots(ctx, tx, snapshots, false); err != nil {
			return err
		}
		if guilds != nil {
			if err := s.persistGuildRows(ctx, tx, guilds, nil); err != nil {
				return err
			}
		}
		if state != nil {
			return s.writeOwnedInstanceRows(ctx, tx, state, nil, len(snapshots) != 0)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if guilds != nil && (s.guildsTxtPath != "" || s.sharedGuildExportWake != nil) {
		// Guilds.txt is a derived artifact: the PostgreSQL commit above is the
		// truth. An export failure is retried and never reaches the handler as
		// if the authoritative transaction had failed.
		s.scheduleGuildExport(guilds)
		s.scheduleGuildStateExport()
	}
	return nil
}

// SavePlayerState commits the account, charstate and optionally the guilds in
// the same serializable commit. Crafts/quests that spend items and
// per-character counters use it: there is no window where only half survives.
func (s *PostgresStore) SavePlayerState(guilds *model.GuildRegistry, account *model.Account,
	characterUID string, state *model.CharState) error {
	if s.readOnly {
		return errors.New("store: PostgreSQL is read-only")
	}
	seq := s.writeSeq.Add(1)
	stateKey, err := postgresStateFenceKey(characterUID)
	if err != nil {
		return err
	}
	release, err := s.beginPostgresWrite()
	if err != nil {
		return err
	}
	defer release()
	unlockAccounts := s.accountFences.lock(accountModelKeys(account)...)
	defer unlockAccounts()
	unlockState := s.stateFences.lock(stateKey)
	defer unlockState()
	snapshots, err := snapshotAccounts(account)
	if err != nil {
		return err
	}
	statePayload, err := charStatePayload(stateKey, state)
	if err != nil {
		return err
	}
	stateUID, err := postgresUUID(stateKey)
	if err != nil {
		return err
	}
	if guilds != nil {
		if err := guilds.Validate(); err != nil {
			return fmt.Errorf("store: invalid guilds: %w", err)
		}
	}
	s.fenceAccountSnapshots(seq, snapshots)
	s.fenceCharStates(seq, stateKey)
	if err := s.withSerializableTx(func(ctx context.Context, tx pgx.Tx) error {
		if err := s.persistAccountSnapshots(ctx, tx, snapshots, false); err != nil {
			return err
		}
		if statePayload == nil {
			if _, err := tx.Exec(ctx,
				deleteProgressionSQL, stateUID); err != nil {
				return err
			}
		} else if _, err := tx.Exec(ctx, upsertProgressionSQL,
			stateUID, statePayload); err != nil {
			return err
		}
		if guilds != nil {
			return s.persistGuildRows(ctx, tx, guilds, nil)
		}
		return nil
	}); err != nil {
		return err
	}
	if guilds != nil && (s.guildsTxtPath != "" || s.sharedGuildExportWake != nil) {
		s.scheduleGuildExport(guilds)
		s.scheduleGuildStateExport()
	}
	return nil
}

func emptyCharState(state *model.CharState) bool {
	return state == nil || (len(state.Affects) == 0 && len(state.SpecialCoins) == 0)
}

func charStatePayload(uid string, state *model.CharState) ([]byte, error) {
	if _, err := postgresStateFenceKey(uid); err != nil {
		return nil, err
	}
	if emptyCharState(state) {
		return nil, nil
	}
	clone := *state
	if !state.ValidFractions() {
		return nil, errors.New("store: invalid charstate fraction")
	}
	clone.Version = model.CharStateVersion
	return json.Marshal(&clone)
}

// The portal displays the later account or progression timestamp. Preserve
// that signal when the last progression row disappears. A repeated delete
// has no returned UID and leaves the account untouched.
const deleteProgressionSQL = `
 WITH removed AS (
    DELETE FROM character_states WHERE character_uid=$1 RETURNING character_uid
 )
 UPDATE accounts a SET updated_at=now()
 FROM characters c JOIN removed r ON r.character_uid=c.character_uid
 WHERE a.name_key=c.account_key AND a.updated_at < now()`

const upsertProgressionSQL = `
 INSERT INTO character_states(character_uid,payload) VALUES($1,$2)
 ON CONFLICT(character_uid) DO UPDATE SET payload=EXCLUDED.payload,updated_at=now()
 WHERE character_states.payload IS DISTINCT FROM EXCLUDED.payload`

func (s *PostgresStore) saveCharStatePayload(uid string, payload []byte) error {
	s.forgetUnchanged(nil, []string{uid})
	ctx, cancel := s.postgresContext()
	defer cancel()
	key, err := postgresUUID(uid)
	if err != nil {
		return err
	}
	if payload == nil {
		_, err := s.pool.Exec(ctx,
			deleteProgressionSQL, key)
		return err
	}
	_, err = s.pool.Exec(ctx, upsertProgressionSQL,
		key, payload)
	return err
}

func (s *PostgresStore) saveCharStateSnapshots(snapshots []*postgresCharStateSnapshot) error {
	uids := make([]string, 0, len(snapshots))
	for _, snapshot := range snapshots {
		uids = append(uids, snapshot.uid)
	}
	s.forgetUnchanged(nil, uids)
	return s.withSerializableTx(func(ctx context.Context, tx pgx.Tx) error {
		for _, snapshot := range snapshots {
			key, err := postgresUUID(snapshot.uid)
			if err != nil {
				return err
			}
			if snapshot.payload == nil {
				if _, err := tx.Exec(ctx,
					deleteProgressionSQL, key); err != nil {
					return err
				}
				continue
			}
			if _, err := tx.Exec(ctx, upsertProgressionSQL,
				key, snapshot.payload); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *PostgresStore) SaveCharState(uid string, state *model.CharState) error {
	if s.readOnly {
		return errors.New("store: PostgreSQL is read-only")
	}
	seq := s.writeSeq.Add(1)
	stateKey, err := postgresStateFenceKey(uid)
	if err != nil {
		return err
	}
	release, err := s.beginPostgresWrite()
	if err != nil {
		return err
	}
	defer release()
	unlockFences := s.stateFences.lock(stateKey)
	defer unlockFences()
	payload, err := charStatePayload(stateKey, state)
	if err != nil {
		return err
	}
	s.fenceCharStates(seq, stateKey)
	return s.saveCharStatePayload(stateKey, payload)
}

func (s *PostgresStore) SaveCharStateAsync(uid string, state *model.CharState) error {
	if s.readOnly {
		return errors.New("store: PostgreSQL is read-only")
	}
	seq := s.writeSeq.Add(1)
	stateKey, err := postgresStateFenceKey(uid)
	if err != nil {
		return err
	}
	release, err := s.beginPostgresWrite()
	if err != nil {
		return err
	}
	defer release()
	unlockFences := s.stateFences.lock(stateKey)
	defer unlockFences()
	payload, err := charStatePayload(stateKey, state)
	if err != nil {
		return err
	}
	return s.enqueue(postgresWriteJob{
		label:     "charstate autosave " + stateKey,
		seq:       seq,
		charState: &postgresCharStateSnapshot{uid: stateKey, payload: payload},
	})
}

func (s *PostgresStore) LoadCharState(uid string) (*model.CharState, error) {
	ctx, cancel := s.postgresReadContext()
	defer cancel()
	key, err := postgresUUID(uid)
	if err != nil {
		return nil, err
	}
	var payload []byte
	err = s.pool.QueryRow(ctx,
		`SELECT payload FROM character_states WHERE character_uid=$1`, key).Scan(&payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	var state model.CharState
	if err := decoder.Decode(&state); err != nil {
		return nil, err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return nil, errors.New("store: charstate contains trailing JSON")
	}
	if !state.ValidFractions() {
		return nil, errors.New("store: invalid charstate fraction")
	}
	if state.Version != model.CharStateVersion {
		return nil, fmt.Errorf("store: charstate %q version %d; expected %d",
			uid, state.Version, model.CharStateVersion)
	}
	return &state, nil
}

package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"wydgo/internal/model"
)

// Instance participant rows (DOCS/server/server-correction-plan.md, W8).
// Each runtime instance is one row keyed by channel and runtime ID; each
// channel has one row for its globals (Nightmare run counters and the Gamble
// jackpot and pool). A write commits only the rows it declares, so writes of
// different runtimes do not share a row.

const postgresInstanceRowsSchema = `
CREATE TABLE IF NOT EXISTS instance_runtime_state (
    channel     smallint NOT NULL CHECK (channel BETWEEN 1 AND 255),
    runtime_id  text NOT NULL CHECK (length(runtime_id) BETWEEN 1 AND 160),
    payload     jsonb NOT NULL,
    version     bigint NOT NULL DEFAULT 1,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (channel, runtime_id)
);
CREATE TABLE IF NOT EXISTS instance_channel_state (
    channel     smallint PRIMARY KEY CHECK (channel BETWEEN 1 AND 255),
    payload     jsonb NOT NULL,
    version     bigint NOT NULL DEFAULT 1,
    updated_at  timestamptz NOT NULL DEFAULT now()
);`

// InstanceParticipant names one durable instance row. An empty RuntimeID
// names the channel's globals row.
type InstanceParticipant struct {
	Channel   byte
	RuntimeID string
}

type instanceChannelGlobals struct {
	NightmarePartyRuns map[string]int              `json:"nightmarePartyRuns,omitempty"`
	HellGateRewards    []model.HellGateRewardClaim `json:"hellGateRewards,omitempty"`
	GambleJackpot      uint32                      `json:"gambleJackpot,omitempty"`
	GamblePool         uint64                      `json:"gamblePool,omitempty"`
}

// instanceChannels maps the snapshot root to channels: the top level is
// channel 1 and Channels holds every other channel.
func instanceChannels(state *model.InstanceStateSnapshot) map[byte]*model.InstanceStateSnapshot {
	channels := make(map[byte]*model.InstanceStateSnapshot, 1+len(state.Channels))
	channels[1] = state
	for channel, snapshot := range state.Channels {
		if channel != 1 && snapshot != nil {
			channels[channel] = snapshot
		}
	}
	return channels
}

func channelGlobals(snapshot *model.InstanceStateSnapshot) instanceChannelGlobals {
	globals := instanceChannelGlobals{GambleJackpot: snapshot.GambleJackpot, GamblePool: snapshot.GamblePool,
		HellGateRewards: snapshot.HellGateRewards}
	if len(snapshot.NightmarePartyRuns) > 0 {
		globals.NightmarePartyRuns = maps.Clone(snapshot.NightmarePartyRuns)
	}
	return globals
}

func validInstanceRuntimeID(id string) bool {
	return id != "" && len(id) <= 160 && strings.TrimSpace(id) == id
}

// Account-bearing writes already hold the generation lock. An instance-only
// write also needs it: a replaced process cannot resurrect a paid reward.
func (s *PostgresStore) writeOwnedInstanceRows(ctx context.Context, tx pgx.Tx,
	state *model.InstanceStateSnapshot, keys []InstanceParticipant, accountFenceHeld bool) error {
	if process := s.leaseProcess.Load(); process != nil && !accountFenceHeld {
		if err := lockLiveGameProcess(ctx, tx, *process); err != nil {
			return err
		}
	}
	return writeInstanceRows(ctx, tx, state, keys, s.instanceChannel)
}

var (
	ErrRetiredCharacterHellGateClaimConflict = errors.New("store: retired character has active Hell Gate claim on another channel")
	ErrHellGateClaimOwnerMissing             = errors.New("store: Hell Gate claim owner character missing")
)

func deleteRetiredAccountCharacters(ctx context.Context, tx pgx.Tx, accountKey string, desiredUIDs []pgtype.UUID, trackRetired bool) ([]string, error) {
	if !trackRetired {
		if len(desiredUIDs) == 0 {
			_, err := tx.Exec(ctx, `DELETE FROM characters WHERE account_key=$1`, accountKey)
			return nil, err
		}
		_, err := tx.Exec(ctx,
			`DELETE FROM characters WHERE account_key=$1 AND NOT (character_uid=ANY($2))`,
			accountKey, desiredUIDs)
		return nil, err
	}
	var (
		rows pgx.Rows
		err  error
	)
	if len(desiredUIDs) == 0 {
		rows, err = tx.Query(ctx, `DELETE FROM characters WHERE account_key=$1 RETURNING character_uid::text`, accountKey)
	} else {
		rows, err = tx.Query(ctx,
			`DELETE FROM characters WHERE account_key=$1 AND NOT (character_uid=ANY($2)) RETURNING character_uid::text`,
			accountKey, desiredUIDs)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var retired []string
	for rows.Next() {
		var uid string
		if err := rows.Scan(&uid); err != nil {
			return nil, err
		}
		if uid != "" {
			retired = append(retired, uid)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return retired, nil
}

func rejectOtherChannelHellGateClaims(ctx context.Context, tx pgx.Tx, ownedChannel byte, retiredUIDs []string) error {
	if ownedChannel == 0 || len(retiredUIDs) == 0 {
		return nil
	}
	normalized := make([]string, 0, len(retiredUIDs))
	for _, uid := range retiredUIDs {
		uid = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(uid)), "-", "")
		if uid != "" {
			normalized = append(normalized, uid)
		}
	}
	if len(normalized) == 0 {
		return nil
	}
	slices.Sort(normalized)
	normalized = slices.Compact(normalized)

	var (
		claimKind string
		channel   int16
		runtimeID string
		claimUID  string
	)
	err := tx.QueryRow(ctx, `
		SELECT claim_kind, channel, runtime_id, character_uid
		FROM (
			SELECT 'deferred' AS claim_kind, s.channel, '' AS runtime_id, lower(btrim(claim->>'characterUid')) AS character_uid
			FROM instance_channel_state s
			CROSS JOIN LATERAL jsonb_array_elements(
				CASE
					WHEN jsonb_typeof(s.payload->'hellGateRewards') = 'array' THEN s.payload->'hellGateRewards'
					ELSE '[]'::jsonb
				END
			) AS claim
			WHERE s.channel <> $1
			  AND replace(lower(btrim(COALESCE(claim->>'characterUid', ''))), '-', '') = ANY($2::text[])
			UNION ALL
			SELECT 'frozen' AS claim_kind, r.channel, r.runtime_id, lower(btrim(claim->>'characterUid')) AS character_uid
			FROM instance_runtime_state r
			CROSS JOIN LATERAL jsonb_array_elements(
				CASE
					WHEN jsonb_typeof(r.payload->'hellGatePendingRewards') = 'array' THEN r.payload->'hellGatePendingRewards'
					ELSE '[]'::jsonb
				END
			) AS claim
			WHERE r.channel <> $1
			  AND replace(lower(btrim(COALESCE(claim->>'characterUid', ''))), '-', '') = ANY($2::text[])
		) conflicts
		ORDER BY channel, claim_kind, runtime_id, character_uid
		LIMIT 1`, int16(ownedChannel), normalized).Scan(&claimKind, &channel, &runtimeID, &claimUID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if claimKind == "frozen" {
		return fmt.Errorf("%w: character %s has frozen Hell Gate claim on channel %d runtime %s",
			ErrRetiredCharacterHellGateClaimConflict, claimUID, channel, runtimeID)
	}
	return fmt.Errorf("%w: character %s has deferred Hell Gate claim on channel %d",
		ErrRetiredCharacterHellGateClaimConflict, claimUID, channel)
}

type hellGateClaimOwnerRef struct {
	uid       pgtype.UUID
	rawUID    string
	runtimeID string
}

func lockScopedHellGateClaimOwners(ctx context.Context, tx pgx.Tx, ownedChannel byte,
	channels map[byte]*model.InstanceStateSnapshot, keys []InstanceParticipant) error {
	if ownedChannel == 0 {
		return nil
	}
	var refs []hellGateClaimOwnerRef
	seen := make(map[[16]byte]struct{})
	var uniqueUIDs []pgtype.UUID
	collect := func(runtimeID string, claims []model.HellGateRewardClaim) error {
		for _, claim := range claims {
			rawUID := strings.TrimSpace(claim.CharacterUID)
			if rawUID == "" {
				continue
			}
			var dbUID pgtype.UUID
			if err := dbUID.Scan(rawUID); err != nil || !dbUID.Valid {
				if runtimeID != "" {
					return fmt.Errorf("%w: character %q invalid for frozen Hell Gate claim on channel %d runtime %s",
						ErrHellGateClaimOwnerMissing, rawUID, ownedChannel, runtimeID)
				}
				return fmt.Errorf("%w: character %q invalid for deferred Hell Gate claim on channel %d",
					ErrHellGateClaimOwnerMissing, rawUID, ownedChannel)
			}
			refs = append(refs, hellGateClaimOwnerRef{uid: dbUID, rawUID: rawUID, runtimeID: runtimeID})
			if _, ok := seen[dbUID.Bytes]; !ok {
				seen[dbUID.Bytes] = struct{}{}
				uniqueUIDs = append(uniqueUIDs, dbUID)
			}
		}
		return nil
	}
	for _, key := range keys {
		snapshot := channels[key.Channel]
		if snapshot == nil {
			continue
		}
		if key.RuntimeID == "" {
			if err := collect("", snapshot.HellGateRewards); err != nil {
				return err
			}
			continue
		}
		for i := range snapshot.Instances {
			if snapshot.Instances[i].RuntimeID == key.RuntimeID {
				if err := collect(key.RuntimeID, snapshot.Instances[i].HellGatePendingRewards); err != nil {
					return err
				}
				break
			}
		}
	}
	if len(uniqueUIDs) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT character_uid
		FROM characters
		WHERE character_uid = ANY($1)
		ORDER BY character_uid
		FOR KEY SHARE`, uniqueUIDs)
	if err != nil {
		return err
	}
	defer rows.Close()
	present := make(map[[16]byte]struct{}, len(uniqueUIDs))
	for rows.Next() {
		var uid pgtype.UUID
		if err := rows.Scan(&uid); err != nil {
			return err
		}
		if uid.Valid {
			present[uid.Bytes] = struct{}{}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, ref := range refs {
		if _, ok := present[ref.uid.Bytes]; !ok {
			if ref.runtimeID != "" {
				return fmt.Errorf("%w: character %s missing for frozen Hell Gate claim on channel %d runtime %s",
					ErrHellGateClaimOwnerMissing, ref.rawUID, ownedChannel, ref.runtimeID)
			}
			return fmt.Errorf("%w: character %s missing for deferred Hell Gate claim on channel %d",
				ErrHellGateClaimOwnerMissing, ref.rawUID, ownedChannel)
		}
	}
	return nil
}

// writeInstanceRows commits the declared participants. Nil keys replace the
// owned channel, or each channel in the snapshot if the store is unscoped.
func writeInstanceRows(ctx context.Context, tx pgx.Tx, state *model.InstanceStateSnapshot, keys []InstanceParticipant, ownedChannel byte) error {
	if state == nil || state.Version != model.InstanceStateVersion {
		return errors.New("store: instance rows need a current snapshot")
	}
	channels := instanceChannels(state)
	if ownedChannel != 0 {
		if keys == nil && channels[ownedChannel] == nil {
			return fmt.Errorf("store: instance snapshot missing owned channel %d", ownedChannel)
		}
		for _, key := range keys {
			if key.Channel != ownedChannel {
				return fmt.Errorf("store: instance channel %d belongs outside owned channel %d", key.Channel, ownedChannel)
			}
		}
	}
	replaceChannel := keys == nil
	if replaceChannel {
		for channel, snapshot := range channels {
			if ownedChannel != 0 && channel != ownedChannel {
				continue
			}
			keys = append(keys, InstanceParticipant{Channel: channel})
			for _, runtime := range snapshot.Instances {
				keys = append(keys, InstanceParticipant{Channel: channel, RuntimeID: runtime.RuntimeID})
			}
		}
	}
	slices.SortFunc(keys, func(a, b InstanceParticipant) int {
		if a.Channel != b.Channel {
			return int(a.Channel) - int(b.Channel)
		}
		return strings.Compare(a.RuntimeID, b.RuntimeID)
	})
	keys = slices.Compact(keys)
	for _, key := range keys {
		if key.Channel == 0 {
			return errors.New("store: instance participant without a channel")
		}
		if key.RuntimeID != "" && !validInstanceRuntimeID(key.RuntimeID) {
			return fmt.Errorf("store: invalid instance runtime ID %q", key.RuntimeID)
		}
	}
	if ownedChannel != 0 {
		if err := lockScopedHellGateClaimOwners(ctx, tx, ownedChannel, channels, keys); err != nil {
			return err
		}
	}
	if replaceChannel {
		channelOrder := make([]byte, 0, len(channels))
		for channel := range channels {
			if ownedChannel != 0 && channel != ownedChannel {
				continue
			}
			channelOrder = append(channelOrder, channel)
		}
		slices.Sort(channelOrder)
		for _, channel := range channelOrder {
			snapshot := channels[channel]
			present := make([]string, 0, len(snapshot.Instances))
			for _, runtime := range snapshot.Instances {
				present = append(present, runtime.RuntimeID)
			}
			if _, err := tx.Exec(ctx, `DELETE FROM instance_runtime_state
				WHERE channel=$1 AND NOT (runtime_id = ANY($2::text[]))`, int16(channel), present); err != nil {
				return err
			}
		}
	}
	for _, key := range keys {
		snapshot := channels[key.Channel]
		if key.RuntimeID == "" {
			globals := instanceChannelGlobals{}
			if snapshot != nil {
				globals = channelGlobals(snapshot)
			}
			payload, err := json.Marshal(globals)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO instance_channel_state(channel,payload) VALUES($1,$2)
				ON CONFLICT(channel) DO UPDATE SET payload=CASE
					WHEN instance_channel_state.payload ? 'corruptedCrystalOccurrence'
					THEN jsonb_set(EXCLUDED.payload, '{corruptedCrystalOccurrence}',
						instance_channel_state.payload->'corruptedCrystalOccurrence')
					ELSE EXCLUDED.payload END,
					version=instance_channel_state.version+1,updated_at=now()`, int16(key.Channel), payload); err != nil {
				return err
			}
			continue
		}
		var runtime *model.InstanceRuntimeState
		if snapshot != nil {
			for i := range snapshot.Instances {
				if snapshot.Instances[i].RuntimeID == key.RuntimeID {
					runtime = &snapshot.Instances[i]
					break
				}
			}
		}
		if runtime == nil {
			if _, err := tx.Exec(ctx, `DELETE FROM instance_runtime_state WHERE channel=$1 AND runtime_id=$2`,
				int16(key.Channel), key.RuntimeID); err != nil {
				return err
			}
			continue
		}
		payload, err := json.Marshal(runtime)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO instance_runtime_state(channel,runtime_id,payload) VALUES($1,$2,$3)
			ON CONFLICT(channel,runtime_id) DO UPDATE SET payload=EXCLUDED.payload,
				version=instance_runtime_state.version+1,updated_at=now()`,
			int16(key.Channel), key.RuntimeID, payload); err != nil {
			return err
		}
	}
	return nil
}

type instanceRowQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

// loadInstanceRows rebuilds the snapshot root from participant rows.
func loadInstanceRows(ctx context.Context, q instanceRowQuerier) (*model.InstanceStateSnapshot, error) {
	return loadInstanceRowsForChannel(ctx, q, 0)
}

func loadInstanceRowsForChannel(ctx context.Context, q instanceRowQuerier, ownedChannel byte) (*model.InstanceStateSnapshot, error) {
	root := &model.InstanceStateSnapshot{Version: model.InstanceStateVersion}
	channel := func(id byte) *model.InstanceStateSnapshot {
		if id == 1 {
			return root
		}
		if root.Channels == nil {
			root.Channels = make(map[byte]*model.InstanceStateSnapshot)
		}
		if root.Channels[id] == nil {
			root.Channels[id] = &model.InstanceStateSnapshot{Version: model.InstanceStateVersion}
		}
		return root.Channels[id]
	}
	rows, err := q.Query(ctx, `SELECT channel,payload FROM instance_channel_state
		WHERE ($1::smallint = 0 OR channel = $1) ORDER BY channel`, int16(ownedChannel))
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int16
		var payload []byte
		if err := rows.Scan(&id, &payload); err != nil {
			rows.Close()
			return nil, err
		}
		var globals instanceChannelGlobals
		if err := json.Unmarshal(payload, &globals); err != nil {
			rows.Close()
			return nil, fmt.Errorf("store: corrupt instance channel %d: %w", id, err)
		}
		target := channel(byte(id))
		target.NightmarePartyRuns = globals.NightmarePartyRuns
		target.HellGateRewards = globals.HellGateRewards
		target.GambleJackpot, target.GamblePool = globals.GambleJackpot, globals.GamblePool
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = q.Query(ctx, `SELECT channel,runtime_id,payload FROM instance_runtime_state
		WHERE ($1::smallint = 0 OR channel = $1) ORDER BY channel,runtime_id`, int16(ownedChannel))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int16
		var runtimeID string
		var payload []byte
		if err := rows.Scan(&id, &runtimeID, &payload); err != nil {
			return nil, err
		}
		var runtime model.InstanceRuntimeState
		if err := json.Unmarshal(payload, &runtime); err != nil {
			return nil, fmt.Errorf("store: corrupt instance %d/%s: %w", id, runtimeID, err)
		}
		if runtime.RuntimeID != runtimeID {
			return nil, fmt.Errorf("store: instance row %d/%s holds runtime %q", id, runtimeID, runtime.RuntimeID)
		}
		target := channel(byte(id))
		target.Instances = append(target.Instances, runtime)
	}
	return root, rows.Err()
}

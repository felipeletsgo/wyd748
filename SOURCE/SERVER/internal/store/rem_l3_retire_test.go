package store

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/model"
)

func insertRemL3RetireAccountAndCharacter(t *testing.T, ctx context.Context, tx pgx.Tx, accountKey, charUID, charName string) {
	t.Helper()
	if _, err := tx.Exec(ctx, `INSERT INTO accounts(name_key, payload) VALUES ($1, $2)`, accountKey, []byte("{}")); err != nil {
		t.Fatalf("insert account %s: %v", accountKey, err)
	}
	if charUID != "" {
		if _, err := tx.Exec(ctx, `
			INSERT INTO characters(character_uid, account_key, slot, name_key, evolution, mortal_uid)
			VALUES ($1::uuid, $2, 0, $3, 1, NULL)`,
			charUID, accountKey, charName); err != nil {
			t.Fatalf("insert character %s: %v", charUID, err)
		}
	}
}

func TestRemL3RetireRejectsOtherChannelDeferredClaim(t *testing.T) {
	st, ctx := newIsolatedPostgresStoreForCoverage(t)
	tx, err := st.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const (
		acctKey = "reml3acct1"
		uid1    = "11111111-1111-4111-8111-111111111111"
		uid1Hex = "11111111111141118111111111111111"
	)
	insertRemL3RetireAccountAndCharacter(t, ctx, tx, acctKey, uid1, "reml3char1")

	ch2State := &model.InstanceStateSnapshot{
		Version: model.InstanceStateVersion,
		Channels: map[byte]*model.InstanceStateSnapshot{
			2: {
				HellGateRewards: []model.HellGateRewardClaim{{CharacterUID: uid1Hex}},
			},
		},
	}
	if err := writeInstanceRows(ctx, tx, ch2State, nil, 2); err != nil {
		t.Fatalf("seed channel 2 deferred claim: %v", err)
	}

	err = writeAccountSnapshotsForChannel(ctx, tx, []*accountSnapshot{{key: acctKey, payload: []byte("{}")}}, false, 1)
	if !errors.Is(err, ErrRetiredCharacterHellGateClaimConflict) {
		t.Fatalf("expected ErrRetiredCharacterHellGateClaimConflict, got %v", err)
	}
	if !strings.Contains(err.Error(), "deferred") || !strings.Contains(err.Error(), "channel 2") || !strings.Contains(err.Error(), uid1Hex) {
		t.Fatalf("expected precise deferred claim conflict reason, got %q", err.Error())
	}
}

func TestRemL3RetireRejectsOtherChannelFrozenClaim(t *testing.T) {
	st, ctx := newIsolatedPostgresStoreForCoverage(t)
	tx, err := st.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const (
		acctKey   = "reml3acct2"
		uid2      = "22222222-2222-4222-8222-222222222222"
		runtimeID = "hellgate:ch2:1"
	)
	insertRemL3RetireAccountAndCharacter(t, ctx, tx, acctKey, uid2, "reml3char2")

	ch2State := &model.InstanceStateSnapshot{
		Version: model.InstanceStateVersion,
		Channels: map[byte]*model.InstanceStateSnapshot{
			2: {
				Instances: []model.InstanceRuntimeState{
					{
						RuntimeID:              runtimeID,
						HellGatePendingRewards: []model.HellGateRewardClaim{{CharacterUID: uid2}},
					},
				},
			},
		},
	}
	if err := writeInstanceRows(ctx, tx, ch2State, []InstanceParticipant{{Channel: 2, RuntimeID: runtimeID}}, 2); err != nil {
		t.Fatalf("seed channel 2 frozen claim: %v", err)
	}

	err = writeAccountSnapshotsForChannel(ctx, tx, []*accountSnapshot{{key: acctKey, payload: []byte("{}")}}, false, 1)
	if !errors.Is(err, ErrRetiredCharacterHellGateClaimConflict) {
		t.Fatalf("expected ErrRetiredCharacterHellGateClaimConflict, got %v", err)
	}
	if !strings.Contains(err.Error(), "frozen") || !strings.Contains(err.Error(), "channel 2") || !strings.Contains(err.Error(), runtimeID) || !strings.Contains(err.Error(), uid2) {
		t.Fatalf("expected precise frozen claim conflict reason, got %q", err.Error())
	}
}

func TestRemL3RetireAllowsOwnChannelZeroRetireAndUnscoped(t *testing.T) {
	st, ctx := newIsolatedPostgresStoreForCoverage(t)

	t.Run("own_channel_and_zero_retirement", func(t *testing.T) {
		tx, err := st.pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin tx: %v", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()

		const (
			acctWithChar = "reml3acct3"
			acctEmpty    = "reml3acct4"
			uid3         = "33333333-3333-4333-8333-333333333333"
			ch1RuntimeID = "hellgate:ch1:1"
		)
		insertRemL3RetireAccountAndCharacter(t, ctx, tx, acctWithChar, uid3, "reml3char3")
		insertRemL3RetireAccountAndCharacter(t, ctx, tx, acctEmpty, "", "")

		ch1State := &model.InstanceStateSnapshot{
			Version:         model.InstanceStateVersion,
			HellGateRewards: []model.HellGateRewardClaim{{CharacterUID: uid3}},
			Instances: []model.InstanceRuntimeState{
				{
					RuntimeID:              ch1RuntimeID,
					HellGatePendingRewards: []model.HellGateRewardClaim{{CharacterUID: uid3}},
				},
			},
		}
		if err := writeInstanceRows(ctx, tx, ch1State, nil, 1); err != nil {
			t.Fatalf("seed channel 1 claims: %v", err)
		}

		ch2State := &model.InstanceStateSnapshot{
			Version: model.InstanceStateVersion,
			Channels: map[byte]*model.InstanceStateSnapshot{
				2: {
					HellGateRewards: []model.HellGateRewardClaim{{CharacterUID: uid3}},
				},
			},
		}
		if err := writeInstanceRows(ctx, tx, ch2State, nil, 2); err != nil {
			t.Fatalf("seed channel 2 claim: %v", err)
		}

		// Ordinary save with zero character retirements must succeed.
		if err := writeAccountSnapshotsForChannel(ctx, tx, []*accountSnapshot{{key: acctEmpty, payload: []byte("{}")}}, false, 1); err != nil {
			t.Fatalf("zero-retirement save should succeed: %v", err)
		}

		// Once channel 2 clears its claim, channel 1 deletion succeeds even while channel 1 rows still await local update.
		ch2Cleared := &model.InstanceStateSnapshot{
			Version: model.InstanceStateVersion,
			Channels: map[byte]*model.InstanceStateSnapshot{
				2: {},
			},
		}
		if err := writeInstanceRows(ctx, tx, ch2Cleared, nil, 2); err != nil {
			t.Fatalf("clear channel 2 claim: %v", err)
		}
		if err := writeAccountSnapshotsForChannel(ctx, tx, []*accountSnapshot{{key: acctWithChar, payload: []byte("{}")}}, false, 1); err != nil {
			t.Fatalf("retire with only own-channel claims should succeed: %v", err)
		}
	})

	t.Run("unscoped_wrapper_preserved", func(t *testing.T) {
		tx, err := st.pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin tx: %v", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()

		const (
			acctKey = "reml3acct5"
			uid5    = "55555555-5555-4555-8555-555555555555"
		)
		insertRemL3RetireAccountAndCharacter(t, ctx, tx, acctKey, uid5, "reml3char5")
		ch2State := &model.InstanceStateSnapshot{
			Version: model.InstanceStateVersion,
			Channels: map[byte]*model.InstanceStateSnapshot{
				2: {
					HellGateRewards: []model.HellGateRewardClaim{{CharacterUID: uid5}},
				},
			},
		}
		if err := writeInstanceRows(ctx, tx, ch2State, nil, 2); err != nil {
			t.Fatalf("seed channel 2 claim: %v", err)
		}
		if err := writeAccountSnapshots(ctx, tx, []*accountSnapshot{{key: acctKey, payload: []byte("{}")}}, false); err != nil {
			t.Fatalf("unscoped writeAccountSnapshots should remain compatible: %v", err)
		}
	})
}

func TestRemL3RetireFencesScopedMissingClaimOwner(t *testing.T) {
	st, ctx := newIsolatedPostgresStoreForCoverage(t)

	const (
		acctKey    = "reml3acct6"
		uidPresent = "66666666-6666-4666-8666-666666666666"
		uidMissing = "77777777-7777-4777-8777-777777777777"
	)

	t.Run("reject_missing_and_allow_empty_or_unscoped", func(t *testing.T) {
		tx, err := st.pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin tx: %v", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()

		insertRemL3RetireAccountAndCharacter(t, ctx, tx, acctKey, uidPresent, "reml3char6")

		missingDeferred := &model.InstanceStateSnapshot{
			Version: model.InstanceStateVersion,
			Channels: map[byte]*model.InstanceStateSnapshot{
				2: {
					HellGateRewards: []model.HellGateRewardClaim{{CharacterUID: uidMissing}},
				},
			},
		}
		err = writeInstanceRows(ctx, tx, missingDeferred, nil, 2)
		if !errors.Is(err, ErrHellGateClaimOwnerMissing) {
			t.Fatalf("expected ErrHellGateClaimOwnerMissing for deferred claim, got %v", err)
		}
		if !strings.Contains(err.Error(), "deferred") || !strings.Contains(err.Error(), uidMissing) {
			t.Fatalf("expected precise missing deferred owner reason, got %q", err.Error())
		}

		missingFrozen := &model.InstanceStateSnapshot{
			Version: model.InstanceStateVersion,
			Channels: map[byte]*model.InstanceStateSnapshot{
				2: {
					Instances: []model.InstanceRuntimeState{
						{
							RuntimeID:              "hellgate:ch2:missing",
							HellGatePendingRewards: []model.HellGateRewardClaim{{CharacterUID: uidMissing}},
						},
					},
				},
			},
		}
		err = writeInstanceRows(ctx, tx, missingFrozen, []InstanceParticipant{{Channel: 2, RuntimeID: "hellgate:ch2:missing"}}, 2)
		if !errors.Is(err, ErrHellGateClaimOwnerMissing) {
			t.Fatalf("expected ErrHellGateClaimOwnerMissing for frozen claim, got %v", err)
		}
		if !strings.Contains(err.Error(), "frozen") || !strings.Contains(err.Error(), "hellgate:ch2:missing") || !strings.Contains(err.Error(), uidMissing) {
			t.Fatalf("expected precise missing frozen owner reason, got %q", err.Error())
		}

		validAndEmptyUID := &model.InstanceStateSnapshot{
			Version: model.InstanceStateVersion,
			Channels: map[byte]*model.InstanceStateSnapshot{
				2: {
					HellGateRewards: []model.HellGateRewardClaim{
						{CharacterUID: ""},
						{CharacterUID: uidPresent},
					},
				},
			},
		}
		if err := writeInstanceRows(ctx, tx, validAndEmptyUID, nil, 2); err != nil {
			t.Fatalf("scoped write with existing owner and empty UID claim should succeed: %v", err)
		}

		if err := writeInstanceRows(ctx, tx, missingDeferred, nil, 0); err != nil {
			t.Fatalf("unscoped writeInstanceRows should not enforce scoped owner check: %v", err)
		}
	})

	t.Run("stale_write_rejected_after_retirement", func(t *testing.T) {
		tx, err := st.pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin tx: %v", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()

		insertRemL3RetireAccountAndCharacter(t, ctx, tx, acctKey, uidPresent, "reml3char6")
		if err := writeAccountSnapshotsForChannel(ctx, tx, []*accountSnapshot{{key: acctKey, payload: []byte("{}")}}, false, 1); err != nil {
			t.Fatalf("retire character: %v", err)
		}

		staleClaim := &model.InstanceStateSnapshot{
			Version: model.InstanceStateVersion,
			Channels: map[byte]*model.InstanceStateSnapshot{
				2: {
					HellGateRewards: []model.HellGateRewardClaim{{CharacterUID: uidPresent}},
				},
			},
		}
		err = writeInstanceRows(ctx, tx, staleClaim, nil, 2)
		if !errors.Is(err, ErrHellGateClaimOwnerMissing) {
			t.Fatalf("expected ErrHellGateClaimOwnerMissing after retirement, got %v", err)
		}
	})
}

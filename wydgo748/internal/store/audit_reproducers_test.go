package store

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"wydgo/internal/model"
)

type sameProcessLeaseRaceTx struct {
	pgx.Tx
	queryStep     int
	insertCalls   int
	updateCalls   int
	storedOwner   string
	storedChannel byte
	storedSession int64
}

func (tx *sameProcessLeaseRaceTx) QueryRow(_ context.Context, query string, _ ...any) pgx.Row {
	tx.queryStep++
	switch tx.queryStep {
	case 1:
		// Step 1: SELECT ... FOR UPDATE sees no row yet, while another concurrent
		// transaction of the same process ("p1") inserts session=10 on channel=1.
		tx.storedOwner = "p1"
		tx.storedChannel = 1
		tx.storedSession = 10
		return accountLeaseTxRow{err: pgx.ErrNoRows}
	case 2:
		// Step 3: SELECT process FROM account_leases sees the concurrent winner ("p1").
		return accountLeaseTxRow{owner: tx.storedOwner}
	default:
		return accountLeaseTxRow{err: pgx.ErrNoRows}
	}
}

func (tx *sameProcessLeaseRaceTx) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	upper := strings.ToUpper(query)
	if strings.Contains(upper, "INSERT INTO ACCOUNT_LEASES") {
		tx.insertCalls++
		if strings.Contains(upper, "DO NOTHING") {
			return pgconn.NewCommandTag("INSERT 0 0"), nil
		}
	}
	switch {
	case strings.Contains(upper, "UPDATE ACCOUNT_LEASES") || strings.Contains(upper, "DO UPDATE"):
		tx.updateCalls++
		if len(args) >= 4 {
			if owner, ok := args[1].(string); ok {
				tx.storedOwner = owner
			}
			if ch, ok := args[2].(int16); ok {
				tx.storedChannel = byte(ch)
			}
			if session, ok := args[3].(int64); ok {
				tx.storedSession = session
			}
		}
		return pgconn.NewCommandTag("UPDATE 1"), nil
	default:
		return pgconn.NewCommandTag("SELECT 0"), nil
	}
}

func TestReproClaimAccountLeaseTxSameProcessConcurrentRaceLeavesSessionStale(t *testing.T) {
	tx := &sameProcessLeaseRaceTx{}
	owner, err := claimAccountLeaseTx(context.Background(), tx, "player", "p1", 2, 20, false)
	if err != nil {
		t.Fatalf("claimAccountLeaseTx returned unexpected error: %v", err)
	}
	if owner != "" {
		t.Fatalf("claimAccountLeaseTx returned owner=%q, want empty string for same-process claim", owner)
	}
	if tx.insertCalls != 1 {
		t.Fatalf("expected 1 INSERT attempt, got %d", tx.insertCalls)
	}
	if tx.storedSession != 20 || tx.storedChannel != 2 {
		t.Fatalf("claimAccountLeaseTx reported success for (channel=2, session=20) without updating concurrent same-process lease: got (channel=%d, session=%d, updateCalls=%d)",
			tx.storedChannel, tx.storedSession, tx.updateCalls)
	}
}

func TestReproVisitAccountItemRefsOmitsAlternateCelestialFaceAndCapsuleItems(t *testing.T) {
	activeUID, err := model.NewCharacterUID()
	if err != nil {
		t.Fatal(err)
	}
	sealedUID, err := model.NewCharacterUID()
	if err != nil {
		t.Fatal(err)
	}
	activeEquipFaceUID, err := model.NewItemUID()
	if err != nil {
		t.Fatal(err)
	}
	sealItemUID, err := model.NewItemUID()
	if err != nil {
		t.Fatal(err)
	}

	validScore := func() *model.Score {
		return &model.Score{Version: model.ScoreVersion, Level: 10, MaxHP: 500, CurHP: 500, MaxMP: 200, CurMP: 200}
	}

	acc := &model.Account{
		Name:         "celestialowner",
		PasswordHash: "hash",
		Chars: []model.Char{{
			UID:       activeUID,
			Name:      "ActiveCel",
			Class:     0,
			Evolution: "celestial",
			Score:     validScore(),
			Equip: [16]model.Item{
				0: {Index: 21, UID: activeEquipFaceUID},
			},
			AlternateCelestial: &model.CelestialForm{
				Evolution: "subcelestial",
				Class:     1,
				Face:      model.Item{Index: 22}, // UID intentionally empty to check materialization/traversal
				Score:     validScore(),
			},
		}},
		CelestialCapsules: []model.CelestialCapsule{{
			ID:        1,
			ItemUID:   sealItemUID,
			SourceUID: sealedUID,
			Character: model.Char{
				UID:       sealedUID,
				Name:      "SealedCel",
				Class:     2,
				Evolution: "celestial",
				Score:     validScore(),
				Equip: [16]model.Item{
					0: {Index: 31}, // UID intentionally empty
				},
				Inv: [64]model.Item{
					0: {Index: 412}, // UID intentionally empty
				},
				AlternateCelestial: &model.CelestialForm{
					Evolution: "subcelestial",
					Class:     3,
					Face:      model.Item{Index: 36}, // UID intentionally empty
					Score:     validScore(),
				},
			},
			CreatedUnix: 1_700_000_000,
		}},
	}
	acc.Cargo[0] = model.NewCelestialSeal(sealItemUID, 1)

	if err := acc.Validate(); err != nil {
		t.Fatalf("fixture account must pass model validation: %v", err)
	}

	visited := make(map[*model.Item]string)
	for ref := range accountItemRefs(acc) {
		visited[ref.item] = ref.location
	}

	jsonStore := NewJSONStore(t.TempDir())
	t.Cleanup(jsonStore.Flush)
	if err := jsonStore.SaveAccount(acc); err != nil {
		t.Fatalf("SaveAccount returned unexpected error: %v", err)
	}
	pgSnap, err := snapshotAccount(acc)
	if err != nil {
		t.Fatalf("snapshotAccount returned unexpected error: %v", err)
	}

	omitted := 0
	for _, item := range []*model.Item{
		&acc.Chars[0].AlternateCelestial.Face,
		&acc.CelestialCapsules[0].Character.Equip[0],
		&acc.CelestialCapsules[0].Character.Inv[0],
		&acc.CelestialCapsules[0].Character.AlternateCelestial.Face,
	} {
		if _, seen := visited[item]; !seen || item.UID == "" {
			omitted++
		}
	}

	if omitted > 0 || len(pgSnap.items) < 6 {
		t.Fatalf("visitAccountItemRefs omitted %d Celestial/capsule items (visited=%d, snapshot.items=%d, want 6)",
			omitted, len(visited), len(pgSnap.items))
	}
}

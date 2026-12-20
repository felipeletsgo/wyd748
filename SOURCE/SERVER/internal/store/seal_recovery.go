package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"wydgo/internal/model"
)

type SealRecovery struct {
	Items  int
	Gold   uint32
	Digest string
}

type sealRecoveryMove struct {
	item model.Item
	from string
	to   string
}

// RecoverLegacySeal returns stored assets to the owner's Cargo. The seal and
// character snapshot remain available for the regular extraction flow.
func RecoverLegacySeal(ctx context.Context, conn *pgx.Conn, name string, id uint16, approved string) (SealRecovery, error) {
	var result SealRecovery
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" || id == 0 {
		return result, errors.New("expected an account and a nonzero seal ID")
	}
	options := pgx.TxOptions{IsoLevel: pgx.Serializable, AccessMode: pgx.ReadOnly}
	if approved != "" {
		options.AccessMode = pgx.ReadWrite
	}
	tx, err := conn.BeginTx(ctx, options)
	if err != nil {
		return result, err
	}
	defer tx.Rollback(context.Background())
	if approved != "" {
		if _, err = tx.Exec(ctx, "LOCK TABLE game_processes,account_leases,accounts,characters,item_instances IN SHARE ROW EXCLUSIVE MODE NOWAIT"); err != nil {
			return result, err
		}
		var busy bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(TABLE game_processes) OR EXISTS(TABLE account_leases)").Scan(&busy); err != nil {
			return result, err
		}
		if busy {
			return result, errors.New("offline recovery requires no registered processes or leases")
		}
	}
	var database, schema string
	err = tx.QueryRow(ctx, `SELECT current_database(), n.nspname
		FROM pg_catalog.pg_class AS c JOIN pg_catalog.pg_namespace AS n ON n.oid=c.relnamespace
		WHERE c.oid IN ('game_processes'::regclass,'account_leases'::regclass,'accounts'::regclass,
			'characters'::regclass,'item_instances'::regclass) AND c.relkind IN ('r','p')
		GROUP BY n.nspname HAVING count(*)=5`).Scan(&database, &schema)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, errors.New("recovery tables must belong to one schema")
	}
	if err != nil {
		return result, err
	}
	var raw []byte
	var version int64
	if err = tx.QueryRow(ctx, "SELECT payload,version FROM accounts WHERE name_key=$1", key).Scan(&raw, &version); err != nil {
		return result, err
	}
	var account model.Account
	if decodeAccountJSON(raw, &account) != nil || strings.ToLower(account.Name) != key || account.Validate() != nil {
		return result, errors.New("invalid account payload")
	}
	var capsule *model.CelestialCapsule
	for i := range account.CelestialCapsules {
		if account.CelestialCapsules[i].ID == id {
			capsule = &account.CelestialCapsules[i]
			break
		}
	}
	if capsule == nil {
		return result, errors.New("seal not found in this account")
	}
	var active bool
	if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM characters WHERE character_uid=$1::text::uuid)", capsule.SourceUID).Scan(&active); err != nil {
		return result, err
	}
	if active {
		return result, errors.New("sealed character remains active in the character ledger")
	}
	var seal accountItemRef
	seen := make(map[string]struct{})
	for ref := range accountItemRefs(&account) {
		if ref.item.UID == "" {
			continue
		}
		if _, duplicate := seen[ref.item.UID]; duplicate {
			return result, errors.New("account contains duplicate item identities")
		}
		seen[ref.item.UID] = struct{}{}
		if ref.item.UID == capsule.ItemUID {
			seal = ref
		}
	}
	if seal.item == nil {
		return result, errors.New("seal is missing from the account")
	}
	if err = verifySealRecoveryItem(ctx, tx, key, sealRecoveryMove{item: *seal.item, from: seal.location}); err != nil {
		return result, err
	}
	moves, gold, err := moveCapsuleAssetsToCargo(&account, capsule)
	if err != nil {
		return result, err
	}
	for _, move := range moves {
		if err = verifySealRecoveryItem(ctx, tx, key, move); err != nil {
			return result, err
		}
	}
	if err = account.Validate(); err != nil {
		return result, errors.New("proposed recovery has invalid account state")
	}
	config := conn.Config()
	digest := sha256.Sum256([]byte(fmt.Sprintf("seal-recovery-v2\n%q:%d/%q/%q\n%q\n%q:%d:%d:%x",
		config.Host, config.Port, database, schema, conn.PgConn().Conn().RemoteAddr().String(), key, id, version, sha256.Sum256(raw))))
	result = SealRecovery{Items: len(moves), Gold: gold, Digest: hex.EncodeToString(digest[:])}
	if approved == "" {
		return result, nil
	}
	if approved != result.Digest || result.Items == 0 && result.Gold == 0 {
		return SealRecovery{}, errors.New("preview expired or no assets require recovery")
	}
	for _, move := range moves {
		tag, err := tx.Exec(ctx, "UPDATE item_instances SET location=$3 WHERE uid=$1::text::uuid AND account_key=$2", move.item.UID, key, move.to)
		if err != nil {
			return SealRecovery{}, err
		}
		if tag.RowsAffected() != 1 {
			return SealRecovery{}, errors.New("item ledger did not record the recovery")
		}
	}
	payload, err := json.Marshal(&account)
	if err != nil {
		return SealRecovery{}, err
	}
	tag, err := tx.Exec(ctx, "UPDATE accounts SET payload=$2,version=version+1,updated_at=now() WHERE name_key=$1 AND version=$3", key, payload, version)
	if err != nil {
		return SealRecovery{}, err
	}
	if tag.RowsAffected() != 1 {
		return SealRecovery{}, errors.New("account payload did not record the recovery")
	}
	if err = tx.Commit(ctx); err != nil {
		return SealRecovery{}, fmt.Errorf("verify outcome before retry: %w", err)
	}
	return result, nil
}

func moveCapsuleAssetsToCargo(account *model.Account, capsule *model.CelestialCapsule) ([]sealRecoveryMove, uint32, error) {
	ch := &capsule.Character
	gold := ch.Gold
	if uint64(account.CargoGold)+uint64(gold) > uint64(model.MaxGoldBalance) {
		return nil, 0, errors.New("recovering gold would exceed the Cargo balance limit")
	}
	var moves []sealRecoveryMove
	slot := 0
	prefix := fmt.Sprintf("capsule[%d]/", capsule.ID)
	for ref := range accountItemRefs(account) {
		if !strings.HasPrefix(ref.location, prefix+"inv[") && !strings.HasPrefix(ref.location, prefix+"equip[") ||
			ref.item == &ch.Equip[0] || ref.item == &ch.Equip[model.CapeSlot] {
			continue
		}
		if _, filled := model.CelestialSealID(*ref.item); filled {
			return nil, 0, errors.New("nested filled seal requires separate review")
		}
		uid, err := model.NormalizeItemUID(ref.item.UID)
		if err != nil || uid == "" || uid != ref.item.UID {
			return nil, 0, errors.New("stored asset has no canonical item UID")
		}
		for slot < model.PlayerCargoSlots && account.Cargo[slot] != (model.Item{}) {
			slot++
		}
		if slot == model.PlayerCargoSlots {
			return nil, 0, errors.New("insufficient empty Cargo slots")
		}
		moves = append(moves, sealRecoveryMove{item: *ref.item, from: ref.location, to: fmt.Sprintf("cargo[%d]", slot)})
		account.Cargo[slot], *ref.item = *ref.item, model.Item{}
		slot++
	}
	account.CargoGold += gold
	ch.Gold = 0
	return moves, gold, nil
}

func verifySealRecoveryItem(ctx context.Context, tx pgx.Tx, key string, move sealRecoveryMove) error {
	var matched, destinationUsed bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM item_instances
		WHERE account_key=$1 AND uid=$2::text::uuid AND location=$3 AND item_index=$4
		  AND effects=$5 AND activated_unix=$6 AND expires_unix=$7),
		EXISTS(SELECT 1 FROM item_instances WHERE account_key=$1 AND location=$8)`,
		key, move.item.UID, move.from, move.item.Index, move.item.Eff[:],
		move.item.ActivatedUnix, move.item.ExpiresUnix, move.to).Scan(&matched, &destinationUsed)
	if err != nil {
		return err
	}
	if !matched || destinationUsed {
		return fmt.Errorf("item ledger disagrees with %s or its Cargo destination", move.from)
	}
	return nil
}

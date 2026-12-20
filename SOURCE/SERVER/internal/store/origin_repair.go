package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"wydgo/internal/model"
)

type OriginRepair struct {
	Changed int
	Digest  string
}

// RepairArchOrigins previews a named offline batch. A nonempty digest authorizes
// exactly the reviewed source rows. Never initialize a schema or import items here.
func RepairArchOrigins(ctx context.Context, conn *pgx.Conn, names []string, approved string) (OriginRepair, error) {
	var empty OriginRepair
	if len(names) == 0 || len(names) > 64 {
		return empty, errors.New("expected 1 to 64 accounts")
	}
	keys := make([]string, len(names))
	for i, n := range names {
		keys[i] = strings.ToLower(strings.TrimSpace(n))
	}
	sort.Strings(keys)
	for i, key := range keys {
		if key == "" || i > 0 && key == keys[i-1] {
			return empty, errors.New("empty or duplicate account")
		}
	}
	options := pgx.TxOptions{IsoLevel: pgx.Serializable, AccessMode: pgx.ReadOnly}
	if approved != "" {
		options.AccessMode = pgx.ReadWrite
	}
	tx, err := conn.BeginTx(ctx, options)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback(context.Background())
	if approved != "" {
		if _, err = tx.Exec(ctx, "LOCK TABLE game_processes,account_leases,accounts,characters IN SHARE ROW EXCLUSIVE MODE NOWAIT"); err != nil {
			return empty, err
		}
		var busy bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(TABLE game_processes) OR EXISTS(TABLE account_leases)").Scan(&busy); err != nil {
			return empty, err
		}
		if busy {
			return empty, errors.New("offline repair requires no registered processes or leases")
		}
	}
	h := sha256.New()
	var db, schema string
	err = tx.QueryRow(ctx, `SELECT current_database(), n.nspname
		FROM pg_catalog.pg_class AS c JOIN pg_catalog.pg_namespace AS n ON n.oid=c.relnamespace
		WHERE c.oid IN ('game_processes'::regclass,'account_leases'::regclass,'accounts'::regclass,
			'characters'::regclass) AND c.relkind IN ('r','p')
		GROUP BY n.nspname HAVING count(*)=4`).Scan(&db, &schema)
	if errors.Is(err, pgx.ErrNoRows) {
		return empty, errors.New("origin repair tables must belong to one schema")
	}
	if err != nil {
		return empty, err
	}
	config := conn.Config()
	fmt.Fprintf(h, "origins-v2\n%q:%d/%q/%q\n%q\n", config.Host, config.Port, db, schema,
		conn.PgConn().Conn().RemoteAddr().String())
	repairs := make([]originRepairAccount, 0, len(keys))
	var result OriginRepair
	for pos, key := range keys {
		var raw, roster []byte
		var version int64
		err = tx.QueryRow(ctx, `SELECT payload,version,COALESCE(
 (SELECT jsonb_agg(to_jsonb(c) ORDER BY slot) FROM characters c WHERE c.account_key=a.name_key),'[]')
 FROM accounts a WHERE name_key=$1`, key).Scan(&raw, &version, &roster)
		if err != nil {
			return empty, err
		}
		fmt.Fprintf(h, "%q %d %x %x\n", key, version, sha256.Sum256(raw), sha256.Sum256(roster))
		repair, err := planOriginRepair(ctx, tx, key, raw)
		if err != nil {
			return empty, fmt.Errorf("account %d: %w", pos+1, err)
		}
		if repair.payload != nil || len(repair.links) > 0 {
			repair.position = pos + 1
			repairs = append(repairs, repair)
		}
	}
	result.Changed = len(repairs)
	result.Digest = hex.EncodeToString(h.Sum(nil))
	if approved == "" {
		return result, nil
	}
	if approved != result.Digest {
		return empty, errors.New("preview expired; transaction rolled back")
	}
	for _, repair := range repairs {
		if err := repair.apply(ctx, tx); err != nil {
			return empty, fmt.Errorf("account %d: %w", repair.position, err)
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return empty, fmt.Errorf("verify outcome before retry: %w", err)
	}
	return result, nil
}

type originRepairAccount struct {
	position int
	key      string
	payload  []byte
	links    []originRepairLink
}

type originRepairLink struct {
	slot int
	uid  string
}

func planOriginRepair(ctx context.Context, tx pgx.Tx, key string, raw []byte) (originRepairAccount, error) {
	repair := originRepairAccount{key: key}
	var a model.Account
	if err := decodeAccountJSON(raw, &a); err != nil || strings.ToLower(a.Name) != key {
		return repair, errors.New("invalid account payload")
	}
	original := append([]model.Char(nil), a.Chars...)
	payloadChanged := a.NormalizeArchOrigins()
	if a.Validate() != nil {
		return repair, errors.New("invalid normalized account")
	}
	rows, err := tx.Query(ctx, `SELECT slot,replace(character_uid::text,'-',''),name_key,evolution,
 coalesce(replace(mortal_uid::text,'-',''),'') FROM characters WHERE account_key=$1`, key)
	if err != nil {
		return repair, err
	}
	defer rows.Close()
	stored := map[int]string{}
	for rows.Next() {
		var slot int
		var uid, name, evolution, link string
		if err = rows.Scan(&slot, &uid, &name, &evolution, &link); err != nil {
			return repair, err
		}
		if slot < 0 || slot >= len(a.Chars) {
			return repair, errors.New("invalid slot")
		}
		c := a.Chars[slot]
		if uid != c.UID || name != strings.ToLower(c.Name) || evolution != c.Evolution {
			return repair, errors.New("character identity mismatch")
		}
		stored[slot] = link
	}
	if rows.Err() != nil {
		return repair, rows.Err()
	}
	for i, c := range a.Chars {
		if c.Name != "" {
			old, ok := stored[i]
			if !ok {
				return repair, errors.New("missing character")
			}
			if old != c.ArchMortalUID {
				repair.links = append(repair.links, originRepairLink{slot: i, uid: c.ArchMortalUID})
			}
		}
	}
	if payloadChanged {
		repair.payload, err = patchOrigins(raw, original, a.Chars)
	}
	return repair, err
}

func (repair originRepairAccount) apply(ctx context.Context, tx pgx.Tx) error {
	for _, link := range repair.links {
		tag, err := tx.Exec(ctx, `UPDATE characters SET mortal_uid=nullif($3::text,'')::uuid WHERE account_key=$1 AND slot=$2`,
			repair.key, link.slot, link.uid)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errors.New("missing link row")
		}
	}
	if repair.payload == nil {
		return nil
	}
	tag, err := tx.Exec(ctx, "UPDATE accounts SET version=version+1,updated_at=now(),payload=$2 WHERE name_key=$1",
		repair.key, repair.payload)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("missing account row")
	}
	return nil
}

// Preserve omitted defaults and integer precision in unrelated fields.
func patchOrigins(raw []byte, before, after []model.Char) ([]byte, error) {
	var doc map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	chars, _ := doc["chars"].([]any)
	if len(chars) != len(after) {
		return nil, errors.New("invalid character array")
	}
	for i, v := range chars {
		if before[i].ArchMortalUID == after[i].ArchMortalUID && before[i].ArchMortalLevel == after[i].ArchMortalLevel {
			continue
		}
		ch, ok := v.(map[string]any)
		if !ok {
			return nil, errors.New("invalid character object")
		}
		if after[i].ArchMortalUID == "" {
			delete(ch, "archMortalUid")
		} else {
			ch["archMortalUid"] = after[i].ArchMortalUID
		}
		if before[i].ArchMortalLevel != after[i].ArchMortalLevel {
			ch["archMortalLevel"] = after[i].ArchMortalLevel
		}
	}
	capsules, _ := doc["celestialCapsules"].([]any)
	for _, v := range capsules {
		capsule, _ := v.(map[string]any)
		ch, _ := capsule["character"].(map[string]any)
		delete(ch, "archMortalUid")
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	var check model.Account
	if decodeAccountJSON(data, &check) != nil || check.NormalizeArchOrigins() || check.Validate() != nil {
		return nil, errors.New("origin repair verification failed")
	}
	return data, nil
}

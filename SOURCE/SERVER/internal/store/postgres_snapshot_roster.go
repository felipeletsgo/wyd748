package store

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// One account has at most four slots. Keep the arrays in the same order.
type snapshotRoster struct {
	account                         string
	ids, mortals                    []pgtype.UUID
	slots                           []int16
	names, evolutions, reservations []string
}

func rosterForSnapshot(s *accountSnapshot) snapshotRoster {
	n := len(s.characters)
	r := snapshotRoster{account: s.key, ids: make([]pgtype.UUID, n), mortals: make([]pgtype.UUID, n),
		slots: make([]int16, n), names: make([]string, n), evolutions: make([]string, n), reservations: make([]string, 0, n)}
	for i, c := range s.characters {
		r.ids[i], r.slots[i], r.names[i], r.evolutions[i] = c.dbUID, int16(c.slot), c.nameKey, c.evolution
		if c.mortalUID != nil {
			r.mortals[i] = *c.mortalUID
		}
		if !slices.Contains(r.reservations, c.nameKey) {
			r.reservations = append(r.reservations, c.nameKey)
		}
	}
	return r
}

func (r snapshotRoster) writeCharacters(ctx context.Context, tx pgx.Tx) error {
	if len(r.ids) == 0 {
		return nil
	}
	tag, err := tx.Exec(ctx, `INSERT INTO characters(character_uid,account_key,slot,name_key,evolution,mortal_uid)
 SELECT uid,$1,slot,name,evolution,NULL
 FROM unnest($2::uuid[],$3::smallint[],$4::text[],$5::text[]) AS r(uid,slot,name,evolution)
 ON CONFLICT(character_uid) DO UPDATE SET slot=EXCLUDED.slot,name_key=EXCLUDED.name_key,evolution=EXCLUDED.evolution
 WHERE characters.account_key=EXCLUDED.account_key AND
 (characters.slot,characters.name_key,characters.evolution) IS DISTINCT FROM
 (EXCLUDED.slot,EXCLUDED.name_key,EXCLUDED.evolution)`, r.account, r.ids, r.slots, r.names, r.evolutions)
	if err != nil || tag.RowsAffected() == int64(len(r.ids)) {
		return err
	}
	// A skipped row can be unchanged or foreign. Verify all owners together.
	var uid string
	err = tx.QueryRow(ctx, `SELECT replace(r.uid::text,'-','') FROM unnest($1::uuid[]) AS r(uid)
 LEFT JOIN characters c ON c.character_uid=r.uid
 WHERE c.account_key IS DISTINCT FROM $2 LIMIT 1`, r.ids, r.account).Scan(&uid)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("store: character UID %s belongs to another account", uid)
}

func (r snapshotRoster) reserveNames(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `DELETE FROM character_names WHERE account_key=$1 AND NOT (name_key=ANY($2::text[]))`, r.account, r.reservations); err != nil {
		return err
	}
	if len(r.reservations) == 0 {
		return nil
	}
	tag, err := tx.Exec(ctx, `INSERT INTO character_names(name_key,account_key)
 SELECT name,$1 FROM unnest($2::text[]) AS r(name)
 ON CONFLICT (name_key) DO NOTHING`, r.account, r.reservations)
	if err != nil || tag.RowsAffected() == int64(len(r.reservations)) {
		return err
	}
	var name string
	err = tx.QueryRow(ctx, `SELECT r.name FROM unnest($1::text[]) AS r(name)
 LEFT JOIN character_names n ON n.name_key=r.name
 WHERE n.account_key IS DISTINCT FROM $2 LIMIT 1`, r.reservations, r.account).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("store: character %q already belongs to another account", name)
}

// Compare both directions inside the serializable write. Account upserts already
// hold the owner locks. A changed roster uses the normal retirement and lease checks.
func storedRostersMatch(ctx context.Context, tx pgx.Tx, snapshots []*accountSnapshot) (bool, error) {
	keys := make([]string, 0, len(snapshots))
	var ids, mortals []pgtype.UUID
	var accounts, names, evolutions []string
	var slots []int16
	for _, s := range snapshots {
		keys = append(keys, s.key)
		for _, ch := range s.characters {
			accounts = append(accounts, s.key)
			ids = append(ids, ch.dbUID)
			var mortal pgtype.UUID
			if ch.mortalUID != nil {
				mortal = *ch.mortalUID
			}
			mortals = append(mortals, mortal)
			names = append(names, ch.nameKey)
			evolutions = append(evolutions, ch.evolution)
			slots = append(slots, int16(ch.slot))
		}
	}
	var same bool
	err := tx.QueryRow(ctx, `
 WITH wanted AS (
   SELECT * FROM unnest($2::text[], $3::uuid[], $4::smallint[], $5::text[], $6::text[], $7::uuid[])
     AS w(account_key,character_uid,slot,name_key,evolution,mortal_uid)
 ), stored AS (
   SELECT account_key,character_uid,slot,name_key,evolution,mortal_uid
   FROM characters WHERE account_key=ANY($1::text[])
 ), reserved AS (
   SELECT account_key,name_key FROM character_names WHERE account_key=ANY($1::text[])
 )
 SELECT NOT EXISTS (
    (TABLE wanted EXCEPT ALL TABLE stored)
    UNION ALL (TABLE stored EXCEPT ALL TABLE wanted)
 ) AND NOT EXISTS (
        (SELECT account_key,name_key FROM wanted EXCEPT TABLE reserved)
        UNION ALL (TABLE reserved EXCEPT SELECT account_key,name_key FROM wanted)
 )`, keys, accounts, ids, slots, names, evolutions, mortals).Scan(&same)
	return same, err
}

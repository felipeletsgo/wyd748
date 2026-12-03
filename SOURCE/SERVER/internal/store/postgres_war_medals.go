package store

import (
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// MissingWarMedalRecipients reports only UIDs absent from committed character
// rows. Online presence and account inventory have no bearing on the result.
func (s *PostgresStore) MissingWarMedalRecipients(uids []string) (map[string]bool, error) {
	keys := make([]pgtype.UUID, len(uids))
	for i, uid := range uids {
		key, err := postgresUUID(uid)
		if err != nil {
			return nil, err
		}
		keys[i] = key
	}
	ctx, cancel := s.postgresReadContext()
	defer cancel()
	rows, err := s.pool.Query(ctx, `
		SELECT replace(candidate.uid::text, '-', '')
		FROM unnest($1::uuid[]) AS candidate(uid)
		WHERE NOT EXISTS (SELECT 1 FROM characters WHERE character_uid = candidate.uid)`, keys)
	if err != nil {
		observePostgresRead(err)
		return nil, err
	}
	missing := make(map[string]bool)
	var uid string
	_, err = pgx.ForEachRow(rows, []any{&uid}, func() error {
		missing[uid] = true
		return nil
	})
	observePostgresRead(err)
	if err != nil {
		return nil, err
	}
	return missing, nil
}

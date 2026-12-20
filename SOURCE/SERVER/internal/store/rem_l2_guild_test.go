package store

import (
	"errors"
	"testing"

	"wydgo/internal/model"
)

func TestRemL2GuildReadOnly(t *testing.T) {
	st, ctx := newIsolatedPostgresStoreForCoverage(t)
	tx, err := st.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer tx.Rollback(ctx)

	registry := &model.GuildRegistry{
		Version: model.GuildRegistryVersion,
		Guilds: []model.Guild{
			{
				ID:          1,
				Name:        "Alpha",
				Incarnation: "inc-1",
			},
		},
	}
	if err := writeGuildRows(ctx, tx, registry, nil); err != nil {
		t.Fatalf("seed guild rows: %v", err)
	}

	var headerVersionBefore, guildVersionBefore int64
	if err := tx.QueryRow(ctx, `SELECT version FROM guild_registry_state WHERE singleton=true`).Scan(&headerVersionBefore); err != nil {
		t.Fatalf("read header version before: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT version FROM guild_rows WHERE guild_id=$1`, int32(1)).Scan(&guildVersionBefore); err != nil {
		t.Fatalf("read guild version before: %v", err)
	}

	if err := writeGuildRows(ctx, tx, registry, []GuildParticipant{
		{GuildID: 0, Version: headerVersionBefore, ReadOnly: true},
		{GuildID: 1, Version: guildVersionBefore, ReadOnly: true},
		{AbsentMember: "Ghost"},
	}); err != nil {
		t.Fatalf("read-only check with absent member: %v", err)
	}

	var headerVersionAfter, guildVersionAfter int64
	if err := tx.QueryRow(ctx, `SELECT version FROM guild_registry_state WHERE singleton=true`).Scan(&headerVersionAfter); err != nil {
		t.Fatalf("read header version after: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT version FROM guild_rows WHERE guild_id=$1`, int32(1)).Scan(&guildVersionAfter); err != nil {
		t.Fatalf("read guild version after: %v", err)
	}
	if headerVersionAfter != headerVersionBefore {
		t.Fatalf("header version changed on read-only check: got %d, want %d", headerVersionAfter, headerVersionBefore)
	}
	if guildVersionAfter != guildVersionBefore {
		t.Fatalf("guild version changed on read-only check: got %d, want %d", guildVersionAfter, guildVersionBefore)
	}

	if err := writeGuildRows(ctx, tx, registry, []GuildParticipant{
		{GuildID: 0, Version: headerVersionBefore + 1, ReadOnly: true},
	}); !errors.Is(err, ErrGuildRowConflict) {
		t.Fatalf("wrong positive header version err = %v, want ErrGuildRowConflict", err)
	}

	if err := writeGuildRows(ctx, tx, registry, []GuildParticipant{
		{GuildID: 1, Version: guildVersionBefore + 1, ReadOnly: true},
	}); !errors.Is(err, ErrGuildRowConflict) {
		t.Fatalf("wrong positive guild version err = %v, want ErrGuildRowConflict", err)
	}
}

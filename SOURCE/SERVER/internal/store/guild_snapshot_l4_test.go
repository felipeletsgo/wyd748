package store

import (
	"context"
	"github.com/jackc/pgx/v5"
	"os"
	"strings"
	"testing"
)

func TestL4GuildNoticeBytes(t *testing.T) {
	p := "c\u00e3o"
	ids := strings.Repeat("2", 7998-len(p))
	if len(guildNotice(p, ids)) != 7999 || guildNotice(p, ids+"1") != p+"|*" {
		t.Fatal("byte boundary")
	}
}
func TestL4GuildSnapshotUnion(t *testing.T) {
	dsn := os.Getenv("WYD_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("isolated database required")
	}
	ctx := context.Background()
	db, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	_, err = db.Exec(ctx, `CREATE TEMP TABLE guild_registry_state(singleton boolean,payload jsonb,version bigint);
 CREATE TEMP TABLE guild_rows(guild_id integer,payload jsonb,version bigint);
 INSERT INTO guild_registry_state VALUES(true,'{"version":1}',11);
 INSERT INTO guild_rows VALUES(2,'{"id":2}',12),(4,'{"id":4}',13);`)
	if err != nil {
		t.Fatal(err)
	}
	states, err := readGuildSnapshot(ctx, db, []uint16{0, 2, 9})
	if err != nil || len(states) != 3 || states[0].Header == nil || states[1].GuildID != 2 || states[2].Present || states[2].GuildID != 9 {
		t.Fatalf("mixed query: %v %+v", err, states)
	}
	reg, ok, err := loadGuildRows(ctx, db)
	if err != nil || !ok || len(reg.Guilds) != 2 || reg.Guilds[1].ID != 4 {
		t.Fatalf("full read: %v", err)
	}
}

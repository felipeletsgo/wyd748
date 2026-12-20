package game

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestArrivalProbeRejectsIncompleteVisibility(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	peer := loadProbePlayerWithQueue(w, 21, p.X+1, p.Y, 256)
	if err := arrivalProbeError(w, peer); err != nil {
		t.Fatal(err)
	}
	reject := func(reason string) {
		t.Helper()
		if err := arrivalProbeError(w, peer); err == nil {
			t.Fatalf("probe accepted %s", reason)
		}
	}
	peer.sceneIncomplete = true
	reject("unfinished scene")
	peer.sceneIncomplete = false
	peer.hide(p.ID)
	reject("missing visible peer")
	peer.show(p.ID)
	p.hide(peer.ID)
	reject("missing reverse observer")
	p.show(peer.ID)
	drop := &GroundItem{ID: 10001, X: p.X, Y: p.Y, Item: model.Item{Index: 201}, Expire: w.now().Add(time.Minute)}
	w.registerGroundItem(drop)
	peer.hide(drop.ID)
	reject("missing ground item")
	peer.show(drop.ID)
	if err := arrivalProbeError(w, peer); err != nil {
		t.Fatal(err)
	}
	peer.Session.Close()
	reject("closed session")
}

func TestCriticalPickupDeadlineBoundary(t *testing.T) {
	for _, mode := range []string{"committed", "expired", "indeterminate"} {
		t.Run(mode, func(t *testing.T) {
			w, p, g, _, backend, q, release := criticalPickupFixture(t)
			clock := w.clock.(*fakeClock)
			if mode == "indeterminate" {
				backend.failure = errors.New("no acknowledgement")
			}
			other := &GroundItem{ID: g.ID + 1, Item: model.Item{Index: 201}, X: g.X, Y: g.Y, Expire: g.Expire}
			w.registerGroundItem(other)
			clock.Advance(g.Expire.Sub(w.now()) - time.Nanosecond)
			if mode == "expired" {
				clock.Advance(time.Nanosecond)
			}
			w.onGetItem(p.Session, criticalPickupRequest(g.ID, 7))
			if mode == "expired" {
				if g.criticalPickup != 0 || len(q.pending) != 0 || len(backend.entered) != 0 {
					t.Fatal("admitted expired pickup")
				}
				w.expireGroundItems(w.now())
				if len(w.groundItems) != 0 {
					t.Fatal("expired objects survived sweep")
				}
				return
			}
			awaitCriticalWrite(t, backend.entered)
			clock.Advance(time.Nanosecond)
			w.expireGroundItems(w.now())
			if w.groundItems[g.ID] != g || g.criticalPickup == 0 || w.groundItems[other.ID] != nil {
				t.Fatal("wrong expiry at the claim boundary")
			}
			release()
			awaitReadyCriticalResults(t, q, 1)
			w.processCriticalCompletions(1)
			w.expireGroundItems(w.now())
			if mode == "committed" {
				if p.Char.Inv[7] != g.Item || w.groundItems[g.ID] != nil || len(q.pending) != 0 {
					t.Fatal("lost committed item")
				}
			} else if !p.PersistencePoisoned || w.groundItems[g.ID] != g || g.criticalPickup == 0 || len(q.pending) != 1 || p.Char.Inv[7].Index != 0 {
				t.Fatal("lost indeterminate claim")
			}
		})
	}
}

// Use a transaction so the sentinel cannot survive the fixture.
func TestHellGateFixtureChannelGuards(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("requires an isolated PostgreSQL database")
	}
	ctx := context.Background()
	conn := openHellGateFixture(t, ctx, url)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	check := func(want bool) {
		t.Helper()
		occupied, err := hellGateChannelsOccupied(ctx, conn, 241, 242)
		if err != nil || occupied != want {
			t.Fatalf("occupied=%t want=%t err=%v", occupied, want, err)
		}
	}
	check(false)
	if _, err := tx.Exec(ctx, `INSERT INTO instance_runtime_state(channel,runtime_id,payload) VALUES(242,'peer-guard','{}')`); err != nil {
		t.Fatal(err)
	}
	check(true)
	if _, err := tx.Exec(ctx, `DELETE FROM instance_runtime_state WHERE channel=242 AND runtime_id='peer-guard';
 INSERT INTO instance_channel_state(channel,payload) VALUES(241,'{}')`); err != nil {
		t.Fatal(err)
	}
	check(true)
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	check(false)
}

func TestGuildSyncFixtureInitialCommit(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("requires an isolated PostgreSQL database")
	}
	ctx := context.Background()
	const id = 4089
	first, process, conn := openGuildSyncFixture(t, ctx, url, id)
	guilds := &model.GuildRegistry{Version: model.GuildRegistryVersion, Guilds: []model.Guild{{ID: id, Name: "FirstSync", Fame: 72,
		Members: []model.GuildMember{{Character: "SyncOwner", Account: "syncowner", Rank: model.GuildRankLeader}}}}}
	if err := first.SaveCriticalGameStateRows(guilds, []store.GuildParticipant{{GuildID: id, Version: -1}}, nil, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	reader, other := openGuildSyncProcess(t, ctx, url)
	if other == process {
		t.Fatal("shared process identity")
	}
	snapshot, err := reader.LoadGuilds()
	if err != nil || snapshot == nil {
		t.Fatal("read initial commit", err)
	}
	var raw []byte
	if err := conn.QueryRow(ctx, `SELECT payload FROM guild_rows WHERE guild_id=$1 AND version=1`, id).Scan(&raw); err != nil || !containsFame(raw, 72) {
		t.Fatal("missing first version", err)
	}
	for _, guild := range snapshot.Guilds {
		if guild.ID == id && guild.Fame == 72 {
			return
		}
	}
	t.Fatal("second process missed first guild commit")
}

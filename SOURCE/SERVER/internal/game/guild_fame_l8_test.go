package game

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestL8ChannelWarSettlementPostgres(t *testing.T) {
	url := os.Getenv("WYD_TEST_EMPTY_GUILD_DATABASE_URL")
	if url == "" {
		t.Skip("requires a disposable empty guild database")
	}
	connect := func() *store.PostgresStore {
		db, err := store.NewPostgresStore(context.Background(), store.PostgresConfig{URL: url, MaxConns: 3})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		db.EnableSharedGuildExports()
		return db
	}
	db, peer := connect(), connect()
	states, err := db.LoadGuildRowStates(nil)
	if err != nil || len(states) > 1 || len(states) == 1 && (states[0].Header == nil || states[0].Header.FameResetDay != "") {
		t.Fatal("need empty database", err)
	}
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	for _, shared := range []bool{false, true} {
		for _, start := range []byte{1, 2} {
			t.Run(fmt.Sprintf("shared-%t/first-%d", shared, start), func(t *testing.T) {
				reg := &model.GuildRegistry{Version: model.GuildRegistryVersion, ChannelWars: map[byte]model.GuildWarState{}}
				for id := uint16(1); id <= 3; id++ {
					reg.Guilds = append(reg.Guilds, model.Guild{ID: id, Name: fmt.Sprintf("War%d", id), Fame: 100, Members: []model.GuildMember{{Character: fmt.Sprintf("Hero%d", id), Account: fmt.Sprintf("owner%d", id), Rank: model.GuildRankLeader}}})
				}
				for _, channel := range []byte{1, 2} {
					state := model.GuildWarState{FameResetDay: "2026-12-06", Cities: model.CityWarState{Phase: "registration", Day: "2026-12-19", StartsAt: now, FameBids: true}}
					state.Cities.Territories[0].Owner = uint16(channel)
					if channel == 3-start {
						state.FameResetDay = "2026-12-13"
					}
					reg.ChannelWars[channel] = state
				}
				reg.Wars = reg.ChannelWars[1]
				reg.Wars.FameResetDay = "2026-12-06"
				if err := db.SaveCriticalGameState(reg, nil, "", nil); err != nil {
					t.Fatal(err)
				}
				var cluster *ChannelCluster
				if shared {
					var err error
					cluster, err = NewChannelCluster(db)
					if err != nil {
						t.Fatal(err)
					}
				}
				worlds := [2]*World{newZoneTestWorld(), newZoneTestWorld()}
				for i, w := range worlds {
					w.channel, w.store = start, db
					if i == 1 {
						w.channel = 3 - start
						if !shared {
							w.store = peer
						}
					}
					if err := w.loadGuildRowVersions(); err != nil {
						t.Fatal(err)
					}
					if shared {
						if err := cluster.attach(w); err != nil {
							t.Fatal(err)
						}
					}
				}
				refresh := func(w *World, ids []uint16) {
					rows, err := w.store.(guildRowStore).LoadGuildRowStates(ids)
					if err != nil {
						t.Fatal(err)
					}
					w.onGuildSync(&guildSyncEvent{loaded: true, states: rows, all: ids == nil, ids: ids})
				}
				save := func(w *World, r *model.GuildRegistry) error {
					keys := w.versionedGuildKeys(criticalWrite{guildKeys: []store.GuildParticipant{{}, {GuildID: 3}}})
					return w.store.(*store.PostgresStore).SaveCriticalGameStateRows(r, keys, nil, nil, "", nil)
				}
				for i, w := range worlds {
					if shared {
						cluster.enter(w)
					}
					if i == 1 {
						if !shared {
							if err := save(w, w.guilds.Clone()); !errors.Is(err, store.ErrGuildRowConflict) {
								t.Fatal("stale header accepted", err)
							}
						}
						refresh(w, []uint16{0, 3})
					}
					r := w.guilds.Clone()
					city := &r.Wars.Cities
					if city.Territories[0].Owner != uint16(w.channel) || r.ResetWeeklyGuildFame(now) || r.FindByID(3).Fame != uint32(100-20*i) {
						t.Fatal("wrong active owner or repeated reset", w.channel, r.FameResetDay, r.FindByID(3).Fame)
					}
					if city.Register(r.FindByID(uint16(w.channel)), 0, 10) == nil {
						t.Fatal("owner bid accepted")
					}
					g := r.FindByID(3)
					if city.Register(g, 0, 12) != nil || city.Register(g, 0, 20) != nil || city.Register(g, 0, 19) == nil || g.Fame != uint32(80-20*i) {
						t.Fatal("wrong delta")
					}
					if err := save(w, r); err != nil {
						t.Fatal(err)
					}
					refresh(w, nil)
					if w.guilds.Wars.Cities.Territories[0].Bid != 20 || w.guilds.ActiveWarChannel != w.channel {
						t.Fatal("wrong full refresh")
					}
				}
				stored, err := peer.LoadGuilds()
				if err != nil {
					t.Fatal(err)
				}
				if stored.FindByID(3).Fame != 60 || stored.Wars.Cities.Territories[0].Owner != 1 {
					t.Fatal("lost mirror or fame")
				}
				for _, id := range []byte{1, 2} {
					city := stored.ChannelWars[id].Cities
					if city.Territories[0].Owner != uint16(id) || city.Territories[0].Bid != 20 || len(city.Entries) != 1 {
						t.Fatal("lost receipt", id)
					}
				}
			})
		}
	}
}

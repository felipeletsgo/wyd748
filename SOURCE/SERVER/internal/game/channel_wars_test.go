package game

import (
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestTowerArenaAllowsPublicWalking(t *testing.T) {
	terrain, err := data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                   string
		fromX, fromY, toX, toY uint16
		route                  string
		towerActive            bool
	}{
		{"guildless player crossing the boundary between wars", 2526, 1920, 2507, 1911, "1111111111114444777", false},
		{"foreign guild member walking after teleport during war", 2494, 1896, 2493, 1896, "4", true},
	} {
		for _, topology := range []string{"cluster", "standalone peers"} {
			t.Run(tc.name+"/"+topology, func(t *testing.T) {
				p, session := networkedTestPlayer(1, "Visitor", tc.fromX, tc.fromY)
				effectiveScore(p.Char).AttackRun = 3
				w := worldWithNetworkedPlayers(p)
				now := time.Date(2026, 12, 4, 22, 9, 9, 0, time.UTC)
				w.clock = newFakeClock(now)
				w.terrain = terrain
				w.warConfig = model.DefaultGuildWarConfig()
				w.channel = 1
				if topology == "cluster" {
					w.cluster = &ChannelCluster{}
				} else {
					WithRemoteChannels(2)(w)
				}
				if tc.towerActive {
					p.Char.GuildID, p.Char.Citizenship = 1, 2
					w.guilds.Guilds = []model.Guild{{ID: 1, Kingdom: 7, Citizenship: 2,
						Members: []model.GuildMember{{Character: p.Char.Name, Account: p.Account.Name}}}}
					w.guilds.Wars.Tower = model.TowerWarState{
						Day: now.Format("2006-01-02"), Started: true, Kingdom: 8,
						StartsAt: now.Add(-time.Minute), EndsAt: now.Add(time.Minute),
					}
				}
				if w.towerBattleActive(now) != tc.towerActive ||
					w.towerTargetAllowed(p, &Mob{GuildWarTower: true}) {
					t.Fatal("the visitor must remain ineligible for tower combat")
				}
				w.onMove(session, wire.PlayerMove(p.ID, tc.fromX, tc.fromY, tc.toX, tc.toY, 3, []byte(tc.route)))
				if !p.MovePublished || len(p.MoveAuthorityRoute) != len(tc.route) || movementTilesPerSecond(p) != 3 {
					t.Fatal("the public route must be admitted at speed 3")
				}
				w.applyDuePlayerMovement(p, now.Add(7*time.Second))
				if p.X != tc.toX || p.Y != tc.toY || p.Char.X != tc.toX || p.Char.Y != tc.toY || p.MovePublished {
					t.Fatalf("walk ended at (%d,%d), want (%d,%d)", p.X, p.Y, tc.toX, tc.toY)
				}
			})
		}
	}
}

func TestChannelWarEligibilityRequiresMatchingGuildCitizenshipInCluster(t *testing.T) {
	p := &Player{Char: &model.Char{Name: "Warrior", GuildID: 7, Citizenship: 2}}
	w := inlineWorld(&World{channel: 2})
	if !w.channelWarEligible(p) {
		t.Fatal("standalone legacy world changed its admission rule")
	}
	w.cluster = &ChannelCluster{}
	if w.channelWarEligible(nil) || w.channelWarEligible(&Player{}) || w.channelWarEligible(p) {
		t.Fatal("cluster admitted a missing or unregistered guild member")
	}
	w.guilds = &model.GuildRegistry{Guilds: []model.Guild{{ID: 7, Citizenship: 2,
		Members: []model.GuildMember{{Character: "Warrior", Account: "warrior"}}}}}
	if !w.channelWarEligible(p) {
		t.Fatal("matching channel, character and guild citizenship was rejected")
	}
	p.Char.Citizenship = 1
	if w.channelWarEligible(p) {
		t.Fatal("character citizenship from another channel was accepted")
	}
	p.Char.Citizenship = 2
	w.guilds.Guilds[0].Citizenship = 1
	if w.channelWarEligible(p) {
		t.Fatal("guild citizenship from another channel was accepted")
	}
	w.guilds.Guilds[0].Citizenship = 2
	w.channel = 0
	if w.channelWarEligible(p) {
		t.Fatal("channel zero admitted a clustered war participant")
	}
}

func TestChannelWarCitizenshipAppliesToTowerCombatAndMedals(t *testing.T) {
	for _, topology := range []string{"in-process", "split"} {
		t.Run(topology, func(t *testing.T) {
			w, _, a, b, _ := scheduledWarWorld(t, "2026-10-19 21:15")
			w.channel = 2
			if topology == "in-process" {
				w.cluster = &ChannelCluster{}
			} else {
				WithRemoteChannels(1)(w)
			}
			prepareWarMedalPlayer(w, a)
			prepareWarMedalPlayer(w, b)
			local, foreign := w.guilds.FindByID(1), w.guilds.FindByID(2)
			local.Kingdom, local.Citizenship, a.Char.Citizenship = 7, 2, 2
			foreign.Kingdom, foreign.Citizenship, b.Char.Citizenship = 7, 1, 2
			now := w.now()
			w.guilds.Wars.Tower = model.TowerWarState{
				Day: now.Format("2006-01-02"), Started: true, Kingdom: 8,
				StartsAt: now.Add(-time.Minute), EndsAt: now.Add(time.Minute),
			}
			tower := &Mob{GuildWarTower: true}
			if !w.towerTargetAllowed(a, tower) || w.towerTargetAllowed(b, tower) {
				t.Fatal("tower combat diverged from channel citizenship")
			}
			w.guilds.Wars.Tower.Kingdom = 7
			w.addTowerMedals(w.guilds, "finish")
			w.addTowerMedals(w.guilds, "finish")
			medals := w.guilds.Wars.Medals
			if len(medals) != 1 || medals[0].CharacterUID != a.Char.UID {
				t.Fatalf("want one claim for the eligible character, got %+v", medals)
			}
		})
	}
}

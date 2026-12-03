package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestChannelWarEligibilityRequiresMatchingGuildCitizenshipInCluster(t *testing.T) {
	p := &Player{Char: &model.Char{Name: "Warrior", GuildID: 7, Citizenship: 2}}
	w := &World{channel: 2}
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

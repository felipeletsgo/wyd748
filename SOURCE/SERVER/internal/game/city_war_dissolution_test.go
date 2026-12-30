package game

import (
	"errors"
	"reflect"
	"testing"

	"wydgo/internal/model"
)

func TestCityWarDissolutionRestoresInactiveChannelOnRejection(t *testing.T) {
	leader, _ := networkedTestPlayer(1, "LastBidder", 2100, 2100)
	leader.Char.GuildID, leader.Char.GuildRank = 1, model.GuildRankLeader
	w, backend := guildFlowWorld(leader)
	w.guilds.Guilds = []model.Guild{
		{ID: 1, Name: "HighBidder", Members: []model.GuildMember{{
			Character: leader.Char.Name, Account: leader.Account.Name, Rank: model.GuildRankLeader,
		}}},
		{ID: 2, Name: "Standby"},
	}
	war := model.GuildWarState{Cities: model.CityWarState{
		Phase: "registration", FameBids: true,
		Territories: [4]model.CityTerritory{{Challenger: 1, Bid: 50}},
		Entries:     []model.CityWarEntry{{Guild: 1, City: 0, Bid: 50}, {Guild: 2, City: 0, Bid: 25}},
	}}
	w.guilds.ChannelWars = map[byte]model.GuildWarState{2: war}
	backend.err = errors.New("reject guild dissolution")
	w.guildCommandLeave(leader.Session, leader, "")
	settleWrites(w)
	if leader.Char.GuildID != 1 || w.guilds.FindByID(1) == nil || !reflect.DeepEqual(w.guilds.ChannelWars[2], war) {
		t.Fatal("rejected departure changed the inactive channel's calendar")
	}
	backend.err = nil
	w.guildCommandLeave(leader.Session, leader, "")
	settleWrites(w)
	state := w.guilds.ChannelWars[2].Cities
	if leader.Char.GuildID != 0 || w.guilds.FindByID(1) != nil ||
		state.Territories[0].Challenger != 2 || state.Territories[0].Bid != 25 || len(state.Entries) != 1 {
		t.Fatal("departure did not select the inactive channel's paid standby")
	}
}

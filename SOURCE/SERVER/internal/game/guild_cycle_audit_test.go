package game

import (
	"fmt"
	"maps"
	"strings"

	"wydgo/internal/model"
)

// cycleAudit examines each stored write of a guild cycle. Its rules come from
// DOCS/guild-wars.md and do not call the settlement code of the server.
type cycleAudit struct {
	winners   map[int]uint16  // expected owner of each contested city
	finishers map[string]byte // players in the tower arena at the deadline: UID to kingdom
	counts    map[string]int
}

type cycleTotals struct {
	gold  int64
	items map[string]uint16 // item UID to index
}

func cycleTotalsOf(state *warState) (cycleTotals, error) {
	total := cycleTotals{items: map[string]uint16{}}
	var wrong error
	for _, account := range state.accounts {
		total.gold += int64(account.CargoGold)
		for i := range account.Chars {
			total.gold += int64(account.Chars[i].Gold)
		}
		economyHoldings(account, func(where string, item *model.Item) {
			if item.Index == 0 {
				return
			}
			if _, twice := total.items[item.UID]; item.UID == "" || twice {
				wrong = fmt.Errorf("item %d of %s has a missing or repeated UID", item.Index, account.Name)
			}
			total.items[item.UID] = item.Index
		})
	}
	return total, wrong
}

func cycleFame(r *model.GuildRegistry) map[uint16]int64 {
	fame := map[uint16]int64{}
	for _, guild := range r.Guilds {
		fame[guild.ID] = int64(guild.Fame)
	}
	return fame
}

func cycleBids(s model.CityWarState) map[[2]int]int64 {
	bids := map[[2]int]int64{}
	for _, entry := range s.Entries {
		bids[[2]int{int(entry.Guild), entry.City}] += int64(entry.Bid)
	}
	return bids
}

func cycleClaims(s model.GuildWarState) map[string]uint16 {
	claims := map[string]uint16{}
	for _, claim := range s.Medals {
		claims[claim.Event+" "+claim.CharacterUID] = claim.Item
	}
	return claims
}

func cycleKingdom(r *model.GuildRegistry, id uint16) byte {
	for _, guild := range r.Guilds {
		if guild.ID == id && id != 0 {
			return guild.Kingdom
		}
	}
	return 0
}

// cycleMembers also checks that no character is in two guilds, that each guild
// has one leader and that the account of each member agrees.
func cycleMembers(state *warState) (map[string]uint16, error) {
	members := map[string]uint16{}
	for _, guild := range state.guilds.Guilds {
		leaders := 0
		for _, member := range guild.Members {
			name := strings.ToLower(member.Character)
			if members[name] != 0 {
				return nil, fmt.Errorf("%s belongs to two guilds", member.Character)
			}
			members[name] = guild.ID
			if member.Rank == model.GuildRankLeader {
				leaders++
			}
		}
		if leaders != 1 {
			return nil, fmt.Errorf("guild %d has %d leaders", guild.ID, leaders)
		}
	}
	return members, nil
}

// expectedFame applies the documented rule of one event to the stored balance.
func (a *cycleAudit) expectedFame(before, after *warState) (map[uint16]int64, string, error) {
	from, to := before.guilds.Wars, after.guilds.Wars
	fame := cycleFame(before.guilds)
	take := func(id uint16, amount int64) {
		if _, exists := fame[id]; exists {
			fame[id] = max(0, fame[id]-amount)
		}
	}
	event := ""
	set := func(name string) error {
		if event != "" {
			return fmt.Errorf("one write contains %s and %s", event, name)
		}
		event = name
		return nil
	}
	if to.FameResetDay != from.FameResetDay {
		if err := set("weekly reset"); err != nil {
			return nil, "", err
		}
		for id := range fame {
			if from.FameResetDay != "" {
				fame[id] = 0
			}
		}
	}
	if to.Tower.Finished && !from.Tower.Finished {
		if err := set("tower finish"); err != nil {
			return nil, "", err
		}
		if t := from.Tower; t.Kingdom != 0 && t.Kingdom != t.InitialKingdom {
			fame[t.Owner] += 100
			penalty := int64(1000 / max(t.DefenderCaptures, 1))
			owners := []uint16{from.Castle.Owner}
			for _, territory := range from.Cities.Territories {
				owners = append(owners, territory.Owner)
			}
			for _, owner := range owners {
				if owner != 0 && cycleKingdom(before.guilds, owner) == t.InitialKingdom {
					take(owner, penalty)
				}
			}
		}
	}
	if from.Cities.Phase == "battle" && to.Cities.Phase == "finished" && a.winners != nil {
		if err := set("city settlement"); err != nil {
			return nil, "", err
		}
		for city, territory := range from.Cities.Territories {
			winner, contested := a.winners[city]
			if !contested {
				winner = territory.Owner
			}
			if got := to.Cities.Territories[city]; got.Owner != winner || got.Challenger != 0 || got.Bid != 0 {
				return nil, "", fmt.Errorf("city %d has owner %d, want %d", city, got.Owner, winner)
			}
			if winner != territory.Owner {
				fame[winner] += 50
				take(territory.Owner, 50)
			}
		}
		a.winners = nil
		// The castle stays with an owner that matches a city. If none matches,
		// it goes to the owner of the first city that has one.
		castle, matched := from.Castle.Owner, false
		for _, territory := range to.Cities.Territories {
			matched = matched || territory.Owner == castle
		}
		for city := 3; !matched && city >= 0; city-- {
			if owner := to.Cities.Territories[city].Owner; owner != 0 {
				castle = owner
			}
		}
		if to.Castle.Owner != castle {
			return nil, "", fmt.Errorf("the castle has owner %d after the settlement, want %d", to.Castle.Owner, castle)
		}
	}
	if to.Castle.Captured && !from.Castle.Captured {
		if err := set("castle capture"); err != nil {
			return nil, "", err
		}
		owns := false
		for _, territory := range from.Cities.Territories {
			owns = owns || territory.Owner == to.Castle.Owner
		}
		if !owns || to.Castle.Owner == from.Castle.Owner {
			return nil, "", fmt.Errorf("guild %d cannot take the castle", to.Castle.Owner)
		}
		fame[to.Castle.Owner] += 650
		take(from.Castle.Owner, 650)
	}
	bidsBefore, bidsAfter := cycleBids(from.Cities), cycleBids(to.Cities)
	paid := int64(0)
	for key, bid := range bidsAfter {
		if raise := bid - bidsBefore[key]; raise < 0 {
			return nil, "", fmt.Errorf("the bid of guild %d decreased", key[0])
		} else if raise > 0 {
			paid += raise
			fame[uint16(key[0])] -= raise
		}
	}
	if paid != 0 || len(bidsAfter) > len(bidsBefore) {
		if err := set("bid"); err != nil {
			return nil, "", err
		}
	}
	return fame, event, nil
}

func (a *cycleAudit) examine(before, after *warState) error {
	fame, event, err := a.expectedFame(before, after)
	if err != nil {
		return err
	}
	members, err := cycleMembers(after)
	if err != nil {
		return err
	}
	stored := cycleFame(after.guilds)
	for id := range fame {
		if _, exists := stored[id]; !exists {
			delete(fame, id) // the guild dissolved with its balance
			a.counts["dissolution"]++
		}
	}
	for id := range stored {
		if _, exists := fame[id]; !exists {
			fame[id] = 0
			a.counts["foundation"]++
		}
	}
	if !maps.Equal(fame, stored) {
		return fmt.Errorf("%s: guild fame is %v, want %v", event, stored, fame)
	}
	if event != "" {
		a.counts[event]++
	}
	known := map[uint16]bool{0: true}
	for id := range stored {
		known[id] = true
	}
	wars := after.guilds.Wars
	for city, territory := range wars.Cities.Territories {
		if !known[territory.Owner] || !known[territory.Challenger] {
			return fmt.Errorf("city %d refers to a dissolved guild", city)
		}
		if old := before.guilds.Wars.Cities.Territories[city].Owner; territory.Owner != old &&
			event != "city settlement" && known[old] {
			return fmt.Errorf("city %d changed its owner without a settlement", city)
		}
	}
	if old := before.guilds.Wars.Castle.Owner; wars.Castle.Owner != old && known[old] &&
		event != "city settlement" && event != "castle capture" {
		return fmt.Errorf("the castle changed its owner during %q", event)
	}

	// A recruitment is the only payment. A claim becomes one medal.
	old, err := cycleTotalsOf(before)
	if err != nil {
		return err
	}
	now, err := cycleTotalsOf(after)
	if err != nil {
		return err
	}
	joined := 0
	oldMembers, err := cycleMembers(before)
	if err != nil {
		return err
	}
	for name, guild := range members {
		if oldMembers[name] == 0 && guild != 0 {
			joined++
		}
	}
	switch spent := old.gold - now.gold; {
	case spent == 0:
	case joined == 1 && (spent == 4_000_000 || spent == 100_000_000):
		a.counts["recruitment"]++
	default:
		return fmt.Errorf("the gold changed by %d with %d recruits", -spent, joined)
	}
	for uid, index := range old.items {
		if now.items[uid] != index {
			return fmt.Errorf("item %d disappeared", index)
		}
	}
	var delivered, removed []uint16
	for uid, index := range now.items {
		if _, exists := old.items[uid]; !exists {
			delivered = append(delivered, index)
		}
	}
	oldClaims, newClaims := cycleClaims(before.guilds.Wars), cycleClaims(wars)
	for claim, index := range oldClaims {
		if _, exists := newClaims[claim]; !exists {
			removed = append(removed, index)
		}
	}
	if len(delivered) != len(removed) || len(delivered) > 1 || len(delivered) == 1 && delivered[0] != removed[0] {
		return fmt.Errorf("claims %v became items %v", removed, delivered)
	}
	a.counts["medal"] += len(delivered)
	captured := wars.Tower.Captures > before.guilds.Wars.Tower.Captures && wars.Tower.Day == before.guilds.Wars.Tower.Day
	for claim := range newClaims {
		if _, exists := oldClaims[claim]; !exists && !captured && event != "tower finish" {
			return fmt.Errorf("claim %s has no tower event", claim)
		}
	}
	if captured {
		a.counts["tower capture"]++
	}
	if event == "tower finish" && a.finishers != nil {
		finished := 0
		for claim := range newClaims {
			if _, exists := oldClaims[claim]; exists {
				continue
			}
			finished++
			if uid := claim[strings.LastIndex(claim, " ")+1:]; a.finishers[uid] != wars.Tower.Kingdom {
				return fmt.Errorf("character %s was not a winner in the arena", uid)
			}
		}
		for _, kingdom := range a.finishers {
			if kingdom == wars.Tower.Kingdom {
				finished--
			}
		}
		if finished != 0 {
			return fmt.Errorf("the tower gave %+d medals more than its winners", finished)
		}
	}
	return nil
}

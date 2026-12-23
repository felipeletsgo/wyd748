package game

import (
	"fmt"
	"slices"

	"wydgo/internal/data"
	"wydgo/internal/model"
)

// This file pays kills with exact shares. The player with the final blow gets
// all items and gold. Each party member near the killer gets the same full
// experience. Loot goes to the ground only when the inventory cannot hold it,
// and the area reward of a boss goes only to the ground. The ground refuses
// loot when the nine cells at the monster hold items (DOCS/server/ground-items.md).
type economyStrike struct {
	mob    *Mob
	action string
	slots  int                               // the most inventory slots that the loot needs
	loot   func(units map[uint16]int64) bool // the killer and the ground together
	area   map[uint16]int64                  // the ground only
}

// strike gives one lethal blow and permits its payment to the killer once.
func (e *economySimulation) strike(k int, s economyStrike) {
	p, m := e.players[k], s.mob
	if !m.Dead {
		free, attempted, shared := freeInventorySlots(p.Char), false, e.expectExperience(p, m)
		cells := e.freeCells(m)
		e.intents = append(e.intents, economyIntent{player: -1, action: s.action, takers: []int{k}, over: func() bool {
			cells = e.freeCells(m) // the last value before the write arrives
			return attempted && !m.pendingDefeat
		}, match: func(delta economyDelta) bool {
			move := e.held.since(e.previous)
			atLimit := e.players[k].Char.Gold == maxCharacterGold
			if delta.gold != 0 && delta.gold != economyMaxHunt && !(atLimit && delta.gold > 0 && delta.gold < economyMaxHunt) {
				return false
			}
			floor, total := map[uint16]int64{}, map[uint16]int64{}
			for index, units := range move.ground().items {
				if units -= s.area[index]; units != 0 {
					floor[index] += units
					total[index] += units
				}
			}
			for index, units := range s.area {
				if move.ground().items[index] < units {
					e.note(k, fmt.Sprintf("area reward has %d of %d units of item %d", move.ground().items[index], units, index))
					return false
				}
			}
			for index, units := range move[k].items {
				total[index] += units
			}
			if free == 0 && len(move[k].items) != 0 || free >= s.slots && len(floor) != 0 {
				e.note(k, fmt.Sprintf("%d free slot(s): killer %v, ground %v", free, move[k].items, floor))
				return false
			}
			if err := shared(); err != nil {
				e.note(k, err.Error())
				return false
			}
			if !s.loot(total) && (free >= s.slots || cells >= s.slots) {
				e.note(k, fmt.Sprintf("%s cannot give %v with %d free cell(s)", s.action, total, cells))
				return false
			}
			if len(floor) != 0 {
				e.grounded[s.action]++
			}
			return true
		}})
		defer func() { attempted = true }()
	}
	e.note(k, s.action)
	m.HP = 0
	e.w.killMobState(p, m, 100, 100)
	e.observe(s.action)
}

// freeCells counts the cells where the loot of the monster can fall.
func (e *economySimulation) freeCells(m *Mob) (free int) {
	for x := m.X - 1; x <= m.X+1; x++ {
		for y := m.Y - 1; y <= m.Y+1; y++ {
			if e.w.terrain.Walkable(x, y) && !e.w.groundCellOccupied(x, y, "") {
				free++
			}
		}
	}
	return free
}

// expectExperience calculates the shares before the blow. The returned check
// runs when the rewards of the same write arrive.
func (e *economySimulation) expectExperience(killer *Player, m *Mob) func() error {
	members := []*Player{killer}
	if killer.Party != nil {
		members = slices.DeleteFunc(slices.Clone(killer.Party.Members), func(member *Player) bool {
			return !member.InWorld || playerCurHP(member.Char) == 0 ||
				member.X/128 != killer.X/128 || member.Y/128 != killer.Y/128
		})
	}
	base := uint64(scaledMobExperience(m.Def.ExpReward, e.w.gameplay))
	reward := uint32(base * uint64(100+int(e.w.gameplay.PartyEXPBonusPercent)*len(members)) / 100)
	type share struct {
		char *model.Char
		want uint32
	}
	shares := make([]share, 0, len(members))
	for _, member := range members {
		shares = append(shares, share{member.Char, member.Char.Exp + e.w.mobKillExperienceForReceiver(killer.Char, member.Char, reward)})
	}
	return func() error {
		for _, share := range shares {
			if share.char.Exp != share.want {
				return fmt.Errorf("%s has %d experience after a kill with %d member(s) and needs %d", share.char.Name, share.char.Exp, len(shares), share.want)
			}
		}
		return nil
	}
}

// band joins players without a party. The training accounts stay alone, or
// the shares would raise them above the level limit of their quests.
func (e *economySimulation) band(players ...int) {
	slices.Sort(players)
	players = slices.Compact(players)
	for _, i := range players {
		if !e.online(i) || e.players[i].Party != nil || e.w.criticalPlayerReserved(e.players[i]) || economyNovice(i) {
			return
		}
	}
	if len(players) < 2 {
		return
	}
	party := &Party{}
	for _, i := range players {
		party.Members = append(party.Members, e.players[i])
		e.players[i].Party = party
	}
}

// fill leaves no free slot, so the next loot must stay on the ground.
func (e *economySimulation) fill(i int) {
	if free := freeInventorySlots(e.players[i].Char); free != 0 {
		e.supply(i, slices.Repeat([]model.Item{e.loot[2]}, free))
	}
}

// addBosses loads the real encounters. Only their position is different,
// because the party must stand in the same sector.
func (e *economySimulation) addBosses() {
	catalog, err := data.LoadBossCatalog("../../data/content/boss")
	if err != nil {
		e.fault = err
		return
	}
	e.grounded = map[string]int{}
	for _, config := range catalog.Bosses {
		base, err := e.w.bossBaseNPC(config)
		if err != nil {
			e.fault = err
			return
		}
		profile, err := compileBossProfile(config)
		if err != nil {
			e.fault = err
			return
		}
		e.w.bossSpawns = append(e.w.bossSpawns, &bossSpawnState{config: config, profile: profile, def: bossDefFrom(base, config), respawnAt: e.clock.Now()})
	}
}

// raid makes a party finish one real boss.
func (e *economySimulation) raid(i, j int) {
	for _, state := range e.w.bossSpawns {
		if state.mobID == 0 { // the last area reward can still cover the old place
			state.config.Spawn.X = economyBaseX + uint16(e.rng.Intn(60)) - 30
			state.config.Spawn.Y = economyBaseY + uint16(e.rng.Intn(60)) - 30
		}
	}
	e.w.tickBossRespawns(e.clock.Now())
	var alive []*bossSpawnState
	for _, state := range e.w.bossSpawns {
		if m := e.w.mobsByID[state.mobID]; state.mobID != 0 && m != nil && !m.Dead {
			alive = append(alive, state)
		}
	}
	if len(alive) == 0 || economyNovice(i) || e.w.criticalPlayerReserved(e.players[i]) {
		return
	}
	state := alive[e.rng.Intn(len(alive))]
	m := e.w.mobsByID[state.mobID]
	if e.rng.Intn(2) == 0 {
		e.band(i, j, e.rng.Intn(economyPlayers))
	}
	action := "boss"
	if e.players[i].Party != nil && len(e.players[i].Party.Members) > 1 {
		action = "boss party"
	}
	if e.rng.Intn(3) == 0 {
		if e.fill(i); freeInventorySlots(e.players[i].Char) == 0 {
			action = "boss overflow"
		}
	}
	strike := economyStrike{mob: m, action: action, slots: len(state.config.Drops),
		area: map[uint16]int64{state.config.AreaReward.Item: int64(state.config.AreaReward.Amount)},
		loot: func(units map[uint16]int64) bool {
			explained := 0
			for _, drop := range state.config.Drops {
				got := units[drop.Item]
				if got != 0 {
					explained++
				}
				if got != int64(max(1, drop.Amount)) && (got != 0 || drop.ChancePercent == 100) {
					return false
				}
			}
			return explained == len(units)
		}}
	e.strike(i, strike)
	if e.online(j) {
		e.strike(j, strike) // the second blow arrives before the write
	}
	if e.rng.Intn(4) == 0 {
		e.disconnect(i)
	}
	if err := e.settle(); err != nil && e.fault == nil {
		e.fault = err
	}
	if e.online(i) && m.Dead {
		e.strike(i, strike) // and after the write
	}
}

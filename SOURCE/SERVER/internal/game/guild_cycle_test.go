package game

import (
	"encoding/binary"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// guildCycle plays complete guild weeks from an empty registry: foundation,
// recruitment, tower wars, city bids, city wars and Noatum. Players act through
// client packets. Only walking is replaced by a direct position change.
type guildCycle struct {
	*warRehearsal
	audit    *cycleAudit
	rng      *rand.Rand
	faults   bool
	hits     int         // faults that occurred
	fighters map[int]int // expected fighters of the city wars: player to city
	lost     map[string]int
}

const (
	cycleGuilds  = 4
	cycleTeam    = 3
	cyclePlayers = cycleGuilds * cycleTeam
	cycleSealX   = 1046
	cycleSealY   = 1690
)

var cycleGuildNames = [cycleGuilds]string{"Aurora", "Boreal", "Cometa", "Dragao"}

func newGuildCycle(t *testing.T, seed int64, faults bool) *guildCycle {
	t.Helper()
	const start = "2026-09-07 10:00" // a Monday
	build := func() *World {
		w, _, a, b, _ := scheduledWarWorld(t, start)
		for _, p := range []*Player{a, b} {
			w.unregisterPlayerSpatial(p)
			settleWrites(w)
			delete(w.players, p.Session)
			delete(w.playersByID, p.ID)
			delete(w.playersByCharacterUID, p.Char.UID)
		}
		w.channel = 1
		setupNoatumRehearsal(w)
		settleWrites(w)
		w.guilds = &model.GuildRegistry{Version: model.GuildRegistryVersion}
		w.guilds.BindStoredWars(w.channel)
		for i := range w.terrain.Attribute {
			w.terrain.Attribute[i] = 0x40 // the wars need PvP cells
		}
		for _, cell := range cyclePrivateCells {
			w.terrain.Attribute[int(cell[1])/4*model.AttributeWidth+int(cell[0])/4] |= 0x20
		}
		return w
	}
	w := build()
	var players []*Player
	for i := range cyclePlayers {
		p, _ := networkedTestPlayer(uint16(i+1), fmt.Sprintf("%s%d", cycleGuildNames[i/cycleTeam], i%cycleTeam), 2100, 2100+uint16(i))
		p.Char.UID, p.Char.Citizenship = fmt.Sprintf("%032x", p.ID), 1
		claimPlayers(w)
		p.Char.Gold = 1_500_000_000
		p.Char.Equip[model.CapeSlot] = model.Item{Index: uint16(543 + i/cycleTeam%2), UID: fmt.Sprintf("%032x", 0x1000+i)}
		p.Char.Inv[0] = model.Item{Index: 400, UID: fmt.Sprintf("%032x", 0x2000+i)}
		p.Char.Score.Level = uint32(10 + 7*i)
		if i%cycleTeam == 2 {
			p.Char.Evolution = "arch"
		}
		applyScore(p.Char)
		w.players[p.Session], w.playersByID[p.ID] = p, p
		claimPlayers(w)
		w.updatePlayerSpatial(p)
		settleWrites(w)
		players = append(players, p)
	}
	at, err := time.ParseInLocation("2006-01-02 15:04", start, w.warLocation)
	if err != nil {
		t.Fatal(err)
	}
	c := &guildCycle{rng: rand.New(rand.NewSource(seed)), faults: faults, lost: map[string]int{},
		audit: &cycleAudit{counts: map[string]int{}}}
	c.warRehearsal = newWarRehearsal(t, w, newFakeClock(at), build, players...)
	settleWrites(w)
	c.st.audit = c.audit.examine
	c.arm()
	return c
}

// One cell in each city belongs to the guild that owns the city.
var cyclePrivateCells = [4][2]uint16{{2120, 2120}, {2560, 1720}, {2460, 1980}, {3640, 3200}}

// arm selects a later write and one of its possible outcomes.
func (c *guildCycle) arm() {
	if !c.faults {
		return
	}
	skip := 1 + c.rng.Intn(25)
	outcome := warOutcomes[1+c.rng.Intn(3)]
	victim := -1
	if c.rng.Intn(3) == 0 {
		victim = c.rng.Intn(cyclePlayers)
	}
	c.inject(outcome, func() {
		if victim >= 0 {
			c.leave(victim)
		}
	}, func(_, _ *warState) bool { skip--; return skip == 0 })
}

// recover applies the result of the last writes: it reports the first audit
// error, restarts a contained process and arms the next fault.
func (c *guildCycle) recover() {
	c.t.Helper()
	c.st.mu.Lock()
	wrong, hit := c.st.wrong, c.st.fault != nil && c.st.fault.hits != 0
	c.st.mu.Unlock()
	if wrong != nil {
		c.t.Fatalf("%s: %v", c.clock.Now().Format("Mon 2006-01-02 15:04:05"), wrong)
	}
	if hit {
		c.hits++
		c.arm()
	}
	if c.contained() {
		phase := c.w.guilds.Wars.Cities.Phase
		c.audit.winners, c.audit.finishers = nil, nil
		if c.fighters != nil {
			c.lost["city war, phase "+phase]++
			c.fighters = nil
		}
		c.restart()
		c.tick()
	}
}

func (c *guildCycle) leave(i int) {
	c.disconnect(i)
	delete(c.fighters, i)
}

// run advances the event second by second.
func (c *guildCycle) run(hhmmss string, each func()) {
	c.t.Helper()
	for c.clock.Now().Format("15:04:05") < hhmmss {
		c.tick()
		c.recover()
		if each != nil {
			each()
			c.recover()
		}
	}
}

func (c *guildCycle) day(date, hhmmss string) {
	c.t.Helper()
	c.jump(date + " " + hhmmss)
	c.recover()
	c.tick()
	c.recover()
}

func (c *guildCycle) online(i int) *Player {
	if p := c.player(i); p != nil {
		return p
	}
	// A rejected final save keeps the old session until the retry.
	for range 60 {
		if !c.retained(i) {
			break
		}
		c.tick()
	}
	return c.login(i, 2100, 2100+uint16(i))
}

func (c *guildCycle) retained(i int) bool {
	for s, p := range c.w.players {
		if s.IsClosed() && p.Account != nil && accountSessionKey(p.Account.Name) == accountSessionKey(c.names[i]) {
			return true
		}
	}
	return false
}

// stand replaces a walk. It does not heal.
func (c *guildCycle) stand(i int, x, y uint16) *Player {
	p := c.online(i)
	p.X, p.Y, p.Char.X, p.Char.Y = x, y, x, y
	c.w.updatePlayerSpatial(p)
	return p
}

func (c *guildCycle) send(i int, pkt []byte) {
	c.t.Helper()
	p := c.online(i)
	binary.LittleEndian.PutUint16(pkt, uint16(len(pkt)))
	binary.LittleEndian.PutUint16(pkt[6:], p.ID)
	binary.LittleEndian.PutUint32(pkt[8:], uint32(c.clock.Now().UnixMilli()))
	c.w.handle(command{s: p.Session, pkt: pkt, queuedAt: c.clock.Now()})
	c.settle()
}

func (c *guildCycle) say(i int, text string) {
	c.t.Helper()
	pkt := wire.Build(wire.OpMessageChat, 0, 108)
	copy(pkt[12:], text)
	c.send(i, pkt)
}

func (c *guildCycle) attack(i int, id, x, y uint16) {
	pkt := wire.Build(wire.OpAttackOne, 0, 48)
	copy(pkt[12:], physicalAttackPacket(0, id, x, y)[12:])
	c.send(i, pkt)
}

// repeat sends one action until it is stored. A rejected or lost write needs
// another request; an action that already succeeded must have no effect.
func (c *guildCycle) repeat(what string, done func() bool, act func()) {
	c.t.Helper()
	for range 8 {
		if done() {
			act() // the repeated request
			c.recover()
			if !done() {
				c.t.Fatalf("%s: a repeated request changed the result", what)
			}
			return
		}
		act()
		c.recover()
		c.clock.Advance(3 * time.Second)
	}
	c.t.Fatalf("%s did not succeed", what)
}

func (c *guildCycle) guildOfPlayer(i int) *model.Guild {
	name := c.stored().accounts[accountSessionKey(c.names[i])].Chars[0].Name
	guild, _ := c.stored().guilds.FindByCharacter(name)
	return guild
}

func (c *guildCycle) wars() model.GuildWarState { return c.stored().guilds.Wars }

// found creates the guild of one team and recruits its members in both ways.
func (c *guildCycle) found(team int) {
	c.t.Helper()
	leader := team * cycleTeam
	c.repeat("the foundation", func() bool { return c.guildOfPlayer(leader) != nil }, func() {
		c.say(leader, "/create "+cycleGuildNames[team])
	})
	for n := 1; n < cycleTeam; n++ {
		recruit := leader + n
		c.repeat("the recruitment", func() bool { return c.guildOfPlayer(recruit) != nil }, func() {
			a, b := c.stand(leader, 2100, 2100), c.stand(recruit, 2101, 2100)
			inviteType := uint32(0)
			if n == 1 {
				inviteType = 1 // first sub-leader
			}
			c.send(leader, wire.StandardParm2(wire.OpInviteGuild, a.ID, uint32(b.ID), inviteType))
			if invitation := b.guildInvitation; invitation != nil {
				c.send(recruit, guildInvitationReply(b.ID, a.ID, invitation.id, wire.GuildInvitationAccept))
			}
		})
	}
}

// requireMembers compares the registry with the account of each member.
func (c *guildCycle) requireMembers() {
	c.t.Helper()
	state := c.stored()
	members, err := cycleMembers(state)
	if err != nil {
		c.t.Fatal(err)
	}
	for i := range cyclePlayers {
		p := c.online(i)
		c.recover()
		p = c.online(i)
		if guild, _ := c.w.guildOf(p.Char); (guild == nil) != (p.Char.GuildID == 0) || guild != nil && guild.ID != p.Char.GuildID {
			c.t.Fatalf("%s shows guild %d, registry has %d", p.Char.Name, p.Char.GuildID, members[p.Char.Name])
		}
	}
}

// tower plays one daily round. After a random delay an opponent enters with
// the real command and attacks the tower.
func (c *guildCycle) tower(date string, attackers func(kingdom byte) int) {
	c.t.Helper()
	c.day(date, "20:59:58")
	c.run("21:05:02", nil)
	attacker, wait := -1, 0
	c.run("21:34:58", func() {
		if wait > 0 {
			wait--
			return
		}
		kingdom := c.w.guilds.TowerKingdom()
		if attacker < 0 {
			if attacker = attackers(kingdom); attacker < 0 {
				wait = 60
				return
			}
			c.enterTower(attacker)
			return
		}
		guild := c.guildOfPlayer(attacker)
		m := c.w.warTower()
		if guild == nil || guild.Kingdom == kingdom || m == nil {
			attacker, wait = -1, 30+c.rng.Intn(300) // it has the tower
			return
		}
		c.stand(attacker, m.X-1, m.Y).show(m.ID)
		c.attack(attacker, m.ID, m.X, m.Y)
	})
	// Some players wait in the arena for the end.
	for i := range cyclePlayers {
		if c.rng.Intn(2) == 0 {
			if p := c.stand(i, 2480+uint16(i), 1860); c.rng.Intn(4) == 0 {
				setPlayerCurHP(p.Char, 0) // a dead member receives no medal
			}
		} else {
			c.stand(i, 2100, 2100+uint16(i))
		}
	}
	c.recover()
	c.run("21:34:59", nil)
	c.audit.finishers = map[string]byte{}
	for i := range cyclePlayers {
		if p := c.player(i); p != nil && playerCurHP(p.Char) != 0 && towerWarArena.contains(p.X, p.Y) {
			if guild, _ := c.w.guildOf(p.Char); guild != nil {
				c.audit.finishers[p.Char.UID] = guild.Kingdom
			}
		}
	}
	c.run("21:35:05", nil)
	c.audit.finishers = nil
	for i := range cyclePlayers {
		c.place(c.online(i), 2100, 2100+uint16(i))
	}
	for range 120 {
		if len(c.wars().Medals) == 0 {
			break
		}
		c.tick()
		c.recover()
		for i := range cyclePlayers {
			c.online(i)
		}
	}
	if s := c.wars(); !s.Tower.Finished || s.Tower.Day != date || len(s.Medals) != 0 {
		c.t.Fatalf("the tower round is open or keeps %d claims: %+v", len(s.Medals), s.Tower)
	}
}

func (c *guildCycle) enterTower(i int) {
	p := c.stand(i, 2453, 2000)
	setPlayerCurHP(p.Char, playerMaxHP(p.Char))
	hits := c.st.fault
	c.say(i, "/tower")
	c.recover()
	if p = c.player(i); p != nil && hits == c.st.fault && (p.X < 2440 || p.X > 2460 || p.Y < 1845 || p.Y > 1865) {
		c.t.Fatalf("/tower left %s at %d,%d", p.Char.Name, p.X, p.Y)
	}
}

// bid sends /citywar and compares the result with the documented rule.
func (c *guildCycle) bid(i, city int, amount uint32) (accepted bool) {
	c.t.Helper()
	before, guild := c.wars().Cities, c.guildOfPlayer(i)
	name := c.online(i).Char.Name
	previous, entered := uint32(0), false
	for _, entry := range before.Entries {
		if guild != nil && entry.Guild == guild.ID && entry.City == city {
			previous, entered = entry.Bid, true
		}
	}
	want := guild != nil && guild.Member(name).Rank == model.GuildRankLeader &&
		before.Territories[city].Owner != guild.ID && amount >= previous && amount-previous <= guild.Fame
	c.place(c.online(i), warCityPositions[city][0], warCityPositions[city][1]) // a dead leader cannot bid
	hits := c.hits
	c.say(i, fmt.Sprintf("/citywar %d %d", city+1, amount))
	c.recover()
	if hits != c.hits {
		return false // the write failed; the audit examined what was stored
	}
	after, paid := c.wars().Cities, false
	for _, entry := range after.Entries {
		paid = paid || guild != nil && entry.Guild == guild.ID && entry.City == city && entry.Bid == amount
	}
	if want && !paid || !want && len(after.Entries) != len(before.Entries) || !want && paid && !(entered && amount == previous) {
		c.t.Fatalf("bid of %d by %s for city %d: want %t, entries %+v", amount, name, city, want, after.Entries)
	}
	return want
}

// requireChallengers selects the highest bid of each city, the first on a tie.
func (c *guildCycle) requireChallengers() {
	c.t.Helper()
	s := c.wars().Cities
	for city, territory := range s.Territories {
		var best *model.CityWarEntry
		for i := range s.Entries {
			if e := &s.Entries[i]; e.City == city && (best == nil || e.Bid > best.Bid) {
				best = e
			}
		}
		if best == nil && territory.Challenger != 0 || best != nil && (territory.Challenger != best.Guild || territory.Bid != best.Bid) {
			c.t.Fatalf("city %d has %+v, entries %+v", city, territory, s.Entries)
		}
	}
}

// cityWars plays 20:00 to 20:31. choose returns the city where a player waits.
func (c *guildCycle) cityWars(date string, choose func(i int) int, fight func(second int) bool) {
	c.t.Helper()
	c.day(date, "19:54:58")
	c.run("20:02:50", nil)
	cities := map[int]int{}
	for i := range cyclePlayers {
		cities[i] = choose(i)
		x, y := uint16(2300), 2300+uint16(i)
		if city := cities[i]; city >= 0 {
			x, y = warCityPositions[city][0]+uint16(i), warCityPositions[city][1]
		}
		p := c.stand(i, x, y)
		setPlayerCurHP(p.Char, playerMaxHP(p.Char))
	}
	c.recover()
	if c.player(0) == nil { // a restart before the summons
		for i := range cyclePlayers {
			c.stand(i, 2300, 2300+uint16(i))
		}
	}
	c.run("20:02:59", nil)
	c.fighters = map[int]int{}
	for i := range cyclePlayers {
		p, guild := c.player(i), c.guildOfPlayer(i)
		if p == nil || guild == nil {
			continue
		}
		for city, territory := range c.w.guilds.Wars.Cities.Territories {
			if cityWarZones[city].city.contains(p.X, p.Y) && territory.Challenger != 0 &&
				(guild.ID == territory.Owner || guild.ID == territory.Challenger) &&
				(city != 2 || p.Char.Evolution == "") {
				c.fighters[i] = city
			}
		}
	}
	hits := c.hits
	c.run("20:03:05", nil)
	if c.fighters != nil && hits != c.hits {
		// The summons moves each fighter with its own write. A rejected write
		// or a disconnect leaves that fighter outside for this war.
		for i := range c.fighters {
			if _, ok := c.w.cityFighters[c.player(i)]; !ok {
				delete(c.fighters, i)
				c.lost["summons"]++
			}
		}
	}
	if c.fighters != nil {
		c.requireFighters("the summons")
	}
	c.run("20:06:01", nil)
	second := 0
	c.run("20:30:59", func() {
		second++
		if c.fighters == nil || !fight(second) {
			return
		}
		for _, i := range c.rng.Perm(cyclePlayers) {
			city, fighting := c.fighters[i]
			if !fighting {
				continue
			}
			for j, other := range c.fighters {
				p, enemy := c.player(i), c.player(j)
				if other != city || p == nil || enemy == nil || p.Char.GuildID == enemy.Char.GuildID {
					continue
				}
				x := enemy.X - 1
				if !cityWarZones[city].arena.contains(x, enemy.Y) {
					x = enemy.X + 1
				}
				c.stand(i, x, enemy.Y)
				c.attack(i, enemy.ID, enemy.X, enemy.Y)
				if playerCurHP(enemy.Char) == 0 {
					delete(c.fighters, j)
					c.audit.counts["death"]++
					c.send(j, wire.Build(wire.OpRestart, 0, 12))
				}
				break
			}
		}
		if second%97 == 0 {
			c.requireFighters("the battle")
		}
	})
	opened := c.w.cityOpened()
	if c.fighters != nil {
		c.requireFighters("the deadline")
		if !opened {
			c.t.Fatal("the battle did not open")
		}
		scores := [4]map[uint16]uint64{{}, {}, {}, {}}
		for i, city := range c.fighters {
			p := c.player(i)
			score := uint64(p.Char.Score.Level) + 1
			if p.Char.Evolution != "" {
				score += 399
			}
			scores[city][p.Char.GuildID] += score
		}
		c.audit.winners = map[int]uint16{}
		for city, territory := range c.wars().Cities.Territories {
			if territory.Challenger != 0 {
				c.audit.winners[city] = territory.Owner
				if scores[city][territory.Challenger] > scores[city][territory.Owner] {
					c.audit.winners[city] = territory.Challenger
				}
			}
		}
	}
	c.run("20:32:00", nil)
	c.fighters = nil
	if s := c.wars().Cities; s.Phase != "finished" || len(s.Entries) != 0 || c.audit.winners != nil {
		c.t.Fatalf("the city wars did not close: %+v", s)
	}
	for i := range cyclePlayers {
		if p := c.player(i); p != nil && cityWarZones[0].arena.contains(p.X, p.Y) {
			c.t.Fatalf("%s stays in the arena", p.Char.Name)
		}
	}
}

func (c *guildCycle) requireFighters(when string) {
	c.t.Helper()
	valid := 0
	for p, f := range c.w.cityFighters {
		if c.w.cityFighterValid(p, f) { // the next tick removes the others
			valid++
		}
	}
	if valid != len(c.fighters) {
		c.t.Fatalf("%s: the server has %d fighters, want %v", when, valid, c.fighters)
	}
	for i, city := range c.fighters {
		p := c.player(i)
		if f, ok := c.w.cityFighters[p]; !ok || f.city != city || !cityWarZones[city].arena.contains(p.X, p.Y) {
			c.t.Fatalf("%s: player %d is not in arena %d", when, i, city)
		}
	}
}

// noatum plays 21:00 to 21:55. The candidate leader stands on the seal.
func (c *guildCycle) noatum(date string, candidate int) (captured bool) {
	c.t.Helper()
	c.run("21:06:10", nil)
	if s := c.wars().Castle; s.Day != date || s.Phase != model.CastleAssault {
		c.t.Fatalf("Noatum did not open: %+v", s)
	}
	c.run("21:15:05", nil)
	owner := c.wars().Castle.Owner
	c.run("21:56:00", func() {
		if candidate < 0 || c.wars().Castle.Phase == model.CastleFinished {
			return
		}
		if p := c.player(candidate); p == nil || p.X != cycleSealX || p.Y != cycleSealY {
			c.stand(candidate, cycleSealX, cycleSealY)
		}
	})
	s := c.wars().Castle
	if s.Phase != model.CastleFinished || !s.Captured && s.Owner != owner {
		c.t.Fatalf("Noatum did not close: %+v", s)
	}
	if want := c.sealAllowed(candidate, owner); want != s.Captured {
		c.t.Fatalf("Noatum captured=%t, want %t: %+v", s.Captured, want, s)
	}
	return s.Captured
}

func (c *guildCycle) sealAllowed(i int, owner uint16) bool {
	if i < 0 {
		return false
	}
	guild := c.guildOfPlayer(i)
	if guild == nil || guild.ID == owner || guild.Member(c.online(i).Char.Name).Rank != model.GuildRankLeader {
		return false
	}
	for _, territory := range c.wars().Cities.Territories {
		if territory.Owner == guild.ID {
			return true
		}
	}
	return false
}

// requireTerritories enters the private area of each city with each player.
func (c *guildCycle) requireTerritories() {
	c.t.Helper()
	for city, territory := range c.wars().Cities.Territories {
		for i := range cyclePlayers {
			p, id := c.online(i), uint16(0)
			if guild := c.guildOfPlayer(i); guild != nil {
				id = guild.ID
			}
			cell := cyclePrivateCells[city]
			if got := c.w.guildCityAreaAllowed(p.Char, cell[0], cell[1]); got != (id == territory.Owner) {
				c.t.Fatalf("player %d of guild %d in city %d of guild %d: access is %t", i, id, city, territory.Owner, got)
			}
		}
	}
	c.requireChange(c.ledger(), "") // the live and the stored totals agree
}

// The first two weeks of a new server, with exact results.
func TestGuildCycleFirstWeeks(t *testing.T) {
	c := newGuildCycle(t, 1, false)
	for team := range cycleGuilds {
		c.found(team)
	}
	const aurora, boreal, cometa = 0, cycleTeam, 2 * cycleTeam // leaders; kingdoms 7, 8 and 7
	id := func(i int) uint16 { return c.guildOfPlayer(i).ID }
	fame := func(i int) uint32 { return c.guildOfPlayer(i).Fame }
	c.requireMembers()
	before := c.ledger()

	// No guild owns the castle, so the last guild of each day receives 100.
	turn := func(order ...int) func(byte) int {
		return func(byte) int {
			if len(order) == 0 {
				return -1
			}
			next := order[0]
			order = order[1:]
			return next
		}
	}
	c.tower("2026-09-07", turn(aurora))
	c.tower("2026-09-08", turn(aurora, boreal))
	c.tower("2026-09-09", turn(boreal, aurora))
	c.tower("2026-09-10", turn(boreal, cometa))
	c.tower("2026-09-11", turn())
	if fame(aurora) != 200 || fame(boreal) != 100 || fame(cometa) != 100 {
		t.Fatalf("tower fame is %d, %d and %d", fame(aurora), fame(boreal), fame(cometa))
	}

	c.day("2026-09-12", "10:00:00")
	for _, bid := range []struct {
		player, city int
		amount       uint32
		want         bool
	}{
		{aurora, 0, 60, true}, {boreal, 0, 80, true}, {aurora, 0, 100, true}, // Aurora leads Armia
		{boreal, 0, 70, false}, {boreal, 0, 101, false}, {boreal, 1, 20, true}, // Boreal leads Azran
		{aurora + 1, 2, 10, false}, {cometa, 2, 100, true}, {aurora, 2, 100, true}, // the first keeps the tie
	} {
		if got := c.bid(bid.player, bid.city, bid.amount); got != bid.want {
			t.Fatalf("bid %+v accepted=%t", bid, got)
		}
	}
	c.requireChallengers()
	if s := c.wars().Cities.Territories; s[0].Challenger != id(aurora) || s[1].Challenger != id(boreal) || s[2].Challenger != id(cometa) || s[3].Challenger != 0 {
		t.Fatalf("challengers: %+v", s)
	}
	c.day("2026-09-13", "00:00:01")
	if fame(aurora)+fame(boreal)+fame(cometa) != 0 {
		t.Fatal("the weekly reset kept fame")
	}
	wait := map[int]int{aurora: 0, boreal: 1, cometa: 2}
	at := func(i int) int {
		if city, ok := wait[i]; ok {
			return city
		}
		return -1
	}
	quiet := func(int) bool { return false }
	c.cityWars("2026-09-13", at, quiet)
	c.requireTerritories()
	if s := c.wars(); s.Cities.Territories[0].Owner != id(aurora) || s.Cities.Territories[1].Owner != id(boreal) ||
		s.Cities.Territories[2].Owner != id(cometa) || s.Cities.Territories[3].Owner != 0 || s.Castle.Owner != 0 {
		t.Fatalf("first conquest: %+v", s)
	}

	// Fame of conquest: 50 each. The tower gives 100 to Boreal twice.
	c.tower("2026-09-14", turn(boreal))
	c.tower("2026-09-15", turn(aurora, boreal))
	if fame(aurora) != 50 || fame(boreal) != 250 || fame(cometa) != 50 {
		t.Fatalf("second week fame is %d, %d and %d", fame(aurora), fame(boreal), fame(cometa))
	}
	c.day("2026-09-19", "00:00:01")
	c.bid(boreal, 0, 200)
	c.bid(aurora, 1, 50)
	c.day("2026-09-20", "00:00:01")
	// Boreal attacks Armia with two fighters against one. It leaves Azran.
	wait = map[int]int{aurora: 0, boreal: 0, boreal + 1: 0, aurora + 1: 1}
	c.cityWars("2026-09-20", at, func(second int) bool { return second > 60 })
	c.requireTerritories()
	armia := c.wars().Cities.Territories[0].Owner
	if armia != id(boreal) || c.wars().Cities.Territories[1].Owner != id(aurora) {
		t.Fatalf("the challenge results are %+v", c.wars().Cities.Territories)
	}
	// Each guild gained 50 and lost 50. The castle adds 650 to Boreal.
	castle := fame(boreal)
	if !c.noatum("2026-09-20", boreal) || fame(boreal) != castle+650 || c.wars().Castle.Owner != id(boreal) {
		t.Fatalf("the castle is %+v and the fame %d", c.wars().Castle, fame(boreal))
	}
	// Now the castle belongs to kingdom 8. Its defeat at the tower costs 1000,
	// limited by the balance.
	c.tower("2026-09-21", turn(cometa))
	if fame(boreal) != 0 || fame(cometa) != 100 {
		t.Fatalf("the tower left %d and %d", fame(boreal), fame(cometa))
	}
	after := c.ledger()
	if after["gold"] != before["gold"] || after["treasury"] != 0 {
		t.Fatalf("the wars changed gold: %d to %d", before["gold"], after["gold"])
	}
	c.restart()
	c.requireMembers()
	t.Logf("events: %v", c.audit.counts)
}

// Random weeks with failed writes, lost connections and restarts. The audit
// examines each stored write.
func TestGuildCycleSimulation(t *testing.T) {
	first, seeds := int64(1), 3
	if value, err := strconv.ParseInt(os.Getenv("WYD_GUILD_CYCLE_FIRST_SEED"), 10, 64); err == nil {
		first = value
	}
	if value, err := strconv.Atoi(os.Getenv("WYD_GUILD_CYCLE_SEEDS")); err == nil && value > 0 {
		seeds = value
	}
	for seed := first; seed < first+int64(seeds); seed++ {
		t.Run(fmt.Sprintf("seed=%d", seed), func(t *testing.T) { runGuildCycle(t, seed) })
	}
}

func runGuildCycle(t *testing.T, seed int64) {
	c := newGuildCycle(t, seed, seed%4 != 0)
	for team := range cycleGuilds {
		c.found(team)
	}
	c.requireMembers()
	leader := func() int { return c.rng.Intn(cycleGuilds) * cycleTeam }
	attackers := func(kingdom byte) int {
		if i := c.rng.Intn(cyclePlayers); c.rng.Intn(4) != 0 {
			if guild := c.guildOfPlayer(i); guild != nil && guild.Kingdom != kingdom {
				return i
			}
		}
		return -1
	}
	monday := c.clock.Now()
	date := func(week, day int) string { return monday.AddDate(0, 0, 7*week+day).Format("2006-01-02") }
	for week := range 4 {
		first := c.rng.Intn(3)
		c.tower(date(week, first), attackers)
		c.tower(date(week, first+1+c.rng.Intn(4-first)), attackers)

		c.day(date(week, 5), "09:00:00")
		for range 12 {
			i, city := leader(), c.rng.Intn(4)
			if c.rng.Intn(6) == 0 {
				i++ // not the leader
			}
			most := uint32(50)
			if guild := c.guildOfPlayer(i); guild != nil {
				most = guild.Fame + 20
			}
			c.bid(i, city, uint32(c.rng.Intn(int(most)+1)))
		}
		c.requireChallengers()
		team := -1
		if c.rng.Intn(3) == 0 { // one guild ends after the bids
			team = c.rng.Intn(cycleGuilds)
			for n := range cycleTeam {
				i := team*cycleTeam + n
				c.repeat("the departure", func() bool { return c.guildOfPlayer(i) == nil }, func() { c.say(i, "/leave") })
			}
			c.requireChallengers()
			c.requireMembers()
		}
		sunday := date(week, 6)
		c.day(sunday, "00:00:01")
		quietAfter := c.rng.Intn(1200)
		c.cityWars(sunday, func(i int) int {
			if guild := c.guildOfPlayer(i); guild != nil && c.rng.Intn(5) != 0 {
				var cities []int
				for city, territory := range c.wars().Cities.Territories {
					if territory.Challenger != 0 && (territory.Owner == guild.ID || territory.Challenger == guild.ID) {
						cities = append(cities, city)
					}
				}
				if len(cities) != 0 {
					return cities[c.rng.Intn(len(cities))]
				}
			}
			return c.rng.Intn(5) - 1
		}, func(second int) bool {
			if c.rng.Intn(400) == 0 {
				c.leave(c.rng.Intn(cyclePlayers))
			}
			return second < quietAfter && second%3 == 0
		})
		c.requireTerritories()
		if week%2 == 1 {
			candidate := -1
			if c.rng.Intn(5) != 0 {
				candidate = leader()
			}
			c.noatum(sunday, candidate)
			c.requireTerritories()
		}
		if team >= 0 {
			c.day(date(week, 7), "09:00:00") // recruitment is closed on Sunday
			c.found(team)
		}
		c.requireMembers()
	}
	t.Logf("%d faults, %d restarts, lost %v, events %v", c.hits, c.recoveries, c.lost, c.audit.counts)
}

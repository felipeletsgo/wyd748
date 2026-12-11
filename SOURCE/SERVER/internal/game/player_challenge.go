package game

import (
	"sort"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// MODERNIZACAO_COMPATIVEL: sub_5745D0 selects the rosters and arena.
// sub_573A30 checks survivors every five four-second ticks.
const (
	challengeDuration       = 121 * 4 * time.Second
	challengeScoreInterval  = 20 * time.Second
	challengeHazardInterval = 4 * time.Second
	challengeSpace          = "player-challenge"
	challengeTimerOpcode    = 0x3A1
)

var challengeArena = warRect{142, 4007, 195, 4082}

type challengeSeat struct {
	side int
	id   uint16
	char *model.Char
	x, y uint16
}

type playerChallengeMatch struct {
	seats                         map[*Player]challengeSeat
	endsAt, nextScore, nextHazard time.Time
	names                         [2]string
	mode                          uint32
}

func (w *World) challengeSeat(p *Player) (challengeSeat, bool) {
	if w.playerChallenge == nil || p == nil {
		return challengeSeat{}, false
	}
	seat, ok := w.playerChallenge.seats[p]
	return seat, ok && p.ID == seat.id && p.Char == seat.char
}

func (w *World) challengeAvailable(p *Player) bool {
	return validPlayerMobParticipant(p) && p.Session != nil && !p.Session.IsClosed() && !p.AirMoveActive &&
		!w.criticalPlayerReserved(p) && w.gameplaySpaceForPlayer(p) == "" && !w.isOXMember(p)
}

func (w *World) challengeRoster(leader *Player, mode uint32, guildRoster bool) []*Player {
	members := []*Player{leader}
	appendMember := func(p *Player) {
		if p != leader && w.challengeAvailable(p) {
			members = append(members, p)
		}
	}
	if guildRoster {
		guild, _ := w.guildOf(leader.Char)
		for _, p := range w.playersByID {
			if p != nil {
				g, _ := w.guildOf(p.Char)
				if g != nil && g == guild {
					appendMember(p)
				}
			}
		}
		sort.Slice(members[1:], func(i, j int) bool { return members[i+1].ID < members[j+1].ID })
	} else if mode != 0 && leader.Party != nil {
		limit := [...]int{1, 5, 10, 100}[mode]
		for _, p := range leader.Party.Members {
			appendMember(p)
			if len(members) == limit {
				break
			}
		}
	}
	return members
}

func challengeRosterRating(players []*Player) uint32 {
	var highest uint32
	for _, p := range players[1:] {
		level := playerLevel(p.Char)
		if p.Char.Equip[0].Index%10 > 5 {
			level = level/100 + 5
		}
		highest = max(highest, min(2, level))
	}
	return highest
}

func (w *World) startPlayerChallenge(target, inviter *Player, mode uint32) string {
	if w.playerChallenge != nil {
		return "_WG_Player_Challenge_Busy"
	}
	if mode > 3 || !w.challengeAvailable(target) || !w.challengeAvailable(inviter) {
		return "_WG_Player_Challenge_No_Longer_Valid"
	}
	a, am := w.guildOf(target.Char)
	b, bm := w.guildOf(inviter.Char)
	if (mode != 0 && a == b && a != nil) || (target.Party != nil && target.Party == inviter.Party) {
		return "_WG_Player_Challenge_Same_Team"
	}
	guildRoster := mode == 3 && am != nil && bm != nil && am.Rank > model.GuildRankMember && bm.Rank > model.GuildRankMember
	teams := [2][]*Player{w.challengeRoster(target, mode, guildRoster), w.challengeRoster(inviter, mode, guildRoster)}
	if (mode == 1 || mode == 2) && challengeRosterRating(teams[0]) != challengeRosterRating(teams[1]) {
		return "_WG_Player_Challenge_Rating_Mismatch"
	}
	now := w.now()
	match := &playerChallengeMatch{
		seats: make(map[*Player]challengeSeat), mode: mode, names: [2]string{target.Char.Name, inviter.Char.Name},
		endsAt: now.Add(challengeDuration), nextScore: now.Add(challengeScoreInterval), nextHazard: now.Add(challengeHazardInterval),
	}
	positions := make(map[[2]uint16]bool)
	landings := make(map[*Player][2]uint16)
	for side, team := range teams {
		for _, p := range team[:min(len(team), 100)] {
			if len(match.seats) == 150 {
				break
			}
			if _, duplicate := match.seats[p]; duplicate {
				return "_WG_Player_Challenge_Same_Team"
			}
			x, y, ok := w.challengeLanding(side, positions)
			if !ok {
				return "_WG_Player_Challenge_Arena_Blocked"
			}
			positions[[2]uint16{x, y}] = true
			landings[p] = [2]uint16{x, y}
			match.seats[p] = challengeSeat{side: side, id: p.ID, char: p.Char, x: p.X, y: p.Y}
		}
	}
	w.playerChallenge = match
	for p, pos := range landings {
		p.X, p.Y = pos[0], pos[1]
	}
	for p := range match.seats {
		p.clearPlayerChallenge()
		w.closeTradeContext(p, "player challenge")
		w.publishChallengeMove(p)
		p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Player_Challenge_Accepted")))
		p.Session.Send(wire.StandardParm(challengeTimerOpcode, 30000, uint32(challengeDuration/time.Second)))
	}
	return ""
}

func (w *World) challengeLanding(side int, used map[[2]uint16]bool) (uint16, uint16, bool) {
	x := [...]uint16{147, 189}[side]
	for r := 0; r <= 20; r++ {
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if max(absInt(dx), absInt(dy)) != r {
					continue
				}
				pos := [2]uint16{uint16(int(x) + dx), uint16(4045 + dy)}
				if !used[pos] && challengeArena.contains(pos[0], pos[1]) &&
					w.terrain.Walkable(pos[0], pos[1]) && w.terrain.PvPZone(pos[0], pos[1]) &&
					!w.positionOccupiedInGameplaySpace(pos[0], pos[1], challengeSpace, nil, nil, nil) {
					return pos[0], pos[1], true
				}
			}
		}
	}
	return 0, 0, false
}

func (w *World) publishChallengeMove(p *Player) {
	// The passive hatchling travels with its owner across the arena boundary.
	w.removePlayerSummonsExcept(p.ID, w.findCriaPet(p.ID))
	clearPublishedPlayerMove(p)
	clearAirMove(p)
	w.refreshPlayerWarpVisibility(p)
	w.publishPlayerWarp(p)
}

func (w *World) challengePvP(a, b *Player) (allowed, handled bool) {
	as, aOK := w.challengeSeat(a)
	bs, bOK := w.challengeSeat(b)
	return aOK && bOK && as.side != bs.side && w.now().Before(w.playerChallenge.endsAt) &&
		challengeArena.contains(a.X, a.Y) && challengeArena.contains(b.X, b.Y), aOK || bOK
}

func (w *World) challengeStepAllowed(p *Player, x, y uint16) bool {
	_, playing := w.challengeSeat(p)
	return !playing || challengeArena.contains(x, y)
}

func (w *World) syncPublicPosition(p *Player) {
	if _, playing := w.challengeSeat(p); !playing {
		p.Char.X, p.Char.Y = p.X, p.Y
	}
}

func (w *World) leavePlayerChallenge(p *Player, returnToOrigin bool) {
	seat, ok := w.challengeSeat(p)
	if !ok {
		return
	}
	delete(w.playerChallenge.seats, p)
	if p.Session != nil && !p.Session.IsClosed() {
		p.Session.Send(wire.StandardParm(challengeTimerOpcode, 30000, 0))
	}
	if returnToOrigin {
		if !p.InWorld || p.Session == nil || p.Session.IsClosed() {
			return
		}
		x, y, ok := w.resolvePlayerTeleportDestination(p, seat.x, seat.y)
		if !ok {
			_, x, y = w.recallSpawn(p.Char)
			x, y = w.findFreePlayerPosition(x, y, 3, p)
		}
		p.X, p.Y = x, y
		w.syncPublicPosition(p)
		if playerCurHP(p.Char) == 0 {
			setPlayerCurHP(p.Char, min(200, playerMaxHP(p.Char)))
			p.DeadAt = time.Time{}
			w.syncPlayerVitals(p)
		}
		w.publishChallengeMove(p)
	}
}

func (w *World) tickPlayerChallenge(now time.Time) {
	m := w.playerChallenge
	if m == nil {
		return
	}
	if !now.Before(m.nextHazard) && now.Before(m.endsAt) {
		m.nextHazard = now.Add(challengeHazardInterval)
		w.pulseChallengeArena(m, now)
	}
	if now.Before(m.nextScore) && now.Before(m.endsAt) {
		return
	}
	m.nextScore = now.Add(challengeScoreInterval)
	var scores [2]uint64
	var active [2]bool
	for p, seat := range m.seats {
		if _, ok := w.challengeSeat(p); ok && validPlayerMobParticipant(p) && !p.Session.IsClosed() && challengeArena.contains(p.X, p.Y) {
			active[seat.side] = true
			weight := uint32(1)
			if m.mode != 0 {
				weight = playerLevel(p.Char)
			}
			scores[seat.side] += uint64(weight)
		}
	}
	if active[0] && active[1] && now.Before(m.endsAt) {
		return
	}
	for p := range m.seats {
		// Let any admitted account mutation finish before changing its live image.
		if w.criticalPlayerReserved(p) && p.Session != nil && !p.Session.IsClosed() {
			return
		}
	}
	for p := range m.seats {
		if p.Session != nil && !p.Session.IsClosed() {
			if scores[0] == scores[1] {
				p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Player_Challenge_Draw")))
			} else {
				winner := 0
				if scores[1] > scores[0] {
					winner = 1
				}
				p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Player_Challenge_Winner", m.names[winner])))
			}
		}
		w.leavePlayerChallenge(p, true)
	}
	w.playerChallenge = nil
}

func (w *World) pulseChallengeArena(m *playerChallengeMatch, now time.Time) {
	lo, hi := uint16(4042), uint16(4046)
	remaining := m.endsAt.Sub(now)
	if remaining >= 120*challengeHazardInterval {
		lo, hi = 4019, 4070
	} else if remaining >= 60*challengeHazardInterval {
		lo, hi = 4034, 4055
	}
	for p := range m.seats {
		if _, ok := w.challengeSeat(p); !ok || p.Session == nil || p.Session.IsClosed() {
			continue
		}
		p.Session.Send(wire.EnvironmentEffect([4]uint16{challengeArena.x1, challengeArena.y1, challengeArena.x2, lo}, 32))
		p.Session.Send(wire.EnvironmentEffect([4]uint16{challengeArena.x1, hi, challengeArena.x2, challengeArena.y2}, 32))
		hp := playerCurHP(p.Char)
		if hp > 1000 && (p.Y <= lo || p.Y >= hi) && !w.criticalPlayerReserved(p) {
			hp -= min(hp-1000, playerMaxHP(p.Char)/4)
			setPlayerCurHP(p.Char, hp)
			w.syncPlayerVitals(p)
		}
	}
}

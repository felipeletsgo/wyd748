package game

import (
	"maps"
	"sort"
	"strings"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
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

// Keep one accepted invitation while its required output drains. The
// original expiry and seat identities bound all retries.
type challengeDecision struct {
	target, inviter       *Player
	mode                  uint32
	deadline              time.Time
	seats                 map[*Player]challengeSeat
	waitFor               *net.Session
	prefix, frames, bytes int
}

type challengeSeat struct {
	session *net.Session
	side    int
	id      uint16
	char    *model.Char
	x, y    uint16
}

type playerChallengeMatch struct {
	terminal                      bool
	scores                        [2]uint64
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

func (w *World) currentChallengeMember(p *Player, name string) bool {
	return p != nil && p.InWorld && p.Char != nil && w.playersByID[p.ID] == p &&
		w.players[p.Session] == p && strings.EqualFold(p.Char.Name, name)
}

func (w *World) challengeRoster(leader *Player, mode uint32, guild *model.Guild) []*Player {
	members := []*Player{leader}
	appendMember := func(p *Player) {
		if p != leader && w.challengeAvailable(p) {
			members = append(members, p)
		}
	}
	if guild != nil {
		// Repair missing entries at most once per roster, including offline names.
		repaired := false
		for i := range guild.Members {
			m := &guild.Members[i]
			key := normalizeCharacterNameKey(m.Character)
			p := w.playersByName[key]
			if !w.currentChallengeMember(p, m.Character) && !repaired {
				repaired = true
				if w.playersByName == nil {
					w.playersByName = make(map[string]*Player)
				}
				for _, candidate := range w.playersByID {
					if candidate != nil && candidate.Char != nil && w.currentChallengeMember(candidate, candidate.Char.Name) {
						w.playersByName[normalizeCharacterNameKey(candidate.Char.Name)] = candidate
					}
				}
				p = w.playersByName[key]
			}
			if w.currentChallengeMember(p, m.Character) {
				appendMember(p)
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

func challengeQuota(own, other int) int { return min(own, 100, 150-min(75, other)) }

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

func (w *World) startPlayerChallenge(decision *challengeDecision) string {
	target, inviter, mode := decision.target, decision.inviter, decision.mode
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
	if !guildRoster {
		a, b = nil, nil
	}
	teams := [2][]*Player{w.challengeRoster(target, mode, a), w.challengeRoster(inviter, mode, b)}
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
		// Reserve half for each side before redistributing unused seats.
		limit := challengeQuota(len(team), len(teams[1-side]))
		for _, p := range team[:limit] {
			if _, duplicate := match.seats[p]; duplicate {
				return "_WG_Player_Challenge_Same_Team"
			}
			x, y, ok := w.challengeLanding(side, positions)
			if !ok {
				return "_WG_Player_Challenge_Arena_Blocked"
			}
			positions[[2]uint16{x, y}] = true
			landings[p] = [2]uint16{x, y}
			match.seats[p] = challengeSeat{session: p.Session, side: side, id: p.ID, char: p.Char, x: p.X, y: p.Y}
		}
	}
	if decision.seats != nil && !maps.Equal(decision.seats, match.seats) {
		return "_WG_Player_Challenge_No_Longer_Valid"
	}
	if blocked, prefix, frames, bytes := w.challengeQueueBlocker(match); blocked != nil {
		if w.waitingChallenge != nil || !now.Before(decision.deadline) {
			return "_WG_Player_Challenge_Busy"
		}
		decision.seats = match.seats
		decision.waitFor, decision.prefix, decision.frames, decision.bytes = blocked, prefix, frames, bytes
		w.waitingChallenge = decision
		return ""
	}
	w.playerChallenge = match
	encounter := nextChallengeID.Add(1)
	for p, pos := range landings {
		w.changeChallengeEncounter(p, encounter)
		p.X, p.Y = pos[0], pos[1]
	}
	travelers := make([]*Player, 0, len(match.seats))
	for p := range match.seats {
		p.clearPlayerChallenge()
		w.closeTradeContext(p, "player challenge")
		w.prepareChallengeMove(p)
		travelers = append(travelers, p)
	}
	w.publishPlayerWarps(travelers)
	for _, p := range travelers {
		p.Session.SendTransition(wire.MessagePanel(w.msgFor(p, "_WG_Player_Challenge_Accepted")))
		p.Session.SendTransition(wire.StandardParm(challengeTimerOpcode, 30000, uint32(challengeDuration/time.Second)))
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

func (w *World) changeChallengeEncounter(p *Player, id uint64) {
	p.challengeEncounter = id
	changed := false
	for i := range p.Char.Affects {
		effect := &p.Char.Affects[i]
		if affectHasPlayerOwner(effect) && effect.ChallengeID != id {
			*effect = model.Affect{}
			changed = true
		}
	}
	if changed {
		w.recalcPlayer(p.Char)
	}
}

// Budget the old view and every co-arrival before assigning the arena.
func (w *World) challengeQueueBlocker(match *playerChallengeMatch) (*net.Session, int, int, int) {
	const removal, warp = 16, 52
	retiring := make(map[uint16]struct{}, len(match.seats))
	type closure struct{ frames, bytes int }
	trades := make(map[*Player]closure)
	for p := range match.seats {
		retiring[p.ID] = struct{}{}
		if trade := p.Trade; trade != nil {
			// Trade state and CloseTrade precede the first retirement.
			trades[p] = closure{2, 772 + 12}
			if peer := w.activeTradeOpponent(p); peer != nil {
				trades[peer] = trades[p]
			} else if peer := w.players[trade.invitation.session]; peer != nil && peer.incomingTrade == trade {
				trades[peer] = closure{1, 772}
			}
		}
	}
	for p := range match.seats {
		close := trades[p]
		// The acceptance panel and timer require 108 and 16 bytes.
		frames, bytes := close.frames+len(p.Visible)+len(match.seats)+2, close.bytes+len(p.Visible)*removal+len(match.seats)*warp+124
		if p.BrowsingGhostShopID != 0 {
			frames++
			bytes += 24
		}
		if !p.Session.CanQueueTransitionAfter(close.frames, frames, bytes) {
			return p.Session, close.frames, frames, bytes
		}
	}
	for id, m := range w.summons {
		if m == nil {
			continue
		}
		if _, ok := retiring[m.SummonerID]; ok {
			retiring[id] = struct{}{}
		}
	}
	for _, observer := range w.players {
		if _, moving := match.seats[observer]; moving || observer == nil || !observer.InWorld ||
			observer.Session == nil || observer.Session.IsClosed() {
			continue
		}
		count := 0
		smaller, larger := observer.Visible, retiring
		if len(smaller) > len(larger) {
			smaller, larger = larger, smaller
		}
		for id := range smaller {
			if _, found := larger[id]; found {
				count++
			}
		}
		close := trades[observer]
		frames, bytes := close.frames+count, close.bytes+count*removal
		if frames > 0 && !observer.Session.CanQueueTransitionAfter(close.frames, frames, bytes) {
			return observer.Session, close.frames, frames, bytes
		}
	}
	return nil, 0, 0, 0
}

func (w *World) prepareChallengeMove(p *Player) {
	// The passive hatchling travels with its owner across the arena boundary.
	w.removePlayerSummonsExcept(p.ID, w.findCriaPet(p.ID))
	clearPublishedPlayerMove(p)
	clearAirMove(p)
}

func (w *World) publishChallengeMove(p *Player) {
	w.prepareChallengeMove(p)
	w.refreshPlayerWarpVisibility(p)
	w.publishPlayerWarp(p)
}

func (w *World) challengePvP(a, b *Player) (allowed, handled bool) {
	as, aOK := w.challengeSeat(a)
	bs, bOK := w.challengeSeat(b)
	return aOK && bOK && as.side != bs.side && !w.playerChallenge.terminal && w.now().Before(w.playerChallenge.endsAt) &&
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
	var x, y uint16
	if returnToOrigin && p.InWorld && p.Session != nil && !p.Session.IsClosed() {
		free := func(x, y uint16) (uint16, uint16, bool) {
			x, y, valid := w.resolvePlayerTeleportDestination(p, x, y)
			return x, y, valid && !w.positionOccupiedInGameplaySpace(x, y, "", nil, p, nil)
		}
		x, y, ok = free(seat.x, seat.y)
		if !ok {
			_, rx, ry := w.recallSpawn(p.Char)
			x, y, ok = free(rx, ry)
		}
		if !ok {
			return
		}
	} else {
		returnToOrigin = false
	}
	delete(w.playerChallenge.seats, p)
	w.changeChallengeEncounter(p, 0)
	if p.Session != nil && !p.Session.IsClosed() {
		p.Session.SendTransition(wire.StandardParm(challengeTimerOpcode, 30000, 0))
	}
	if returnToOrigin {
		p.X, p.Y = x, y
		w.syncPublicPosition(p)
		if playerCurHP(p.Char) == 0 {
			setPlayerCurHP(p.Char, min(200, playerMaxHP(p.Char)))
			p.DeadAt = time.Time{}
			w.syncPlayerVitals(p)
			w.updatePartyMember(p)
		}
		w.publishChallengeMove(p)
	}
}

func (w *World) freezeChallengeResult(now time.Time) {
	m := w.playerChallenge
	if m == nil || m.terminal {
		return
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
	m.scores = scores
	m.terminal = true
}

func (w *World) retryChallengeDecision(now time.Time) {
	d := w.waitingChallenge
	reason := ""
	switch {
	case !now.Before(d.deadline):
		reason = "_WG_Player_Challenge_Expired"
	case w.playerChallenge != nil:
		reason = "_WG_Player_Challenge_Busy"
	case !d.waitFor.IsClosed() && !d.waitFor.CanQueueTransitionAfter(d.prefix, d.frames, d.bytes):
		return
	}
	w.waitingChallenge = nil
	for p, seat := range d.seats {
		if w.players[seat.session] != p || w.playersByID[seat.id] != p || p.Session != seat.session || p.Char != seat.char || p.ID != seat.id ||
			!p.InWorld || p.Session.IsClosed() || p.X != seat.x || p.Y != seat.y {
			reason = "_WG_Player_Challenge_No_Longer_Valid"
			break
		}
	}
	if reason == "" {
		reason = w.startPlayerChallenge(d)
	}
	if reason != "" {
		for _, p := range []*Player{d.target, d.inviter} {
			seat := d.seats[p]
			if w.players[seat.session] == p && p.Char == seat.char && p.Session == seat.session && p.InWorld {
				p.Session.TrySendOptional(0, wire.MessagePanel(w.msgFor(p, reason)))
			}
		}
	}
}

func (w *World) tickPlayerChallenge(now time.Time) {
	if w.waitingChallenge != nil {
		w.retryChallengeDecision(now)
	}
	m := w.playerChallenge
	if m == nil {
		return
	}
	if !m.terminal && !now.Before(m.nextHazard) && now.Before(m.endsAt) {
		m.nextHazard = now.Add(challengeHazardInterval)
		w.pulseChallengeArena(m, now)
	}
	w.freezeChallengeResult(now)
	if !m.terminal {
		return
	}
	// Retire corpses before any warp can replace an immediate removal with a view exit.
	for subject := range m.seats {
		if seat, valid := w.challengeSeat(subject); !valid || !subject.InWorld || subject.Char == nil ||
			subject.Session != seat.session || w.playersByID[subject.ID] != subject || playerCurHP(subject.Char) != 0 {
			continue
		}
		for observer, seat := range m.seats {
			if observer == subject || observer.Session == nil || observer.Session != seat.session ||
				!observer.InWorld || w.players[observer.Session] != observer || !observer.hasVisible(subject.ID) {
				continue
			}
			observer.Session.SendTransition(wire.RemoveMob(subject.ID, 3))
			observer.hide(subject.ID)
		}
	}
	for p := range m.seats {
		if _, valid := w.challengeSeat(p); !valid || p.Session == nil || p.Session.IsClosed() || !p.InWorld || w.players[p.Session] != p {
			delete(m.seats, p)
			continue
		}
		if p.PersistencePoisoned || w.criticalPlayerReserved(p) {
			continue
		}
		w.leavePlayerChallenge(p, true)
		if _, waiting := m.seats[p]; waiting {
			continue
		}
		if m.scores[0] == m.scores[1] {
			p.Session.SendTransition(wire.MessagePanel(w.msgFor(p, "_WG_Player_Challenge_Draw")))
		} else {
			winner := 0
			if m.scores[1] > m.scores[0] {
				winner = 1
			}
			p.Session.SendTransition(wire.MessagePanel(w.msgFor(p, "_WG_Player_Challenge_Winner", m.names[winner])))
		}
	}
	if len(m.seats) == 0 {
		w.playerChallenge = nil
	}
}

func (w *World) pulseChallengeArena(m *playerChallengeMatch, now time.Time) {
	defer w.batchRoster()()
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
			w.updatePartyMember(p)
		}
	}
}

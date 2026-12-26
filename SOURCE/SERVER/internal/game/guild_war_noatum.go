package game

import (
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// MODERNIZACAO_COMPATIVEL: 7.59 calendar and castle state, with 7.48 fixture IDs.
const castleSealInterval = 8 * time.Second

var noatumGates = [...][2]uint16{{1129, 1707}, {1116, 1707}, {1094, 1690}, {1075, 1711}}

func (w *World) noatumStart(now time.Time) (time.Time, bool) {
	hour := w.warConfig.CastleHour
	start := time.Date(now.Year(), now.Month(), now.Day(), int(hour), 0, 0, 0, now.Location())
	// sub_4C4B60: epoch day minus three. ServerIndex is channel minus one.
	week := (start.Unix()/86400 - 3) / 7
	channel := int64(max(w.channel, 1)) - 1
	eligible := hour != 21 || now.Weekday() == time.Sunday && week%2 != channel%2
	return start, eligible && !now.Before(start) && now.Before(start.Add(5*time.Minute))
}

func (w *World) noatumBattleActive(now time.Time) bool {
	if w.guilds == nil || !w.warConfig.Enabled || len(w.npcRoles.NoatumTowers) == 0 {
		return false
	}
	s := w.guilds.Wars.Castle
	return (s.Phase == model.CastleAssault || s.Phase == model.CastleSeal || s.Phase == model.CastleClosing) &&
		!now.Before(s.StartsAt.Add(6*time.Minute)) && now.Before(s.StartsAt.Add(55*time.Minute))
}

func (w *World) commitNoatum(change func(*model.GuildRegistry) error, publish func()) error {
	if w.criticalWrites != nil {
		return w.queueScheduledGuildChange(change, publish)
	}
	if err := w.warCommit(func() error { return change(w.guilds) }); err != nil {
		return err
	}
	publish()
	return nil
}

func (w *World) tickNoatum(now time.Time) error {
	if len(w.npcRoles.NoatumTowers) == 0 {
		return nil
	}
	proposal := *w.guilds
	if changed, err := proposal.AdvanceCastleWar(now); err != nil {
		return err
	} else if changed {
		return w.commitNoatum(func(reg *model.GuildRegistry) error {
			_, err := reg.AdvanceCastleWar(now)
			return err
		}, w.publishNoatumPhase)
	}
	if start, open := w.noatumStart(now); open && proposal.Wars.Castle.Day != start.Format("2006-01-02") {
		return w.commitNoatum(func(reg *model.GuildRegistry) error { return reg.BeginCastleWar(start) }, w.publishNoatumPhase)
	}
	w.syncNoatumActors(now)
	return w.sampleNoatumSeal(now)
}

func (w *World) sendNoatumPhase(p *Player) {
	if p == nil || p.Session == nil || p.Session.IsClosed() || w.guilds == nil || len(w.npcRoles.NoatumTowers) == 0 {
		return
	}
	var phase uint32
	switch w.guilds.Wars.Castle.Phase {
	case model.CastlePreparing:
		phase = 1
	case model.CastleAssault:
		phase = 2
	case model.CastleSeal:
		phase = 3
	case model.CastleClosing:
		phase = 4
	}
	p.Session.Send(wire.StandardParm(0x3AC, 30000, phase))
}

func (w *World) publishNoatumPhase() {
	s := w.guilds.Wars.Castle
	w.noatumEvictions = nil
	switch s.Phase {
	case model.CastlePreparing:
		w.warNotice(w.msg("_WG_Noatum_Preparing"))
	case model.CastleAssault:
		w.warNotice(w.msg("_WG_Noatum_Assault"))
		w.collectNoatumEvictions(s.Owner)
	case model.CastleSeal:
		w.warNotice(w.msg("_WG_Noatum_Seal"))
	case model.CastleClosing:
		w.warNotice(w.msg("_WG_Noatum_Closing"))
	case model.CastleCancelled:
		w.warNotice(w.msg("_WG_Noatum_Cancelled"))
	case model.CastleFinished:
		w.warNotice(w.msg("_WG_Noatum_Finished", w.warGuildName(s.Owner)))
		w.collectNoatumEvictions(s.Owner)
	}
	for _, p := range w.playersByID {
		w.sendNoatumPhase(p)
	}
	w.syncNoatumActors(w.now())
}

func (w *World) syncNoatumActors(now time.Time) {
	active := w.noatumBattleActive(now)
	mask := w.guilds.Wars.Castle.Breaches
	var live uint8
	w.evictNoatumOpponents(now)
	for i, m := range w.noatumActors {
		if m == nil {
			continue
		}
		bit := uint8(1 << i)
		if !active || mask&bit != 0 {
			w.killMobWithoutPlayer(m)
			if m.Dead {
				w.noatumActors[i] = nil
			}
		} else if m.Dead {
			w.noatumActors[i] = nil
		} else {
			live |= bit
		}
	}
	for i, pos := range noatumGates {
		gate := w.noatumGateAt(pos)
		if gate == nil {
			continue
		}
		state := gateOpen
		if active && (i == 3 || mask&(1<<(4+i)) == 0) {
			state = gateClosed
			// Let a player who is on the fixture step out before closing it.
			if gate.State != gateClosed && w.gateOccupied(gate) {
				continue
			}
		}
		w.setFixtureState(gate, state)
		if i < 3 && state == gateClosed && active && (live|mask)&(1<<(4+i)) == 0 {
			if x, y, ok := w.noatumGateActorCell(pos); ok {
				w.spawnNoatumActor(w.npcRoles.NoatumGate, x, y, uint8(5+i))
			}
		}
	}
	if !active {
		w.noatumSeals = nil
		w.noatumNextSeal = time.Time{}
		return
	}
	for i, spawn := range w.npcRoles.NoatumTowers {
		if (live|mask)&(1<<i) == 0 {
			w.spawnNoatumActor(spawn.Template, spawn.X, spawn.Y, uint8(i+1))
		}
	}
}

// noatumGateActorCell returns a free cell in front of a closed gate. The fixture
// raises its own cells, so neither side permits an attack on an actor there.
// Attackers come from the higher X side of each gate.
func (w *World) noatumGateActorCell(pos [2]uint16) (uint16, uint16, bool) {
	for dx := uint16(1); dx <= 3; dx++ {
		for _, y := range [...]uint16{pos[1], pos[1] - 1, pos[1] + 1} {
			if !w.positionOccupiedExcept(pos[0]+dx, y, nil, nil) {
				return pos[0] + dx, y, true
			}
		}
	}
	return 0, 0, false
}

func (w *World) noatumGateAt(pos [2]uint16) *GroundItem {
	for _, g := range w.nearbyGroundItems(pos[0], pos[1], 0) {
		if g.Permanent && g.X == pos[0] && g.Y == pos[1] && (g.Item.Index == 773 || g.Item.Index == 800) {
			return g
		}
	}
	return nil
}

func (w *World) spawnNoatumActor(template string, x, y uint16, role uint8) {
	def := w.npcTemplate(template)
	if def == nil || def.Score == nil || def.Score.MaxHP == 0 || w.positionOccupiedExcept(x, y, nil, nil) {
		return
	}
	id := w.allocMobID()
	if id == 0 {
		return
	}
	m := &Mob{ID: id, Def: noatumActorTemplate(def), X: x, Y: y, HP: def.Score.MaxHP, GenerIndex: -1, noatumActor: role}
	m.Segments[0].X, m.Segments[0].Y = x, y
	w.appendMobInstance(m)
	w.registerMobSpatial(m)
	w.noatumActors[role-1] = m
	w.publishRegisteredMobSpawn(m)
}

func (w *World) collectNoatumEvictions(owner uint16) {
	for _, p := range w.playersByID {
		if !w.isNoatumEvictionOpponent(p, owner) {
			continue
		}
		if w.noatumEvictions == nil {
			w.noatumEvictions = make(map[*Player]time.Time)
		}
		w.noatumEvictions[p] = time.Time{}
	}
}

func (w *World) isNoatumEvictionOpponent(p *Player, owner uint16) bool {
	if p == nil || !p.InWorld || p.Char == nil || p.Account == nil || p.Session == nil || p.Session.IsClosed() ||
		w.playersByID[p.ID] != p || !noatumArena.contains(p.X, p.Y) || w.gameplaySpaceForPlayer(p) != "" {
		return false
	}
	guild, _ := w.guildOf(p.Char)
	if guild == nil {
		return owner != 0
	}
	return guild.ID != owner
}

func (w *World) evictNoatumOpponents(now time.Time) {
	owner := w.guilds.Wars.Castle.Owner
	for p, retryAt := range w.noatumEvictions {
		if !w.isNoatumEvictionOpponent(p, owner) {
			delete(w.noatumEvictions, p)
			continue
		}
		if now.Before(retryAt) || w.criticalPlayerReserved(p) {
			continue
		}
		// Queue admission leaves the position inside until acknowledgement.
		// Spatial publication retires the eviction when the player leaves.
		w.noatumEvictions[p] = now.Add(time.Second)
		w.recallPlayer(p, "Noatum war transition")
	}
}

// isNoatumGate reports a gate actor. It takes damage but never fights.
func (m *Mob) isNoatumGate() bool { return m.noatumActor >= 5 }

func noatumActorTemplate(def *model.NPCDef) *model.NPCDef {
	copyDef, score := *def, *def.Score
	copyDef.Score, copyDef.Tipo = &score, model.TipoMonstro
	score.Merchant, score.AttackRun = 0, 0
	return &copyDef
}

func (w *World) noatumTargetAllowed(p *Player, m *Mob) bool {
	if m == nil || m.noatumActor == 0 {
		return true
	}
	if !w.noatumBattleActive(w.now()) || !validPlayerMobParticipant(p) ||
		w.gameplaySpaceForPlayer(p) != "" || !noatumArena.contains(p.X, p.Y) {
		return false
	}
	g := w.warGuildOf(p)
	return g != nil && g.ID != w.guilds.Wars.Castle.Owner
}

func (w *World) defeatNoatumActor(p *Player, m *Mob, applied uint32) {
	m.HP = max(1, applied)
	if !w.noatumTargetAllowed(p, m) || w.criticalGuildReserved() {
		return
	}
	bit := uint8(1 << (m.noatumActor - 1))
	if err := w.commitNoatum(func(reg *model.GuildRegistry) error {
		reg.Wars.Castle.Breaches |= bit
		return nil
	}, func() { w.syncNoatumActors(w.now()) }); err != nil {
		w.sendToMobViewProtocol(m, func(_ *Player) []byte { return wire.MobHpMp(m.ID, m.HP, m.Def.Score.MaxHP, 0, 0) })
	}
}

func (w *World) sampleNoatumSeal(now time.Time) error {
	if !w.noatumBattleActive(now) || now.Before(w.noatumNextSeal) {
		return nil
	}
	w.noatumNextSeal = now.Add(castleSealInterval)
	if w.noatumSeals == nil {
		w.noatumSeals = make(map[*Player]model.CastleSealProgress)
	}
	clustered := w.cluster != nil || len(w.remoteChannels) != 0
	var channel byte
	if clustered {
		channel = w.channel
	}
	for _, p := range w.playersByID {
		if p == nil || p.X != 1046 || p.Y != 1690 || !validPlayerMobParticipant(p) ||
			p.Session == nil || p.Session.IsClosed() || w.gameplaySpaceForPlayer(p) != "" ||
			clustered && (channel == 0 || p.Char.Citizenship != channel) || hasActiveAffectAt(p.Char, 28, now) {
			delete(w.noatumSeals, p)
			continue
		}
		sample := w.noatumSeals[p]
		complete := sample.ObserveOnChannel(w.guilds, p.Char.Name, p.X, p.Y, channel, now)
		if sample == (model.CastleSealProgress{}) {
			delete(w.noatumSeals, p)
			continue
		}
		w.noatumSeals[p] = sample
		w.sendToPlayerView(p, func() []byte { return wire.StandardParm(0x3AD, p.ID, 1) })
		if complete {
			return w.commitNoatum(func(reg *model.GuildRegistry) error {
				return reg.CaptureCastle(sample, now)
			}, w.publishNoatumPhase)
		}
	}
	return nil
}

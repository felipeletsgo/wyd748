package game

import (
	"log"
	"time"

	"wydgo/internal/model"
)

// Slot zero owns the formation. A reusable network ID does not identify a group.
type generatorFormation struct{ live []*Mob }

func (f *generatorFormation) leaderID() uint16 {
	if f == nil || f.live[0] == nil || f.live[0].Dead {
		return 0
	}
	return f.live[0].ID
}

func (f *generatorFormation) bind(slot int, m *Mob) {
	f.live[slot] = m
	if m != nil {
		m.formation, m.formationSlot = f, slot
	}
	if slot == 0 {
		for _, child := range f.live[1:] {
			if child != nil {
				child.LeaderID = f.leaderID()
			}
		}
	} else if m != nil {
		m.LeaderID = f.leaderID()
	}
}

type generatorRespawn struct {
	mob     *Mob
	readyAt time.Time
}

// Schedule only finalized deaths. Rejected and unsettled kills cannot respawn.
func (w *World) scheduleGeneratorRespawn(g *generState, m *Mob, diedAt time.Time) {
	if g == nil || m == nil || !m.Dead || g.def.RespawnSeconds <= 0 || g.def.MinuteGenerate <= 0 ||
		!g.def.Enabled || m.InstanceID != "" || m.colosseumRetiring || !w.hostileMob(m) || w.generatorReservedForGuildWar(g.def) {
		return
	}
	if m.formation != nil {
		m.formation.bind(m.formationSlot, nil)
	}
	g.respawns = append(g.respawns, generatorRespawn{mob: m,
		readyAt: diedAt.Add(time.Duration(g.def.RespawnSeconds) * time.Second)})
}

func (w *World) tickGeneratorRespawns(g *generState, now time.Time) {
	if len(g.respawns) == 0 || !g.def.Enabled || w.generatorReservedForGuildWar(g.def) || w.generatorBlockedByKefra(g) {
		return
	}
	remaining := g.respawns[:0]
	for _, pending := range g.respawns {
		if now.Before(pending.readyAt) || g.current >= g.def.MaxNumMob {
			remaining = append(remaining, pending)
			continue
		}
		dead := pending.mob
		leaderID := dead.formation.leaderID()
		m := w.spawnGeneratorMob(g, dead.Def, leaderID)
		if m == nil {
			remaining = append(remaining, pending)
			continue
		}
		if dead.formation != nil {
			dead.formation.bind(dead.formationSlot, m)
		}
		w.npcGenerLog.mobs++
	}
	clear(g.respawns[len(remaining):])
	g.respawns = remaining
}

// Share native placement, route scattering, IDs and publication with startup.
func (w *World) spawnGeneratorMob(g *generState, def *model.NPCDef, leaderID uint16) *Mob {
	pos := g.def.Segments[0]
	requestedX, requestedY := w.scatter(pos.X, pos.Y, pos.Range)
	if w.terrain.RequireClientFields && !model.ClientFieldAvailable(requestedX, requestedY) {
		requestedX, requestedY = pos.X, pos.Y
	}
	x, y := w.findFreePosition(requestedX, requestedY, pos.Range)
	if w.positionOccupiedExcept(x, y, nil, nil) {
		if w.npcGenerLogMode == npcGenerLogVerbose {
			log.Printf("NPCGener[%d]: no free spawn for %q near (%d,%d)", g.def.Index, def.Name, requestedX, requestedY)
		}
		return nil
	}
	if x != requestedX || y != requestedY {
		w.npcGenerLog.relocations++
		if w.npcGenerLogMode == npcGenerLogVerbose {
			log.Printf("NPCGener[%d]: spawn %q relocated (%d,%d)->(%d,%d): blocked/occupied terrain",
				g.def.Index, def.Name, requestedX, requestedY, x, y)
		}
	}
	segments := g.def.Segments
	for i := range segments {
		if segments[i].X != 0 && segments[i].Y != 0 {
			segments[i].X, segments[i].Y = w.scatter(segments[i].X, segments[i].Y, segments[i].Range)
			if w.terrain.RequireClientFields && !model.ClientFieldAvailable(segments[i].X, segments[i].Y) {
				segments[i] = g.def.Segments[i]
			}
			segments[i].X, segments[i].Y = w.findWalkablePosition(segments[i].X, segments[i].Y, segments[i].Range)
			if w.terrain.RequireClientFields && !model.ClientFieldAvailable(segments[i].X, segments[i].Y) {
				return nil
			}
		}
	}
	id := w.allocMobID()
	if id == 0 {
		log.Printf("NPCGener[%d]: spawn stopped: mob ID range exhausted", g.def.Index)
		return nil
	}
	m := &Mob{ID: id, Def: def, X: x, Y: y, HP: def.Score.MaxHP, LeaderID: leaderID,
		GenerIndex: g.def.Index, generator: g, Segments: segments, RouteType: g.def.RouteType,
		WaitUntil: w.now().Add(time.Duration(pos.Wait) * time.Second)}
	w.appendMobInstance(m)
	if w.colosseumGenerator(g) && w.colosseum.runMobs != nil {
		w.colosseum.runMobs[m] = struct{}{}
	}
	g.current++
	w.publishMobSpawn(m)
	return m
}

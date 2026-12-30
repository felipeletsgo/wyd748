package game

import (
	"fmt"
	"log"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// Kefra lifecycle, ported from the W2PP TMSrv (MobKilled.cpp, GetFunc.cpp,
// ProcessSecMinTimer.cpp). Killing the Kefra boss marks him defeated, credits
// the killer's guild with 100 fame and announces it. While he stays defeated
// the Hall of Kefra portal leads to Uxmal (W2PP: xv 2364, yv 3924 -> 3250,
// 1703), and his generator does not bring him back. Every Tuesday at 12:00
// (war timezone) he returns and the passage closes again.
//
// His guards, Lich Crunt and Lich Vatama (W2PP KEFRA_MOB_INITIAL..END; names
// from the 7.48 UI/PotalPos.txt), live only while he lives: they respawn at
// once when killed, leave the world when he dies, and return with him.
const (
	kefraBossName   = "Kefra"
	kefraGuildFame  = uint32(100)
	kefraGateX      = 2364
	kefraGateY      = 3924
	kefraResetDay   = time.Tuesday
	kefraResetHour  = 12
	kefraGateClosed = "Kefra still guards the passage."
)

var kefraGuardNames = map[string]bool{"Lich_Crunt": true, "Lich_Vatama": true}

func isKefraGuardDef(def *model.NPCDef) bool {
	return def != nil && kefraGuardNames[def.Name]
}

func isKefraGuard(m *Mob) bool {
	return m != nil && m.InstanceID == "" && isKefraGuardDef(m.Def)
}

func isKefraBoss(m *Mob) bool {
	return m != nil && m.Def != nil && m.Def.Name == kefraBossName && m.InstanceID == ""
}

func (w *World) kefraDefeated() bool {
	return w.guilds != nil && w.guilds.Wars.Kefra.Defeated
}

func (w *World) sendKefraPortalState(p *Player) {
	if p != nil && p.InWorld && p.Session != nil && !p.Session.IsClosed() {
		p.Session.Send(wire.KefraPortalState(w.kefraDefeated()))
	}
}

// Publish the durable world state, including to players outside the hall. A
// later map load must not infer a defeat from whether a boss is in view.
func (w *World) broadcastKefraPortalState() {
	for _, p := range w.players {
		w.sendKefraPortalState(p)
	}
}

func isKefraGate(portal model.Teleport) bool {
	return model.SamePortalAttributeBlock(portal.SourceX, portal.SourceY, kefraGateX, kefraGateY)
}

// generatorBlockedByKefra keeps a defeated Kefra, and his guards, from
// respawning through their NPCGener entries until the weekly reset.
func (w *World) generatorBlockedByKefra(g *generState) bool {
	if g == nil || g.leader == nil || !w.kefraDefeated() {
		return false
	}
	return g.leader.Name == kefraBossName || isKefraGuardDef(g.leader)
}

// removeKefraGuards takes the guards out of the world when Kefra dies. They
// leave without a death: no reward, drop or kill credit.
func (w *World) removeKefraGuards() {
	guards := make([]*Mob, 0, len(kefraGuardNames)*2)
	for _, m := range w.mobs {
		if isKefraGuard(m) && !m.Dead {
			guards = append(guards, m)
		}
	}
	for _, m := range guards {
		m.Dead = true
		w.publishMobRemoval(m)
		if g := w.mobGenerator(m); g != nil && g.current > 0 {
			g.current--
		}
		w.removeMobInstance(m)
	}
}

// respawnKefraGuard brings a killed guard back at once while Kefra lives, as
// W2PP GenerateMob does on its death. The generator counter is already lower.
func (w *World) respawnKefraGuard(m *Mob) {
	if !isKefraGuard(m) || w.kefraDefeated() {
		return
	}
	if g := w.mobGenerator(m); g != nil {
		w.spawnGroup(g)
	}
}

func (w *World) kefraLocation() *time.Location {
	if w.warLocation != nil {
		return w.warLocation
	}
	if w.warConfig.Timezone != "" {
		if location, err := time.LoadLocation(w.warConfig.Timezone); err == nil {
			return location
		}
	}
	return time.Local
}

// kefraResetAt is the first Tuesday 12:00 strictly after the defeat.
func kefraResetAt(defeatedAt time.Time, location *time.Location) time.Time {
	local := defeatedAt.In(location)
	reset := time.Date(local.Year(), local.Month(), local.Day(), kefraResetHour, 0, 0, 0, location)
	reset = reset.AddDate(0, 0, (int(kefraResetDay)-int(reset.Weekday())+7)%7)
	if !reset.After(local) {
		reset = reset.AddDate(0, 0, 7)
	}
	return reset
}

// announceKefraDefeat runs only after the defeat is durable.
func (w *World) announceKefraDefeat(killer *Player, guild *model.Guild) {
	message := "Kefra has been defeated. The way to Uxmal is open."
	if guild != nil {
		message = fmt.Sprintf("Guild %s has defeated Kefra. The way to Uxmal is open.", guild.Name)
	}
	w.removeKefraGuards()
	w.broadcastKefraPortalState()
	w.warNotice(message)
	w.flushWarNotices(w.now())
	log.Printf("kefra: defeated by %q, guild=%d", playerName(killer), w.guilds.Wars.Kefra.Guild)
}

// tickKefra restores Kefra at the weekly reset, also after a restart that
// missed it. His generator spawns him on its next cycle.
func (w *World) tickKefra(now time.Time) {
	if !w.kefraDefeated() {
		return
	}
	if now.Before(kefraResetAt(w.guilds.Wars.Kefra.DefeatedAt, w.kefraLocation())) {
		return
	}
	if err := w.queueScheduledGuildChange(func(guilds *model.GuildRegistry) error {
		guilds.Wars.Kefra = model.KefraState{}
		return nil
	}, func() {
		w.broadcastKefraPortalState()
		log.Printf("kefra: weekly reset, the boss returns")
	}); err != nil {
		log.Printf("kefra weekly reset admission: %v", err)
	}
}

func playerName(p *Player) string {
	if p == nil || p.Char == nil {
		return ""
	}
	return p.Char.Name
}

package game

import (
	"time"
	"wydgo/internal/model"
)

// MODERNIZACAO_COMPATIVEL. The owner records admission separately from preparation.
type cityOpening struct {
	channel byte
	day     string
	start   time.Time
	teams   [4][2]uint16
}

func (w *World) cityRound() cityOpening {
	c := &w.guilds.Wars.Cities
	key := cityOpening{channel: w.channel, day: c.Day, start: c.StartsAt}
	for i, z := range c.Territories {
		key.teams[i] = [2]uint16{z.Owner, z.Challenger}
	}
	return key
}
func (w *World) cityOpened() bool {
	return w.cityWarRunning && w.cityAdmission.day != "" && w.guilds.Wars.Cities.Phase == "battle" && w.cityAdmission == w.cityRound()
}
func (w *World) ackCityOpening(now time.Time) bool {
	c := &w.guilds.Wars.Cities
	if !w.cityWarRunning || c.Phase != "battle" || now.Before(c.StartsAt.Add(6*time.Minute)) || !now.Before(c.StartsAt.Add(31*time.Minute)) {
		return false
	}
	w.cityAdmission = w.cityRound()
	w.cityWarScores = [4]map[uint16]uint64{}
	return true
}

type towerCandidate struct {
	kingdom byte
	claim   model.WarMedalClaim
}
type towerCutoff struct {
	channel      byte
	day          string
	end          time.Time
	participants []towerCandidate
}

func (w *World) captureWarCutoffs(now time.Time) {
	if w.guilds == nil {
		return
	}
	c := &w.guilds.Wars.Cities
	if w.cityWarScores[0] == nil && w.cityWarRunning && !now.Before(c.StartsAt.Add(31*time.Minute)) && w.cityOpened() {
		for i := range w.cityWarScores {
			w.cityWarScores[i] = make(map[uint16]uint64)
		}
		for p, f := range w.cityFighters {
			if !w.cityFighterValid(p, f) {
				continue
			}
			score := uint64(playerLevel(p.Char))
			if !warMortal(p.Char) {
				score += 399
			}
			w.cityWarScores[f.city][f.guild] += score
		}
	}
	s := &w.guilds.Wars.Tower
	if s.Day == "" || s.Finished || s.EndsAt.IsZero() || now.Before(s.EndsAt) {
		return
	}
	t := &w.towerDeadline
	if t.channel == w.channel && t.day == s.Day && t.end.Equal(s.EndsAt) {
		return
	}
	*t = towerCutoff{channel: w.channel, day: s.Day, end: s.EndsAt}
	for _, p := range w.players {
		guild := w.towerRewardGuild(p)
		if guild != nil && (guild.Kingdom == 7 || guild.Kingdom == 8) {
			t.participants = append(t.participants, towerCandidate{guild.Kingdom, model.WarMedalClaim{Account: p.Account.Name, CharacterUID: p.Char.UID}})
		}
	}
}

type scheduledWarNotice struct {
	text  string
	day   string
	until time.Time
	tower bool
}

func (n scheduledWarNotice) valid(w *World, now time.Time) bool {
	if n.until.IsZero() {
		return true
	}
	if w.guilds == nil || !now.Before(n.until) {
		return false
	}
	if n.tower {
		return w.guilds.Wars.Tower.Day == n.day && !w.guilds.Wars.Tower.Finished
	}
	return w.guilds.Wars.Cities.Day == n.day && w.guilds.Wars.Cities.Phase != "finished"
}
func (w *World) timedWarNotice(text string, tower bool, until time.Time) {
	day := w.guilds.Wars.Cities.Day
	if tower {
		day = w.guilds.Wars.Tower.Day
	}
	w.enqueueWarNotice(scheduledWarNotice{text, day, until, tower})
}

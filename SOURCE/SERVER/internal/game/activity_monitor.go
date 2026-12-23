package game

import (
	"encoding/binary"
	"math"
	"time"

	"wydgo/internal/wire"
)

// MODERNIZACAO_COMPATIVEL: bot detection in observation mode (DOCS/server/
// staff-operations.md, "Automation evidence"). The World actor records how a
// session plays in fixed memory. No game rule reads these values.

type activityKind uint8

const (
	activityAttack activityKind = iota
	activitySkill
	activityMove
	activityKinds
)

const (
	activityBuckets      = 32
	activityBucketMillis = 100
	activityLags         = 8
	activityRouteSlots   = 32
	// A longer interval is a break of the rhythm, not a part of it.
	activityRhythmMillis = activityBuckets * activityBucketMillis
	// Halve all counters at this number of actions, so old play loses weight.
	activityWindowActions = 4096
)

// activityRhythm holds the intervals between actions of one kind.
type activityRhythm struct {
	last    int64
	count   uint32
	sum     uint64
	squares uint64
	buckets [activityBuckets]uint16
}

func (r *activityRhythm) add(at int64) int64 {
	interval := at - r.last
	if r.last == 0 || interval < 0 {
		interval = math.MaxInt32
	}
	r.last = at
	if interval < activityRhythmMillis {
		r.count++
		r.sum += uint64(interval)
		r.squares += uint64(interval * interval)
		r.buckets[interval/activityBucketMillis]++
	}
	return interval
}

// activityMonitor has no pointer, map or slice: a copy is a snapshot.
type activityMonitor struct {
	last                     int64 // last action
	runStart, longestRun     int64 // play time without a pause
	active                   int64 // sum of all intervals that are not a pause
	actions                  uint32
	rhythms                  [activityKinds]activityRhythm
	tokens                   [activityLags]uint32 // newest actions
	tokenCount               uint32
	compared                 uint32
	repeats                  [activityLags]uint32 // equal to the action lag+1 before
	routes                   [activityRouteSlots]uint32
	moves, repeatedMoves     uint32
	destination              uint32
	target                   uint16
	combat, walking          uint32
	reachChecked, outOfReach uint32
}

// activityAction is one intention of the client.
type activityAction struct {
	kind        activityKind
	skill       uint8
	target      uint16
	destination uint32 // moves only
	origin      uint32
	walking     bool
	reachKnown  bool
	outOfReach  bool
}

func (a *activityMonitor) observe(at int64, action activityAction) {
	gap := at - a.last
	if a.last == 0 || gap < 0 || gap >= activityPause.Milliseconds() {
		a.runStart = at
	} else {
		a.active += gap
	}
	a.last = at
	a.longestRun = max(a.longestRun, at-a.runStart)
	if action.kind == activityMove {
		// The client repeats the same destination while it walks.
		if action.destination == a.destination {
			return
		}
		a.destination = action.destination
	}
	if a.actions >= activityWindowActions {
		a.halve()
	}
	a.actions++
	interval := a.rhythms[action.kind].add(at)
	token := uint32(action.kind)<<24 | uint32(action.skill)<<16 | uint32(min(interval/200, 63))
	if action.kind == activityMove {
		a.moves++
		// A route joins a start area of 4x4 cells and an exact destination.
		key := (uint64(action.origin)<<32 | uint64(action.destination)) * 0x9E3779B97F4A7C15
		route := uint32(key>>32) | 1
		slot := &a.routes[key>>59]
		if *slot == route {
			a.repeatedMoves++
		}
		*slot = route
		token ^= route << 8
	} else {
		a.combat++
		if action.target == a.target {
			token |= 1 << 15
		}
		a.target = action.target
		if action.walking {
			a.walking++
		}
		if action.reachKnown {
			a.reachChecked++
			if action.outOfReach {
				a.outOfReach++
			}
		}
	}
	if a.tokenCount >= activityLags {
		a.compared++
		for lag := range uint32(activityLags) {
			if a.tokens[(a.tokenCount-1-lag)%activityLags] == token {
				a.repeats[lag]++
			}
		}
	}
	a.tokens[a.tokenCount%activityLags] = token
	a.tokenCount++
}

func (a *activityMonitor) halve() {
	for i := range a.rhythms {
		r := &a.rhythms[i]
		r.count, r.sum, r.squares = 0, r.sum/2, r.squares/2
		for b := range r.buckets {
			r.buckets[b] /= 2
			r.count += uint32(r.buckets[b])
		}
	}
	for i := range a.repeats {
		a.repeats[i] /= 2
	}
	for _, counter := range []*uint32{&a.actions, &a.compared, &a.moves, &a.repeatedMoves,
		&a.combat, &a.walking, &a.reachChecked, &a.outOfReach} {
		*counter /= 2
	}
}

// observeActivity records an attack, a skill or a move at its arrival time.
// It runs after the due movement and before the handler. It returns nothing,
// so the handler cannot depend on it.
func (w *World) observeActivity(p *Player, opcode uint16, pkt []byte, arrived time.Time) {
	var action activityAction
	switch opcode {
	case wire.OpAction:
		if len(pkt) < 28 {
			return
		}
		action.kind = activityMove
		action.destination = binary.LittleEndian.Uint32(pkt[24:28])
	case wire.OpAttackOne, wire.OpAttackMulti, wire.OpAttackTwo:
	default:
		return
	}
	if p == nil || !p.InWorld || p.Char == nil {
		return
	}
	now := w.now()
	if arrived.IsZero() {
		arrived = now
	}
	if action.kind == activityMove {
		action.origin = uint32(p.X/4)<<16 | uint32(p.Y/4)
		p.activity.observe(arrived.UnixMilli(), action)
		return
	}
	req := parseAttackSkill(pkt)
	action.target = req.TargetID
	reach := 0
	if isLearnedClassSkill(p.Char, req.Skill) {
		action.kind, action.skill = activitySkill, uint8(req.Skill)
		skill := w.skills[req.Skill]
		reach = max(attackRange, skillCastRange(p.Char, skill)) + offensiveSkillAreaRadius(p.Char, skill)
	} else {
		reach = w.physicalAttackRange(p.Char)
	}
	if p.MovePublished && len(p.MoveAuthorityRoute) > p.MoveAuthorityStep {
		action.walking = movementStepDeadline(p, len(p.MoveAuthorityRoute)).Sub(now) >= activityWalkMargin
	}
	// The client attacks a few large targets from a longer distance. Skip them.
	if m := w.mobsByID[req.TargetID]; m != nil && !m.Dead && !m.GuildWarTower && m.noatumActor == 0 &&
		!isKefraBoss(m) && w.bossFor(m.ID) == nil {
		action.reachKnown = true
		action.outOfReach = chebyshev(p.X, p.Y, m.X, m.Y) > reach+activityReachMargin
	}
	p.activity.observe(arrived.UnixMilli(), action)
}

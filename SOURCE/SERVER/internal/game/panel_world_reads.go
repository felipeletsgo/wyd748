package game

import (
	"cmp"
	"context"
	"slices"
	"sort"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/model"
)

// MODERNIZACAO_COMPATIVEL: bounded staff reads of live World state. They share
// the overview admission gate (one read at a time), use the spatial index for
// the map and the instance table for instances, and copy values out.

// worldRead admits one read through the overview gate.
func (w *World) worldRead(ctx context.Context, label string, fn func()) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !w.controlPending.CompareAndSwap(false, true) {
		return control.ErrBusy
	}
	return w.queueStaff(ctx, label, fn, func() { w.controlPending.Store(false) })
}

func (w *World) MapSnapshot(ctx context.Context, x, y uint16, radius int) (control.MapSnapshot, error) {
	if radius < 1 || radius > control.MaxMapRadius || int(x) >= model.TerrainWidth || int(y) >= model.TerrainHeight {
		return control.MapSnapshot{}, control.ErrBusy
	}
	var snapshot control.MapSnapshot
	if err := w.worldRead(ctx, "control.map", func() { snapshot = w.mapSnapshot(x, y, radius) }); err != nil {
		return control.MapSnapshot{}, err
	}
	return snapshot, nil
}

// mapCandidates retains earlier cells in spatial order. Only the cell that
// overflows the buffer competes for its remaining positions.
func mapCandidates[T any](cells map[uint32]map[uint16]*T, x, y uint16, radius int, rows []*T, eligible func(*T) bool, compare func(*T, *T) int) ([]*T, bool) {
	cx, cy := int(x)/spatialCellSize, int(y)/spatialCellSize
	cr := radius/spatialCellSize + 1
	for yy := max(0, cy-cr); yy <= cy+cr; yy++ {
		for xx := max(0, cx-cr); xx <= cx+cr; xx++ {
			start := len(rows)
			overflow := false
			for _, v := range cells[uint32(xx)<<16|uint32(yy)] {
				if v == nil || !eligible(v) {
					continue
				}
				if len(rows) < cap(rows) {
					rows = append(rows, v)
					continue
				}
				if start == len(rows) {
					return rows, true
				}
				boundary := rows[start:]
				if !overflow {
					slices.SortFunc(boundary, compare)
					overflow = true
				}
				last := len(boundary) - 1
				if compare(v, boundary[last]) >= 0 {
					continue
				}
				pos, _ := slices.BinarySearchFunc(boundary, v, compare)
				copy(boundary[pos+1:], boundary[pos:last])
				boundary[pos] = v
			}
			if overflow {
				return rows, true
			}
		}
	}
	return rows, false
}

func (w *World) mapSnapshot(x, y uint16, radius int) control.MapSnapshot {
	byPlayer := func(a, b *Player) int {
		if order := cmp.Compare(a.Char.UID, b.Char.UID); order != 0 {
			return order
		}
		return cmp.Compare(a.ID, b.ID)
	}
	byMob := func(a, b *Mob) int { return cmp.Compare(a.ID, b.ID) }
	var playerBuffer [control.MaxMapPlayers]*Player
	var mobBuffer [control.MaxMapMobs]*Mob
	players, cutPlayers := mapCandidates(w.playerCells, x, y, radius, playerBuffer[:0], func(p *Player) bool {
		return p.InWorld && p.Char != nil && p.Account != nil && chebyshev(x, y, p.X, p.Y) <= radius
	}, byPlayer)
	mobs, cutMobs := mapCandidates(w.mobCells, x, y, radius, mobBuffer[:0], func(m *Mob) bool {
		return !m.Dead && m.Def != nil && chebyshev(x, y, m.X, m.Y) <= radius
	}, byMob)
	slices.SortFunc(players, byPlayer)
	slices.SortFunc(mobs, byMob)
	out := control.MapSnapshot{Version: 1, AsOf: w.now().UTC(), X: x, Y: y, Radius: radius, Truncated: cutPlayers || cutMobs,
		Players: make([]control.MapPlayer, 0, len(players)), Mobs: make([]control.MapMob, 0, len(mobs))}
	// Allocate group numbers in final row order. Both lists share one namespace.
	groups := map[string]uint16{}
	group := func(space string) uint16 {
		if space == "" {
			return 0
		}
		if id := groups[space]; id != 0 {
			return id
		}
		id := uint16(len(groups) + 1)
		groups[space] = id
		return id
	}
	for _, p := range players {
		row := control.MapPlayer{Group: group(w.gameplaySpaceForPlayer(p)), UID: p.Char.UID, Name: p.Char.Name, Account: p.Account.Name, X: p.X, Y: p.Y}
		if score := p.Char.RuntimeScore; score != nil {
			row.Level = score.Level
		} else if p.Char.Score != nil {
			row.Level = p.Char.Score.Level
		}
		if p.Session != nil {
			row.SessionID = p.Session.ID
		}
		out.Players = append(out.Players, row)
	}
	for _, m := range mobs {
		row := control.MapMob{Group: group(mobGameplaySpace(m)), ID: m.ID, Name: m.Def.Name, X: m.X, Y: m.Y, HP: m.HP,
			Boss: w.bossFor(m.ID) != nil, NPC: m.Def.Tipo != model.TipoMonstro}
		if m.Def.Score != nil {
			row.MaxHP = m.Def.Score.MaxHP
		}
		out.Mobs = append(out.Mobs, row)
	}
	return out
}

func (w *World) Instances(ctx context.Context) (control.InstancesView, error) {
	var view control.InstancesView
	if err := w.worldRead(ctx, "control.instances", func() { view = w.instancesView() }); err != nil {
		return control.InstancesView{}, err
	}
	return view, nil
}

func optionalTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	utc := t.UTC()
	return &utc
}

func (w *World) instancesView() control.InstancesView {
	view := control.InstancesView{Version: 1, AsOf: w.now().UTC(), Instances: []control.InstanceStatus{}}
	for _, inst := range w.itemInstances {
		if inst == nil {
			continue
		}
		status := control.InstanceStatus{RuntimeID: inst.RuntimeID, ConfigID: inst.Config.ID, Name: inst.Config.Name,
			X: inst.Config.X, Y: inst.Config.Y, AreaRadius: inst.Config.AreaRadius, State: inst.State, Stage: inst.CurrentStage,
			Members: []control.InstanceMember{}, Mobs: len(inst.MobIDs), Remaining: inst.Remaining,
			BossSpawned: inst.BossSpawned, RewardGranted: inst.RewardGranted, MaxPlayers: inst.Config.MaxPlayers,
			CombatEnds: optionalTime(inst.CombatDeadline), TransitionAt: optionalTime(inst.TransitionDeadline),
			QuizEnds: optionalTime(inst.QuizDeadline), ExitAt: optionalTime(inst.ExitDeadline),
			HardDeadline: optionalTime(inst.HardDeadline), ScheduleEnd: optionalTime(inst.ScheduleEnd)}
		for _, id := range inst.MemberIDs {
			name := "(offline)"
			if p := w.playersByID[id]; p != nil && p.Char != nil {
				name = p.Char.Name
			}
			status.Members = append(status.Members, control.InstanceMember{Name: name, Leader: id == inst.LeaderID})
		}
		view.Instances = append(view.Instances, status)
	}
	sort.Slice(view.Instances, func(i, j int) bool { return view.Instances[i].RuntimeID < view.Instances[j].RuntimeID })
	return view
}

// ReservedGenerators returns the enabled NPCGener entries NewWorld skipped
// before the template check, keyed by generator index, with the owning
// feature ("item_instance" or "colosseum"). The set never changes after
// construction, so it is safe to read without the World goroutine.
func (w *World) ReservedGenerators() map[int]string {
	out := make(map[int]string, len(w.reservedGenerators))
	for index, reason := range w.reservedGenerators {
		out[index] = reason
	}
	return out
}

// BootNPCSources exposes restored definitions only during startup, before World runs.
// The caller projects values immediately and retains no character or definition pointers.
func (w *World) BootNPCSources() (byte, []model.NPCDef, map[string]bool) {
	if w.npcDefinitionState == nil {
		return w.channel, w.npcs, nil
	}
	return w.channel, w.npcs, w.npcDefinitionState.spawned
}

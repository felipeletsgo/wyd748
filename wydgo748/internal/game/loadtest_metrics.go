package game

import "expvar"

// Counters apply only to provisioned accounts on servers with test spawns enabled.
// Fixed metric names keep account and session identities out of diagnostics.
var loadtestMetrics = expvar.NewMap("world_loadtest")
var loadtestMoveRejections = expvar.NewMap("world_loadtest_move_rejections")
var loadtestMoveStops = expvar.NewMap("world_loadtest_move_stops")
var loadtestAdmittedSkills = expvar.NewMap("world_loadtest_admitted_skills")

func (w *World) isLoadtestPlayer(p *Player) bool {
	return w.loadtestAccountPrefix != "" && p != nil && p.Account != nil &&
		isLoadtestAccountName(p.Account.Name, w.loadtestAccountPrefix)
}

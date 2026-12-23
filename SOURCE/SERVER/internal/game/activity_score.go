package game

import (
	"cmp"
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"

	"wydgo/internal/control"
)

// All limits of the automation score. These are initial operator values, not
// native game rules. The closed beta must measure them before any use other
// than a staff review.
const (
	activityReviewScore = 60 // staff look at the player; nothing else happens

	// Minimum sample before any score.
	activityMinimumActions = 150
	activityMinimumActive  = 3 * time.Minute
	// Minimum sample of one reason.
	activityMinimumPart = 60

	// A session without an attack, a skill or a move for this time paused.
	activityPause = 2 * time.Minute
	// An attack counts as made while walking when this much of the route remains.
	// The margin covers network delay.
	activityWalkMargin = 750 * time.Millisecond
	// Tiles beyond the server reach before an attack counts as out of reach.
	// The margin covers a mob that walks away.
	activityReachMargin = 4
)

type activityLimit struct {
	code       string
	unit       string
	from, full float64
	points     int
	supporting bool
}

// The automatic combat of the 7.48 client produces every supporting reason:
// it attacks at a fixed interval, keeps or changes the target without a delay,
// returns to one point, and does not need a pause. Their sum must stay below
// activityReviewScore. That client does not attack while it walks, and it
// checks the reach before it attacks. Only these two reasons can cause a review,
// and one of them needs a supporting reason too.
// On 2026-12-22, load-test bots that walked often made 15% to 35% of their
// attacks while walking. Bots that stood still made 0% to 10%, and a model of
// the client with a poor connection made 1%.
var activityLimits = [...]activityLimit{
	{"steady_intervals", "share", 0.60, 0.95, 20, true},
	{"repeated_inputs", "share", 0.50, 0.90, 10, true},
	{"repeated_routes", "share", 0.50, 0.90, 10, true},
	{"no_pause", "hours", 2, 8, 10, true},
	{"attacks_while_walking", "share", 0.10, 0.20, 50, false},
	{"attacks_out_of_reach", "share", 0.10, 0.20, 50, false},
}

func activityShare(part, whole uint32) float64 {
	if whole < activityMinimumPart {
		return 0
	}
	return math.Round(1000*float64(part)/float64(whole)) / 1000
}

// steadyShare is the largest share of intervals in two adjacent buckets.
func (r *activityRhythm) steadyShare() float64 {
	best := uint32(0)
	for i := range activityBuckets - 1 {
		best = max(best, uint32(r.buckets[i])+uint32(r.buckets[i+1]))
	}
	return activityShare(best, r.count)
}

func (r *activityRhythm) view(kind string) control.ActivityRhythm {
	view := control.ActivityRhythm{Kind: kind, Intervals: int(r.count), SteadyShare: r.steadyShare()}
	if r.count == 0 || r.sum == 0 {
		return view
	}
	mean := float64(r.sum) / float64(r.count)
	variance := max(0, float64(r.squares)/float64(r.count)-mean*mean)
	view.MeanMillis = int(math.Round(mean))
	view.Variation = math.Round(1000*math.Sqrt(variance)/mean) / 1000
	return view
}

// evaluate fills the score of row. It reads only the copied values.
func (a *activityMonitor) evaluate(row *control.ActivityPlayer) {
	row.Actions, row.ActiveSeconds = int(a.actions), int(a.active/1000)
	row.State, row.Score = "collecting", 0
	enough := a.actions >= activityMinimumActions && a.active >= activityMinimumActive.Milliseconds()
	if enough {
		row.State = "scored"
	}
	steady, repeats := 0.0, uint32(0)
	row.Rhythms = make([]control.ActivityRhythm, 0, activityKinds)
	for kind, name := range [activityKinds]string{"attack", "skill", "move"} {
		view := a.rhythms[kind].view(name)
		steady = max(steady, view.SteadyShare)
		row.Rhythms = append(row.Rhythms, view)
	}
	for _, count := range a.repeats {
		repeats = max(repeats, count)
	}
	values := [len(activityLimits)]float64{
		steady,
		activityShare(repeats, a.compared),
		activityShare(a.repeatedMoves, a.moves),
		math.Round(float64(a.longestRun)/36_000) / 100,
		activityShare(a.walking, a.combat),
		activityShare(a.outOfReach, a.reachChecked),
	}
	row.Reasons = make([]control.ActivityReason, 0, len(activityLimits))
	for i, limit := range activityLimits {
		points := 0
		if enough {
			part := min(1, max(0, (values[i]-limit.from)/(limit.full-limit.from)))
			points = int(math.Round(part * float64(limit.points)))
		}
		row.Score += points
		row.Reasons = append(row.Reasons, control.ActivityReason{Code: limit.code, Points: points, Maximum: limit.points,
			Value: values[i], Unit: limit.unit, From: limit.from, Full: limit.full, Supporting: limit.supporting})
	}
	row.Score = min(row.Score, 100)
	row.Review = row.Score >= activityReviewScore
}

// activitySample is the copy that leaves the World actor.
type activitySample struct {
	monitor activityMonitor
	row     control.ActivityPlayer
}

// activityPart is the share of one channel process.
type activityPart struct {
	Online    int                      `json:"online"`
	Truncated bool                     `json:"truncated"`
	Players   []control.ActivityPlayer `json:"players"`
}

func (w *World) activitySamples(account string) (samples []activitySample, online int) {
	samples = []activitySample{}
	for _, channel := range w.channelWorlds() {
		if account == "" {
			samples = slices.Grow(samples, len(channel.players))
		}
		for _, p := range channel.players {
			if p == nil || !p.InWorld || p.Char == nil || p.Account == nil {
				continue
			}
			online++
			if account != "" && !strings.EqualFold(p.Account.Name, account) {
				continue
			}
			row := control.ActivityPlayer{UID: p.Char.UID, Name: p.Char.Name, Account: p.Account.Name, Channel: int(channel.channel)}
			if p.Session != nil {
				row.SessionID = p.Session.ID
			}
			samples = append(samples, activitySample{p.activity, row})
		}
	}
	return samples, online
}

// scoreActivity runs outside the World actor.
func scoreActivity(samples []activitySample, online int) activityPart {
	part := activityPart{Online: online, Players: make([]control.ActivityPlayer, 0, len(samples))}
	for i := range samples {
		samples[i].monitor.evaluate(&samples[i].row)
		part.Players = append(part.Players, samples[i].row)
	}
	part.limit()
	return part
}

func (part *activityPart) limit() {
	slices.SortFunc(part.Players, func(a, b control.ActivityPlayer) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(b.Actions, a.Actions), cmp.Compare(a.UID, b.UID))
	})
	if len(part.Players) > control.MaxActivityPlayers {
		part.Players, part.Truncated = part.Players[:control.MaxActivityPlayers], true
	}
}

// Activity returns the automation evidence of all channels.
func (w *World) Activity(ctx context.Context, account string) (control.ActivityView, error) {
	if account != "" && !control.ValidAccountKey(account) {
		return control.ActivityView{}, control.ErrBusy
	}
	var samples []activitySample
	var online int
	if err := w.worldRead(ctx, "control.activity", func() { samples, online = w.activitySamples(account) }); err != nil {
		return control.ActivityView{}, err
	}
	part, partial := scoreActivity(samples, online), false
	if w.remotePeers() > 0 {
		body, _ := json.Marshal(account)
		responded := 0
		for _, reply := range w.staffReadReplies(ctx, outboxStaffActivity, body) {
			var remote activityPart
			if json.Unmarshal(reply.Body, &remote) != nil || remote.Players == nil {
				continue
			}
			responded++
			part.Online += remote.Online
			part.Truncated = part.Truncated || remote.Truncated
			part.Players = append(part.Players, remote.Players...)
		}
		partial = responded < w.remotePeers()
		part.limit()
	}
	return control.ActivityView{Version: 1, AsOf: time.Now().UTC(), ReviewThreshold: activityReviewScore,
		MinimumActions: activityMinimumActions, MinimumActiveSeconds: int(activityMinimumActive / time.Second),
		Online: part.Online, Partial: partial, Truncated: part.Truncated, Players: part.Players}, nil
}

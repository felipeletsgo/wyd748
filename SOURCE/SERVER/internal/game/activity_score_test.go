package game

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"math/rand"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/loadtest"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

// activityPlay sends packets of one simulated client through World.handle.
type activityPlay struct {
	t       testing.TB
	w       *World
	p       *Player
	clock   *fakeClock
	rng     *rand.Rand
	time    time.Time                      // clock of the client
	x, y    uint16                         // position on the client
	latency func(*rand.Rand) time.Duration // one way
}

func newActivityPlay(t *testing.T, seed int64) *activityPlay {
	w, p, clock := trailTestWorld(t)
	p.Session = net.NewTestSession(77, 4096)
	claimPlayers(w)
	w.players = map[*net.Session]*Player{p.Session: p}
	claimPlayers(w)
	effectiveScore(p.Char).AttackRun = 3
	return &activityPlay{t: t, w: w, p: p, clock: clock, rng: rand.New(rand.NewSource(seed)), time: clock.Now(), x: p.X, y: p.Y,
		latency: func(r *rand.Rand) time.Duration {
			return 40*time.Millisecond + time.Duration(r.Intn(25))*time.Millisecond
		}}
}

// activityPacket completes the header, as the client does.
func activityPacket(pkt []byte, at time.Time) []byte {
	binary.LittleEndian.PutUint16(pkt, uint16(len(pkt)))
	binary.LittleEndian.PutUint32(pkt[8:], uint32(at.UnixMilli()))
	return pkt
}

func activityAttackPacket(p *Player, m *Mob, at time.Time) []byte {
	pkt := wire.Build(wire.OpAttackOne, p.ID, 48)
	copy(pkt[12:], physicalAttackPacket(0, m.ID, m.X, m.Y)[12:])
	return activityPacket(pkt, at)
}

func (a *activityPlay) send(pkt []byte) {
	activityPacket(pkt, a.time)
	arrival := a.time.Add(a.latency(a.rng))
	if arrival.After(a.clock.current) { // TCP keeps the order.
		a.clock.current = arrival
	}
	a.w.handle(command{s: a.p.Session, pkt: pkt, queuedAt: a.clock.current})
	for ok := true; ok; {
		_, ok = a.p.Session.DequeuePacketForTest()
	}
}

func (a *activityPlay) attack(m *Mob) {
	a.send(activityAttackPacket(a.p, m, a.time))
}

// move sends a straight route and returns the time that the walk takes.
func (a *activityPlay) move(x, y uint16) time.Duration {
	var route []byte
	for fromX, fromY := a.x, a.y; fromX != x || fromY != y; {
		nextX, nextY := stepToward(fromX, fromY, x, y)
		for code, step := range routeDirections {
			if int(fromX)+step[0] == int(nextX) && int(fromY)+step[1] == int(nextY) {
				route = append(route, code)
			}
		}
		fromX, fromY = nextX, nextY
	}
	if len(route) == 0 {
		return 0
	}
	a.send(wire.PlayerMove(a.p.ID, a.x, a.y, x, y, 3, route))
	a.x, a.y = x, y
	return time.Duration(len(route)) * movementStepInterval(a.p)
}

func (a *activityPlay) row() control.ActivityPlayer {
	samples, _ := a.w.activitySamples("")
	row := scoreActivity(samples, 1).Players[0]
	a.t.Logf("score=%d actions=%d active=%ds rhythms=%+v", row.Score, row.Actions, row.ActiveSeconds, row.Rhythms)
	for _, reason := range row.Reasons {
		a.t.Logf("  %-22s %2d of %d  value=%g", reason.Code, reason.Points, reason.Maximum, reason.Value)
	}
	return row
}

// autoCombat follows TMFieldScene::GameAuto in the cyclic mode: attack at the
// client interval inside the reach, walk to the next target, return to one
// point. No packet leaves the client while it walks.
func (a *activityPlay) autoCombat(duration time.Duration) {
	anchorX, anchorY := a.x, a.y
	spots := [][2]int{{6, 0}, {0, 6}, {-6, 2}, {5, -5}}
	mobs := make([]*Mob, len(spots))
	for i, spot := range spots {
		mobs[i] = trailTestMob(a.w, a.p, spot[0], spot[1], 0)
	}
	frame := func() time.Duration { return time.Duration(a.rng.Intn(17)) * time.Millisecond }
	last := time.Time{}
	for i, end := 0, a.time.Add(duration); a.time.Before(end); i++ {
		m := mobs[i%len(mobs)]
		x, y := a.x, a.y
		for chebyshev(x, y, m.X, m.Y) > 2 {
			x, y = stepToward(x, y, m.X, m.Y)
		}
		a.time = a.time.Add(a.move(x, y) + frame())
		for range 3 + a.rng.Intn(4) {
			if next := last.Add(time.Second); a.time.Before(next) {
				a.time = next
			}
			a.time = a.time.Add(frame())
			last = a.time
			m.HP = 1_000_000
			a.attack(m)
		}
		a.time = a.time.Add(frame())
		if i%len(mobs) == len(mobs)-1 {
			a.time = a.time.Add(a.move(anchorX, anchorY) + frame())
		}
	}
}

// The model uses the two timers of internal/loadtest: an attack at each
// interval and a move ticker of 900 ms, without a relation between them.
func TestLoadtestBotNeedsReview(t *testing.T) {
	a := newActivityPlay(t, 1)
	a.latency = func(r *rand.Rand) time.Duration { return time.Duration(r.Intn(3)) * time.Millisecond }
	effectiveScore(a.p.Char).AttackRun = 2 // speed of a new character
	m := trailTestMob(a.w, a.p, 12, 0, 0)
	start, turn := a.time, 0
	attack, move := start.Add(loadtest.DefaultAttackInterval), start.Add(900*time.Millisecond)
	for a.time.Before(start.Add(4 * time.Minute)) {
		if attack.Before(move) {
			a.time = attack
			attack = attack.Add(loadtest.DefaultAttackInterval + time.Duration(a.rng.Intn(16))*time.Millisecond)
			m.HP = 1_000_000
			a.attack(m)
			continue
		}
		a.time = move
		move = move.Add(900 * time.Millisecond)
		if a.rng.Intn(100) < 50 {
			// The bot walks around the target at a distance of three tiles.
			a.x, a.y = a.p.X, a.p.Y
			goal := func() (uint16, uint16) {
				step := [][2]int{{-1, -1}, {0, -1}, {1, -1}, {-1, 0}, {1, 0}, {-1, 1}, {0, 1}, {1, 1}}[turn%8]
				return uint16(int(m.X) + 3*step[0]), uint16(int(m.Y) + 3*step[1])
			}
			if x, y := goal(); x == a.x && y == a.y {
				turn++
			}
			a.move(goal())
		}
	}
	if row := a.row(); !row.Review || row.State != "scored" {
		t.Fatal("the load-test bot stays below the review score")
	}
}

func TestLegitimatePlayStaysBelowReview(t *testing.T) {
	for _, test := range []struct {
		name string
		play func(*activityPlay)
	}{
		{"held attack for ten minutes", func(a *activityPlay) {
			m := trailTestMob(a.w, a.p, 1, 0, 0)
			for range 600 {
				a.time = a.time.Add(time.Second + time.Duration(a.rng.Intn(17))*time.Millisecond)
				m.HP = 1_000_000
				a.attack(m)
			}
		}},
		{"automatic combat of the client for ten hours", func(a *activityPlay) { a.autoCombat(10 * time.Hour) }},
		{"automatic combat with a poor connection", func(a *activityPlay) {
			a.latency = func(r *rand.Rand) time.Duration {
				if r.Intn(20) == 0 {
					return 400*time.Millisecond + time.Duration(r.Intn(1200))*time.Millisecond
				}
				return 100*time.Millisecond + time.Duration(r.Intn(150))*time.Millisecond
			}
			a.autoCombat(2 * time.Hour)
		}},
		{"irregular player", func(a *activityPlay) {
			var mobs []*Mob
			for i := range 8 {
				mobs = append(mobs, trailTestMob(a.w, a.p, 3+i, a.rng.Intn(15)-7, 0))
			}
			for i := range 200 {
				m := mobs[a.rng.Intn(len(mobs))]
				x, y := uint16(int(m.X)+a.rng.Intn(3)-1), uint16(int(m.Y)+a.rng.Intn(3)-1)
				a.time = a.time.Add(a.move(x, y) + time.Duration(200+a.rng.Intn(1500))*time.Millisecond)
				for range 1 + a.rng.Intn(6) {
					m.HP = 1_000_000
					a.attack(m)
					// People react with a skewed delay.
					a.time = a.time.Add(time.Second + time.Duration(500*math.Exp(a.rng.NormFloat64()*0.7))*time.Millisecond)
				}
				if i%40 == 39 {
					a.time = a.time.Add(3 * time.Minute)
				}
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := newActivityPlay(t, 7)
			test.play(a)
			if row := a.row(); row.State != "scored" || row.Review {
				t.Fatalf("state=%s score=%d", row.State, row.Score)
			}
		})
	}
}

// The client cannot cause a review with its own automatic combat.
func TestSupportingReasonsCannotCauseReview(t *testing.T) {
	supporting, all := 0, 0
	for _, limit := range activityLimits {
		all += limit.points
		if limit.supporting {
			supporting += limit.points
		}
	}
	if supporting >= activityReviewScore || all < 100 {
		t.Fatalf("supporting=%d all=%d review=%d", supporting, all, activityReviewScore)
	}
}

func TestActivityNeedsAMinimumSample(t *testing.T) {
	var a activityMonitor
	evaluate := func() (row control.ActivityPlayer) { a.evaluate(&row); return row }
	at := int64(1_000_000)
	for range activityMinimumActions - 1 {
		at += 2000
		a.observe(at, activityAction{kind: activityAttack, target: 1000, walking: true, reachKnown: true, outOfReach: true})
	}
	if row := evaluate(); row.State != "collecting" || row.Score != 0 || row.Review || len(row.Reasons) != len(activityLimits) {
		t.Fatalf("%+v", row)
	}
	at += 2000
	a.observe(at, activityAction{kind: activityAttack, target: 1000, walking: true})
	if row := evaluate(); row.State != "scored" || row.Score != 100 || !row.Review {
		t.Fatalf("%+v", row)
	}
	if size := reflect.TypeOf(a).Size(); size > 640 {
		t.Fatalf("one session needs %d bytes", size)
	}
	// Many actions in a short time are not enough.
	a = activityMonitor{}
	for range 1000 {
		at += 100
		a.observe(at, activityAction{kind: activityAttack, target: 1000, walking: true})
	}
	if row := evaluate(); row.State != "collecting" || row.Score != 0 {
		t.Fatalf("%+v", row)
	}
}

func TestActivityPauseWindowAndClock(t *testing.T) {
	var a activityMonitor
	at := int64(1_000_000)
	attack := activityAction{kind: activityAttack, target: 1000}
	for range 100 {
		at += 1000
		a.observe(at, attack)
	}
	first := a.longestRun
	a.observe(at+activityPause.Milliseconds(), attack)
	if first != 99_000 || a.longestRun != first || a.active != first || a.runStart == 1_001_000 {
		t.Fatalf("pause: first=%d %+v", first, a)
	}
	a.observe(at, attack) // A clock that moves back starts a new run.
	if a.longestRun != first || a.rhythms[activityAttack].count != 99 {
		t.Fatal("the clock step changed the play time")
	}
	// Old play loses its weight, and all counters stay bounded.
	a = activityMonitor{}
	bad := attack
	bad.walking = true
	for range activityWindowActions {
		at += 1000
		a.observe(at, bad)
	}
	for range 4 * activityWindowActions {
		at += 1000
		a.observe(at, attack)
	}
	r := &a.rhythms[activityAttack]
	if a.actions > activityWindowActions || a.combat > activityWindowActions || r.count > activityWindowActions ||
		activityShare(a.walking, a.combat) > 0.05 || r.view("attack").MeanMillis != 1000 {
		t.Fatalf("actions=%d combat=%d walking=%d rhythm=%+v", a.actions, a.combat, a.walking, r.view("attack"))
	}
	// A repeated destination is one move.
	a = activityMonitor{}
	for range 5 {
		at += 100
		a.observe(at, activityAction{kind: activityMove, destination: 5})
	}
	if a.moves != 1 || a.active != 400 {
		t.Fatalf("moves=%d active=%d", a.moves, a.active)
	}
}

// Observation cannot change the result of a packet.
func TestObservationDoesNotChangeTheGame(t *testing.T) {
	play := func(observe bool) (*Player, *Mob, int) {
		a := newActivityPlay(t, 3)
		m := trailTestMob(a.w, a.p, 2, 0, 0)
		a.w.rng = fixedRNG{value: 1}
		packets := 0
		for i := range 50 {
			a.time = a.time.Add(time.Second)
			a.clock.current = a.time
			if i%5 == 0 {
				pkt := activityPacket(wire.PlayerMove(a.p.ID, a.p.X, a.p.Y, a.p.X, a.p.Y+1, 3, []byte{'8'}), a.time)
				if observe {
					a.w.handle(command{s: a.p.Session, pkt: pkt, queuedAt: a.time})
				} else {
					a.w.advancePlayerMovement(a.p, a.w.now())
					a.w.onMove(a.p.Session, pkt)
				}
				continue
			}
			pkt := activityAttackPacket(a.p, m, a.time)
			if observe {
				a.w.handle(command{s: a.p.Session, pkt: pkt, queuedAt: a.time})
			} else {
				a.w.advancePlayerMovement(a.p, a.w.now())
				a.w.onAttack(a.p.Session, pkt)
			}
		}
		packets = a.p.Session.QueuedPacketsForTest()
		return a.p, m, packets
	}
	p1, m1, n1 := play(true)
	p2, m2, n2 := play(false)
	if p1.activity.actions != 50 || p2.activity.actions != 0 {
		t.Fatalf("actions observed=%d direct=%d", p1.activity.actions, p2.activity.actions)
	}
	if n1 != n2 || p1.X != p2.X || p1.Y != p2.Y || m1.HP != m2.HP || m1.HP == 1_000_000 || !p1.LastAttackAt.Equal(p2.LastAttackAt) ||
		!reflect.DeepEqual(p1.Char, p2.Char) {
		t.Fatalf("packets %d/%d position %d,%d/%d,%d mob %d/%d", n1, n2, p1.X, p1.Y, p2.X, p2.Y, m1.HP, m2.HP)
	}
}

func TestActivityViewCopiesTheWorldState(t *testing.T) {
	a := newActivityPlay(t, 5)
	a.p.Account.Name = "player"
	m := trailTestMob(a.w, a.p, 1, 0, 0)
	a.w.commands = make(chan command, 8)
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() { // The World actor.
		defer close(finished)
		for {
			select {
			case cmd := <-a.w.commands:
				a.w.handle(cmd)
			case <-done:
				return
			default:
				a.time = a.time.Add(time.Second)
				a.attack(m)
			}
		}
	}()
	for _, account := range []string{"", "player", "other"} {
		view, err := a.w.Activity(context.Background(), account)
		want := 1
		if account == "other" {
			want = 0
		}
		if err != nil || view.Version != 1 || view.Online != 1 || view.Partial || len(view.Players) != want ||
			view.ReviewThreshold != activityReviewScore {
			t.Fatalf("%q: %+v %v", account, view, err)
		}
	}
	close(done)
	<-finished
	if _, err := a.w.Activity(context.Background(), "bad name"); err == nil {
		t.Fatal("invalid account accepted")
	}
	a.w.controlPending.Store(true)
	if _, err := a.w.Activity(context.Background(), ""); err != control.ErrBusy {
		t.Fatalf("busy gate: %v", err)
	}
}

func TestActivityMergesChannelProcesses(t *testing.T) {
	outbox := remoteStaffOutbox()
	a := newActivityPlay(t, 5)
	a.w.outbox = outbox
	a.p.Account.Name = "player"
	body, _ := json.Marshal("player")
	a.w.onRemoteStaffRequest(outboxStaffActivity, outboxPayload{Request: "bad-request", ReplyTo: 2, Body: json.RawMessage(`"bad name"`)})
	a.w.onRemoteStaffRequest(outboxStaffActivity, outboxPayload{Request: "activity-request", ReplyTo: 2, Body: body})
	var reply outboxPayload
	var part activityPart
	message := awaitRemoteStaffReply(t, outbox)
	if json.Unmarshal(message.Payload, &reply) != nil || json.Unmarshal(reply.Body, &part) != nil ||
		reply.Request != "activity-request" || part.Online != 1 || len(part.Players) != 1 {
		t.Fatalf("reply %+v part %+v", reply, part)
	}
	for range control.MaxActivityPlayers {
		part.Players = append(part.Players, control.ActivityPlayer{Score: 1})
	}
	part.Players = append(part.Players, control.ActivityPlayer{UID: "top", Score: 90})
	part.limit()
	if !part.Truncated || len(part.Players) != control.MaxActivityPlayers || part.Players[0].UID != "top" {
		t.Fatalf("truncated=%v first=%+v", part.Truncated, part.Players[0])
	}
}

func BenchmarkActivityObserve(b *testing.B) {
	var a activityMonitor
	b.ReportAllocs()
	at := int64(1_000_000)
	for i := range b.N {
		at += 1000
		kind := activityKind(i % 3)
		a.observe(at, activityAction{kind: kind, target: 1000, destination: uint32(i), reachKnown: true})
	}
}

func benchmarkActivityWorld() (*World, *Player, *Mob) {
	p, _ := networkedTestPlayer(1, "Handler", 2100, 2100)
	w := worldWithNetworkedPlayers(p)
	w.mobsByID = map[uint16]*Mob{}
	m := trailTestMob(w, p, 1, 0, 0)
	settleWrites(w)
	w.mobsByID[m.ID] = m
	return w, p, m
}

func BenchmarkActivityPacket(b *testing.B) {
	w, p, m := benchmarkActivityWorld()
	attack := activityAttackPacket(p, m, time.Now())
	move := wire.PlayerMove(p.ID, p.X, p.Y, p.X+3, p.Y, 3, []byte("666"))
	ping := wire.Build(wire.OpPing, p.ID, 12)
	for _, test := range []struct {
		name string
		op   uint16
		pkt  []byte
	}{{"attack", wire.OpAttackOne, attack}, {"move", wire.OpAction, move}, {"other", wire.OpPing, ping}} {
		b.Run(test.name, func(b *testing.B) {
			b.ReportAllocs()
			at := time.Now()
			for i := range b.N {
				at = at.Add(time.Second)
				move[24] = byte(i)
				w.observeActivity(p, test.op, test.pkt, at)
				settleWrites(w)
			}
		})
	}
}

// The first part runs on the World actor, the second part does not.
func BenchmarkActivityView1000(b *testing.B) {
	w, p, _ := benchmarkActivityWorld()
	w.players = map[*net.Session]*Player{}
	for i := range 1000 {
		other, account, char := *p, *p.Account, *p.Char
		char.UID = "" // claimPlayers gives each copy its own identity.
		other.Account, other.Char, other.ID = &account, &char, uint16(i+1)
		other.Session = net.NewTestSession(int64(i+1), 1)
		w.players[other.Session] = &other
	}
	claimPlayers(w)
	b.Run("copy", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			w.activitySamples("")
			settleWrites(w)
		}
	})
	samples, online := w.activitySamples("")
	settleWrites(w)
	b.Run("score", func(b *testing.B) {
		for range b.N {
			scoreActivity(samples, online)
		}
	})
}

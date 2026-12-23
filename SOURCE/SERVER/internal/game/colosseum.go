package game

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

// The Colosseum follows the 7.59 TMSRV scheduler (sub_567780): every day at
// EventHour+1 (N, mortals only), +2 (M, no Celestials) and +3 (A, consumes an
// Elixir_Notice) the steel windows close at minute 5 and waves spawn from
// minute 6 to 15. Project rule: the inner gates open with wave 1 at minute 6;
// minute 17 empties and resets the arena. One transition runs per one-second
// tick, like the native scheduler.
const (
	colosseumElixirItem = 3170
	colosseumExitX      = 2615
	colosseumExitY      = 1727
	steelWindowItem     = 472
	// colosseumElixirSlots is the carry range sub_565F50 scans.
	colosseumElixirSlots = 60
	// colosseumStartWindow is the last minute an hour may still start:
	// wave 1 and the inner gates start at minute 6.
	colosseumStartWindow = 6
	// colosseumIndexBase keeps event generators apart from NPCGener indices.
	colosseumIndexBase = 1 << 20
)

var (
	// colosseumArea bounds the entry filters (sub_565E30/sub_565F50) and the
	// fixtures; the native elixir check stops one row earlier, at 1744.
	colosseumArea       = warRect{2604, 1706, 2651, 1745}
	colosseumElixirArea = warRect{2604, 1706, 2651, 1744}
	// colosseumMoveArea is the movement filter while N or M runs.
	colosseumMoveArea = warRect{2604, 1708, 2648, 1744}
	// colosseumExitArea is emptied to (2615,1727) at minute 17 (sub_566230).
	colosseumExitArea = warRect{2622, 1708, 2651, 1745}
	// colosseumFixtureArea holds the steel windows (x 2603) and inner gates.
	colosseumFixtureArea = warRect{2600, 1706, 2651, 1745}
)

// colosseumWaves lists, per tier, the generator labels of the five waves at
// minutes 6, 9, 11, 13 and 15.
var colosseumWaves = [model.ColosseumTiers][5][]int{
	model.ColosseumTierN: {{5}, {6}, {5, 6}, {6, 7}, {7, 7}},
	model.ColosseumTierM: {{0}, {1}, {0, 1}, {1, 2}, {2, 2}},
	model.ColosseumTierA: {{103}, {104}, {103, 104}, {104, 105}, {106, 105, 105}},
}

type colosseumCreditSettlementKey struct {
	run       uint64
	character string
}

type colosseumPublishedCreditKey struct {
	token     string
	character string
}

type colosseumCreditSettlementState uint8

const (
	colosseumSettlementPending colosseumCreditSettlementState = iota + 1
	colosseumSettlementCommitted
	colosseumSettlementUnknown
)

type colosseumCreditSettlement struct {
	state          colosseumCreditSettlementState
	acknowledgedAt time.Time
	token          string
	writeID        uint64
	player         *Player
	char           *model.Char
}

type colosseumCreditRefund struct {
	charUID string
	token   string
	player  *Player
	char    *model.Char
	writeID uint64
}

type colosseumCreditFinalization struct {
	charUID string
	token   string
	player  *Player
	char    *model.Char
	writeID uint64
}

type colosseumPaidEntry struct {
	player  *Player
	char    *model.Char
	charKey string
}

type colosseumRuntime struct {
	config     model.ColosseumConfig
	generators [model.ColosseumTiers]map[int]*generState
	runMobs    map[*Mob]struct{}
	// stage mirrors the native dword_647378: 0 idle, 1 windows locked, 2..7
	// waves and gates, 8 finished until minute 0..4 of a later event hour.
	stage int
	// filter mirrors dword_61AA114: N and M recall ineligible classes that
	// move inside the arena until the event ends.
	filter             bool
	openingClassChecks map[*Player]*model.Char
	// unpaid holds Colosseum A players whose charge or recall could not run
	// yet (pending critical write) or whose elixir write was rejected.
	unpaid map[*Player]bool
	// paid binds a durable entry credit to the character waiting in this run.
	paid map[*Player]*model.Char
	// runID distinguishes each Colosseum run independently of control revisions.
	runID            uint64
	runToken         string
	runCombatStarted *bool
	decisionID       uint64
	decisionRoster   map[*Player]*model.Char
	// settlements tracks idempotent Tier A credit settlement per character and
	// run before combat opens. Each debit clears ColosseumElixirCredit and sets
	// a durable ColosseumPendingCredit token atomically.
	settlements map[colosseumCreditSettlementKey]*colosseumCreditSettlement
	// inFlightCredits retains pending or unresolved critical credit write IDs
	// per character across runs until committed, rejected, or quarantine-verified.
	inFlightCredits map[string]uint64
	// refunds restores unused credits whose durable pending marker committed
	// before cancellation or departure prevented combat publication.
	refunds map[string]*colosseumCreditRefund
	// finalizations clears durable ColosseumPendingCredit markers via critical
	// persistence after combat actually publishes.
	finalizations map[string]*colosseumCreditFinalization
	// publishedCredits records (token, charKey) pairs that reached
	// published combat in this process so relogin before finalization clears
	// the pending marker instead of issuing a duplicate refund.
	publishedCredits map[colosseumPublishedCreditKey]bool
	// exits survives clock resets until every admitted arena exit commits.
	exits    map[*Player]bool
	endsAt   time.Time
	nextTick time.Time
	// A manual start uses the same timeline relative to startedAt, independent
	// of the wall-clock hour. Day claims and admin receipts are process-local.
	tier       int
	startedAt  time.Time
	claimed    [model.ColosseumTiers]string
	epoch      string
	revision   uint64
	receipts   map[string]colosseumReceipt
	notices    [model.ColosseumTiers]colosseumNoticeState
	countdowns map[*Player]time.Time
}

func WithColosseum(config model.ColosseumConfig, generators model.ColosseumGenerators) WorldOption {
	return func(w *World) {
		c := &colosseumRuntime{config: config}
		for tier, geners := range generators {
			c.generators[tier] = make(map[int]*generState, len(geners))
			for _, g := range geners {
				g.Index = colosseumIndexBase + tier*1000 + g.Label
				c.generators[tier][g.Label] = &generState{def: g, colosseum: true}
			}
		}
		w.colosseum = c
	}
}

// bindColosseumTemplates resolves the event generators once NPC templates are
// known; a missing template fails startup like an NPCGener entry.
func (w *World) bindColosseumTemplates(templates map[string]*model.NPCDef) error {
	if w.colosseum == nil {
		return nil
	}
	for _, gens := range w.colosseum.generators {
		for _, g := range gens {
			g.leader, g.follower = templates[g.def.Leader], templates[g.def.Follower]
			if g.leader == nil {
				g.leader = templates[generName(g.def.Leader)]
			}
			if g.follower == nil {
				g.follower = templates[generName(g.def.Follower)]
			}
			if g.leader == nil || g.follower == nil {
				return fmt.Errorf("colosseum generator %d: missing template (Leader=%q Follower=%q)",
					g.def.Label, g.def.Leader, g.def.Follower)
			}
		}
	}
	return nil
}

// generatorReservedForColosseum drops the base NPCGener arena spawns
// (MinuteGenerate -1 inside the arena): only the event populates it.
func generatorReservedForColosseum(g model.NPCGener) bool {
	start := g.Segments[0]
	return g.MinuteGenerate < 0 && colosseumArea.contains(start.X, start.Y)
}

func (w *World) tickColosseum(now time.Time) {
	c := w.colosseum
	if c == nil {
		return
	}
	if !c.config.Enabled {
		w.clearColosseumCountdowns(now)
		// Stopping new events must not strand a paid player between retries.
		if (len(c.finalizations) > 0 || len(c.refunds) > 0) && !now.Before(c.nextTick) {
			c.nextTick, _ = advanceScheduledBoundary(c.nextTick, now, time.Second)
			w.retryColosseumFinalizations()
			w.retryColosseumRefunds()
		}
		return
	}
	if now.Before(c.nextTick) {
		return
	}
	c.nextTick, _ = advanceScheduledBoundary(c.nextTick, now, time.Second)
	defer w.syncColosseumCountdowns(now)
	w.retryColosseumExits()
	w.retryColosseumRefunds()
	w.retryColosseumFinalizations()
	location, err := w.serverLocation()
	if err != nil {
		log.Printf("colosseum timezone: %v", err)
		return
	}
	local := now.In(location)
	w.tickColosseumNotices(local)
	minute := local.Minute()
	if !c.endsAt.IsZero() && !now.Before(c.endsAt) && c.stage >= 1 && c.stage <= 7 {
		w.finishColosseum()
		c.stage, c.filter, c.unpaid = 8, false, nil
		return
	}
	// The reset window belongs to the event clock, not to a valid tier. After
	// tier A finishes, the next event starts at EventHour+1, so this check must
	// run before the tier guard or stage 8 would survive until the next day.
	if minute < 5 && c.stage == 8 {
		c.stage, c.filter, c.unpaid = 0, false, nil
	}
	tier := c.tier
	if c.stage == 0 || c.stage == 8 {
		tier = local.Hour() - int(c.config.EventHour) - 1
		if tier < 0 || tier >= model.ColosseumTiers || c.claimed[tier] == local.Format("2006-01-02") {
			return
		}
		if c.stage != 0 || minute < 5 {
			return
		}
		if minute > colosseumStartWindow || len(c.exits) != 0 {
			c.stage = 8
			return
		}
		w.startColosseum(tier, time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), 5, 0, 0, location))
		return
	}
	minute = 5 + int(now.Sub(c.startedAt)/time.Minute)
	if c.filter {
		w.retryColosseumOpeningClasses(tier)
		w.enforceColosseumClass(tier, colosseumMoveArea)
	}
	if tier == model.ColosseumTierA && c.stage >= 1 && c.stage <= 7 {
		w.retryColosseumElixir()
	}
	// Persistence delays must not grant unpaid entry or extend the event past
	// its existing end time. Pending exits remain retryable after finalization.
	if minute >= 17 && c.stage >= 1 && c.stage <= 7 {
		w.finishColosseum()
		c.stage, c.filter, c.unpaid = 8, false, nil
		log.Printf("colosseum %c: finished", "NMA"[tier])
		return
	}
	if c.stage == 1 {
		firstWave := c.startedAt.Add(time.Minute)
		if now.Before(firstWave) {
			if tier == model.ColosseumTierA && len(c.unpaid) == 0 {
				if w.settleColosseumCredits() && w.criticalWrites != nil && c.decisionID == 0 && !w.colosseumRosterReady(c) {
					w.decideColosseumCombat(c)
				}
			}
			return
		}
		ready := now.Before(firstWave.Add(time.Second)) && len(c.openingClassChecks) == 0
		if ready && tier == model.ColosseumTierA {
			ready = len(c.unpaid) == 0 && w.colosseumCreditsReady(firstWave) &&
				(w.criticalWrites == nil || c.decisionID == 0 && w.colosseumRosterReady(c))
		}
		if !ready {
			w.colosseumNotice(w.msg("_WG_Colosseum_Entry_Cancelled"))
			w.finishColosseum()
			c.stage, c.filter, c.unpaid = 8, false, nil
			return
		}
		w.openColosseumCombat(tier)
		return
	}
	switch {
	case minute >= 7 && c.stage == 2:
		// Preserve the stage numbers exposed by staff status and countdowns.
		c.stage = 3
	case minute >= 9 && c.stage == 3:
		w.spawnColosseumWave(tier, 1)
		c.stage = 4
	case minute >= 11 && c.stage == 4:
		w.spawnColosseumWave(tier, 2)
		c.stage = 5
	case minute >= 13 && c.stage == 5:
		w.spawnColosseumWave(tier, 3)
		c.stage = 6
	case minute >= 15 && c.stage == 6:
		w.spawnColosseumWave(tier, 4)
		c.stage = 7
	}
}

// MODERNIZACAO_COMPATIVEL: scheduled and staff-triggered runs share all
// admission, persistence, wave and cleanup rules. Starting early consumes
// today's scheduled tier in this process; it is not an extra reward session.
func (w *World) startColosseum(tier int, start time.Time) {
	c := w.colosseum
	c.tier, c.startedAt, c.endsAt = tier, start, start.Add(12*time.Minute)
	c.stage, c.filter, c.unpaid = 1, false, nil
	c.paid, c.settlements = nil, nil
	c.openingClassChecks = nil
	c.claimed[tier] = start.Format("2006-01-02")
	c.revision++
	c.runID++
	c.runToken = fmt.Sprintf("%s:%d", c.ensureEpoch(), c.runID)
	c.decisionID, c.decisionRoster = 0, nil
	c.runCombatStarted = new(bool)
	c.runMobs = make(map[*Mob]struct{})
	for label, previous := range c.generators[tier] {
		c.generators[tier][label] = &generState{def: previous.def, leader: previous.leader, follower: previous.follower, colosseum: true}
	}
	w.setColosseumFixtures(steelWindowItem, gateClosed)
	switch tier {
	case model.ColosseumTierN, model.ColosseumTierM:
		c.filter = true
		c.openingClassChecks = make(map[*Player]*model.Char)
		for _, p := range w.colosseumPlayers(colosseumArea) {
			if colosseumClassRestricted(tier, p.Char) {
				c.openingClassChecks[p] = p.Char
			}
		}
		w.retryColosseumOpeningClasses(tier)
	case model.ColosseumTierA:
		c.unpaid = make(map[*Player]bool)
		for _, p := range w.colosseumPlayers(colosseumElixirArea) {
			if w.colosseumPayerPresent(p) {
				w.chargeColosseumElixir(p)
			}
		}
	}
	log.Printf("colosseum %c: started", "NMA"[tier])
	w.colosseumNotice(w.msg("_WG_Colosseum_Started", "NMA"[tier]))
	w.syncColosseumCountdowns(w.now())
}

// spawnColosseumWave ports sub_566770: each label runs GenerateMob 3..5 times.
func (w *World) spawnColosseumWave(tier, wave int) {
	for _, label := range colosseumWaves[tier][wave] {
		g := w.colosseum.generators[tier][label]
		if g == nil {
			continue
		}
		for i, n := 0, 3+w.intn(3); i < n; i++ {
			w.spawnGroup(g)
		}
	}
	message := w.msg("_WG_Colosseum_Wave_Begun", "NMA"[tier], wave+1)
	if wave == 0 {
		w.colosseumNotice(w.msg("_WG_Colosseum_Combat_Begun", "NMA"[tier]))
	} else {
		for _, p := range w.colosseumPlayers(colosseumArea) {
			if w.gameplaySpaceForPlayer(p) == "" && p.Session != nil && !p.Session.IsClosed() {
				p.Session.Send(wire.MessagePanel(message))
				p.Session.Send(wire.MessageWhisper(0, "[Colosseum]", message, 7))
			}
		}
	}
}

// setColosseumFixtures drives the steel windows (sub_566470) or the inner
// gates (sub_5665F0); both are KEYID 9 fixtures only events change.
func (w *World) setColosseumFixtures(item uint16, state byte) {
	for _, g := range w.nearbyGroundItems(2626, 1726, 26) {
		if g != nil && g.Permanent && g.Item.Index == item && colosseumFixtureArea.contains(g.X, g.Y) {
			w.setFixtureState(g, state)
		}
	}
}

// colosseumPlayers lists live world players inside the rectangle.
func (w *World) colosseumPlayers(area warRect) []*Player {
	var out []*Player
	for _, p := range w.nearbyWorldPlayers(2627, 1726, 30) {
		if w.publicWorldPlayer(p) && area.contains(p.X, p.Y) {
			out = append(out, p)
		}
	}
	return out
}

func colosseumClassRestricted(tier int, ch *model.Char) bool {
	return isCelestialEvolution(ch) || tier == model.ColosseumTierN && isArch(ch)
}

func (w *World) retryColosseumOpeningClasses(tier int) {
	checks := w.colosseum.openingClassChecks
	for p, ch := range checks {
		if !w.publicWorldPlayer(p) || p.Char != ch || !colosseumArea.contains(p.X, p.Y) || !colosseumClassRestricted(tier, p.Char) {
			delete(checks, p)
			continue
		}
		if !w.criticalPlayerReserved(p) && w.recallPlayer(p, "colosseum class") && w.criticalWrites == nil {
			delete(checks, p)
		}
	}
}

// enforceColosseumClass ports sub_565E30: N recalls every Arch or Celestial,
// M recalls Celestials (Is2stClass 2).
func (w *World) enforceColosseumClass(tier int, area warRect) {
	for _, p := range w.colosseumPlayers(area) {
		// A player with a pending write (such as the previous recall) is checked
		// again on the next tick instead of queueing a duplicate recall.
		if w.criticalWrites != nil && w.criticalPlayerReserved(p) {
			continue
		}
		if w.colosseum.openingClassChecks[p] == nil && colosseumClassRestricted(tier, p.Char) {
			w.recallPlayer(p, "colosseum class")
		}
	}
}

// A player uses a saved credit or pays one Elixir Notice. Retry a blocked
// payment or recall until the run ends.
func (w *World) chargeColosseumElixir(p *Player) {
	c := w.colosseum
	c.unpaid[p] = true
	if w.criticalWrites != nil && w.criticalPlayerReserved(p) {
		return
	}
	charKey := colosseumCharacterKey(p, p.Char)
	if c.refunds[charKey] != nil {
		w.retryColosseumRefund(charKey)
		if c.refunds[charKey] != nil {
			return
		}
	}
	if c.finalizations[charKey] != nil {
		w.retryColosseumFinalization(charKey)
		if c.finalizations[charKey] != nil {
			return
		}
	}
	if c.creditBlocked(charKey) {
		return
	}
	if p.Char.ColosseumPendingCredit != "" {
		w.reconcileLiveColosseumPendingCredit(p, p.Char, charKey)
		return
	}
	if p.Char.ColosseumElixirCredit {
		w.admitColosseumCredit(p)
		return
	}
	slots := min(colosseumElixirSlots, model.PlayerCarrySlots)
	for i := 0; i < slots; i++ {
		if p.Char.Inv[i].Index == colosseumElixirItem {
			w.consumeColosseumElixir(p, byte(i))
			return
		}
	}
	if p.Session != nil {
		p.Session.Send(wire.MessagePanel(w.msgFor(p, "_NN_Need_Elixer")))
	}
	if w.recallPlayer(p, "colosseum elixir") && w.criticalWrites == nil {
		delete(c.unpaid, p)
	}
}

// retryColosseumElixir charges unpaid players still inside Colosseum A.
func (w *World) retryColosseumElixir() {
	for p := range w.colosseum.unpaid {
		if !w.colosseumPayerPresent(p) {
			delete(w.colosseum.unpaid, p)
			continue
		}
		w.chargeColosseumElixir(p)
	}
}

func (w *World) colosseumPayerPresent(p *Player) bool {
	return w.publicWorldPlayer(p) && colosseumElixirArea.contains(p.X, p.Y)
}

func (w *World) admitColosseumCredit(p *Player) {
	c := w.colosseum
	if c.paid == nil {
		c.paid = make(map[*Player]*model.Char)
	}
	c.paid[p] = p.Char
	delete(c.unpaid, p)
}

func (w *World) notifyUnusedColosseumCredit(p *Player) {
	if p != nil && p.Session != nil && !p.Session.IsClosed() {
		p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Colosseum_Entry_Credit_Saved")))
	}
}

// Install the debit and credit together. A late acknowledgement can keep
// the durable credit, but cannot change the admission state of another run.
func (w *World) consumeColosseumElixir(p *Player, slot byte) {
	if w.criticalWrites != nil {
		if p == nil || p.Account == nil || p.Char == nil || p.CharSlot < 0 ||
			p.CharSlot >= len(p.Account.Chars) || p.Char != &p.Account.Chars[p.CharSlot] {
			return
		}
		c := w.colosseum
		revision := c.revision
		charKey := colosseumCharacterKey(p, p.Char)
		proposed := accountStateSnapshot(p.Account)
		ch := &proposed.Chars[p.CharSlot]
		consumeOne(&ch.Inv[slot])
		ch.ColosseumElixirCredit = true
		var admitted bool
		var writeID uint64
		id, err := w.queueCriticalAccountWriteID(p, proposed, criticalWrite{}, "colosseum_elixir",
			"The Colosseum entry could not be saved.", func() {
				if c.inFlightCredits[charKey] == writeID {
					delete(c.inFlightCredits, charKey)
				}
				p.Char.Inv[slot] = ch.Inv[slot]
				p.Char.ColosseumElixirCredit = true
				if w.colosseum == c && c.revision == revision && c.unpaid[p] && w.colosseumPayerPresent(p) &&
					(c.endsAt.IsZero() || w.now().Before(c.endsAt)) {
					w.admitColosseumCredit(p)
					admitted = true
				}
			},
			func() {
				resyncUsedItem(p.Session, p, slot)
				if !admitted {
					w.notifyUnusedColosseumCredit(p)
				}
			}, false, criticalAccountMutationHooks{
				reject: func() {
					if c.inFlightCredits[charKey] == writeID {
						delete(c.inFlightCredits, charKey)
					}
				},
				releaseQuarantine: func(string) {
					if c.inFlightCredits[charKey] == writeID {
						delete(c.inFlightCredits, charKey)
					}
				},
			})
		if err == nil {
			writeID = id
			if c.inFlightCredits == nil {
				c.inFlightCredits = make(map[string]uint64)
			}
			c.inFlightCredits[charKey] = id
		}
		return
	}
	before := p.Char.Inv[slot]
	consumeOne(&p.Char.Inv[slot])
	p.Char.ColosseumElixirCredit = true
	if err := w.saveAccount(p.Account); err != nil {
		p.Char.Inv[slot] = before
		p.Char.ColosseumElixirCredit = false
		log.Printf("colosseum elixir save: %v", err)
		return
	}
	w.admitColosseumCredit(p)
	if p.Session != nil {
		resyncUsedItem(p.Session, p, slot)
	}
}

func colosseumAccountCharKey(acc *model.Account, slot int, ch *model.Char) string {
	if ch != nil && ch.UID != "" {
		return "uid:" + ch.UID
	}
	if acc != nil {
		name := ""
		if ch != nil {
			name = ch.Name
		}
		return fmt.Sprintf("slot:%s:%d:%s", accountSessionKey(acc.Name), slot, name)
	}
	return fmt.Sprintf("char:%p", ch)
}

func colosseumCharacterKey(p *Player, ch *model.Char) string {
	if p != nil && p.Account != nil {
		return colosseumAccountCharKey(p.Account, p.CharSlot, ch)
	}
	return colosseumAccountCharKey(nil, -1, ch)
}

func (c *colosseumRuntime) activeRunToken(runID uint64) string {
	if c == nil {
		return ""
	}
	if c.runToken == "" {
		c.runToken = fmt.Sprintf("%s:%d", c.ensureEpoch(), runID)
	}
	return c.runToken
}

func (c *colosseumRuntime) isPublishedCredit(token, charKey string) bool {
	return c != nil && token != "" && charKey != "" && c.publishedCredits[colosseumPublishedCreditKey{
		token:     token,
		character: charKey,
	}]
}

func (c *colosseumRuntime) creditBlocked(charKey string) bool {
	return c != nil && (c.inFlightCredits[charKey] != 0 || c.refunds[charKey] != nil || c.finalizations[charKey] != nil)
}

func (w *World) colosseumPendingCreditWasPublished(token, charKey string) bool {
	for _, world := range w.colosseumCreditWorlds() {
		if world.colosseum != nil && world.colosseum.isPublishedCredit(token, charKey) {
			return true
		}
	}
	return false
}

// ChannelCluster runs its worlds on one owner loop.
func (w *World) colosseumCreditWorlds() []*World {
	if w.cluster != nil && len(w.cluster.worlds) > 0 {
		return w.cluster.worlds
	}
	return []*World{w}
}

func (w *World) reconcileLiveColosseumPendingCredit(p *Player, ch *model.Char, charKey string) {
	c := w.colosseum
	if c == nil || ch == nil || ch.ColosseumPendingCredit == "" {
		return
	}
	token := ch.ColosseumPendingCredit
	if c.isPublishedCredit(token, charKey) {
		w.queueColosseumCreditFinalization(p, ch, charKey, token)
		w.retryColosseumFinalization(charKey)
		return
	}
	w.queueColosseumCreditRefund(p, ch, charKey, token)
	w.retryColosseumRefund(charKey)
}

// reconcileColosseumPendingCreditsOnAdmission durably resolves per-character
// ColosseumPendingCredit markers before login publication. Unpublished markers
// restore ColosseumElixirCredit exactly once; markers whose (token, character)
// already entered published combat in this process are finalized without refund.
func (w *World) reconcileColosseumPendingCreditsOnAdmission(s *net.Session, p *Player, result *loginResult, publishLogin func()) bool {
	if p == nil || p.Account == nil {
		return false
	}
	acc := p.Account
	type pendingSlot struct {
		slot          int
		charKey       string
		token         string
		restoreCredit bool
		prevCredit    bool
	}
	var slots []pendingSlot
	for i := range acc.Chars {
		ch := &acc.Chars[i]
		if ch.Name == "" || ch.ColosseumPendingCredit == "" {
			continue
		}
		charKey := colosseumAccountCharKey(acc, i, ch)
		for _, world := range w.colosseumCreditWorlds() {
			if world.colosseum != nil && world.colosseum.inFlightCredits[charKey] != 0 {
				w.rejectPendingColosseumAdmission(s, p, result)
				return true
			}
		}
		slots = append(slots, pendingSlot{
			slot:          i,
			charKey:       charKey,
			token:         ch.ColosseumPendingCredit,
			restoreCredit: !w.colosseumPendingCreditWasPublished(ch.ColosseumPendingCredit, charKey),
			prevCredit:    ch.ColosseumElixirCredit,
		})
	}
	if len(slots) == 0 {
		return false
	}
	clearInMemory := func() {
		for _, world := range w.colosseumCreditWorlds() {
			c := world.colosseum
			if c == nil {
				continue
			}
			for _, item := range slots {
				if ref := c.refunds[item.charKey]; ref != nil && ref.token == item.token && ref.writeID == 0 {
					delete(c.refunds, item.charKey)
				}
				if fin := c.finalizations[item.charKey]; fin != nil && fin.token == item.token && fin.writeID == 0 {
					delete(c.finalizations, item.charKey)
				}
				delete(c.publishedCredits, colosseumPublishedCreditKey{item.token, item.charKey})
			}
		}
	}
	if w.criticalWrites != nil {
		proposed := accountStateSnapshot(acc)
		for _, item := range slots {
			ch := &proposed.Chars[item.slot]
			if item.restoreCredit {
				ch.ColosseumElixirCredit = true
			}
			ch.ColosseumPendingCredit = ""
		}
		var writeID uint64
		clearInFlight := func() {
			if w.colosseum == nil || writeID == 0 {
				return
			}
			for _, item := range slots {
				if w.colosseum.inFlightCredits[item.charKey] == writeID {
					delete(w.colosseum.inFlightCredits, item.charKey)
				}
			}
		}
		id, err := w.submitCriticalWriteWithRejection(criticalWrite{accounts: []*model.Account{proposed}, economy: economy(model.EconomyReasonColosseum, "credit delivery")}, []*Player{p}, false,
			func(criticalPersistenceResult) error {
				if len(p.Account.Chars) != len(proposed.Chars) {
					return errCriticalPersistenceIdentity
				}
				for i := range proposed.Chars {
					if p.Account.Chars[i].UID != proposed.Chars[i].UID || p.Account.Chars[i].Name != proposed.Chars[i].Name {
						return errCriticalPersistenceIdentity
					}
				}
				for _, item := range slots {
					p.Account.Chars[item.slot].ColosseumElixirCredit = proposed.Chars[item.slot].ColosseumElixirCredit
					p.Account.Chars[item.slot].ColosseumPendingCredit = ""
				}
				clearInFlight()
				clearInMemory()
				return nil
			},
			func(criticalPersistenceResult) error {
				if s.IsClosed() || s.AdmissionRejected() || w.shuttingDown || w.players[s] != p {
					return nil
				}
				publishLogin()
				return nil
			},
			func(res criticalPersistenceResult) error {
				clearInFlight()
				log.Printf("[#%d] colosseum pending credit admission reconciliation rejected for %q: %v",
					s.ID, acc.Name, res.err)
				w.rejectPendingColosseumAdmission(s, p, result)
				return nil
			})
		if err != nil {
			log.Printf("[#%d] colosseum pending credit admission failed for %q: %v", s.ID, acc.Name, err)
			w.rejectPendingColosseumAdmission(s, p, result)
			return true
		}
		writeID = id
		if w.colosseum != nil {
			if w.colosseum.inFlightCredits == nil {
				w.colosseum.inFlightCredits = make(map[string]uint64, len(slots))
			}
			for _, item := range slots {
				w.colosseum.inFlightCredits[item.charKey] = id
			}
		}
		if cont := w.criticalWrites.continuations[id]; cont != nil {
			cont.releaseQuarantine = func(string) {
				clearInFlight()
			}
		}
		return true
	}
	for _, item := range slots {
		ch := &acc.Chars[item.slot]
		if item.restoreCredit {
			ch.ColosseumElixirCredit = true
		}
		ch.ColosseumPendingCredit = ""
	}
	if err := w.saveAccount(acc); err != nil {
		for _, item := range slots {
			ch := &acc.Chars[item.slot]
			ch.ColosseumElixirCredit = item.prevCredit
			ch.ColosseumPendingCredit = item.token
		}
		log.Printf("[#%d] save colosseum pending credit reconciliation for %q: %v", s.ID, acc.Name, err)
		w.rejectPendingColosseumAdmission(s, p, result)
		return true
	}
	clearInMemory()
	return false
}

func (w *World) rejectPendingColosseumAdmission(s *net.Session, p *Player, result *loginResult) {
	if result != nil && result.transfer != nil && w.cluster != nil && w.cluster.transfers[result.transfer.account] == result.transfer {
		delete(w.cluster.transfers, result.transfer.account)
	}
	if w.players[s] == p {
		delete(w.players, s)
	}
	delete(w.criticalDisconnects, s)
	if p != nil && p.Account != nil {
		w.releaseAccountSession(s, p.Account)
	}
	w.releaseAuthenticatedClientSlot(s)
	if !s.IsClosed() && !s.AdmissionRejected() {
		s.Send(wire.MessagePanel(w.msg("_WG_Login_Temporarily_Unavailable_Try_Again_Shortly")))
		time.AfterFunc(300*time.Millisecond, s.Close)
	}
}

func (w *World) colosseumWriteQuarantined(id uint64) bool {
	if id == 0 || w.criticalWrites == nil || w.criticalWrites.queue == nil {
		return false
	}
	if _, ok := w.criticalQuarantine[id]; ok {
		return true
	}
	pending := w.criticalWrites.queue.pending[id]
	return pending != nil && pending.quarantined
}

func sortedColosseumPaid(paid map[*Player]*model.Char) []colosseumPaidEntry {
	entries := make([]colosseumPaidEntry, 0, len(paid))
	for p, ch := range paid {
		entries = append(entries, colosseumPaidEntry{
			player:  p,
			char:    ch,
			charKey: colosseumCharacterKey(p, ch),
		})
	}
	slices.SortFunc(entries, func(a, b colosseumPaidEntry) int {
		if a.charKey < b.charKey {
			return -1
		}
		if a.charKey > b.charKey {
			return 1
		}
		if a.player != nil && b.player != nil {
			if a.player.ID < b.player.ID {
				return -1
			}
			if a.player.ID > b.player.ID {
				return 1
			}
		}
		return 0
	})
	return entries
}

func (w *World) openColosseumCombat(tier int) {
	c := w.colosseum
	if c == nil {
		return
	}
	w.setColosseumFixtures(arenaGateItem, gateOpen)
	w.spawnColosseumWave(tier, 0)
	c.stage = 2
	if tier == model.ColosseumTierA {
		w.completeColosseumCombatStart()
	}
}

func (w *World) colosseumAtomicBatchSupported() bool {
	var st any
	if w.criticalWrites != nil && w.criticalWrites.queue != nil {
		st = w.criticalWrites.queue.store
	} else {
		st = w.store
	}
	if st == nil {
		return false
	}
	if _, ok := st.(criticalAccountStore); ok {
		return true
	}
	_, ok := st.(tradeBatchStore)
	return ok
}

// Keep a single transaction for groups within the store limit. Larger
// groups use independent durable markers and the same publication barrier.
func (w *World) settleColosseumGroup(c *colosseumRuntime, runID uint64, token string, started *bool) bool {
	entries := sortedColosseumPaid(c.paid)
	eligible := make([]colosseumPaidEntry, 0, len(entries))
	seenAccounts := make(map[string]bool, len(entries))
	blocked := false
	for _, entry := range entries {
		p, ch, charKey := entry.player, entry.char, entry.charKey
		if !w.colosseumPayerPresent(p) || p.Char != ch {
			delete(c.paid, p)
			if p != nil && ch != nil && ch.ColosseumElixirCredit {
				w.notifyUnusedColosseumCredit(p)
			}
			continue
		}
		if c.creditBlocked(charKey) {
			blocked = true
			continue
		}
		if !ch.ColosseumElixirCredit {
			delete(c.paid, p)
			w.chargeColosseumElixir(p)
			blocked = true
			continue
		}
		if p == nil || p.Account == nil || p.CharSlot < 0 ||
			p.CharSlot >= len(p.Account.Chars) || p.Char != &p.Account.Chars[p.CharSlot] {
			blocked = true
			continue
		}
		if w.criticalWrites != nil && (w.criticalPlayerReserved(p) || w.criticalTradeReserved(p)) {
			blocked = true
			continue
		}
		accountKey := accountSessionKey(p.Account.Name)
		if accountKey == "" || seenAccounts[accountKey] {
			blocked = true
			continue
		}
		seenAccounts[accountKey] = true
		eligible = append(eligible, entry)
	}
	if blocked || len(c.unpaid) != 0 {
		return false
	}
	if len(eligible) == 0 {
		return true
	}

	accounts := make([]*model.Account, len(eligible))
	players := make([]*Player, len(eligible))
	for i, e := range eligible {
		players[i] = e.player
		accounts[i] = accountStateSnapshot(e.player.Account)
		ch := &accounts[i].Chars[e.player.CharSlot]
		ch.ColosseumElixirCredit = false
		ch.ColosseumPendingCredit = token
	}
	var id uint64
	resolve := func(committed bool) {
		for _, e := range eligible {
			if c.inFlightCredits[e.charKey] == id {
				delete(c.inFlightCredits, e.charKey)
			}
			key := colosseumCreditSettlementKey{run: runID, character: e.charKey}
			if rec := c.settlements[key]; rec != nil && rec.writeID == id {
				if committed {
					rec.state = colosseumSettlementCommitted
					rec.acknowledgedAt = w.now()
				} else {
					delete(c.settlements, key)
				}
			}
		}
	}
	var err error
	id, err = w.submitCriticalWriteWithRejection(criticalWrite{accounts: accounts, economy: economy(model.EconomyReasonColosseum, "settlement")}, players, false,
		func(criticalPersistenceResult) error {
			for _, e := range eligible {
				e.char.ColosseumElixirCredit = false
				e.char.ColosseumPendingCredit = token
			}
			resolve(true)
			return nil
		}, func(criticalPersistenceResult) error {
			if w.colosseum != c || *started {
				return nil
			}
			if c.runID != runID || c.stage != 1 {
				for _, e := range eligible {
					w.queueColosseumCreditRefund(e.player, e.char, e.charKey, token)
				}
				w.retryColosseumRefunds()
			}
			return nil
		}, func(result criticalPersistenceResult) error {
			resolve(false)
			log.Printf("colosseum group rejection: %v", result.err)
			return nil
		})
	if err != nil {
		return false
	}
	if cont := w.criticalWrites.continuations[id]; cont != nil {
		cont.releaseQuarantine = func(status string) { resolve(status == "committed") }
	}
	if c.inFlightCredits == nil {
		c.inFlightCredits = make(map[string]uint64)
	}
	c.settlements = make(map[colosseumCreditSettlementKey]*colosseumCreditSettlement, len(eligible))
	for _, e := range eligible {
		c.inFlightCredits[e.charKey] = id
		c.settlements[colosseumCreditSettlementKey{run: runID, character: e.charKey}] = &colosseumCreditSettlement{state: colosseumSettlementPending, token: token, writeID: id, player: e.player, char: e.char}
	}
	return false
}

func (w *World) colosseumCreditsReady(deadline time.Time) bool {
	c := w.colosseum
	if w.criticalWrites == nil {
		return w.settleColosseumCredits()
	}
	for _, entry := range sortedColosseumPaid(c.paid) {
		if !w.colosseumPayerPresent(entry.player) || entry.player.Char != entry.char {
			continue
		}
		rec := c.settlements[colosseumCreditSettlementKey{run: c.runID, character: entry.charKey}]
		if rec == nil || rec.state != colosseumSettlementCommitted || rec.acknowledgedAt.After(deadline) {
			return false
		}
	}
	return true
}

func (w *World) colosseumRosterReady(c *colosseumRuntime) bool {
	for p, ch := range c.paid {
		if w.colosseumPayerPresent(p) && p.Char == ch && c.decisionRoster[p] != ch {
			return false
		}
	}
	return true
}

// Commit the roster with refundable markers before the first wave tick.
func (w *World) decideColosseumCombat(c *colosseumRuntime) bool {
	run, token := c.runID, c.runToken
	var players []*Player
	var accounts []*model.Account
	var entries []colosseumPaidEntry
	for _, e := range sortedColosseumPaid(c.paid) {
		p, ch := e.player, e.char
		if !w.colosseumPayerPresent(p) || p.Char != ch {
			delete(c.paid, p)
			if ch != nil && ch.ColosseumPendingCredit == token {
				w.queueColosseumCreditRefund(p, ch, e.charKey, token)
			}
			continue
		}
		if token == "" || ch == nil || ch.ColosseumPendingCredit != token || ch.ColosseumElixirCredit || p.Account == nil || p.CharSlot < 0 || p.CharSlot >= len(p.Account.Chars) || ch != &p.Account.Chars[p.CharSlot] || c.creditBlocked(e.charKey) {
			return false
		}
		if w.criticalPlayerReserved(p) || w.criticalTradeReserved(p) {
			return true
		}
		proposal := accountStateSnapshot(p.Account)
		// Keep the run token durable until the gate and first wave exist.
		// A lost decision receipt must still be recoverable at admission.
		accounts = append(accounts, proposal)
		players = append(players, p)
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		return true
	}
	var id uint64
	clearPending := func() {
		if c.decisionID == id {
			c.decisionID = 0
		}
		for _, e := range entries {
			if c.inFlightCredits[e.charKey] == id {
				delete(c.inFlightCredits, e.charKey)
			}
		}
	}
	var err error
	id, err = w.submitCriticalWriteWithRejection(criticalWrite{accounts: accounts, colosseumDecision: true,
		economy: economy(model.EconomyReasonColosseum, "decision")}, players, false,
		func(criticalPersistenceResult) error { return nil },
		func(criticalPersistenceResult) error {
			clearPending()
			if w.colosseum != c || c.runID != run || c.stage != 1 {
				for _, e := range entries {
					w.queueColosseumCreditRefund(e.player, e.char, e.charKey, token)
				}
				w.retryColosseumRefunds()
				return nil
			}
			if w.now().After(c.startedAt.Add(time.Minute)) {
				return nil
			}
			c.decisionRoster = make(map[*Player]*model.Char, len(entries))
			for _, e := range entries {
				if !w.colosseumPayerPresent(e.player) || e.player.Char != e.char {
					delete(c.paid, e.player)
					w.queueColosseumCreditRefund(e.player, e.char, e.charKey, token)
					continue
				}
				c.decisionRoster[e.player] = e.char
			}
			return nil
		}, func(criticalPersistenceResult) error {
			clearPending()
			if c.runID == run && c.stage == 1 {
				w.colosseumNotice(w.msg("_WG_Colosseum_Entry_Cancelled"))
				w.finishColosseum()
				c.stage, c.filter, c.unpaid = 8, false, nil
			}
			return nil
		})
	if err != nil {
		return errors.Is(err, errCriticalPersistenceFull) || errors.Is(err, errCriticalPersistenceBusy)
	}
	c.decisionID = id
	if c.inFlightCredits == nil {
		c.inFlightCredits = make(map[string]uint64)
	}
	for _, e := range entries {
		c.inFlightCredits[e.charKey] = id
	}
	w.criticalWrites.continuations[id].releaseQuarantine = func(string) { clearPending() }
	return true
}

// Prepare refundable debits before the first wave deadline.
func (w *World) settleColosseumCredits() bool {
	c := w.colosseum
	if c == nil {
		return true
	}
	if len(c.paid) == 0 {
		return true
	}
	if c.runCombatStarted == nil {
		c.runCombatStarted = new(bool)
	}
	runID := c.runID
	token := c.activeRunToken(runID)
	combatStarted := c.runCombatStarted
	if w.criticalWrites != nil && len(c.settlements) == 0 && len(c.paid) <= criticalPersistenceMaxAccounts && w.colosseumAtomicBatchSupported() {
		return w.settleColosseumGroup(c, runID, token, combatStarted)
	}
	allReady := true
	queueFull := false
	for _, entry := range sortedColosseumPaid(c.paid) {
		p, ch, charKey := entry.player, entry.char, entry.charKey
		key := colosseumCreditSettlementKey{run: runID, character: charKey}
		rec := c.settlements[key]
		if rec != nil {
			switch rec.state {
			case colosseumSettlementCommitted:
				if !w.colosseumPayerPresent(p) || p.Char != ch {
					delete(c.paid, p)
					if ch != nil && (ch.UID != "" || (p != nil && p.Char == ch)) {
						w.queueColosseumCreditRefund(p, ch, charKey, rec.token)
					}
				}
				continue
			case colosseumSettlementPending:
				if w.colosseumWriteQuarantined(rec.writeID) {
					rec.state = colosseumSettlementUnknown
					if !w.colosseumPayerPresent(p) || p.Char != ch {
						delete(c.paid, p)
					} else {
						allReady = false
					}
					continue
				}
				allReady = false
				continue
			case colosseumSettlementUnknown:
				if !w.colosseumPayerPresent(p) || p.Char != ch {
					delete(c.paid, p)
				} else {
					allReady = false
				}
				continue
			}
		}
		if !w.colosseumPayerPresent(p) || p.Char != ch {
			delete(c.paid, p)
			if p != nil && ch != nil && ch.ColosseumElixirCredit {
				w.notifyUnusedColosseumCredit(p)
			}
			continue
		}
		if c.creditBlocked(charKey) {
			allReady = false
			continue
		}
		if ch.ColosseumPendingCredit != "" {
			w.reconcileLiveColosseumPendingCredit(p, ch, charKey)
			allReady = false
			continue
		}
		if !ch.ColosseumElixirCredit {
			delete(c.paid, p)
			w.chargeColosseumElixir(p)
			allReady = false
			continue
		}
		if queueFull {
			allReady = false
			continue
		}
		committed, full := w.startColosseumCreditSettlement(p, ch, charKey, runID, token, combatStarted)
		if !committed {
			allReady = false
		}
		if full {
			queueFull = true
		}
	}
	return allReady
}

func (w *World) advanceColosseumCreditSettlements(runID uint64, token string, combatStarted *bool) {
	c := w.colosseum
	if c == nil || c.runID != runID || c.stage != 1 || combatStarted == nil || *combatStarted || !w.now().Before(c.startedAt.Add(time.Minute)) {
		return
	}
	for _, entry := range sortedColosseumPaid(c.paid) {
		p, ch, charKey := entry.player, entry.char, entry.charKey
		key := colosseumCreditSettlementKey{run: runID, character: charKey}
		if c.settlements[key] != nil || !w.colosseumPayerPresent(p) || p.Char != ch ||
			c.creditBlocked(charKey) || ch.ColosseumPendingCredit != "" || !ch.ColosseumElixirCredit {
			continue
		}
		_, full := w.startColosseumCreditSettlement(p, ch, charKey, runID, token, combatStarted)
		if full {
			return
		}
	}
}

func (w *World) startColosseumCreditSettlement(p *Player, ch *model.Char, charKey string, runID uint64, token string, combatStarted *bool) (bool, bool) {
	c := w.colosseum
	key := colosseumCreditSettlementKey{run: runID, character: charKey}
	if w.criticalWrites != nil {
		if p == nil || p.Account == nil || p.Char != ch || p.CharSlot < 0 ||
			p.CharSlot >= len(p.Account.Chars) || p.Char != &p.Account.Chars[p.CharSlot] {
			return false, false
		}
		if w.criticalPlayerReserved(p) || w.criticalTradeReserved(p) {
			return false, false
		}
		proposed := accountStateSnapshot(p.Account)
		proposed.Chars[p.CharSlot].ColosseumElixirCredit = false
		proposed.Chars[p.CharSlot].ColosseumPendingCredit = token
		var writeID uint64
		id, err := w.queueCriticalAccountWriteID(p, proposed, criticalWrite{}, "colosseum_credit_settlement", "",
			func() {
				p.Char.ColosseumElixirCredit = false
				p.Char.ColosseumPendingCredit = token
				if c.inFlightCredits[charKey] == writeID {
					delete(c.inFlightCredits, charKey)
				}
				if w.colosseum == c {
					if rec := c.settlements[key]; rec != nil && rec.writeID == writeID {
						rec.state = colosseumSettlementCommitted
						rec.acknowledgedAt = w.now()
					}
				}
			}, nil, false, criticalAccountMutationHooks{
				afterAck: func() {
					if w.colosseum != c {
						return
					}
					if c.runID == runID && c.stage == 1 && !*combatStarted {
						if !w.colosseumPayerPresent(p) || p.Char != ch {
							delete(c.paid, p)
							w.queueColosseumCreditRefund(p, ch, charKey, token)
							w.retryColosseumRefunds()
							return
						}
						w.advanceColosseumCreditSettlements(runID, token, combatStarted)
						return
					}
					if !c.isPublishedCredit(token, charKey) {
						w.queueColosseumCreditRefund(p, ch, charKey, token)
						w.retryColosseumRefunds()
					}
				},
				rejectResult: func(result criticalPersistenceResult) error {
					if c.inFlightCredits[charKey] == writeID {
						delete(c.inFlightCredits, charKey)
					}
					if w.colosseum == c {
						if rec := c.settlements[key]; rec != nil && rec.writeID == writeID {
							delete(c.settlements, key)
						}
						if c.runID != runID && !*combatStarted && p.Char == ch && ch.ColosseumElixirCredit {
							w.notifyUnusedColosseumCredit(p)
						}
					}
					log.Printf("[#%d] colosseum credit settlement rejected: %v", p.Session.ID, result.err)
					return nil
				},
				releaseQuarantine: func(status string) {
					if c.inFlightCredits[charKey] == writeID {
						delete(c.inFlightCredits, charKey)
					}
					if w.colosseum == c {
						if rec := c.settlements[key]; rec != nil && rec.writeID == writeID {
							if status == "committed" {
								rec.state = colosseumSettlementCommitted
								rec.acknowledgedAt = w.now()
							} else {
								delete(c.settlements, key)
							}
						}
					}
				},
			})
		if err != nil {
			if errors.Is(err, errCriticalPersistenceFull) {
				return false, true
			}
			if !errors.Is(err, errCriticalPersistenceBusy) {
				var sessionID int64
				if p.Session != nil {
					sessionID = p.Session.ID
				}
				log.Printf("[#%d] colosseum credit settlement admission failed: %v", sessionID, err)
			}
			return false, false
		}
		writeID = id
		if c.settlements == nil {
			c.settlements = make(map[colosseumCreditSettlementKey]*colosseumCreditSettlement)
		}
		if c.inFlightCredits == nil {
			c.inFlightCredits = make(map[string]uint64)
		}
		c.settlements[key] = &colosseumCreditSettlement{
			state:   colosseumSettlementPending,
			token:   token,
			writeID: id,
			player:  p,
			char:    ch,
		}
		c.inFlightCredits[charKey] = id
		return false, false
	}
	ch.ColosseumElixirCredit = false
	ch.ColosseumPendingCredit = token
	if err := w.saveAccount(p.Account); err != nil {
		ch.ColosseumElixirCredit = true
		ch.ColosseumPendingCredit = ""
		log.Printf("colosseum credit settlement: %v", err)
		return false, false
	}
	if c.settlements == nil {
		c.settlements = make(map[colosseumCreditSettlementKey]*colosseumCreditSettlement)
	}
	c.settlements[key] = &colosseumCreditSettlement{
		state:  colosseumSettlementCommitted,
		token:  token,
		player: p,
		char:   ch,
	}
	return true, false
}

func (w *World) completeColosseumCombatStart() {
	c := w.colosseum
	if c == nil {
		return
	}
	runID := c.runID
	token := c.runToken
	if c.runCombatStarted != nil {
		*c.runCombatStarted = true
	}
	var published []colosseumPaidEntry
	if len(c.paid) > 0 {
		if c.publishedCredits == nil {
			c.publishedCredits = make(map[colosseumPublishedCreditKey]bool, len(c.paid))
		}
		for _, entry := range sortedColosseumPaid(c.paid) {
			p, ch, charKey := entry.player, entry.char, entry.charKey
			rec := c.settlements[colosseumCreditSettlementKey{run: runID, character: charKey}]
			entryToken := token
			if rec != nil && rec.token != "" {
				entryToken = rec.token
			}
			if entryToken == "" && ch != nil {
				entryToken = ch.ColosseumPendingCredit
			}
			if entryToken == "" {
				continue
			}
			if !w.colosseumPayerPresent(p) || p.Char != ch {
				if rec != nil && rec.state == colosseumSettlementCommitted {
					w.queueColosseumCreditRefund(p, ch, charKey, entryToken)
				}
				continue
			}
			if ch != nil && ch.ColosseumPendingCredit == entryToken {
				c.publishedCredits[colosseumPublishedCreditKey{token: entryToken, character: charKey}] = true
				w.queueColosseumCreditFinalization(p, ch, charKey, entryToken)
				if entryToken == token {
					published = append(published, entry)
				}
			}
		}
	}
	c.paid = nil
	c.settlements = nil
	c.decisionRoster = nil
	c.runToken = ""
	if c.stage == 2 && len(published) > 1 && w.criticalWrites != nil && w.colosseumAtomicBatchSupported() {
		w.finalizePublishedColosseumRoster(c, published, token)
	}
	w.retryColosseumFinalizations()
	w.retryColosseumRefunds()
}

// Clear the published roster in one write. Retain individual retry records
// for players who leave or whose write cannot be admitted.
func (w *World) finalizePublishedColosseumRoster(c *colosseumRuntime, entries []colosseumPaidEntry, token string) {
	players := make([]*Player, 0, len(entries))
	accounts := make([]*model.Account, 0, len(entries))
	for _, entry := range entries {
		p := entry.player
		fin := c.finalizations[entry.charKey]
		// The publication fence protects gameplay. Cleanup owns that fence.
		if fin == nil || fin.token != token || fin.writeID != 0 || c.inFlightCredits[entry.charKey] != 0 ||
			p.Account == nil || p.CharSlot < 0 || p.CharSlot >= len(p.Account.Chars) ||
			&p.Account.Chars[p.CharSlot] != entry.char || w.criticalTradeConflict(p) != noConflict {
			return
		}
		proposed := accountStateSnapshot(p.Account)
		proposed.Chars[p.CharSlot].ColosseumPendingCredit = ""
		players = append(players, p)
		accounts = append(accounts, proposed)
	}
	var id uint64
	finish := func(committed bool) {
		for _, entry := range entries {
			key := entry.charKey
			if c.inFlightCredits[key] == id {
				delete(c.inFlightCredits, key)
			}
			fin := c.finalizations[key]
			if fin == nil || fin.writeID != id || fin.token != token {
				continue
			}
			if !committed {
				fin.writeID = 0
				continue
			}
			if entry.char.ColosseumPendingCredit == token {
				entry.char.ColosseumPendingCredit = ""
			}
			delete(c.publishedCredits, colosseumPublishedCreditKey{token: token, character: key})
			delete(c.finalizations, key)
		}
	}
	var err error
	id, err = w.submitCriticalWriteWithRejection(criticalWrite{accounts: accounts, colosseumDecision: true,
		economy: economy(model.EconomyReasonColosseum, "decision")}, players, false,
		func(criticalPersistenceResult) error { finish(true); return nil }, nil,
		func(criticalPersistenceResult) error { finish(false); return nil })
	if err != nil {
		return
	}
	if c.inFlightCredits == nil {
		c.inFlightCredits = make(map[string]uint64)
	}
	for _, entry := range entries {
		c.inFlightCredits[entry.charKey] = id
		c.finalizations[entry.charKey].writeID = id
	}
	w.criticalWrites.continuations[id].releaseQuarantine = func(status string) { finish(status == "committed") }
}

func (w *World) queueColosseumCreditFinalization(p *Player, ch *model.Char, charKey, token string) {
	c := w.colosseum
	if c == nil || ch == nil || token == "" {
		return
	}
	if c.finalizations == nil {
		c.finalizations = make(map[string]*colosseumCreditFinalization)
	}
	if existing := c.finalizations[charKey]; existing != nil {
		if existing.token == token || existing.writeID != 0 {
			return
		}
	}
	fin := &colosseumCreditFinalization{charUID: ch.UID, token: token}
	if fin.charUID == "" {
		fin.player, fin.char = p, ch
	}
	c.finalizations[charKey] = fin
}

func (w *World) retryColosseumFinalizations() {
	c := w.colosseum
	if c == nil || len(c.finalizations) == 0 {
		return
	}
	keys := make([]string, 0, len(c.finalizations))
	for charKey := range c.finalizations {
		keys = append(keys, charKey)
	}
	slices.Sort(keys)
	for _, charKey := range keys {
		if w.retryColosseumFinalization(charKey) {
			return
		}
	}
}

func (w *World) retryColosseumFinalization(charKey string) bool {
	c := w.colosseum
	if c == nil {
		return false
	}
	fin := c.finalizations[charKey]
	if fin == nil || fin.writeID != 0 {
		return false
	}
	if c.inFlightCredits[charKey] != 0 {
		return false
	}
	p, ch := w.resolveColosseumCreditPlayer(fin.charUID, fin.player, fin.char)
	if p == nil || ch == nil {
		return false
	}
	if ch.ColosseumPendingCredit != fin.token {
		delete(c.publishedCredits, colosseumPublishedCreditKey{fin.token, charKey})
		delete(c.finalizations, charKey)
		return false
	}
	if w.criticalWrites != nil {
		if p.CharSlot < 0 || p.CharSlot >= len(p.Account.Chars) || p.Char != &p.Account.Chars[p.CharSlot] {
			return false
		}
		// Finalization owns the published credit fence. Check concurrent writes only.
		if w.criticalTradeConflict(p) != noConflict {
			return false
		}
		proposed := accountStateSnapshot(p.Account)
		proposed.Chars[p.CharSlot].ColosseumPendingCredit = ""
		var writeID uint64
		id, err := w.queueCriticalAccountWriteID(p, proposed, criticalWrite{}, "colosseum_credit_finalization", "",
			func() {
				if p.Char.ColosseumPendingCredit == fin.token {
					p.Char.ColosseumPendingCredit = ""
				}
				if c.inFlightCredits[charKey] == writeID {
					delete(c.inFlightCredits, charKey)
				}
				if c.finalizations[charKey] == fin {
					delete(c.publishedCredits, colosseumPublishedCreditKey{fin.token, charKey})
					delete(c.finalizations, charKey)
				}
			}, nil, false, criticalAccountMutationHooks{
				afterAck: func() {
					if w.colosseum == c {
						w.retryColosseumFinalizations()
					}
				},
				rejectResult: func(result criticalPersistenceResult) error {
					if c.inFlightCredits[charKey] == writeID {
						delete(c.inFlightCredits, charKey)
					}
					if c.finalizations[charKey] == fin && fin.writeID == writeID {
						fin.writeID = 0
					}
					log.Printf("[#%d] colosseum credit finalization rejected: %v", p.Session.ID, result.err)
					return nil
				},
				releaseQuarantine: func(status string) {
					if c.inFlightCredits[charKey] == writeID {
						delete(c.inFlightCredits, charKey)
					}
					if c.finalizations[charKey] == fin && fin.writeID == writeID {
						if status == "committed" {
							delete(c.publishedCredits, colosseumPublishedCreditKey{fin.token, charKey})
							delete(c.finalizations, charKey)
						} else {
							fin.writeID = 0
						}
					}
				},
			})
		if err != nil {
			if errors.Is(err, errCriticalPersistenceFull) {
				return true
			}
			if !errors.Is(err, errCriticalPersistenceBusy) {
				log.Printf("[#%d] colosseum credit finalization admission failed: %v", p.Session.ID, err)
			}
			return false
		}
		writeID = id
		fin.writeID = id
		if c.inFlightCredits == nil {
			c.inFlightCredits = make(map[string]uint64)
		}
		c.inFlightCredits[charKey] = id
		return false
	}
	prev := ch.ColosseumPendingCredit
	ch.ColosseumPendingCredit = ""
	if err := w.saveAccount(p.Account); err != nil {
		ch.ColosseumPendingCredit = prev
		log.Printf("colosseum credit finalization: %v", err)
		return false
	}
	delete(c.publishedCredits, colosseumPublishedCreditKey{fin.token, charKey})
	delete(c.finalizations, charKey)
	return false
}

func (w *World) queueColosseumCreditRefund(p *Player, ch *model.Char, charKey, token string) {
	c := w.colosseum
	if c == nil || ch == nil || token == "" || c.isPublishedCredit(token, charKey) {
		return
	}
	if c.refunds == nil {
		c.refunds = make(map[string]*colosseumCreditRefund)
	}
	if existing := c.refunds[charKey]; existing != nil {
		if existing.token == token || existing.writeID != 0 {
			return
		}
	}
	ref := &colosseumCreditRefund{charUID: ch.UID, token: token}
	if ref.charUID == "" {
		ref.player, ref.char = p, ch
	}
	c.refunds[charKey] = ref
}

func (w *World) resolveColosseumCreditPlayer(charUID string, fallbackPlayer *Player, fallbackChar *model.Char) (*Player, *model.Char) {
	var p *Player
	if charUID != "" {
		p = w.playersByCharacterUID[charUID]
	} else {
		p = fallbackPlayer
	}
	if p == nil || p.Char == nil || p.Account == nil || p.Session == nil || p.Session.IsClosed() ||
		w.players[p.Session] != p || !p.InWorld || p.PersistencePoisoned {
		return nil, nil
	}
	if charUID != "" {
		if p.Char.UID != charUID {
			return nil, nil
		}
	} else if p.Char != fallbackChar {
		return nil, nil
	}
	return p, p.Char
}

func (w *World) retryColosseumRefunds() {
	c := w.colosseum
	if c == nil || len(c.refunds) == 0 {
		return
	}
	keys := make([]string, 0, len(c.refunds))
	for charKey := range c.refunds {
		keys = append(keys, charKey)
	}
	slices.Sort(keys)
	for _, charKey := range keys {
		if w.retryColosseumRefund(charKey) {
			return
		}
	}
}

func (w *World) retryColosseumRefund(charKey string) bool {
	c := w.colosseum
	if c == nil {
		return false
	}
	ref := c.refunds[charKey]
	if ref == nil || ref.writeID != 0 {
		return false
	}
	if c.inFlightCredits[charKey] != 0 {
		return false
	}
	if c.isPublishedCredit(ref.token, charKey) {
		delete(c.refunds, charKey)
		return false
	}
	p, ch := w.resolveColosseumCreditPlayer(ref.charUID, ref.player, ref.char)
	if p == nil || ch == nil {
		return false
	}
	if ch.ColosseumPendingCredit != ref.token {
		delete(c.refunds, charKey)
		return false
	}
	if w.criticalWrites != nil {
		if p.CharSlot < 0 || p.CharSlot >= len(p.Account.Chars) || p.Char != &p.Account.Chars[p.CharSlot] {
			return false
		}
		if w.criticalPlayerReserved(p) || w.criticalTradeReserved(p) {
			return false
		}
		proposed := accountStateSnapshot(p.Account)
		proposed.Chars[p.CharSlot].ColosseumElixirCredit = true
		proposed.Chars[p.CharSlot].ColosseumPendingCredit = ""
		var writeID uint64
		id, err := w.queueCriticalAccountWriteID(p, proposed, criticalWrite{}, "colosseum_credit_refund", "",
			func() {
				p.Char.ColosseumElixirCredit = true
				p.Char.ColosseumPendingCredit = ""
				if c.inFlightCredits[charKey] == writeID {
					delete(c.inFlightCredits, charKey)
				}
				if c.refunds[charKey] == ref {
					delete(c.refunds, charKey)
				}
			}, func() {
				w.notifyUnusedColosseumCredit(p)
			}, false, criticalAccountMutationHooks{
				afterAck: func() {
					if w.colosseum == c {
						w.retryColosseumRefunds()
					}
				},
				rejectResult: func(result criticalPersistenceResult) error {
					if c.inFlightCredits[charKey] == writeID {
						delete(c.inFlightCredits, charKey)
					}
					if c.refunds[charKey] == ref && ref.writeID == writeID {
						ref.writeID = 0
					}
					log.Printf("[#%d] colosseum credit refund rejected: %v", p.Session.ID, result.err)
					return nil
				},
				releaseQuarantine: func(status string) {
					if c.inFlightCredits[charKey] == writeID {
						delete(c.inFlightCredits, charKey)
					}
					if c.refunds[charKey] == ref && ref.writeID == writeID {
						if status == "committed" {
							delete(c.refunds, charKey)
						} else {
							ref.writeID = 0
						}
					}
				},
			})
		if err != nil {
			if errors.Is(err, errCriticalPersistenceFull) {
				return true
			}
			if !errors.Is(err, errCriticalPersistenceBusy) {
				log.Printf("[#%d] colosseum credit refund admission failed: %v", p.Session.ID, err)
			}
			return false
		}
		writeID = id
		ref.writeID = id
		if c.inFlightCredits == nil {
			c.inFlightCredits = make(map[string]uint64)
		}
		c.inFlightCredits[charKey] = id
		return false
	}
	prevCredit, prevPending := ch.ColosseumElixirCredit, ch.ColosseumPendingCredit
	ch.ColosseumElixirCredit = true
	ch.ColosseumPendingCredit = ""
	if err := w.saveAccount(p.Account); err != nil {
		ch.ColosseumElixirCredit = prevCredit
		ch.ColosseumPendingCredit = prevPending
		log.Printf("colosseum credit refund: %v", err)
		return false
	}
	delete(c.refunds, charKey)
	w.notifyUnusedColosseumCredit(p)
	return false
}

// finishColosseum ports minute 17: revive and move players out of the arena
// (sub_566230), reopen the windows, lock the inner gates and delete the event
// mobs that are still alive (sub_5667F0).
func (w *World) finishColosseum() {
	c := w.colosseum
	runID := c.runID
	combatStarted := c.runCombatStarted != nil && *c.runCombatStarted
	c.revision++
	c.runID++
	c.runToken = ""
	c.runCombatStarted = nil
	if !combatStarted {
		for _, entry := range sortedColosseumPaid(c.paid) {
			p, ch, charKey := entry.player, entry.char, entry.charKey
			rec := c.settlements[colosseumCreditSettlementKey{run: runID, character: charKey}]
			switch {
			case rec == nil:
				w.notifyUnusedColosseumCredit(p)
			case rec.state == colosseumSettlementCommitted:
				token := rec.token
				if token == "" && ch != nil {
					token = ch.ColosseumPendingCredit
				}
				w.queueColosseumCreditRefund(p, ch, charKey, token)
			case rec.state == colosseumSettlementPending:
				// Leave an in-flight write to self-refund on late commit or
				// notify on late rejection; never refund a quarantined write.
			case rec.state == colosseumSettlementUnknown:
				// Keep unknown outcome quarantined until verified.
			}
		}
	}
	c.paid = nil
	c.settlements = nil
	c.decisionRoster = nil
	c.openingClassChecks = nil
	w.clearColosseumCountdowns(w.now())
	if c.exits == nil {
		c.exits = make(map[*Player]bool)
	}
	for _, p := range w.colosseumPlayers(colosseumExitArea) {
		c.exits[p] = true
	}
	w.retryColosseumExits()
	w.retryColosseumRefunds()
	w.retryColosseumFinalizations()
	w.setColosseumFixtures(steelWindowItem, gateOpen)
	w.setColosseumFixtures(arenaGateItem, gateClosed)
	w.removeColosseumMobs()
}

func (w *World) retryColosseumExits() {
	c := w.colosseum
	for p := range c.exits {
		if !w.publicWorldPlayer(p) || !colosseumExitArea.contains(p.X, p.Y) {
			delete(c.exits, p)
			continue
		}
		if w.criticalWrites != nil && w.criticalPlayerReserved(p) {
			continue
		}
		if w.moveOutOfArenaWithAck(p, colosseumExitX, colosseumExitY, func() { delete(c.exits, p) }) &&
			w.criticalWrites == nil {
			delete(c.exits, p)
		}
	}
}

// moveOutOfArena ports sub_566230 for one player: the dead get 1 HP, their
// corpse leaves every observer's view and they are teleported, through the
// critical persistence coordinator when it is active.
func (w *World) moveOutOfArena(p *Player, x, y uint16) bool {
	return w.moveOutOfArenaWithAck(p, x, y, nil)
}

func (w *World) retireArenaCorpse(p *Player, observers []*Player) {
	for _, observer := range observers {
		if observer != p && observer.Session != nil && w.players[observer.Session] == observer && observer.hasVisible(p.ID) {
			observer.Session.SendTransition(wire.RemoveMob(p.ID, 3))
			observer.hide(p.ID)
		}
	}
}

func sendArenaRevivalVitals(p *Player) {
	if p.InWorld {
		// Observers get vitals from the recreated actor's scene snapshot.
		p.Session.Send(wire.HpMp(p.ID, wireScoreState(p.Char)))
	}
}

func (w *World) moveOutOfArenaWithAck(p *Player, x, y uint16, afterAck func()) bool {
	if p == nil || p.Char == nil || p.Account == nil {
		return false
	}
	dead := playerCurHP(p.Char) == 0
	if w.criticalWrites != nil {
		proposed := accountStateSnapshot(p.Account)
		if dead {
			setPlayerCurHP(&proposed.Chars[p.CharSlot], 1)
		}
		return w.queuePlayerTeleportState(p, proposed, x, y, "arena exit", nil, afterAck, nil, dead) == nil
	}
	if !dead {
		moved := w.teleportPlayer(p, x, y)
		if moved && afterAck != nil {
			afterAck()
		}
		return moved
	}
	if _, _, ok := w.resolvePlayerTeleportDestination(p, x, y); !ok {
		return false
	}
	oldHP := playerCurHP(p.Char)
	oldDeadAt := p.DeadAt
	observers := w.nearbyWorldPlayers(p.X, p.Y, viewHalfX)
	w.retireArenaCorpse(p, observers)
	setPlayerCurHP(p.Char, 1)
	p.DeadAt = time.Time{}
	moved := w.teleportPlayer(p, x, y)
	if !moved {
		// teleportPlayer restores the coordinates when persistence fails, but it
		// cannot know that this caller also staged a revival and corpse removal.
		// Roll back those local changes and rematerialize the corpse for observers.
		setPlayerCurHP(p.Char, oldHP)
		p.DeadAt = oldDeadAt
		for _, observer := range observers {
			if observer != p && observer.InWorld && w.playersVisibleTogether(observer, p) &&
				inView(observer.X, observer.Y, p.X, p.Y) {
				w.showPlayerPair(observer, p)
			}
		}
		w.syncPlayerVitals(p)
		return false
	}
	sendArenaRevivalVitals(p)
	if afterAck != nil {
		afterAck()
	}
	return true
}

func (w *World) colosseumGenerator(g *generState) bool {
	if w.colosseum == nil || g == nil || !g.colosseum {
		return false
	}
	for _, generators := range w.colosseum.generators {
		if generators[g.def.Label] == g {
			return true
		}
	}
	return false
}

func (w *World) removeColosseumMobs() {
	c := w.colosseum
	for m := range c.runMobs {
		if m.pendingDefeat {
			m.colosseumRetiring = true
			w.publishMobRemoval(m)
			w.detachMobCell(m)
			continue
		}
		w.retireColosseumMob(m)
	}
	// Pending mobs retain their own generator and entity ID until settlement.
	c.runMobs = nil
}

func (w *World) retireColosseumMob(m *Mob) {
	m.generator.current = max(0, m.generator.current-1)
	w.publishMobRemoval(m)
	w.removeMobInstance(m)
}

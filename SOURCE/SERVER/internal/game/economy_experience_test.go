package game

import (
	"fmt"
	"slices"
	"time"

	"wydgo/internal/model"
)

// Big Cube and Hell Gate pay experience. The room monsters of the instance
// profile pay none, so these rooms and Eye Wax are its only sources. Each payment needs one
// debt, and each debt gives one payment.
const (
	economyCubeExp = uint32(100)
	economyHellExp = uint32(70)
	economyWaxExp  = uint32(5000)
)

type economyExpRooms struct {
	opened   int
	cube     *ItemInstance
	stage    int             // the open question, or -1
	answers  map[string]int  // character UID to its player, for the correct answers of that question
	late     map[string]bool // correct answers of players that left before the result
	hell     *ItemInstance   // nil after its result is known
	claims   map[string]int  // unpaid Hell Gate rewards of each character
	exp      map[string]uint32
	wax      [economyPlayers]int64 // Eye Wax that each account holds
	wrong    int
	deferred int
}

func (e *economySimulation) addExperienceRooms() {
	e.exp = economyExpRooms{stage: -1, claims: map[string]int{}, exp: map[string]uint32{}, late: map[string]bool{}}
	e.w.npcDefByName("WTM_DarkElf").ExpReward, e.w.gameplay.EXPMinimum = 0, 0
}

// openRoom joins the available players to a room, as an admission does.
func (e *economySimulation) openRoom(inst *ItemInstance, players ...int) bool {
	if e.w.criticalInstanceWholeReserved() {
		return false
	}
	for _, k := range players {
		p := e.players[k]
		if !e.online(k) || slices.Contains(inst.MemberIDs, p.ID) || e.w.criticalPlayerReserved(p) || e.w.playerRuntimeInstanceID(p.ID) != "" {
			continue
		}
		inst.MemberIDs = append(inst.MemberIDs, p.ID)
		inst.MemberCharacterUIDs = append(inst.MemberCharacterUIDs, p.Char.UID)
	}
	if len(inst.MemberIDs) == 0 {
		return false
	}
	e.exp.opened++
	inst.RuntimeID = fmt.Sprintf("%s:%d", inst.Config.ID, e.exp.opened)
	inst.LeaderID, inst.LeaderCharacterUID = inst.MemberIDs[0], inst.MemberCharacterUIDs[0]
	inst.MobIDs = map[uint16]struct{}{}
	e.w.itemInstances[inst.RuntimeID] = inst
	e.w.rebuildPlayerInstanceIndex()
	return true
}

// openCube starts two questions. The first columns of the base stand on the
// true platform and the last columns stand on the false platform.
func (e *economySimulation) openCube(players ...int) {
	if e.exp.cube != nil {
		return
	}
	cfg := bigCubeTestConfig()
	cfg.ExitX, cfg.ExitY = economyBaseX, economyBaseY
	first := cfg.Stages[0]
	cfg.Stages = nil
	for range 2 {
		stage, quiz := first, *first.Quiz
		quiz.TrueX, quiz.TrueY = economyBaseX+2, economyBaseY+3
		quiz.FalseX, quiz.FalseY = economyBaseX+6, economyBaseY+3
		quiz.Answer, quiz.RewardExp = e.rng.Intn(3) != 0, economyCubeExp
		stage.Quiz = &quiz
		cfg.Stages = append(cfg.Stages, stage)
	}
	if inst := (&ItemInstance{Config: cfg}); e.openRoom(inst, players...) {
		e.exp.cube = inst
	}
}

func (e *economySimulation) openHell(players ...int) {
	if e.exp.hell != nil {
		return
	}
	cfg := *instanceTestRule().Instance
	cfg.ID, cfg.StateMachine, cfg.RewardItem = "economy-hell", "hell_gate", 0
	cfg.ExitX, cfg.ExitY = economyBaseX, economyBaseY
	cfg.HellGate = &model.VolatileHellGate{Version: 2, RewardEXP: economyHellExp}
	inst := &ItemInstance{Config: cfg, State: "protection", HardDeadline: e.clock.Now().Add(5 * time.Second), HellGateDionysHP: 1}
	if !e.openRoom(inst, players...) {
		return
	}
	protector := &Mob{ID: uint16(1600 + e.exp.opened), X: cfg.X, Y: cfg.Y, HP: 10, InstanceID: inst.RuntimeID,
		Def: &model.NPCDef{Name: "Dionys", Score: &model.Score{MaxHP: 10, CurHP: 10}}}
	e.w.mobsByID[protector.ID] = protector
	inst.NPCIDs = map[uint16]struct{}{protector.ID: {}}
	e.exp.hell = inst
}

// expectRoomPay finds the new debts before the World pays them.
func (e *economySimulation) expectRoomPay(now time.Time) {
	x := &e.exp
	if inst := x.hell; inst != nil && inst.State == "protection" && !now.Before(inst.HardDeadline) &&
		!e.w.criticalInstanceWholeReserved() && !e.w.criticalInstanceRuntimeReserved(inst.RuntimeID) {
		for k, p := range e.players {
			if slices.Contains(inst.MemberIDs, p.ID) && e.w.players[p.Session] == p && !p.Session.IsClosed() {
				x.claims[e.players[k].Char.UID]++
			}
		}
	}
	if inst := x.cube; inst != nil && x.stage != inst.CurrentStage && !inst.QuizAt.IsZero() {
		quiz := inst.Config.Stages[inst.CurrentStage].Quiz
		x.stage, x.answers = inst.CurrentStage, map[string]int{}
		for k, p := range e.players {
			right := p.X <= economyBaseX+2
			if !quiz.Answer {
				right = p.X >= economyBaseX+3
			}
			if !slices.Contains(inst.MemberIDs, p.ID) {
				continue
			}
			if right {
				x.answers[p.Char.UID] = k
			} else {
				x.wrong++
			}
		}
	}
}

// checkRoomPay explains each change of the experience of a live character.
func (e *economySimulation) checkRoomPay(owned [economyPlayers]map[uint16]int64) error {
	if e.roomsContained() {
		return nil // a payment without a known outcome waits for a restart
	}
	x := &e.exp
	for k, p := range e.players {
		if !e.online(k) || p.PersistencePoisoned {
			continue
		}
		wax := x.wax[k]
		x.wax[k] = owned[k][economyEyeWax]
		uid := p.Char.UID
		answered := x.late[uid]
		if hasKey(x.answers, uid) && x.answers[uid] == k {
			answered = true
		}
		now, old := p.Char.Exp, x.exp[uid]
		claims, cube, ok := x.explain(now-old, x.claims[uid], answered, x.wax[k] == wax-1)
		if now < old || !ok {
			return fmt.Errorf("the experience of %s changed from %d to %d without a reason: claims=%d answers=%v", e.names[k], old, now, x.claims[uid], x.answers)
		}
		x.exp[uid] = now
		x.claims[uid] -= claims
		e.settled["hell experience"] += claims
		if cube {
			delete(x.answers, uid)
			e.settled["cube experience"]++
		}
		delete(x.late, uid) // the stored account is known now
	}
	// The World must hold exactly the claims that no character received.
	pending := map[string]int{}
	for _, claim := range e.w.hellGateRewards {
		pending[claim.CharacterUID]++
	}
	if inst := x.hell; inst != nil {
		for _, claim := range inst.HellGatePendingRewards {
			pending[claim.CharacterUID]++
		}
	}
	for k, name := range e.names {
		uid := fmt.Sprintf("%032x", 0xC000+k)
		if e.quarantined(k) || !e.online(k) {
			continue // the character may hold a payment that this check has not read
		}
		if pending[uid] != x.claims[uid] {
			return fmt.Errorf("%s has %d Hell Gate reward(s) and the World holds %d", name, x.claims[uid], pending[uid])
		}
	}
	return e.closeExperienceRooms(len(e.w.hellGateRewards))
}

// explain finds the debts that give one change of the experience. More than
// one payment can appear after a sign-in.
func (x *economyExpRooms) explain(change uint32, claims int, answered, wax bool) (hell int, cube, ok bool) {
	for hell = 0; hell <= claims; hell++ {
		for _, cube = range []bool{false, true} {
			total := uint32(hell) * economyHellExp
			if cube {
				total += economyCubeExp
			}
			if (!cube || answered) && (change == total || wax && change == total+economyWaxExp) {
				return hell, cube, true
			}
		}
	}
	return 0, false, false
}

func hasKey(answers map[string]int, uid string) bool {
	_, exists := answers[uid]
	return exists
}

func (e *economySimulation) closeExperienceRooms(deferred int) error {
	x := &e.exp
	x.deferred = max(x.deferred, deferred)
	if inst := x.hell; inst != nil && e.w.itemInstances[inst.RuntimeID] != inst {
		x.hell = nil
	}
	inst := x.cube
	if inst == nil {
		return nil
	}
	gone := e.w.itemInstances[inst.RuntimeID] != inst
	if x.stage < 0 {
		if gone {
			x.cube = nil // every member left before the first question
		}
		return nil
	}
	if !gone && !inst.QuizAt.IsZero() && inst.CurrentStage == x.stage {
		return nil // the answer is not stored yet
	}
	for uid, k := range x.answers {
		if p := e.players[k]; e.online(k) && slices.Contains(inst.MemberIDs, p.ID) {
			return fmt.Errorf("%s answered question %d correctly and received nothing (%s)", e.names[k], x.stage, uid)
		}
		x.late[uid] = true // the write can still have a result
	}
	x.answers = nil
	if gone {
		x.cube, x.stage = nil, -1
	}
	return nil
}

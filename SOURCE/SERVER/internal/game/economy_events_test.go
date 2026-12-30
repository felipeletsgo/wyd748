package game

import (
	"context"
	"encoding/binary"
	"fmt"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// Guild recruitment, paid portals and the staff quiz are part of the rewards
// profile. The guild of the first account pays for each new member.
const (
	economyPortalPrice = uint32(700)
	economyQuizAmount  = 2
)

func (e *economySimulation) addEvents() {
	e.joined, e.answered = map[int]bool{}, map[string]bool{}
	for x := uint16(0); x < 8; x += 4 {
		e.w.teleports = append(e.w.teleports, model.Teleport{SourceX: economyBaseX + x, SourceY: economyBaseY,
			DestX: economyBaseX + 2, DestY: economyBaseY + 2, Price: economyPortalPrice, Name: "Economy"})
	}
}

func (e *economySimulation) portal(i int) {
	b := e.packet(wire.OpReqTeleport, e.players[i], 16)
	e.send(i, "portal", b)
	e.send(i, "portal repeat", b)
}

func (e *economySimulation) invite(target int) {
	if target == 0 || !e.online(0) {
		return
	}
	e.clock.Advance(guildInviteCooldown)
	b := e.packet(wire.OpInviteGuild, e.players[0], 20)
	binary.LittleEndian.PutUint32(b[12:], uint32(e.players[target].ID))
	e.send(0, "guild window", b)
	invitation := e.players[target].guildInvitation
	if invitation == nil || !e.online(target) {
		return
	}
	reply := guildInvitationReply(e.players[target].ID, e.players[0].ID, invitation.id, wire.GuildInvitationAccept)
	e.send(target, "guild invite", reply)
	e.send(target, "guild invite repeat", append([]byte(nil), reply...))
}

func (e *economySimulation) quizCommand(action string) {
	status := e.w.quizSnapshot()
	e.requests++
	command := control.QuizCommand{Version: 1, OperationID: fmt.Sprintf("economy-quiz-%08d", e.requests), Epoch: status.Epoch,
		Action: action, Reason: "simulation", ExpectedEventID: status.EventID}
	if action == "start" {
		command.ItemID, command.RewardQuantity, command.DurationSeconds = economyPotion, economyQuizAmount, 120
	}
	request := &quizRequest{ctx: context.Background(), actor: "simulation", command: &command,
		authorize: func() bool { return true }, reply: make(chan control.QuizResult, 1)}
	e.w.handleQuiz(request)
	<-request.reply
}

// quiz starts a round. Two players answer it, each more than once.
func (e *economySimulation) quiz(i, j int) {
	if e.w.quizSnapshot().Active {
		e.quizCommand("stop")
	}
	e.quizCommand("start")
	if e.w.quiz == nil {
		return
	}
	for _, player := range []int{i, j} {
		p := e.players[player]
		q := e.w.quiz.participants[p.Session]
		if q == nil {
			continue
		}
		b := e.packet(wire.OpQuizAnswer, p, wire.QuizAnswerSize)
		binary.LittleEndian.PutUint16(b[12:], 1)
		copy(b[16:32], q.token[:])
		if e.rng.Intn(4) == 0 && !e.w.criticalPlayerReserved(p) && !e.w.criticalTradeReserved(p) {
			binary.LittleEndian.PutUint16(b[14:], (q.correct+1)%4)
			e.send(player, "quiz wrong", b)
		}
		binary.LittleEndian.PutUint16(b[14:], q.correct)
		if e.cfg.unknownCommits && e.rng.Intn(3) == 0 {
			e.loseQuiz(player, b)
			continue
		}
		e.send(player, "quiz", b)
		e.send(player, "quiz repeat", b)
	}
	e.clock.Advance(time.Millisecond)
}

// loseQuiz loses the answer of a reward and recovers the account in the same
// round. The claim must stay, and the old token must give nothing.
func (e *economySimulation) loseQuiz(player int, b []byte) {
	before := e.recovered["committed"] + e.recovered["aborted"]
	e.lose(player, "quiz", b)
	if e.recovered["committed"]+e.recovered["aborted"] > before && e.w.quiz != nil && e.w.quiz.claimed[e.names[player]] {
		e.quizLost++
	}
}

// declareEvent lists the permitted result of a portal, recruitment or answer.
func (e *economySimulation) declareEvent(i int, pkt []byte) (string, func(economyDelta) bool) {
	pays := func(delta economyDelta, price uint32) bool {
		return delta.gold == -int64(price) && len(delta.items) == 0
	}
	switch wire.ParseHeader(pkt).Type {
	case wire.OpReqTeleport:
		return "portal", func(delta economyDelta) bool { return pays(delta, economyPortalPrice) }
	case wire.OpGuildInvitation:
		invitation := e.players[i].guildInvitation
		if invitation == nil {
			return "", nil
		}
		cost := guildInviteCost
		if invitation.inviteType != 0 { // a replay may ask for a sub-leader
			cost = guildSubInviteCost
		}
		return "guild invite", func(delta economyDelta) bool {
			ok := i != 0 && !e.joined[i] && pays(delta, cost) && e.players[i].Char.GuildID == 1
			e.joined[i] = e.joined[i] || ok
			return ok
		}
	case wire.OpQuizAnswer:
		if e.w.quiz == nil {
			return "", nil
		}
		q := e.w.quiz.participants[e.players[i].Session]
		if q == nil || string(q.token[:]) != string(pkt[16:32]) {
			return "", nil
		}
		// One round accepts one answer from each account.
		round := e.w.quiz.status.EventID + e.names[i]
		if binary.LittleEndian.Uint16(pkt[14:]) != q.correct {
			// The server ignores a wrong answer after an admitted correct one,
			// and asks again while another write holds the player.
			if p := e.players[i]; !q.answered && !e.w.criticalPlayerReserved(p) && !e.w.criticalTradeReserved(p) {
				e.answered[round] = true
			}
			return "", nil
		}
		return "quiz", func(delta economyDelta) bool {
			ok := !e.answered[round] && delta.gold == 0 && len(delta.items) == 1 && delta.items[economyPotion] == economyQuizAmount
			e.answered[round] = e.answered[round] || ok
			return ok
		}
	}
	return "", nil
}

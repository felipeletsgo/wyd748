package game

import (
	"encoding/binary"
	"sync/atomic"
	"time"

	"wydgo/internal/net"
	"wydgo/internal/wire"
)

const playerChallengeTTL = 30 * time.Second

// onPing trata o keepalive 0x3A0. O pacote nao pede data/hora e nao possui
// resposta: o client/runtime 7.48 apenas atualiza LastReceiveTime na camada de socket
// e retornam. Recebe-lo pelo game loop ja comprova atividade da sessao.
func (w *World) onPing(_ *net.Session, _ []byte) {}

var nextChallengeID atomic.Uint64

func challengeFrame(recipient uint16, inviter uint16, mode uint32, id uint64) []byte {
	b := wire.Build(wire.OpChallengeDecision, recipient, 32)
	binary.LittleEndian.PutUint32(b[12:], uint32(inviter))
	binary.LittleEndian.PutUint32(b[16:], mode)
	binary.LittleEndian.PutUint32(b[20:], 1)
	binary.LittleEndian.PutUint64(b[24:], id)
	return b
}

func (w *World) onChallengeDecision(s *net.Session, b []byte) {
	p := w.players[s]
	if p == nil || s.IsClosed() || !p.InWorld || p.Char == nil || len(b) != 32 || wire.ParseHeader(b).ID != p.ID || binary.LittleEndian.Uint32(b[20:]) != 1 {
		return
	}
	if p.ChallengeID == 0 || p.ChallengeID != binary.LittleEndian.Uint64(b[24:]) ||
		uint32(p.ChallengeFrom) != binary.LittleEndian.Uint32(b[12:]) || p.ChallengeMode != binary.LittleEndian.Uint32(b[16:]) {
		s.TrySendOptional(0, wire.MessagePanel(w.msgFor(p, "_WG_Player_Challenge_Expired")))
		return
	}
	w.acceptPlayerChallenge(s, p, p.ChallengeFrom)
}

func (w *World) onPlayerChallenge(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || s.IsClosed() || !p.InWorld || p.Char == nil || len(pkt) != 20 {
		return
	}
	header := wire.ParseHeader(pkt)
	if header.ID != p.ID {
		w.recordSecurityViolation(s, wire.OpPlayerChallenge, "id de sessao divergente")
		return
	}
	challengerID := binary.LittleEndian.Uint32(pkt[12:16])
	mode := binary.LittleEndian.Uint32(pkt[16:20])
	if mode > 3 || challengerID == 0 || challengerID > uint32(^uint16(0)) {
		w.recordSecurityViolation(s, wire.OpPlayerChallenge, "desafio invalido")
		return
	}
	challenger := p
	target := w.playerByID(uint16(challengerID))
	if target == nil || target == challenger || target.Session.IsClosed() || !target.InWorld || target.Char == nil ||
		!w.playersShareGameplaySpace(challenger, target) || !challenger.hasVisible(target.ID) ||
		!inView(challenger.X, challenger.Y, target.X, target.Y) {
		s.Send(wire.MessagePanel(w.msg("_WG_Selected_Player_No_Longer_Nearby")))
		return
	}
	if target.ChallengeFrom == challenger.ID && w.now().Before(target.ChallengeUntil.Add(playerInviteCooldown-playerChallengeTTL)) {
		return // The window of this challenge has just opened.
	}
	id := nextChallengeID.Add(1)
	if !target.Session.TrySendOptional(0, challengeFrame(wire.SceneField, challenger.ID, mode, id)) {
		return
	}
	target.ChallengeID = id
	target.ChallengeFrom = challenger.ID
	target.ChallengeSession = challenger.Session
	target.ChallengeMode = mode
	target.ChallengeUntil = w.now().Add(playerChallengeTTL)
}

func (w *World) acceptPlayerChallenge(s *net.Session, target *Player, challengerID uint16) {
	if challengerID == 0 || target.ChallengeFrom != challengerID {
		s.Send(wire.MessagePanel(w.msgFor(target, "_WG_Player_Challenge_Expired")))
		return
	}
	deadline := target.ChallengeUntil
	inviter := target.ChallengeSession
	mode := target.ChallengeMode
	target.clearPlayerChallenge()
	if !w.now().Before(deadline) {
		s.Send(wire.MessagePanel(w.msgFor(target, "_WG_Player_Challenge_Expired")))
		return
	}
	challenger := w.playerByID(challengerID)
	if inviter == nil || challenger == nil || challenger == target || challenger.Session != inviter || inviter.IsClosed() || !challenger.InWorld ||
		challenger.Char == nil || !w.playersShareGameplaySpace(challenger, target) ||
		!inView(challenger.X, challenger.Y, target.X, target.Y) {
		s.Send(wire.MessagePanel(w.msgFor(target, "_WG_Player_Challenge_No_Longer_Valid")))
		return
	}
	decision := &challengeDecision{target: target, inviter: challenger, mode: mode, deadline: deadline}
	if rejection := w.startPlayerChallenge(decision); rejection != "" {
		challenger.Session.Send(wire.MessagePanel(w.msgFor(challenger, rejection)))
		s.Send(wire.MessagePanel(w.msgFor(target, rejection)))
	}
}

func (p *Player) clearPlayerChallenge() {
	p.ChallengeID = 0
	p.ChallengeFrom = 0
	p.ChallengeSession = nil
	p.ChallengeMode = 0
	p.ChallengeUntil = time.Time{}
}

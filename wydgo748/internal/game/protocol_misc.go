package game

import (
	"encoding/binary"
	"time"

	"wydgo/internal/net"
	"wydgo/internal/wire"
)

const playerChallengeTTL = 30 * time.Second

// onPing trata o keepalive 0x3A0. O pacote nao pede data/hora e nao possui
// resposta: o client/runtime 7.48 apenas atualiza LastReceiveTime na camada de socket
// e retornam. Recebe-lo pelo game loop ja comprova atividade da sessao.
func (w *World) onPing(_ *net.Session, _ []byte) {}

// onPlayerChallenge trata o convite e a aceitacao do desafio entre jogadores.
// O mesmo opcode e reutilizado pelo client: Parm2 0..3 solicita o desafio e
// Parm2=4 aceita o convite recebido.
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
	if mode == 4 {
		if challengerID > uint32(^uint16(0)) {
			w.recordSecurityViolation(s, wire.OpPlayerChallenge, "invalid challenger ID")
			return
		}
		w.acceptPlayerChallenge(s, p, uint16(challengerID))
		return
	}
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
	target.ChallengeFrom = challenger.ID
	target.ChallengeSession = challenger.Session
	target.ChallengeMode = mode
	target.ChallengeUntil = w.now().Add(playerChallengeTTL)
	target.Session.Send(wire.StandardParm2(wire.OpPlayerChallenge, target.ID,
		uint32(challenger.ID), mode))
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
	if rejection := w.startPlayerChallenge(target, challenger, mode); rejection != "" {
		challenger.Session.Send(wire.MessagePanel(w.msgFor(challenger, rejection)))
		s.Send(wire.MessagePanel(w.msgFor(target, rejection)))
	}
}

func (p *Player) clearPlayerChallenge() {
	p.ChallengeFrom = 0
	p.ChallengeSession = nil
	p.ChallengeMode = 0
	p.ChallengeUntil = time.Time{}
}

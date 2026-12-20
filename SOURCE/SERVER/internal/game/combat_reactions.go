package game

import "wydgo/internal/net"

// Freeze recipients and bytes at reaction time. The actor can change visibility
// or reserve the attack while the player settlement is in flight.
type reactionFrame struct {
	scene   func()
	session *net.Session
	packet  []byte
}
type combatReactions []reactionFrame

func (w *World) combatFrame(p *Player, packet []byte) {
	if out := w.reactionOutput; out != nil {
		*out = append(*out, reactionFrame{session: p.Session, packet: packet})
		return
	}
	p.Session.Send(packet)
}

func (frames combatReactions) publish() {
	for _, frame := range frames {
		if frame.scene != nil {
			frame.scene()
		} else {
			frame.session.Send(frame.packet)
		}
	}
}

func (w *World) stageMobDamage(out *combatReactions, m *Mob, oldHP uint32, sourceID uint16, damage uint32) {
	if m.HP == 0 || w.bossFor(m.ID) == nil {
		w.notifyMobDamaged(m, oldHP, sourceID, damage)
		return
	}
	previous := w.reactionOutput
	w.reactionOutput = out
	defer func() { w.reactionOutput = previous }()
	w.notifyMobDamaged(m, oldHP, sourceID, damage)
}

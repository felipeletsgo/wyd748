package game

import (
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

const accessCounterPrefix = "access_expires:"

func (w *World) useNoDirectItem(s *net.Session, p *Player, item *model.Item, slot byte,
	message string) {
	s.Send(wire.SendItem(p.ID, placeInv, slot, *item))
	if message == "" {
		message = "This item is used by its corresponding NPC or command."
	}
	s.Send(wire.MessagePanel(w.tr(message)))
}

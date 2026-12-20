package game

import (
	"crypto/sha256"
	"crypto/subtle"
	"sort"
	"time"

	"wydgo/internal/net"
	"wydgo/internal/wire"
)

func (p *Party) advanceView() {
	p.view++
	if p.view == 0 {
		p.view++
	}
}

func (w *World) identifyParty(p *Party) {
	if p.group == 0 {
		w.nextPartyGroup++
		if w.nextPartyGroup == 0 {
			w.nextPartyGroup++
		}
		p.group = w.nextPartyGroup
		p.advanceView()
	}
}

func (p *Party) publish(password []byte) {
	p.managed = true
	p.mode = wire.PartyOpen
	p.password = [32]byte{}
	if len(password) != 0 {
		p.mode = wire.PartyLocked
		p.password = sha256.Sum256(password)
	}
	p.advanceView()
}

func (w *World) onPartyManagerRequest(s *net.Session, pkt []byte) {
	p := w.players[s]
	q, ok := wire.ParsePartyManagerRequest(pkt)
	if !ok || p == nil || !p.InWorld || p.Char == nil {
		return
	}
	if p.lastPartyManagerID != 0 && int32(q.ID-p.lastPartyManagerID) <= 0 {
		return
	}
	p.lastPartyManagerID = q.ID
	now := w.now()
	if now.Before(p.nextPartyManager) {
		s.Send(wire.BuildPartyManagerState(wire.PartyManagerState{ID: q.ID, Status: wire.PartyBusy}))
		return
	}
	p.nextPartyManager = now.Add(250 * time.Millisecond)
	status := w.applyPartyManagerRequest(p, q, now)
	s.Send(wire.BuildPartyManagerState(w.partyManagerState(p, q, status)))
}

func (w *World) applyPartyManagerRequest(p *Player, q wire.PartyManagerRequest, now time.Time) byte {
	switch q.Action {
	case wire.PartyBrowse:
		return wire.PartyOK
	case wire.PartyCreate, wire.PartyJoin:
		if p.Party != nil {
			return wire.PartyAlreadyJoined
		}
		if w.criticalPartyReserved(p) {
			return wire.PartyBusy
		}
		if q.Action == wire.PartyCreate {
			party := &Party{}
			w.identifyParty(party)
			party.publish(q.Password)
			w.addPartyPlayer(party, p)
			return wire.PartyOK
		}
		return w.joinListedParty(p, q, now)
	}

	party := p.Party
	if party == nil || party.closed || party.group != q.Group || party.view != q.View {
		return wire.PartyUnavailable
	}
	if q.Action != wire.PartyLeave && party.leader() != p {
		return wire.PartyNotLeader
	}
	if w.criticalPartyReserved(p) {
		return wire.PartyBusy
	}
	switch q.Action {
	case wire.PartyPublish:
		party.publish(q.Password)
	case wire.PartyHide:
		party.mode = wire.PartyUnlisted
		party.password = [32]byte{}
		party.advanceView()
	case wire.PartyLeave:
		w.removePartyPlayer(p)
	case wire.PartyKick, wire.PartyTransfer:
		target := w.playerByID(q.Target)
		index := party.indexOf(target)
		if index < 1 || target.Party != party || !target.InWorld {
			return wire.PartyUnavailable
		}
		if q.Action == wire.PartyKick {
			w.removePartyPlayer(target)
		} else {
			copy(party.Members[1:index+1], party.Members[:index])
			party.Members[0] = target
			party.advanceView()
			w.transferRuneTrackLeader(p, target)
			w.clearPartyHUD(party)
			w.syncParty(party)
		}
	default:
		return wire.PartyUnavailable
	}
	return wire.PartyOK
}

func (w *World) listedPartyFor(p *Player, party *Party) bool {
	return p != nil && w.listedPartyInSpace(w.gameplaySpaceForPlayer(p), party, nil)
}

func (w *World) listedPartyInSpace(space string, party *Party, ids *roomMembers) bool {
	if party.closed || party.mode == wire.PartyUnlisted {
		return false
	}
	for _, member := range party.Members {
		if member == nil || !member.InWorld || member.Char == nil || member.Party != party ||
			w.batchSpace(member, ids) != space {
			return false
		}
	}
	return len(party.Members) != 0
}

func (w *World) joinListedParty(p *Player, q wire.PartyManagerRequest, now time.Time) byte {
	for _, leader := range w.players {
		party := leader.Party
		if party == nil || party.group != q.Group || party.leader() != leader {
			continue
		}
		if !w.listedPartyFor(p, party) {
			return wire.PartyUnavailable
		}
		if len(party.Members) >= maxPartyMembers {
			return wire.PartyFull
		}
		if party.view != q.View {
			return wire.PartyUnavailable
		}
		if w.criticalPartyReserved(leader) {
			return wire.PartyBusy
		}
		if party.mode == wire.PartyLocked {
			if now.Before(p.nextPartyPassword) {
				return wire.PartyBusy
			}
			p.nextPartyPassword = now.Add(2 * time.Second)
			password := sha256.Sum256(q.Password)
			if subtle.ConstantTimeCompare(password[:], party.password[:]) != 1 {
				return wire.PartyWrongPassword
			}
		}
		w.addPartyPlayer(party, p)
		return wire.PartyOK
	}
	return wire.PartyUnavailable
}

func (w *World) partyManagerState(p *Player, q wire.PartyManagerRequest, status byte) wire.PartyManagerState {
	s := wire.PartyManagerState{ID: q.ID, Status: status}
	if party := p.Party; party != nil {
		w.identifyParty(party)
		s.Group, s.View, s.Mode = party.group, party.view, party.mode
		for _, member := range party.Members {
			s.Roster = append(s.Roster, wire.PartyRosterRow{ID: member.ID, Name: member.Char.Name})
		}
	}
	var ids roomMembers
	w.collectRoomMembers(&ids)
	space := w.batchSpace(p, &ids)
	var directory []wire.PartyDirectoryRow
	for _, leader := range w.players {
		party := leader.Party
		if party == nil || party.leader() != leader || !w.listedPartyInSpace(space, party, &ids) {
			continue
		}
		directory = append(directory, wire.PartyDirectoryRow{
			Group: party.group, View: party.view, Size: byte(len(party.Members)), Mode: party.mode,
			Leader: leader.Char.Name,
		})
	}
	sort.Slice(directory, func(i, j int) bool { return directory[i].Group < directory[j].Group })
	s.Total = uint32(len(directory))
	if s.Total != 0 {
		lastPage := (s.Total - 1) / wire.PartyDirectoryPage * wire.PartyDirectoryPage
		s.Offset = min(q.Offset, lastPage)
		s.Directory = directory[s.Offset:min(s.Offset+wire.PartyDirectoryPage, s.Total)]
	}
	return s
}

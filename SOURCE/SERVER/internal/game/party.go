package game

import (
	"encoding/binary"
	"log"
	"strings"
	"time"

	"wydgo/internal/net"
	"wydgo/internal/wire"
)

const (
	maxPartyMembers = wire.PartyRosterCapacity // Leader plus PartyList[12] in legacy TMSrv.
	partyInviteTTL  = 30 * time.Second
	partySectorSize = 128 // Eligible members must share the same 128x128 sector.
)

func (p *Party) leader() *Player {
	if p == nil || len(p.Members) == 0 {
		return nil
	}
	return p.Members[0]
}

func (p *Party) indexOf(member *Player) int {
	if p == nil || member == nil {
		return -1
	}
	for i, candidate := range p.Members {
		if candidate == member {
			return i
		}
	}
	return -1
}

// Party changes must also respect a reserved target: the requester may be an
// unrelated player who is not covered by the command dispatcher's own fence.
func (w *World) criticalPartyReserved(p *Player) bool {
	if p == nil {
		return false
	}
	if w.criticalPlayerReserved(p) || w.criticalRuneTrackLeaderReserved(p) {
		return true
	}
	if p.Party != nil {
		for _, member := range p.Party.Members {
			if w.criticalPlayerReserved(member) || w.criticalRuneTrackLeaderReserved(member) {
				return true
			}
		}
	}
	return false
}

// Cancel only an outstanding invitation. Zero clears the legacy HUD before
// a replacement invite or roster arrives on the same ordered session.
func (p *Player) cancelPartyInvite() {
	if p.InviteFrom == 0 {
		return
	}
	p.InviteFrom = 0
	p.InviteUntil = time.Time{}
	if p.Party == nil && p.InWorld && p.Session != nil && !p.Session.IsClosed() {
		p.Session.Send(wire.PartyRemove(0))
	}
}

func (w *World) onPartyRequest(s *net.Session, pkt []byte) {
	inviter := w.players[s]
	if inviter == nil || !inviter.InWorld || inviter.Char == nil {
		return
	}
	targetID, ok := partyRequestTarget(pkt)
	if !ok {
		log.Printf("[#%d] PARTY invalid invitation: rejected 0x37F packet (%d bytes)", s.ID, len(pkt))
		return
	}
	target := w.playerByID(targetID)
	if target == nil || target == inviter || !target.InWorld || target.Char == nil ||
		!w.playersShareGameplaySpace(inviter, target) ||
		!inView(inviter.X, inviter.Y, target.X, target.Y) {
		s.Send(wire.MessagePanel(w.msg("_WG_Player_Unavailable_Or_Out_Range")))
		return
	}
	if target.Party != nil {
		s.Send(wire.MessagePanel(w.msg("_NN_Have_Own_Party_Already")))
		return
	}
	if inviter.Party != nil {
		if inviter.Party.leader() != inviter {
			s.Send(wire.MessagePanel(w.msg("_WG_Only_Leader_Can_Invite")))
			return
		}
		if len(inviter.Party.Members) >= maxPartyMembers {
			s.Send(wire.MessagePanel(w.msg("_NN_Partys_Full")))
			return
		}
	}

	if w.criticalPartyReserved(inviter) || w.criticalPartyReserved(target) {
		s.Send(wire.MessagePanel(w.msgFor(inviter, "_WG_Party_Busy")))
		return
	}
	if target.InviteFrom != inviter.ID {
		target.cancelPartyInvite()
	}
	target.InviteFrom = inviter.ID
	target.InviteUntil = w.now().Add(partyInviteTTL)
	level, currentHP, maximumHP := playerLevel(inviter.Char), playerCurHP(inviter.Char), playerMaxHP(inviter.Char)
	target.Session.Send(wire.PartyRequest(inviter.ID, inviter.Char.Name, inviter.Char.Class,
		level, currentHP, maximumHP, target.ID))
	target.Session.Send(wire.MessageParameterized(-938, inviter.Char.Name))
	log.Printf("[#%d] PARTY invitation %s(%d) -> %s(%d)", s.ID,
		inviter.Char.Name, inviter.ID, target.Char.Name, target.ID)
}

// partyRequestTarget requires the 7.48 envelope (44 bytes, DWORD target at +40).
// Validate the complete target before narrowing to a live entity identity;
// the caller still validates target existence, range, and party state.
func partyRequestTarget(pkt []byte) (uint16, bool) {
	if len(pkt) != 44 {
		return 0, false
	}
	target := binary.LittleEndian.Uint32(pkt[40:44])
	if target == 0 || target > uint32(^uint16(0)) {
		return 0, false
	}
	return uint16(target), true
}

func (w *World) onPartyAccept(s *net.Session, pkt []byte) {
	member := w.players[s]
	if member == nil || !member.InWorld || member.Char == nil || member.Party != nil || len(pkt) < 30 {
		return
	}
	leaderID := binary.LittleEndian.Uint16(pkt[12:14])
	leader := w.playerByID(leaderID)
	name := cstr(pkt[14:30])
	// An old click may arrive after the inviter has been replaced.
	if member.InviteFrom == 0 || member.InviteFrom != leaderID {
		s.Send(wire.MessagePanel(w.msg("_WG_Party_Invitation_Expired")))
		return
	}
	if leader == nil || leader.Char == nil || !leader.InWorld ||
		(leader.Session != nil && leader.Session.IsClosed()) ||
		!w.now().Before(member.InviteUntil) || !w.playersShareGameplaySpace(member, leader) {
		member.cancelPartyInvite()
		s.Send(wire.MessagePanel(w.msg("_WG_Party_Invitation_Expired")))
		return
	}
	if !strings.EqualFold(name, leader.Char.Name) {
		s.Send(wire.MessagePanel(w.msg("_WG_Party_Invitation_Expired")))
		return
	}

	if w.criticalPartyReserved(member) || w.criticalPartyReserved(leader) {
		s.Send(wire.MessagePanel(w.msgFor(member, "_WG_Party_Busy")))
		return
	}
	party := leader.Party
	if party == nil {
		leader.cancelPartyInvite()
		party = &Party{Members: []*Player{leader}}
		leader.Party = party
	}
	if party.leader() != leader || len(party.Members) >= maxPartyMembers {
		member.cancelPartyInvite()
		s.Send(wire.MessagePanel(w.msg("_WG_Could_Not_Join_Party")))
		return
	}
	w.addPartyPlayer(party, member)
	log.Printf("[#%d] PARTY %s joined %s's party (%d members)", s.ID,
		member.Char.Name, leader.Char.Name, len(party.Members))
}

func (w *World) addPartyPlayer(party *Party, member *Player) {
	// A roster entry for the same leader replaces the pending legacy row.
	if leader := party.leader(); leader == nil || member.InviteFrom != leader.ID {
		member.cancelPartyInvite()
	}
	party.Members = append(party.Members, member)
	party.advanceView()
	member.Party = party
	member.InviteFrom = 0
	member.InviteUntil = time.Time{}
	w.syncParty(party)
}

func (w *World) onPartyRemove(s *net.Session, pkt []byte) {
	requester := w.players[s]
	if requester == nil || len(pkt) != 16 {
		return
	}
	// Zero remains a voluntary leave; high-word aliases must not become one.
	targetValue := binary.LittleEndian.Uint32(pkt[12:16])
	if targetValue > uint32(^uint16(0)) {
		return
	}
	targetID := uint16(targetValue)
	if requester.Party == nil {
		if targetID == 0 {
			requester.cancelPartyInvite()
		}
		return
	}
	target := requester
	if targetID != 0 && targetID != requester.ID {
		if requester.Party.leader() != requester {
			s.Send(wire.MessagePanel(w.msg("_WG_Only_Leader_Can_Remove_Members")))
			return
		}
		target = w.playerByID(targetID)
		if target == nil || target.Party != requester.Party {
			return
		}
	}
	if w.criticalPartyReserved(requester) || w.criticalPartyReserved(target) {
		s.Send(wire.MessagePanel(w.msgFor(requester, "_WG_Party_Busy")))
		return
	}
	w.removePartyPlayer(target)
}

func (w *World) syncParty(party *Party) {
	if party == nil || len(party.Members) == 0 {
		return
	}
	w.queueRosterSuffix(party, 0)
}

// Nested commands and acknowledgements share the outer publication boundary.
func (w *World) batchRoster() func() {
	w.rosterDepth++
	return w.flushRoster
}

func (w *World) flushRoster() {
	w.rosterDepth--
	if w.rosterDepth != 0 {
		return
	}
	for party, index := range w.rosterDirty {
		delete(w.rosterDirty, party)
		w.publishRosterSuffix(party, index)
	}
}

// The client's 0x37D handler removes an existing member and appends it again.
// Sending only the changed member rotates the list on regeneration, damage,
// or level changes. Replaying the canonical suffix keeps the panel stable;
// its packets travel together through the same TCP queue.
func (w *World) updatePartyMember(member *Player) {
	if member == nil || member.Party == nil || member.Char == nil {
		return
	}
	index := member.Party.indexOf(member)
	if index < 0 {
		return
	}
	w.queueRosterSuffix(member.Party, index)
}

func (w *World) queueRosterSuffix(party *Party, index int) {
	if w.rosterDepth > 0 {
		if w.rosterDirty == nil {
			w.rosterDirty = make(map[*Party]int)
		}
		if first, ok := w.rosterDirty[party]; !ok || index < first {
			w.rosterDirty[party] = index
		}
		return
	}
	w.publishRosterSuffix(party, index)
}

func (w *World) publishRosterSuffix(party *Party, index int) {
	for _, receiver := range party.Members {
		if receiver == nil || !receiver.InWorld {
			continue
		}
		// The prefix before the changed member is already in the correct order.
		// Resending only the suffix restores order with the fewest packets.
		for slot := index; slot < len(party.Members); slot++ {
			candidate := party.Members[slot]
			if candidate == nil || candidate.Char == nil || !candidate.InWorld {
				continue
			}
			level, currentHP, maximumHP := playerLevel(candidate.Char), playerCurHP(candidate.Char), playerMaxHP(candidate.Char)
			w.combatFrame(receiver, wire.PartyMember(candidate.ID, candidate.Char.Name, candidate.Char.Class,
				byte(slot), level, currentHP, maximumHP))
		}
	}
}

func (w *World) removePartyPlayer(leaving *Player) {
	w.removePartyPlayerMode(leaving, false)
}

// A Nightmare disconnect frees its slot but retains a one-member party so
// its survivor can still invite, leave, or accept the returning character.
func (w *World) removePartyPlayerMode(leaving *Player, reconnect bool) {
	if leaving == nil || leaving.Party == nil {
		return
	}
	party := leaving.Party
	index := party.indexOf(leaving)
	if index < 0 {
		leaving.Party = nil
		return
	}
	wasLeader := index == 0
	party.advanceView()
	party.Members = append(party.Members[:index], party.Members[index+1:]...)
	if wasLeader && len(party.Members) > 0 {
		w.transferRuneTrackLeader(leaving, party.Members[0])
	}
	leaving.Party = nil
	if leaving.InWorld {
		leaving.Session.Send(wire.PartyRemove(0))
	}

	if !reconnect && (len(party.Members) == 0 || (len(party.Members) == 1 && !party.managed)) {
		delete(w.rosterDirty, party)
		party.closed = true
		party.password = [32]byte{}
		for _, member := range party.Members {
			member.Party = nil
			if member.InWorld {
				member.Session.Send(wire.PartyRemove(0))
			}
		}
		return
	}
	if wasLeader {
		// The first remaining member inherits leadership. Clear the panel first
		// so the client does not keep highlighting the previous leader.
		w.clearPartyHUD(party)
	} else {
		for _, member := range party.Members {
			if member.InWorld {
				member.Session.Send(wire.PartyRemove(leaving.ID))
			}
		}
	}
	w.syncParty(party)
}

func (w *World) clearPartyHUD(party *Party) {
	delete(w.rosterDirty, party)
	for _, member := range party.Members {
		if member.InWorld {
			member.Session.Send(wire.PartyRemove(0))
		}
	}
}

type partyExpShare struct {
	player *Player
	reward uint32
}

// partyExpShares gives each eligible member the full reward and applies the
// configured percentage per participant. Only living members in the same
// 128x128 sector contribute to the bonus and receive experience.
func partyExpShares(killer *Player, reward, bonusPerMember uint32) []partyExpShare {
	return partyExpSharesFiltered(killer, reward, bonusPerMember, nil)
}

// partyExpShares applies the same rules as the compatibility helper above,
// plus the World gameplay-space boundary used by real kill paths. A party
// member in another event runtime or in the public world never receives EXP
// from a kill it cannot observe.
func (w *World) partyExpShares(killer *Player, reward, bonusPerMember uint32) []partyExpShare {
	return partyExpSharesFiltered(killer, reward, bonusPerMember, func(member *Player) bool {
		return w.playersShareGameplaySpace(killer, member)
	})
}

// partyKillRewardShares selects the union of EXP-eligible participants and
// members that can repay EXP debt or progress an active hatchling on this kill,
// counting the party EXP bonus only for EXP-eligible members.
func (w *World) partyKillRewardShares(killer *Player, mob *Mob, reward, bonusPerMember uint32) []partyExpShare {
	return partyRewardSharesFiltered(killer, reward, bonusPerMember,
		func(member *Player) bool {
			return w.playersShareGameplaySpace(killer, member)
		},
		func(member *Player) bool {
			return member != nil && member.Char != nil &&
				(member.Char.Hold > 0 || w.hasEligibleMountHunt(member, mob))
		},
	)
}

func partyExpSharesFiltered(killer *Player, reward, bonusPerMember uint32,
	sameSpace func(*Player) bool) []partyExpShare {
	return partyRewardSharesFiltered(killer, reward, bonusPerMember, sameSpace, nil)
}

func partyRewardSharesFiltered(killer *Player, reward, bonusPerMember uint32,
	sameSpace, extraEligible func(*Player) bool) []partyExpShare {
	if killer == nil {
		return nil
	}
	participants := make([]*Player, 0, 1)
	expEligibleCount := 0
	if killer.Party != nil {
		for _, member := range killer.Party.Members {
			if member == nil || !member.InWorld || member.Char == nil || playerCurHP(member.Char) == 0 {
				continue
			}
			if sameSpace != nil && !sameSpace(member) {
				continue
			}
			if member.X/partySectorSize != killer.X/partySectorSize ||
				member.Y/partySectorSize != killer.Y/partySectorSize {
				continue
			}
			if canReceiveMortalExperience(member.Char) {
				expEligibleCount++
				participants = append(participants, member)
			} else if extraEligible != nil && extraEligible(member) {
				participants = append(participants, member)
			}
		}
	} else if killer.Char != nil {
		if canReceiveMortalExperience(killer.Char) {
			expEligibleCount = 1
			participants = append(participants, killer)
		} else if extraEligible != nil && extraEligible(killer) {
			participants = append(participants, killer)
		} else {
			return nil
		}
	} else {
		return nil
	}
	percent := uint64(100) + uint64(bonusPerMember)*uint64(expEligibleCount)
	boosted := uint64(reward) * percent / 100
	if boosted > uint64(^uint32(0)) {
		boosted = uint64(^uint32(0))
	}
	shares := make([]partyExpShare, 0, len(participants))
	for _, member := range participants {
		shares = append(shares, partyExpShare{player: member, reward: uint32(boosted)})
	}
	return shares
}

type partyVitals struct{ level, hp, maxHP uint32 }

func currentPartyVitals(p *Player) partyVitals {
	if p == nil || p.Party == nil || p.Char == nil {
		return partyVitals{}
	}
	return partyVitals{playerLevel(p.Char), playerCurHP(p.Char), playerMaxHP(p.Char)}
}
func (w *World) publishPartyChange(p *Player, before partyVitals) {
	if p != nil && p.Party != nil && currentPartyVitals(p) != before {
		w.updatePartyMember(p)
	}
}

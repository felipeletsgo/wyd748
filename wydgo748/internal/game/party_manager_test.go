package game

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"wydgo/internal/wire"
)

func partyManagerPacket(q wire.PartyManagerRequest) []byte {
	b := inboundPacket(wire.OpPartyManagerRequest, wire.PartyManagerReqSize)
	binary.LittleEndian.PutUint16(b[12:], wire.PartyManagerVersion)
	b[14] = q.Action
	binary.LittleEndian.PutUint32(b[16:], q.ID)
	binary.LittleEndian.PutUint32(b[20:], q.Offset)
	binary.LittleEndian.PutUint32(b[24:], q.Group)
	binary.LittleEndian.PutUint32(b[28:], q.View)
	binary.LittleEndian.PutUint16(b[32:], q.Target)
	copy(b[36:], q.Password)
	return b
}

func readPartyManagerPacket(t *testing.T, p *Player) []byte {
	t.Helper()
	for {
		frame, ok := p.Session.DequeuePacketForTest()
		if !ok {
			t.Fatal("missing party manager state")
		}
		b, checksum, err := wire.ReadPacket(bytes.NewReader(frame))
		if err != nil || !checksum {
			t.Fatalf("invalid outbound frame: checksum=%v err=%v", checksum, err)
		}
		if wire.ParseHeader(b).Type == wire.OpPartyManagerState {
			if len(b) != wire.PartyManagerStateSize {
				t.Fatalf("party manager state size = %d", len(b))
			}
			return b
		}
	}
}

func TestPartyManagerLifecycleThroughDispatch(t *testing.T) {
	leader, _ := networkedTestPlayer(1, "Leader", 2100, 2100)
	member, _ := networkedTestPlayer(2, "Member", 2300, 2300)
	observer, _ := networkedTestPlayer(3, "Observer", 2102, 2100)
	w, st := economyWorld(leader, member, observer)
	var id uint32
	send := func(p *Player, q wire.PartyManagerRequest, status byte) []byte {
		t.Helper()
		p.nextPartyManager = time.Time{}
		id++
		q.ID = id
		w.handle(command{s: p.Session, pkt: partyManagerPacket(q)})
		got := readPartyManagerPacket(t, p)
		if got[14] != status || binary.LittleEndian.Uint32(got[16:]) != id {
			t.Fatalf("action %d: status=%d want=%d", q.Action, got[14], status)
		}
		return got
	}
	password := []byte("Party$secret23")
	got := send(leader, wire.PartyManagerRequest{Action: wire.PartyCreate, Password: password}, wire.PartyOK)
	party := leader.Party
	if party == nil || got[15] != wire.PartyLocked || got[36] != 1 || got[37] != 1 || bytes.Contains(got, password) {
		t.Fatal("locked group was not projected without the password")
	}
	if _, ok := instancePartyMembers(leader, "party"); ok {
		t.Fatal("a recruiting leader alone qualified for party-only entry")
	}
	got = send(observer, wire.PartyManagerRequest{Action: wire.PartyBrowse}, wire.PartyOK)
	if got[36] != 1 || got[37] != 0 || got[49] != wire.PartyLocked {
		t.Fatal("observer received the wrong listing or private roster")
	}
	join := wire.PartyManagerRequest{Action: wire.PartyJoin, Group: party.group, View: party.view, Password: []byte("bad")}
	send(member, join, wire.PartyWrongPassword)
	join.Password = password
	send(member, join, wire.PartyBusy)
	member.nextPartyPassword = time.Time{}
	send(member, join, wire.PartyOK)
	if member.Party != party || len(party.Members) != 2 {
		t.Fatal("correct password did not join the existing group")
	}
	send(observer, join, wire.PartyUnavailable)
	action := wire.PartyManagerRequest{Action: wire.PartyKick, Group: party.group, View: party.view, Target: leader.ID}
	send(member, action, wire.PartyNotLeader)
	action.Action, action.Target = wire.PartyTransfer, member.ID
	send(leader, action, wire.PartyOK)
	if party.leader() != member {
		t.Fatal("transfer did not change leadership")
	}
	action.Action, action.Target = wire.PartyKick, leader.ID
	send(member, action, wire.PartyUnavailable)
	action.View = party.view
	send(member, action, wire.PartyOK)
	if leader.Party != nil || member.Party != party || len(party.Members) != 1 {
		t.Fatal("kick did not retain the managed group for its remaining member")
	}
	send(member, wire.PartyManagerRequest{Action: wire.PartyHide, Group: party.group, View: party.view}, wire.PartyOK)
	got = send(observer, wire.PartyManagerRequest{Action: wire.PartyBrowse}, wire.PartyOK)
	if got[36] != 0 {
		t.Fatal("hidden party still appears")
	}
	join.View, join.Password = party.view, nil
	send(observer, join, wire.PartyUnavailable)
	send(member, wire.PartyManagerRequest{Action: wire.PartyPublish, Group: party.group, View: party.view}, wire.PartyOK)
	join.View = party.view
	send(observer, join, wire.PartyOK)
	send(member, wire.PartyManagerRequest{Action: wire.PartyLeave, Group: party.group, View: party.view}, wire.PartyOK)
	if observer.Party != party || party.leader() != observer {
		t.Fatal("leave did not promote the remaining member")
	}
	send(observer, wire.PartyManagerRequest{Action: wire.PartyLeave, Group: party.group, View: party.view}, wire.PartyOK)
	if observer.Party != nil || !party.closed || st.batchSaves != 0 {
		t.Fatal("last leave did not close the transient group")
	}
	w.handle(command{s: leader.Session, pkt: partyManagerPacket(wire.PartyManagerRequest{Action: wire.PartyCreate, ID: 1})})
	if leader.Party != nil {
		t.Fatal("replayed create reopened the group")
	}
}

func TestPartyManagerDirectoryPagingAndSpace(t *testing.T) {
	viewer, _ := networkedTestPlayer(1, "Viewer", 2100, 2100)
	players := []*Player{viewer}
	for id := uint16(2); id <= 14; id++ {
		p, _ := networkedTestPlayer(id, "Leader", 2100, 2100)
		players = append(players, p)
	}
	w, _ := economyWorld(players...)
	for _, p := range players[1:] {
		w.applyPartyManagerRequest(p, wire.PartyManagerRequest{Action: wire.PartyCreate}, w.now())
	}
	foreign := players[len(players)-1]
	w.itemInstances = map[string]*ItemInstance{
		"private-room": {RuntimeID: "private-room", MemberIDs: []uint16{foreign.ID}},
	}
	state := w.partyManagerState(viewer, wire.PartyManagerRequest{Offset: 9990}, wire.PartyOK)
	if state.Total != 12 || state.Offset != 10 || len(state.Directory) != 2 ||
		state.Directory[0].Group >= state.Directory[1].Group {
		t.Fatalf("invalid last page: %+v", state)
	}
	q := wire.PartyManagerRequest{Action: wire.PartyJoin, Group: foreign.Party.group, View: foreign.Party.view}
	if status := w.applyPartyManagerRequest(viewer, q, w.now()); status != wire.PartyUnavailable {
		t.Fatalf("cross-runtime join status = %d", status)
	}
}

package game

import (
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestL9RuneDepartureDuringWrite(t *testing.T) {
	for _, action := range []string{"registration", "donation", "floor"} {
		for _, mode := range []string{"commit", "reject", "unknown"} {
			t.Run(action+"/"+mode, func(t *testing.T) {
				w, p, member, _, clock := runeTrackTestWorld(t)
				var inst *ItemInstance
				if action == "donation" {
					inst = enterRuneTrack(t, w, p, clock, 6)
					npc := runeMob(t, w, inst, 5775)
					p.X, p.Y = npc.X+1, npc.Y
					p.Char.X, p.Char.Y = p.X, p.Y
					w.updatePlayerSpatial(p)
					p.Char.Gold = 60000000
				} else if action == "floor" {
					inst = enterRuneTrack(t, w, p, clock, 0)
					clock.Advance(31 * time.Second)
					w.tickItemInstances(clock.Now())
					for i := 0; i < model.PlayerCarrySlots; i++ {
						p.Char.Inv[i] = model.Item{Index: 5134}
					}
					inst.RuneTrack.Parties[0].PendingReward = true
					inst.RuneTrack.Parties[0].Gold = 311
				}
				claimCriticalTestPlayers(t, w, p, member)
				gate, release := criticalGate(t)
				base := &criticalTestStore{entered: make(chan criticalWrite, 4), release: gate}
				if mode == "reject" {
					base.failure = criticalCertifiedRejection(t)
				}
				if mode == "unknown" {
					base.failure = errors.New("missing rune receipt")
				}
				q := newCriticalTestQueue(t, &criticalInstanceRowsTestStore{&criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}}, 1, 4)
				t.Cleanup(release)
				w.criticalWrites = newCriticalPersistenceOwner(q)
				w.criticalAccountContainment = true
				original := *p.Char
				other := *member.Char
				switch action {
				case "registration":
					w.startUxmal(p.Session, p)
					inst = w.itemInstances["uxmal:0"]
				case "donation":
					packet := make([]byte, 16)
					binary.LittleEndian.PutUint32(packet[12:], 23000000)
					w.donateRuneTrackGold(p, packet)
				case "floor":
					if !w.grantRuneTrackParty(inst, 0, clock.Now()) {
						t.Fatal("award not admitted")
					}
				}
				write := awaitCriticalWrite(t, base.entered)
				if len(write.instanceKeys) != 1 || write.instanceKeys[0].RuntimeID != inst.RuntimeID || !w.criticalInstanceRuntimeReserved(inst.RuntimeID) {
					t.Fatal("missing room reservation")
				}
				party := p.Party
				request := wire.PartyManagerRequest{Action: wire.PartyTransfer, Target: member.ID, Group: party.group, View: party.view}
				if w.applyPartyManagerRequest(p, request, clock.Now()) != wire.PartyBusy || party.leader() != p {
					t.Fatal("voluntary transfer escaped")
				}
				w.removePartyPlayer(p)
				if action == "floor" {
					clock.Advance(groundItemLifetime + time.Second)
					w.expireGroundItems(clock.Now())
					if len(w.groundItems) != 2 {
						t.Fatalf("reserved drops %d", len(w.groundItems))
					}
					for _, drop := range w.groundItems {
						if drop.criticalDrop == 0 || drop.OwnerUID != p.Char.UID {
							t.Fatal("exposed reward")
						}
					}
				}
				if p.Char.Gold != original.Gold || p.Char.Inv != original.Inv || member.Char.Inv != other.Inv {
					t.Fatal("published before receipt")
				}
				release()
				w.applyCriticalCompletion(awaitCriticalResult(t, q))
				w.drainPendingRuneTrackLeaders()
				if w.criticalInstanceRuntimeReserved(inst.RuntimeID) != (mode == "unknown") || w.shuttingDown {
					t.Fatal("incorrect quarantine")
				}
				if mode != "commit" && (p.Char.Gold != original.Gold || p.Char.Inv != original.Inv || member.Char.Inv != other.Inv) {
					t.Fatal("unconfirmed payment")
				}
				if action == "registration" && mode != "commit" {
					if len(inst.RuneTrack.Parties) != 0 {
						t.Fatal("unconfirmed registration")
					}
					return
				}
				group := inst.RuneTrack.Parties[0]
				expected := runeTrackRef(member)
				if mode == "unknown" {
					expected = runeTrackRef(p)
				}
				if group.Leader != expected {
					t.Fatalf("wrong promoted leader %v", group.Leader)
				}
				if mode != "unknown" && len(w.pendingRuneTrackLeaders) != 0 {
					t.Fatal("stranded transfer")
				}
				if mode == "commit" {
					for _, a := range write.accounts {
						owner := p
						if a.Name == member.Account.Name {
							owner = member
						}
						if owner.Char.Inv != a.Chars[owner.CharSlot].Inv || owner.Char.Gold != a.Chars[owner.CharSlot].Gold {
							t.Fatal("receipt mismatch")
						}
					}
				}
				switch action {
				case "registration":
					if original.Inv[0].Index != 5134 || p.Char.Inv[0].Index != 0 {
						t.Fatal("ticket")
					}
				case "donation":
					if mode == "commit" {
						if p.Char.Gold != 37000000 || inst.RuneTrack.Targets[0] != 77 {
							t.Fatal("donation mismatch")
						}
					} else if inst.RuneTrack.Targets[0] != 100 {
						t.Fatal("unpaid reduction")
					}
				case "floor":
					if mode == "reject" && len(w.groundItems) != 0 {
						t.Fatal("rejected drops leaked")
					}
					if group.Rewarded != (mode == "commit") || group.PendingReward == group.Rewarded {
						t.Fatal("wrong reward flag")
					}
					if mode == "commit" {
						if p.Char.Gold != original.Gold+311 || member.Char.Gold != other.Gold || len(w.groundItems) != 2 {
							t.Fatal("award shifted")
						}
						for _, drop := range w.groundItems {
							if drop.criticalDrop != 0 || !drop.Expire.Equal(clock.Now().Add(groundItemLifetime)) || !drop.ProtectedUntil.Equal(clock.Now().Add(groundItemProtection)) {
								t.Fatal("short pickup window")
							}
						}
						w.expireGroundItems(clock.Now().Add(groundItemLifetime))
						if len(w.groundItems) != 0 {
							t.Fatal("leaked expired drops")
						}
					}
				}
			})
		}
	}
}

func TestL9RuneChargeReceiptsPostgres(t *testing.T) {
	pg := final3Database(t)
	w, p, member, _, clock := runeTrackTestWorld(t)
	third, _ := networkedTestPlayer(3, "RThird", 3281, 1681)
	w.players[third.Session], w.playersByID[third.ID] = third, third
	w.updatePlayerSpatial(third)
	third.Party = p.Party
	p.Party.Members = append(p.Party.Members, third)
	p.Char.Gold = 60000000
	p.Char.Inv[0] = model.Item{Index: 5134}
	if !setItemSanc(&p.Char.Inv[0], 6) {
		t.Fatal("invalid ticket")
	}
	member.Char.Gold = 40000000
	for _, pl := range p.Party.Members {
		uid, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}
		pl.Account.Name, pl.Account.PasswordHash = "r9"+uid[:9], "test-hash"
		pl.Char.Name, pl.Char.UID = "R9"+uid[:9], uid
		w.indexPlayerCharacter(pl)
		if err := pg.CreateAccount(pl.Account); err != nil {
			t.Fatal(err)
		}
	}
	claimCriticalTestPlayers(t, w, p, member, third)
	q := newCriticalTestQueue(t, pg, 1, 4)
	w.store, w.criticalWrites = pg, newCriticalPersistenceOwner(q)
	w.startUxmal(p.Session, p)
	result := awaitCriticalResult(t, q)
	if result.err != nil {
		t.Fatal(result.err)
	}
	inst := w.itemInstances["uxmal:6"]
	w.removePartyPlayer(p)
	saved, err := pg.LoadAccount(p.Account.Name)
	if err != nil || saved.Chars[0].Inv[0].Index != 0 || p.Char.Inv[0].Index != 5134 || len(inst.RuneTrack.Parties) != 0 {
		t.Fatal("ticket receipt", err)
	}
	w.applyCriticalCompletion(result)
	if p.Char.Inv[0].Index != 0 || inst.RuneTrack.Parties[0].Leader != runeTrackRef(member) {
		t.Fatal("missing successor")
	}
	clock.Advance(4 * time.Minute)
	w.tickItemInstances(clock.Now())
	result = awaitCriticalResult(t, q)
	if result.err != nil {
		t.Fatal(result.err)
	}
	w.applyCriticalCompletion(result)
	if inst.State != "preparation" || w.itemInstanceForPlayer(member.ID) != inst || w.itemInstanceForPlayer(third.ID) != inst || w.itemInstanceForPlayer(p.ID) != nil {
		t.Fatal("wrong entrant set")
	}
	npc := runeMob(t, w, inst, 5775)
	member.X, member.Y = npc.X+1, npc.Y
	member.Char.X, member.Char.Y = member.X, member.Y
	w.updatePlayerSpatial(member)
	packet := make([]byte, 16)
	binary.LittleEndian.PutUint32(packet[12:], 13000000)
	w.donateRuneTrackGold(member, packet)
	result = awaitCriticalResult(t, q)
	if result.err != nil {
		t.Fatal(result.err)
	}
	w.removePartyPlayer(member)
	saved, err = pg.LoadAccount(member.Account.Name)
	if err != nil || saved.Chars[0].Gold != 27000000 || member.Char.Gold != 40000000 || inst.RuneTrack.Targets[0] != 100 {
		t.Fatal("gold receipt", err)
	}
	w.applyCriticalCompletion(result)
	if member.Char.Gold != 27000000 || inst.RuneTrack.Targets[0] != 87 || inst.RuneTrack.Parties[0].Leader != runeTrackRef(third) || len(q.pending) != 0 || w.shuttingDown {
		t.Fatal("lost charge or second successor")
	}
}

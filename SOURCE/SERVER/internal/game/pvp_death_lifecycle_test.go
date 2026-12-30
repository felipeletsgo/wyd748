package game

import (
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func addPvPTestPlayer(w *World, id uint16, name string, x, y uint16) *Player {
	p, _ := networkedTestPlayer(id, name, x, y)
	w.players[p.Session], w.playersByID[p.ID] = p, p
	claimPlayers(w)
	w.indexPlayerCharacter(p)
	settleWrites(w)
	w.updatePlayerSpatial(p)
	settleWrites(w)
	return p
}

func readPvPTestPackets(t *testing.T, p *Player) [][]byte {
	t.Helper()
	var packets [][]byte
	for pkt, ok := p.Session.DequeuePacketForTest(); ok; pkt, ok = p.Session.DequeuePacketForTest() {
		if !wire.Decrypt(pkt) {
			t.Fatalf("invalid outbound packet for %s", p.Char.Name)
		}
		packets = append(packets, pkt)
	}
	return packets
}

func TestPvPLethalAreaSettlesAllVictimsInOneBatch(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	const skillID = 0 // Heaven's Dust
	for _, outcome := range []string{"commit", "rejected", "indeterminate"} {
		t.Run(outcome, func(t *testing.T) {
			w, killer, first, clock := fixture.duel(0, 3)
			second := addPvPTestPlayer(w, 3, "SecondVictim", first.X, first.Y+1)
			witness := addPvPTestPlayer(w, 4, "Witness", first.X, first.Y+12)
			private := addPvPTestPlayer(w, 5, "PrivateObserver", first.X, first.Y+2)
			instance := privateTestInstance("audience-runtime", private.ID)
			w.itemInstances = map[string]*ItemInstance{instance.RuntimeID: instance}
			victims := []*Player{first, second}
			fighters := []*Player{killer, first, second}
			viewers := []*Player{killer, first, second, witness}
			victimY := [2]uint16{first.Y, second.Y}
			for _, observer := range append(viewers, private) {
				for _, victim := range victims {
					if observer != victim {
						observer.show(victim.ID)
					}
				}
			}
			killer.Char.CP, first.Char.CP, second.Char.CP = 20, -10, 0
			killer.Char.Exp, killer.Char.Gold = 200_000, 600
			for i, victim := range victims {
				victim.Char.Exp, victim.Char.Gold = 800_000+uint32(i)*100_000, 1500+uint32(i)
				victim.Char.Hold = 7 + uint32(i)
				w.recalcPlayer(victim.Char)
				pvpTestRouteNorth(t, w, victim, "22")
				setPlayerCurHP(victim.Char, uint32(11+i))
			}
			for _, p := range append(viewers, private) {
				drainPackets(p)
			}
			type combatBalance struct {
				cp              int16
				exp, gold, hold uint32
			}
			balance := func(ch *model.Char) combatBalance {
				return combatBalance{ch.CP, ch.Exp, ch.Gold, ch.Hold}
			}
			before := make(map[string]combatBalance)
			proposed := make(map[string]combatBalance)
			beforeHP := make(map[*Player]uint32)
			for _, p := range fighters {
				before[p.Account.Name] = balance(p.Char)
				beforeHP[p] = playerCurHP(p.Char)
				ch := cloneCharacterState(p.Char)
				if p == killer {
					ch.CP -= 6
				} else {
					addHeldExperienceDeathDebt(&ch)
					if ch.CP < 0 {
						ch.CP++
					}
				}
				proposed[p.Account.Name] = balance(&ch)
			}
			claimCriticalTestPlayers(t, w, fighters...)
			gate, release := criticalGate(t)
			backend := &criticalTestStore{entered: make(chan criticalWrite, 4), release: gate}
			switch outcome {
			case "rejected":
				backend.failure = criticalCertifiedRejection(t)
			case "indeterminate":
				backend.failure = errors.New("injected lost commit acknowledgement")
			}
			queue := newCriticalTestQueue(t, &criticalBatchTestStore{backend}, 1, 3)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(queue)
			if !pvpTestCast(t, w, killer, first, skillID) {
				t.Fatal("lethal area skill did not cast")
			}
			write := awaitCriticalWrite(t, backend.entered)
			if len(write.accounts) != 3 || len(queue.pending) != 1 {
				t.Fatalf("lethal cast queued %d accounts in %d writes", len(write.accounts), len(queue.pending))
			}
			accountNames := make(map[string]bool)
			for _, snapshot := range write.accounts {
				want, exists := proposed[snapshot.Name]
				if !exists || accountNames[snapshot.Name] || balance(&snapshot.Chars[0]) != want {
					t.Fatalf("wrong or duplicate proposal for %s", snapshot.Name)
				}
				accountNames[snapshot.Name] = true
				if snapshot.Name != killer.Account.Name && playerCurHP(&snapshot.Chars[0]) != 0 {
					t.Fatalf("dead victim %s was saved alive", snapshot.Name)
				}
			}
			for _, victim := range victims {
				if playerCurHP(victim.Char) != beforeHP[victim] || !victim.DeadAt.IsZero() ||
					victim.LastAttackerID != killer.ID {
					t.Fatalf("lethal state changed before acknowledgement for %s", victim.Char.Name)
				}
			}
			for _, viewer := range viewers {
				assertPendingPvPDeathUnpublished(t, viewer)
			}
			if private.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("combat or death leaked to another runtime")
			}
			for _, phase := range []string{"worker-held", "completed-unacknowledged"} {
				if phase == "completed-unacknowledged" {
					release()
					awaitReadyCriticalResults(t, queue, 1)
				}
				clock.Advance(time.Second)
				for i, victim := range victims {
					w.advancePlayerMovement(victim, w.now())
					if victim.Y != victimY[i] {
						t.Fatalf("%s moved a dead fighter", phase)
					}
				}
				w.onSkillAttack(killer, skillCastRequest{Skill: skillID, TargetID: first.ID})
				if pvpTestCast(t, w, first, first, 99) {
					t.Fatalf("%s admitted a replay or revival before settlement", phase)
				}
				pvpTestFrame(t, w, first, wire.Build(wire.OpRestart, first.ID, 12))
				if len(w.criticalDeferred[first.Session]) != 0 {
					t.Fatalf("%s retained recovery for a player who was still alive", phase)
				}
				for _, p := range fighters {
					if balance(p.Char) != before[p.Account.Name] || !w.criticalPlayerReserved(p) {
						t.Fatalf("%s installed penalties or lost the reservation for %s", phase, p.Char.Name)
					}
				}
				if len(queue.pending) != 1 {
					t.Fatalf("%s duplicated the lethal write", phase)
				}
			}
			drainPackets(killer)
			w.processCriticalCompletions(1)
			for _, p := range fighters {
				want := before[p.Account.Name]
				if outcome == "commit" {
					want = proposed[p.Account.Name]
				}
				if balance(p.Char) != want || w.criticalPlayerReserved(p) != (outcome == "indeterminate") {
					t.Fatalf("settlement %s produced wrong state or reservation for %s: %v", outcome, p.Char.Name, w.shutdownErr)
				}
				if p != killer {
					wantHP := beforeHP[p]
					if outcome == "commit" {
						wantHP = 0
					}
					if playerCurHP(p.Char) != wantHP || p.DeadAt.IsZero() != (outcome != "commit") {
						t.Fatalf("settlement %s left the wrong health or death timestamp for %s", outcome, p.Char.Name)
					}
				}
			}
			if outcome == "rejected" {
				assertRejectedKeptOnline(t, w, queue, fighters...)
			}
			if outcome == "indeterminate" {
				if !errors.Is(containedError(w), errCriticalPersistenceIndeterminate) || len(queue.pending) != 1 {
					t.Fatal("unknown outcome lost its retained transaction")
				}
				return
			}
			for _, viewer := range viewers {
				if outcome == "commit" {
					assertPvPOverkillAndDeath(t, viewer, killer, victims, skillID)
				} else {
					assertPendingPvPDeathUnpublished(t, viewer)
				}
			}
			if outcome == "rejected" {
				for _, victim := range victims {
					if len(victim.MoveAuthorityRoute) == 0 {
						t.Fatal("a rejected death cleared a living fighter's route")
					}
				}
				return
			}
			for i, victim := range victims {
				w.advancePlayerMovement(victim, w.now())
				if victim.Y != victimY[i] || len(victim.MoveAuthorityRoute) != 0 {
					t.Fatal("committed death left a usable movement route")
				}
			}
			clock.Advance(time.Minute)
			if pvpTestCast(t, w, killer, second, skillID) || len(queue.pending) != 0 {
				t.Fatal("attacking the corpse again created a write")
			}
		})
	}
}

func assertPendingPvPDeathUnpublished(t *testing.T, viewer *Player) {
	t.Helper()
	for _, pkt := range readPvPTestPackets(t, viewer) {
		switch wire.ParseHeader(pkt).Type {
		case wire.OpMessageWhisper, wire.OpCNFMobKill:
			t.Fatalf("%s received an uncommitted death packet", viewer.Char.Name)
		case wire.OpAttackOne:
			if len(pkt) == 60 && binary.LittleEndian.Uint32(pkt[56:60]) > 12 {
				t.Fatalf("%s received uncommitted lethal damage", viewer.Char.Name)
			}
		}
	}
}

func assertPvPOverkillAndDeath(t *testing.T, viewer, killer *Player, victims []*Player, skillID uint16) {
	t.Helper()
	damage, deaths := make(map[uint16]uint32), make(map[uint16]int)
	for _, pkt := range readPvPTestPackets(t, viewer) {
		switch wire.ParseHeader(pkt).Type {
		case wire.OpAttackOne:
			if len(pkt) == 60 && binary.LittleEndian.Uint16(pkt[24:26]) == skillID {
				victimID := binary.LittleEndian.Uint16(pkt[44:46])
				damage[victimID] = binary.LittleEndian.Uint32(pkt[56:60])
			}
		case wire.OpCNFMobKill:
			victimID := binary.LittleEndian.Uint16(pkt[16:18])
			deaths[victimID]++
			if damage[victimID] <= 12 || binary.LittleEndian.Uint16(pkt[18:20]) != killer.ID ||
				binary.LittleEndian.Uint32(pkt[12:16]) != viewer.Char.Hold ||
				binary.LittleEndian.Uint32(pkt[20:24]) != viewer.Char.Exp {
				t.Fatalf("wrong overkill/death packet sequence for %s and victim %d", viewer.Char.Name, victimID)
			}
		}
	}
	for _, victim := range victims {
		if deaths[victim.ID] != 1 {
			t.Fatalf("%s received %d death notices for %s", viewer.Char.Name, deaths[victim.ID], victim.Char.Name)
		}
	}
}

func TestPvPDeathAndReviveRematerializeForObservers(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for _, mode := range []string{"sephira-self", "foema-ally"} {
		t.Run(mode, func(t *testing.T) {
			w, killer, victim, clock := fixture.duel(0, 3)
			foema := addPvPTestPlayer(w, 3, "Foema", victim.X, victim.Y+2)
			foema.Char.Class, foema.Char.LearnedSkill = 1, 1<<(31-24)
			foema.Char.Score.Mastery[1] = 255
			w.recalcPlayer(foema.Char)
			setPlayerCurMP(foema.Char, playerMaxMP(foema.Char))
			w.store = &guildFlowStore{}
			foema.show(victim.ID)
			victim.show(foema.ID)
			setPlayerCurHP(victim.Char, 1)
			if !pvpTestSwing(t, w, killer, victim) || victim.DeadAt.IsZero() || playerCurHP(victim.Char) != 0 {
				t.Fatal("physical attack did not kill the target")
			}
			drainPackets(foema)
			drainPackets(killer)
			drainPackets(victim)
			clock.Advance(time.Second)
			if pvpTestSwing(t, w, victim, killer) {
				t.Fatal("dead player admitted a normal attack")
			}
			x, y := victim.X, victim.Y
			if mode == "foema-ally" {
				cost := foema.Char.Score.MaxMP / 10
				mana := playerCurMP(foema.Char)
				if pvpTestCast(t, w, foema, victim, 31) || playerCurMP(foema.Char) != mana {
					t.Fatal("Foema could revive a non-party corpse")
				}
				clock.Advance(time.Second)
				group := &Party{Members: []*Player{foema, victim}}
				foema.Party, victim.Party = group, group
				if !pvpTestCast(t, w, foema, victim, 31) || playerCurMP(foema.Char) != mana-cost ||
					playerCurHP(victim.Char) != playerMaxHP(victim.Char)/2 {
					t.Fatal("party revival did not restore half HP at the expected mana cost")
				}
			} else {
				if pvpTestCast(t, w, victim, killer, 99) || playerCurHP(victim.Char) != 0 {
					t.Fatal("dead self revival accepted a different target")
				}
				clock.Advance(time.Second)
				if !pvpTestCast(t, w, victim, victim, 99) || victim.X != x || victim.Y != y ||
					playerCurHP(victim.Char) != (playerMaxHP(victim.Char)+1)/100 || victim.LastAttackerID != 0 {
					t.Fatal("Sephira Resurrection did not revive in place with the expected HP")
				}
			}
			if !victim.DeadAt.IsZero() || !killer.hasVisible(victim.ID) {
				t.Fatal("revival retained death state or failed to restore visibility")
			}
			removed, recreated := false, false
			for _, pkt := range readPvPTestPackets(t, killer) {
				header := wire.ParseHeader(pkt)
				switch header.Type {
				case wire.OpRemoveMob:
					removed = removed || header.ID == victim.ID && binary.LittleEndian.Uint32(pkt[12:16]) == 3
				case wire.OpCreateMob:
					recreated = recreated || removed && binary.LittleEndian.Uint16(pkt[16:18]) == victim.ID
				}
			}
			if !removed || !recreated {
				t.Fatal("visible opponent did not receive corpse removal followed by living creation")
			}
			clock.Advance(time.Second)
			if !pvpTestSwing(t, w, victim, killer) {
				t.Fatal("revived player could not attack again")
			}
		})
	}
}

func TestInPlaceBlessRevivalKeepsDeathPositionUntilFreshMovement(t *testing.T) {
	w, killer, victim, clock := newPvPCatalogFixture(t).duel(0, 3)
	foema := addPvPTestPlayer(w, 3, "Foema", victim.X, victim.Y+2)
	witness := addPvPTestPlayer(w, 4, "WalkingWitness", victim.X+3, victim.Y+4)
	foema.Char.Class, foema.Char.LearnedSkill = 1, 1<<(31-24)
	foema.Char.Score.Mastery[1] = 255
	w.recalcPlayer(foema.Char)
	setPlayerCurMP(foema.Char, playerMaxMP(foema.Char))
	party := &Party{Members: []*Player{foema, victim}}
	foema.Party, victim.Party = party, party
	pvpTestRouteNorth(t, w, victim, "22")
	pvpTestRouteNorth(t, w, witness, "22")
	deadX, deadY, witnessY := victim.X, victim.Y, witness.Y
	setPlayerCurHP(victim.Char, 1)
	claimCriticalTestPlayers(t, w, killer, victim)
	gate, release := criticalGate(t)
	backend := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate}
	queue := newCriticalTestQueue(t, &criticalBatchTestStore{backend}, 1, 4)
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	if !pvpTestSwing(t, w, killer, victim) {
		t.Fatal("lethal swing was not admitted")
	}
	awaitCriticalWrite(t, backend.entered)
	release()
	w.applyCriticalCompletion(awaitCriticalResult(t, queue))
	if playerCurHP(victim.Char) != 0 || victim.DeadAt.IsZero() || victim.MovePublished ||
		len(victim.MoveAuthorityRoute) != 0 || victim.X != deadX || victim.Y != deadY || !witness.MovePublished {
		t.Fatal("lethal settlement did not clear only the victim's pending route")
	}
	fresh := addPvPTestPlayer(w, 5, "NewWitness", victim.X-2, victim.Y+4)
	if !w.showPlayerTo(fresh, victim) {
		t.Fatal("a fresh observer could not see the corpse")
	}
	for _, viewer := range []*Player{killer, victim, foema, fresh} {
		drainPlayerPackets(viewer)
	}
	w.criticalTeleportTiles = make(map[criticalTeleportTile]*Player)
	for y := foema.Y - 7; y <= foema.Y+7; y++ {
		for x := foema.X - 7; x <= foema.X+7; x++ {
			w.criticalTeleportTiles[criticalTile(x, y, "")] = foema
		}
	}
	if !pvpTestCast(t, w, foema, victim, 31) || playerCurHP(victim.Char) != playerMaxHP(victim.Char)/2 ||
		victim.X != deadX || victim.Y != deadY || !victim.DeadAt.IsZero() {
		t.Fatal("Bless Revival did not revive in place when all pull destinations were occupied")
	}
	for _, viewer := range []*Player{killer, fresh} {
		removed, created := false, false
		for _, packet := range readPvPTestPackets(t, viewer) {
			header := wire.ParseHeader(packet)
			switch {
			case header.Type == wire.OpRemoveMob && header.ID == victim.ID:
				removed = binary.LittleEndian.Uint32(packet[12:16]) == 3
			case header.Type == wire.OpCreateMob && binary.LittleEndian.Uint16(packet[16:18]) == victim.ID:
				if !removed || created || binary.LittleEndian.Uint16(packet[12:14]) != deadX || binary.LittleEndian.Uint16(packet[14:16]) != deadY {
					t.Fatalf("%s received an early, duplicate, or displaced living actor", viewer.Char.Name)
				}
				created = true
			}
		}
		if !created {
			t.Fatalf("%s did not receive the revived actor", viewer.Char.Name)
		}
	}
	clear(w.criticalTeleportTiles)
	clock.Advance(time.Second)
	w.advancePlayerMovement(victim, clock.Now())
	w.advancePlayerMovement(witness, clock.Now())
	if victim.X != deadX || victim.Y != deadY || witness.Y != witnessY-2 {
		t.Fatal("the old dead route resumed or the unrelated living route stopped")
	}
	pvpTestRouteNorth(t, w, victim, "2")
	clock.Advance(time.Second)
	w.advancePlayerMovement(victim, clock.Now())
	if victim.X != deadX || victim.Y != deadY-1 {
		t.Fatal("the revived player could not start a fresh route at its announced position")
	}
}

func TestPvPTowerWarKillPolicyThroughCombatPacket(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for _, scenario := range []struct {
		name           string
		active, allied bool
	}{
		{"active-opposing-kingdoms", true, false},
		{"active-same-kingdom", true, true},
		{"outside-war-window", false, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			w, store, a, b, clock := scheduledWarWorld(t, "2026-09-14 21:10")
			now := time.Unix(pvpTestStartUnix, 0)
			clock.Advance(now.Sub(clock.Now()))
			w.items, w.skills, w.rng = fixture.catalog.Items, fixture.catalog.Skills, fixedRNG{}
			w.terrain = pvpTestTerrain()
			if scenario.active {
				w.guilds.Wars.Tower = model.TowerWarState{
					Day: now.Format("2006-01-02"), Started: true, StartsAt: now.Add(-time.Minute),
					EndsAt: now.Add(20 * time.Minute), Kingdom: 7, InitialKingdom: 7, DefenderCaptures: 1,
				}
			}
			if scenario.allied {
				w.guilds.FindByID(2).Kingdom = 7
			}
			a.X, a.Y = towerWarArena.x1+1, towerWarArena.y1+1
			b.X, b.Y = a.X+1, a.Y
			for _, p := range []*Player{a, b} {
				p.Char.X, p.Char.Y = p.X, p.Y
				w.terrain.Attribute[int(p.Y)/4*model.AttributeWidth+int(p.X)/4] = 0x40
				w.updatePlayerSpatial(p)
				w.recalcPlayer(p.Char)
				setPlayerCurMP(p.Char, playerMaxMP(p.Char))
			}
			a.show(b.ID)
			b.show(a.ID)
			wantDeath := scenario.active && !scenario.allied
			a.PKMode = !wantDeath
			a.Char.CP, b.Char.CP = 15, -10
			a.Char.Exp, a.Char.Gold, b.Char.Exp, b.Char.Gold = 800_000, 700, 400_000, 900
			b.Char.Hold = 4
			setPlayerCurHP(b.Char, 1)
			if accepted := pvpTestSwing(t, w, a, b); accepted != wantDeath ||
				(playerCurHP(b.Char) == 0) != wantDeath || b.DeadAt.IsZero() == wantDeath {
				t.Fatalf("war attack accepted=%v HP=%d deadAt=%v", accepted, playerCurHP(b.Char), b.DeadAt)
			}
			if a.Char.CP != 15 || b.Char.CP != -10 || b.Char.Hold != 4 ||
				a.Char.Exp != 800_000 || a.Char.Gold != 700 || b.Char.Exp != 400_000 ||
				b.Char.Gold != 900 || store.gameSaves != 0 {
				t.Fatal("war combat applied open-PK penalties or rewards")
			}
		})
	}
}

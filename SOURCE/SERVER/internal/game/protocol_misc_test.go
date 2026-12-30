package game

import (
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestPingIsNativeNoResponseKeepalive(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	before := p.Session.QueuedPacketsForTest()

	w.onPing(p.Session, make([]byte, 12))
	settleWrites(w)

	if got := p.Session.QueuedPacketsForTest(); got != before {
		t.Fatalf("ping gerou resposta: fila %d -> %d", before, got)
	}
}

func TestPlayerChallengeRequestStoresInviteAndUsesNativePacket(t *testing.T) {
	requester, _ := networkedTestPlayer(1, "Requester", 2100, 2100)
	target, _ := networkedTestPlayer(2, "Target", 2101, 2100)
	w := worldWithNetworkedPlayers(requester, target)
	requester.show(target.ID)
	pkt := wire.StandardParm2(wire.OpPlayerChallenge, requester.ID, uint32(target.ID), 2)
	beforeTarget := target.Session.QueuedPacketsForTest()

	w.onPlayerChallenge(requester.Session, pkt)
	settleWrites(w)

	if target.ChallengeFrom != requester.ID || target.ChallengeMode != 2 || target.ChallengeUntil.Before(time.Now()) {
		t.Fatalf("convite nao registrado: from=%d mode=%d until=%v", target.ChallengeFrom, target.ChallengeMode, target.ChallengeUntil)
	}
	if got := target.Session.QueuedPacketsForTest(); got != beforeTarget+1 {
		t.Fatalf("convite nao foi enviado ao alvo: %d -> %d", beforeTarget, got)
	}
}

func TestPlayerChallengeRejectsInvalidModeAndForgedIdentity(t *testing.T) {
	requester, _ := networkedTestPlayer(1, "Requester", 2100, 2100)
	target, _ := networkedTestPlayer(2, "Target", 2101, 2100)
	w := worldWithNetworkedPlayers(requester, target)
	requester.show(target.ID)

	w.onPlayerChallenge(requester.Session, wire.StandardParm2(wire.OpPlayerChallenge, requester.ID, uint32(target.ID), 5))
	if target.ChallengeFrom != 0 || target.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("aceitacao sem convite foi tratada como solicitacao")
	}
	if state := w.security[requester.Session]; state == nil || state.violations != 1 {
		t.Fatalf("modo invalido nao gerou violacao: state=%+v", state)
	}
	w.onPlayerChallenge(requester.Session, wire.StandardParm2(wire.OpPlayerChallenge, target.ID, uint32(target.ID), 0))
	if target.ChallengeFrom != 0 || target.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("identidade forjada criou convite")
	}
	if state := w.security[requester.Session]; state == nil || state.violations != 2 {
		t.Fatalf("ID de sessao forjado nao gerou violacao: state=%+v", state)
	}
}

func TestPlayerChallengeAcceptsMenuInviteAndSettlesDuel(t *testing.T) {
	challenger, _ := networkedTestPlayer(1, "Challenger", 2100, 2100)
	target, _ := networkedTestPlayer(2, "Target", 2101, 2100)
	observer, _ := networkedTestPlayer(3, "Observer", 147, 4046)
	originViewer, _ := networkedTestPlayer(4, "OriginViewer", 2102, 2100)
	w := worldWithNetworkedPlayers(challenger, target, observer, originViewer)
	clock := newFakeClock(time.Date(2026, 11, 26, 18, 0, 0, 0, time.UTC))
	w.clock = clock
	var err error
	w.terrain, err = data.LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	if !w.showPlayerTo(originViewer, challenger) {
		t.Fatal("fixture did not publish the challenger to the public observer")
	}
	challenger.Char.Equip[mountSlot] = model.Item{Index: model.MountBabyBase}
	challenger.Char.Equip[mountSlot].SetMountHP(81)
	w.syncCriaPet(challenger)
	hatchling := w.findCriaPet(challenger.ID)
	if hatchling == nil || !originViewer.hasVisible(hatchling.ID) {
		t.Fatal("fixture did not publish the hatchling to the public observer")
	}
	challenger.Char.Class, challenger.Char.LearnedSkill = 2, 1<<8
	if !w.castSummon(challenger, model.SkillDef{Index: 56, InstanceValue: 1}, 100) || len(w.summons) != 2 {
		t.Fatal("fixture did not summon the combat follower in the public world")
	}
	challenger.show(target.ID)
	w.onPlayerChallenge(challenger.Session, wire.StandardParm2(wire.OpPlayerChallenge, challenger.ID, uint32(target.ID), 0))
	w.onChallengeDecision(target.Session, challengeFrame(target.ID, challenger.ID, target.ChallengeMode, target.ChallengeID))
	match := w.playerChallenge
	if match == nil || len(match.seats) != 2 || target.ChallengeFrom != 0 || !target.ChallengeUntil.IsZero() {
		t.Fatal("the native menu acceptance did not start exactly one duel")
	}
	if !challengeArena.contains(challenger.X, challenger.Y) || !challengeArena.contains(target.X, target.Y) ||
		challenger.Char.X != 2100 || target.Char.X != 2101 {
		t.Fatal("arena admission changed the public return position")
	}
	if !w.canInitiatePvP(challenger, target) || w.canInitiatePvP(observer, target) ||
		observer.hasVisible(target.ID) || w.challengeStepAllowed(target, 140, 4045) {
		t.Fatal("challenge admission did not isolate combat, observers and movement")
	}
	if len(w.summons) != 1 || w.findCriaPet(challenger.ID) != hatchling || hatchling.HP != 81 ||
		hatchling.InstanceID != challengeSpace || chebyshev(challenger.X, challenger.Y, hatchling.X, hatchling.Y) > summonFollowDistance ||
		!challenger.hasVisible(hatchling.ID) || originViewer.hasVisible(hatchling.ID) || observer.hasVisible(hatchling.ID) ||
		w.playerCanInteractWithMob(target, hatchling) {
		t.Fatal("arena entry must carry the passive hatchling and dismiss the combat summon")
	}
	w.onChallengeDecision(target.Session, challengeFrame(target.ID, challenger.ID, target.ChallengeMode, target.ChallengeID))
	if w.playerChallenge != match {
		t.Fatal("repeated acceptance replaced the match")
	}
	cp := challenger.Char.CP
	setPlayerCurHP(target.Char, 0)
	w.applyPvPKills(challenger, target)
	w.tickPlayerChallenge(clock.Now().Add(challengeScoreInterval))
	if w.playerChallenge != nil || challenger.X != 2100 || target.X != 2101 ||
		challenger.Char.CP != cp || playerCurHP(target.Char) == 0 {
		t.Fatal("duel did not return both characters alive without CP penalties")
	}
	if w.findCriaPet(challenger.ID) != hatchling || hatchling.HP != 81 || hatchling.InstanceID != "" ||
		chebyshev(challenger.X, challenger.Y, hatchling.X, hatchling.Y) > summonFollowDistance ||
		!challenger.hasVisible(hatchling.ID) || !originViewer.hasVisible(hatchling.ID) || observer.hasVisible(hatchling.ID) {
		t.Fatal("arena exit did not return the same hatchling to the public world")
	}
}

// A modified client must not reopen the window on another screen without a pause.
func TestInvitationsToOnePlayerHaveAMinimumInterval(t *testing.T) {
	inviter, _ := networkedTestPlayer(1, "Inviter", 2100, 2100)
	target, _ := networkedTestPlayer(2, "Target", 2101, 2100)
	w := worldWithNetworkedPlayers(inviter, target)
	clock := newFakeClock(time.Unix(1_800_000_000, 0))
	w.clock = clock
	inviter.show(target.ID)
	party := wire.PartyRequest(inviter.ID, "Inviter", 0, 1, 1, 1, target.ID)
	for name, invite := range map[string]func(){
		"challenge": func() {
			w.onPlayerChallenge(inviter.Session, wire.StandardParm2(wire.OpPlayerChallenge, inviter.ID, uint32(target.ID), 0))
		},
		"party": func() { w.onPartyRequest(inviter.Session, party); settleWrites(w) },
	} {
		drainPlayerPackets(target)
		invite()
		first := target.Session.QueuedPacketsForTest()
		if first == 0 {
			t.Fatalf("%s: the first invitation was not delivered", name)
		}
		clock.Advance(playerInviteCooldown - time.Millisecond)
		invite()
		if got := target.Session.QueuedPacketsForTest(); got != first {
			t.Fatalf("%s: repeated invitation reached the target", name)
		}
		clock.Advance(time.Millisecond)
		invite()
		if got := target.Session.QueuedPacketsForTest(); got != 2*first {
			t.Fatalf("%s: invitation after the interval = %d packets, want %d", name, got, 2*first)
		}
	}
}

func TestPlayerChallengeRejectsStaleAcceptAndReusedPlayerID(t *testing.T) {
	first, _ := networkedTestPlayer(1, "First", 2100, 2100)
	target, _ := networkedTestPlayer(2, "Target", 2101, 2100)
	inviter, _ := networkedTestPlayer(3, "Inviter", 2102, 2100)
	w := worldWithNetworkedPlayers(first, target, inviter)
	for _, source := range []*Player{first, inviter} {
		source.show(target.ID)
		w.onPlayerChallenge(source.Session, wire.StandardParm2(wire.OpPlayerChallenge, source.ID, uint32(target.ID), 0))
	}
	w.onChallengeDecision(target.Session, challengeFrame(target.ID, first.ID, target.ChallengeMode, target.ChallengeID))
	if target.ChallengeSession != inviter.Session {
		t.Fatal("the old response cancelled a newer invitation")
	}
	inviter.Session.Close()
	replacement, _ := networkedTestPlayer(inviter.ID, "Replacement", 2102, 2100)
	w.playersByID[inviter.ID] = replacement
	w.onChallengeDecision(target.Session, challengeFrame(target.ID, inviter.ID, target.ChallengeMode, target.ChallengeID))
	if target.ChallengeSession != nil || replacement.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("the new session inherited the old invitation")
	}
}

func TestPlayerChallengeCancelsOnInviterCharacterLogout(t *testing.T) {
	inviter, _ := networkedTestPlayer(1, "Inviter", 2100, 2100)
	target, _ := networkedTestPlayer(2, "Target", 2101, 2100)
	w := worldWithNetworkedPlayers(inviter, target)
	inviter.show(target.ID)
	w.onPlayerChallenge(inviter.Session, wire.StandardParm2(wire.OpPlayerChallenge, inviter.ID, uint32(target.ID), 0))
	if target.ChallengeSession != inviter.Session {
		t.Fatal("invitation setup failed")
	}
	w.removePlayerFromWorld(inviter, "test character logout")
	if target.ChallengeSession != nil || target.ChallengeFrom != 0 || !target.ChallengeUntil.IsZero() {
		t.Fatal("character logout did not cancel its outgoing invitation")
	}
}

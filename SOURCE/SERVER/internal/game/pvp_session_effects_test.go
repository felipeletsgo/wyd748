package game

import (
	"encoding/binary"
	"encoding/json"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func replacePvPTestSession(w *World, old *Player, id uint16) *Player {
	w.unregisterPlayerSpatial(old)
	settleWrites(w)
	w.unindexPlayerCharacter(old)
	settleWrites(w)
	delete(w.players, old.Session)
	delete(w.playersByID, old.ID)
	old.InWorld = false
	claimPlayers(w)
	player, _ := networkedTestPlayer(id, old.Char.Name, old.X, old.Y)
	*player.Char = cloneCharacterState(old.Char)
	clear(player.Char.Affects[:])
	player.PKMode = old.PKMode
	w.players[player.Session], w.playersByID[id] = player, player
	claimPlayers(w)
	w.indexPlayerCharacter(player)
	settleWrites(w)
	w.updatePlayerSpatial(player)
	settleWrites(w)
	return player
}

func pvpSidecarRoundTrip(t *testing.T, player *Player, now time.Time) *model.CharState {
	t.Helper()
	encoded, err := json.Marshal(buildCharState(player, now))
	if err != nil {
		t.Fatal(err)
	}
	var state model.CharState
	if err := json.Unmarshal(encoded, &state); err != nil {
		t.Fatal(err)
	}
	return &state
}

func TestPvPPoisonSidecarKeepsCadenceAndCurrentCasterID(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	w, caster, target, clock := fixture.duel(1, 3)
	start := w.now()
	if !pvpTestCast(t, w, caster, target, 40) {
		t.Fatal("Poison did not cast")
	}
	affect := activePlayerAffectAt(target.Char, 20, w.now())
	if affect == nil {
		t.Fatal("Poison did not apply")
	}
	tickDamage := uint32(affect.Level/2 + affect.Value)
	hp := playerCurHP(target.Char)
	clock.Advance(8 * time.Second)
	w.tickPlayerAffects(w.now())
	if playerCurHP(target.Char) != hp-tickDamage {
		t.Fatal("first Poison tick failed")
	}
	clock.Advance(time.Second)
	saved := pvpSidecarRoundTrip(t, target, w.now())
	formerCasterID := caster.ID
	caster = replacePvPTestSession(w, caster, 11)
	target = replacePvPTestSession(w, target, 12)
	w.applyCharState(target, saved, w.now())
	caster.show(target.ID)
	target.show(caster.ID)
	restored := activePlayerAffectAt(target.Char, 20, w.now())
	if restored == nil || restored.OwnerCharacterUID != caster.Char.UID ||
		restored.OwnerID != formerCasterID || !restored.NextTick.Equal(start.Add(16*time.Second)) ||
		!restored.ExpiresAt.Equal(start.Add(32*time.Second)) {
		t.Fatalf("sidecar restored the wrong Poison schedule or owner: %+v", restored)
	}
	for _, at := range []int{16, 24, 32} {
		deadline := start.Add(time.Duration(at) * time.Second)
		clock.Advance(deadline.Sub(w.now()) - time.Millisecond)
		before := playerCurHP(target.Char)
		w.tickPlayerAffects(w.now())
		if playerCurHP(target.Char) != before {
			t.Fatalf("Poison ticked before %ds", at)
		}
		clock.Advance(time.Millisecond)
		w.tickPlayerAffects(w.now())
		w.tickPlayerAffects(w.now())
		if playerCurHP(target.Char) != before-tickDamage {
			t.Fatalf("Poison tick at %ds was lost or duplicated", at)
		}
		for _, viewer := range []*Player{caster, target} {
			hits := 0
			for _, pkt := range readPvPTestPackets(t, viewer) {
				if wire.ParseHeader(pkt).Type != wire.OpAttackOne || len(pkt) != 52 {
					continue
				}
				hits++
				if binary.LittleEndian.Uint16(pkt[12:14]) != caster.ID ||
					binary.LittleEndian.Uint16(pkt[44:46]) != target.ID ||
					binary.LittleEndian.Uint32(pkt[48:52]) != tickDamage {
					t.Fatalf("wrong Poison source, target or damage for %s", viewer.Char.Name)
				}
			}
			if hits != 1 {
				t.Fatalf("%s received %d poison hits at %ds", viewer.Char.Name, hits, at)
			}
		}
	}
	if hasActiveAffectAt(target.Char, 20, w.now()) || playerCurHP(target.Char) != hp-4*tickDamage {
		t.Fatal("Poison did not finish its original four ticks")
	}
}

func TestPvPCancellationSidecarPreservesPotionBlockDeadline(t *testing.T) {
	catalog, volatiles := fairyDustCatalog(t)
	fixture := pvpCatalogFixture{catalog, pvpTestTerrain()}
	w, caster, target, clock := fixture.duel(0, 3)
	w.volatiles = volatiles
	start := w.now()
	if !pvpTestCast(t, w, caster, target, 100) {
		t.Fatal("Cancellation did not cast")
	}
	target.Char.Inv[0] = model.Item{Index: 400}
	setPlayerCurHP(target.Char, 500)
	clock.Advance(5 * time.Second)
	saved := pvpSidecarRoundTrip(t, target, w.now())
	target = replacePvPTestSession(w, target, 12)
	w.applyCharState(target, saved, w.now())
	status := activePlayerAffectAt(target.Char, 32, w.now())
	if status == nil || !status.ExpiresAt.Equal(start.Add(8*time.Second)) {
		t.Fatalf("Cancellation expiry lost or restarted: %+v", status)
	}
	usePotion := func() {
		pkt := wire.Build(wire.OpUseItem, target.ID, 36)
		copy(pkt[12:], useItemPacket(0, 0)[12:])
		pvpTestFrame(t, w, target, pkt)
	}
	usePotion()
	if target.Char.Inv[0].Index != 400 || playerCurHP(target.Char) != 500 || !target.PotionReadyAt.IsZero() {
		t.Fatal("reconnected character used its blocked potion")
	}
	clock.Advance(3 * time.Second)
	w.tickPlayerAffects(w.now())
	settleWrites(w)
	usePotion()
	if target.Char.Inv[0].Index != 0 || playerCurHP(target.Char) != 550 || hasActiveAffectAt(target.Char, 32, w.now()) {
		t.Fatal("restored Cancellation blocked a potion after its original deadline")
	}
}

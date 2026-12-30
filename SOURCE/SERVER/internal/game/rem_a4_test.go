package game

import (
	"testing"
	"wydgo/internal/model"
)

func TestRemA4Claims(t *testing.T) {
	inst := &ItemInstance{HellGatePendingRewards: []model.HellGateRewardClaim{{CharacterUID: "other"}}}
	w := inlineWorld(&World{guilds: &model.GuildRegistry{}, hellGateRewards: []model.HellGateRewardClaim{{CharacterUID: "other"}}, itemInstances: map[string]*ItemInstance{"nil": nil, "hg": inst}})
	w.guilds.Wars.Medals = []model.WarMedalClaim{{CharacterUID: "other"}}
	bad := (*World)(nil).hasPendingCelestialSealRewards("own") || w.hasPendingCelestialSealRewards("own") || w.hasPendingCelestialSealRewards("")
	w.guilds.Wars.Medals = append(w.guilds.Wars.Medals, model.WarMedalClaim{CharacterUID: "own"})
	m := w.hasPendingCelestialSealRewards("own")
	w.guilds.Wars.Medals, w.hellGateRewards = w.guilds.Wars.Medals[:1], append(w.hellGateRewards, model.HellGateRewardClaim{CharacterUID: "own"})
	h := w.hasPendingCelestialSealRewards("own")
	w.hellGateRewards, inst.HellGatePendingRewards = w.hellGateRewards[:1], append(inst.HellGatePendingRewards, model.HellGateRewardClaim{CharacterUID: "own"})
	p := w.hasPendingCelestialSealRewards("own")
	if inst.HellGatePendingRewards = inst.HellGatePendingRewards[:1]; bad || !m || !h || !p || w.hasPendingCelestialSealRewards("own") {
		t.Fatalf("bad=%v medal=%v hg=%v inst=%v clear=%v", bad, m, h, p, w.hasPendingCelestialSealRewards("own"))
	}
}

func TestRemA4Seal(t *testing.T) {
	ch := &model.Char{}
	ch.Equip[0].Index, ch.Equip[model.CapeSlot].Index, ch.Inv[0].Index = 1, 2, model.CelestialSealItem
	legal, legSeal := characterHasCapsuleAssets(nil, 0) || characterHasCapsuleAssets(ch, 0), characterHasCapsuleAssets(ch, -1)
	ch.Inv[len(ch.Inv)-1].Index = 1
	extra := characterHasCapsuleAssets(ch, 0)
	ch.Inv[len(ch.Inv)-1].Index, ch.Inv[0].Eff = 0, [6]byte{0, 0, 61, 3}
	stack := characterHasCapsuleAssets(ch, 0)
	ch.Inv[0].Eff, ch.Equip[1].Index = [6]byte{}, 3
	eq := characterHasCapsuleAssets(ch, 0)
	if ch.Equip[1].Index, ch.Inv[0].Index = 0, 0; legal || !legSeal || !extra || !stack || !eq || !characterHasCapsuleAssets(&model.Char{Gold: 1}, 0) || !characterHasCapsuleAssets(ch, len(ch.Inv)) || characterHasCapsuleAssets(ch, -1) {
		t.Fatalf("legal=%v legSeal=%v extra=%v stack=%v eq=%v gold=%v oob=%v legClean=%v", legal, legSeal, extra, stack, eq, characterHasCapsuleAssets(&model.Char{Gold: 1}, 0), characterHasCapsuleAssets(ch, len(ch.Inv)), characterHasCapsuleAssets(ch, -1))
	}
}

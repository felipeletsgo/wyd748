package game

import (
	"encoding/binary"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestPlayerCastDecisionV1(t *testing.T) {
	for _, scenario := range []string{"summon", "distant", "no party", "dead ally", "placement", "miss", "hit", "pvp range", "unlearned", "untagged", "one", "multi", "wall", "space", "movement"} {
		t.Run(scenario, func(t *testing.T) {
			caster, _ := networkedTestPlayer(1, "Caster", 2100, 2100)
			other, _ := networkedTestPlayer(2, "Ally", 2106, 2106)
			w := worldWithNetworkedPlayers(caster, other)
			w.rng = fixedRNG{value: 0}
			w.items = make(map[uint16]model.ItemDef)
			w.ghostShops = make(map[uint16]*GhostShop)
			w.store = &guildFlowStore{}
			skill := 42
			caster.Char.Class, caster.Char.LearnedSkill = 1, 1<<18
			party := &Party{Members: []*Player{caster, other}}
			caster.Party, other.Party = party, party
			caster.Char.Score.CurMP, caster.Char.Score.MaxMP = 1000, 1000
			other.Char.Score.CurHP, other.Char.Score.MaxHP = 50000, 50000
			switch scenario {
			case "space":
				w.itemInstances = map[string]*ItemInstance{"private": {RuntimeID: "private", MemberIDs: []uint16{other.ID}}}
			case "movement":
				other.X++
			case "distant":
				other.X++
			case "dead ally":
				other.Char.Score.CurHP = 0
			case "no party":
				caster.Party, other.Party = nil, nil
			case "placement":
				other.Char.Score.Level = 500
				caster.Char.Score.Level = 1
			case "unlearned":
				caster.Char.LearnedSkill = 0
			case "miss", "hit", "pvp range", "one", "wall":
				skill = 0
				caster.Party, other.Party = nil, nil
				caster.Char.Class, caster.Char.LearnedSkill = 0, 1|(1<<29)
				caster.PKMode = true
				other.X, other.Y = 2104, 2104
				if scenario == "pvp range" {
					other.X++
				}
				if scenario == "wall" {
					w.terrain = loadedFlatTerrain()
					for i := range w.terrain.Attribute {
						w.terrain.Attribute[i] = 0x40
					}
					w.terrain.Height[2102*model.TerrainWidth+2102] = model.TerrainBlockedByte
				}
				if scenario == "miss" {
					other.Char.Score.Evasion = 90
					w.rng = fixedRNG{value: 99}
				}
			}
			other.Char.X, other.Char.Y = other.X, other.Y
			applyScore(caster.Char)
			applyScore(other.Char)
			w.skills = map[int]model.SkillDef{
				42: {Index: 42, Delay: 2, ManaSpent: 10, MaxTarget: 1, Party: 1},
				0:  {Index: 0, Delay: 2, ManaSpent: 10, MaxTarget: 1, Aggressive: 1, Range: 4, InstanceType: 2, InstanceValue: 100},
			}
			pkt := physicalAttackTwoPacket(7000, other.ID, other.X, other.Y, 0)
			switch scenario {
			case "movement":
				binary.LittleEndian.PutUint16(pkt[20:], 2101)
			case "one":
				pkt = pkt[:48]
				binary.LittleEndian.PutUint16(pkt[4:], wire.OpAttackOne)
			case "multi", "space":
				pkt = append(pkt, make([]byte, 44)...)
				binary.LittleEndian.PutUint16(pkt[4:], wire.OpAttackMulti)
			}
			binary.LittleEndian.PutUint16(pkt, uint16(len(pkt)))
			binary.LittleEndian.PutUint16(pkt[6:], caster.ID)
			binary.LittleEndian.PutUint16(pkt[24:], uint16(skill))
			if scenario != "untagged" {
				binary.LittleEndian.PutUint16(pkt[38:], wire.SkillRequestV1)
				binary.LittleEndian.PutUint32(pkt[32:], 0x12345678)
			}
			hp, mp := playerCurHP(other.Char), playerCurMP(caster.Char)
			w.handle(command{s: caster.Session, pkt: pkt})
			admitted := scenario == "summon" || scenario == "placement" || scenario == "miss" || scenario == "hit" || scenario == "untagged" || scenario == "one" || scenario == "multi"
			if admitted == caster.SkillReady[skill].IsZero() || admitted != (mp > playerCurMP(caster.Char)) {
				t.Fatalf("admission %v ready %v MP %d to %d", admitted, caster.SkillReady, mp, playerCurMP(caster.Char))
			}
			if (hp > playerCurHP(other.Char)) != (scenario == "hit" || scenario == "one") {
				t.Fatal("unexpected damage")
			}
			if scenario == "placement" && (other.X != 2106 || other.Y != 2106) {
				t.Fatal("failed placement moved target")
			}
			for _, recipient := range []*Player{caster, other} {
				count := 0
				for {
					frame, ok := recipient.Session.DequeuePacketForTest()
					if !ok {
						break
					}
					if !wire.Decrypt(frame) {
						t.Fatal("invalid frame")
					}
					if wire.ParseHeader(frame).Type != wire.OpSkillDecision {
						continue
					}
					count++
					if len(frame) != 28 || frame[12] != 1 || frame[13] > 1 || (frame[13] == 1) != admitted ||
						binary.LittleEndian.Uint32(frame[16:]) != 0x12345678 || binary.LittleEndian.Uint16(frame[20:]) != caster.ID ||
						binary.LittleEndian.Uint16(frame[22:]) != uint16(skill) || binary.LittleEndian.Uint16(frame[24:]) != other.ID {
						t.Fatalf("decision %x", frame)
					}
				}
				want := 0
				if recipient == caster && scenario != "untagged" {
					want = 1
				}
				if count != want {
					t.Fatalf("recipient %d got %d decisions want %d", recipient.ID, count, want)
				}
			}
		})
	}
}

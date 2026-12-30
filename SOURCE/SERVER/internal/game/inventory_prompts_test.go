package game

import (
	"encoding/binary"
	"testing"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestCapsuleNameRetryBounds(t *testing.T) {
	if !validCharacterName("Abcdefghijklm") || validCapsuleCharacterName("Abcdefghijklm") {
		t.Fatal("independent limits")
	}
	for _, name := range []string{"Abcd", "Abcdefghijkl"} {
		t.Run(name, func(t *testing.T) {
			p, _ := networkedTestPlayer(1, "Carrier", 2100, 2100)
			w := worldWithNetworkedPlayers(p)
			w.store = &craftStore{}
			w.charSpawn = model.CharacterSpawn{X: 2100, Y: 2100}
			p.Char.UID = "11111111111141118111111111111111"
			claimPlayers(w)
			p.Account.CelestialCapsules = []model.CelestialCapsule{{ID: 9, ItemUID: "seal-9", Character: model.Char{Name: "OldName", Score: testScore(model.Score{Level: 90})}}}
			p.Char.Inv[3] = model.NewCelestialSeal("seal-9", 9)
			b := inboundPacket(wire.OpSealSelectionV1, 28)
			b[12], b[13], b[16] = 1, 3, 17
			wire.PutItem(b, 20, p.Char.Inv[3])
			w.selectSeal(p.Session, b)
			for _, n := range []string{"KING", "Carrier", name} {
				q := p.sealSelection
				if q.token == 0 || q.request[4] != 17 {
					t.Fatal("missing retry", n)
				}
				pkt := append(putoutSealPacket(placeInv, 3, 2100, 2100, n), make([]byte, 8)...)
				binary.LittleEndian.PutUint64(pkt[52:], q.token)
				if !p.consumeSealSelection(pkt) {
					t.Fatal("confirm", n)
				}
				w.extractSelectedSeal(p.Session, pkt[:52], q)
				settleWrites(w)
				if n != name && (p.sealSelection.token == q.token || p.Char == nil || p.Char.Inv[3].UID != "seal-9") {
					t.Fatal("retry lost seal", n)
				}
			}
			if p.InWorld || len(p.Account.Chars) != 2 || p.Account.Chars[1].Name != name || len(p.Account.CelestialCapsules) != 0 || p.sealSelection.token != 0 {
				t.Fatal("extraction")
			}
		})
	}
}

func TestPickupHintFullCarryFeedback(t *testing.T) {
	for _, mode := range []string{"partial", "expired", "metadata", "stale", "critical", "merged"} {
		t.Run(mode, func(t *testing.T) {
			incoming := testMergeStack("11111111111141118111111111111111", 10)
			w, p, g, _ := nonCriticalGroundPickupFixture(t, incoming)
			if mode == "critical" {
				cw, cp, cg, _, _, _, release := criticalPickupFixture(t)
				defer release()
				w, p, g = cw, cp, cg
				g.Item = incoming
			}
			w.items = fairyTestWorld().items
			p.Char.Equip[fairySlot] = model.Item{Index: goldFairyIndex}
			for slot := range model.PlayerCarrySlots {
				p.Char.Inv[slot] = model.Item{Index: 999}
			}
			p.Char.Inv[7] = testMergeStack("existing", 240)
			switch mode {
			case "partial", "critical":
				p.Char.Inv[7] = testMergeStack("existing", 250)
			case "expired":
				p.Char.Equip[fairySlot].ExpiresUnix = 1
			case "metadata":
				p.Char.Inv[7].Eff[2] = 33
				p.Char.Inv[7].Eff[3] = 2
			case "stale":
				p.Char.Inv[7] = model.Item{Index: 999}
			}
			before := p.Char.Inv
			w.onGetItem(p.Session, criticalPickupRequest(g.ID, 0))
			settleWrites(w)
			if mode == "merged" {
				if w.groundItems[g.ID] != nil || itemStackAmount(p.Char.Inv[7]) != 250 || before[0] != p.Char.Inv[0] {
					t.Fatal("merge hint")
				}
				return
			}
			if before != p.Char.Inv || w.groundItems[g.ID] != g || g.criticalReserved() {
				t.Fatal("rejection changed state")
			}
			msg, ok := p.Session.DequeuePacketForTest()
			if !ok || !wire.Decrypt(msg) || binary.LittleEndian.Uint16(msg[4:]) != binary.LittleEndian.Uint16(wire.MessagePanel("full")[4:]) {
				t.Fatal("missing feedback")
			}
		})
	}
}

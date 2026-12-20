package wire

import (
	"encoding/binary"
	"testing"
)

func TestMasterQuoteContracts(t *testing.T) {
	for _, q := range []KibitaQuoteData{
		{Action: KibitaActionReset, ItemIndex: 3336, ItemCount: 1, BenefitParam: 400},
		{Action: KibitaActionReset, ItemIndex: 697, ItemCount: 30, BenefitParam: 1},
		{Action: KibitaActionSefirot, ItemIndex: 1744, ItemCount: 8, GoldCost: 30000000, BenefitParam: 1763},
	} {
		q.NPCID, q.Token[15] = 1810, 99
		b := KibitaQuote(SceneField, q)
		binary.LittleEndian.PutUint16(b, 48)
		q.ID, q.Version = SceneField, 1
		if got, err := ParseKibitaQuote(b); err != nil || got != q {
			t.Fatalf("unexpected quote %+v, %v", got, err)
		}
		for _, offset := range []int{0, 12, 14, 18, 24, 28, 47} {
			bad := append([]byte(nil), b...)
			clear(bad[offset:min(offset+2, len(bad))])
			if _, err := ParseKibitaQuote(bad); err == nil {
				t.Fatalf("accepted invalid quote field %d", offset)
			}
		}
		confirm := KibitaConfirm(1, q.Action, q.NPCID, q.Token)
		binary.LittleEndian.PutUint16(confirm, 36)
		if got, err := ParseKibitaConfirm(confirm); err != nil || got.Action != q.Action || got.Token != q.Token || got.NPCID != q.NPCID {
			t.Fatalf("confirmation %+v, %v", got, err)
		}
		confirm[18] = 1
		if _, err := ParseKibitaConfirm(confirm); err == nil {
			t.Fatal("accepted reserved bits")
		}
	}
}

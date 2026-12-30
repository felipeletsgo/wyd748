package game

import (
	"encoding/binary"
	"errors"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func abilityResetTestWorld(t *testing.T) (*World, *Player, *Mob, *craftStore) {
	t.Helper()
	w, p, store := handlerTestWorld(t)
	master := &Mob{
		ID: 1810, X: p.X + 1, Y: p.Y,
		Def: &model.NPCDef{
			Name: "Skill_Master", Tipo: model.TipoNPC,
			Score: &model.Score{Merchant: abilityResetMasterMerchant},
		},
	}
	w.registerMobSpatial(master)
	settleWrites(w)
	p.show(master.ID)
	p.Char.Class = 0
	p.Char.Score.Level = 100
	p.Char.Score.Str = 158 // base 8 + 150: somente 100 retornam
	p.Char.Score.Int = 54  // base 4 + 50: todos retornam
	p.Char.Score.Dex = 17  // base 7 + 10: todos retornam
	p.Char.Score.Con = 6
	w.recalcPlayer(p.Char)
	settleWrites(w)
	return w, p, master, store
}

func confirmedAbilityResetPacket(id uint16) []byte {
	pkt := useNPCPacket(id)
	binary.LittleEndian.PutUint32(pkt[16:20], 1)
	return pkt
}

func masterConfirmation(t *testing.T, p *Player, action uint8) []byte {
	t.Helper()
	if p.kibitaQuote == nil || p.kibitaQuote.data.Action != action {
		t.Fatalf("missing master offer %d", action)
	}
	q := p.kibitaQuote.data
	decoded, err := wire.ParseKibitaQuote(final3Frame(wire.KibitaQuote(wire.SceneField, q)))
	if err != nil || decoded.Token != q.Token || decoded.BenefitParam != q.BenefitParam {
		t.Fatalf("master quote round trip failed: %v", err)
	}
	return final3Frame(wire.KibitaConfirm(p.ID, action, q.NPCID, q.Token))
}

func TestSkillMasterUsesPremiumFirstAndResetsAtMostOneHundredPerStat(t *testing.T) {
	w, p, master, store := abilityResetTestWorld(t)
	p.Char.Inv[0] = model.Item{Index: abilityResetPremiumItem}
	p.Char.Inv[1] = model.Item{Index: model.SapphirePack}
	p.Char.Inv[2] = model.Item{Index: model.SapphirePack}
	p.Char.Inv[3] = model.Item{Index: model.SapphirePack}

	w.onUseNPC(p.Session, confirmedAbilityResetPacket(master.ID))
	w.onKibitaConfirm(p.Session, masterConfirmation(t, p, wire.KibitaActionReset))
	settleWrites(w)

	e := p.Char.Score
	if store.saves != 1 || p.Char.Inv[0].Index != 0 ||
		p.Char.Inv[1].Index != model.SapphirePack || p.Char.Inv[2].Index != model.SapphirePack ||
		e.Str != 62 || e.Int != 4 || e.Dex != 7 || e.Con != 13 || e.StatusPts != 450 {
		t.Fatalf("reset premium incorreto: saves=%d inv=%v stats=%+v",
			store.saves, p.Char.Inv[:4], e)
	}
}

func TestSkillMasterConsumesThirtySapphiresWithoutPremium(t *testing.T) {
	w, p, master, store := abilityResetTestWorld(t)
	for slot := 0; slot < 3; slot++ {
		p.Char.Inv[slot] = model.Item{Index: model.SapphirePack}
	}

	w.onUseNPC(p.Session, confirmedAbilityResetPacket(master.ID))
	w.onKibitaConfirm(p.Session, masterConfirmation(t, p, wire.KibitaActionReset))
	settleWrites(w)

	if store.saves != 1 {
		t.Fatalf("reset por safiras salvou %d vez(es)", store.saves)
	}
	for slot := 0; slot < 3; slot++ {
		if p.Char.Inv[slot].Index != 0 {
			t.Fatalf("pacote de safiras no slot %d nao foi consumido", slot)
		}
	}
}

func TestSkillMasterRejectsEquipmentAndMissingPayment(t *testing.T) {
	for _, test := range []struct {
		name  string
		setup func(*model.Char)
	}{
		{name: "equipped", setup: func(ch *model.Char) {
			ch.Equip[1] = model.Item{Index: 100}
			ch.Inv[0] = model.Item{Index: abilityResetPremiumItem}
		}},
		{name: "missing payment", setup: func(*model.Char) {}},
	} {
		t.Run(test.name, func(t *testing.T) {
			w, p, master, store := abilityResetTestWorld(t)
			test.setup(p.Char)
			before := cloneCharacterState(p.Char)

			w.onUseNPC(p.Session, confirmedAbilityResetPacket(master.ID))
			settleWrites(w)

			if store.saves != 0 || p.Char.Inv != before.Inv || p.Char.Equip != before.Equip ||
				p.Char.Score.Str != before.Score.Str {
				t.Fatalf("recusa alterou estado: saves=%d char=%+v", store.saves, p.Char)
			}
		})
	}
}

func TestSkillMasterRollsBackMaterialAndStatsOnSaveFailure(t *testing.T) {
	w, p, master, store := abilityResetTestWorld(t)
	p.Char.Inv[0] = model.Item{Index: abilityResetPremiumItem}
	before := cloneCharacterState(p.Char)
	store.err = errors.New("database unavailable")

	w.onUseNPC(p.Session, confirmedAbilityResetPacket(master.ID))
	w.onKibitaConfirm(p.Session, masterConfirmation(t, p, wire.KibitaActionReset))
	settleWrites(w)

	if store.saves != 1 || p.Char.Inv != before.Inv ||
		p.Char.Score.Str != before.Score.Str || p.Char.Score.Int != before.Score.Int ||
		p.Char.Score.StatusPts != before.Score.StatusPts {
		t.Fatalf("rollback incompleto: saves=%d inv=%v stats=%+v", store.saves, p.Char.Inv[0], p.Char.Score)
	}
}

func TestSkillMasterDoesNotExecuteBeforeNativeConfirmation(t *testing.T) {
	w, p, master, store := abilityResetTestWorld(t)
	p.Char.Inv[0] = model.Item{Index: abilityResetPremiumItem}
	before := cloneCharacterState(p.Char)

	w.onUseNPC(p.Session, useNPCPacket(master.ID))
	settleWrites(w)

	if store.saves != 0 || p.Char.Inv != before.Inv || p.Char.Score.Str != before.Score.Str {
		t.Fatal("clique sem confirmacao executou o reset")
	}
}

func TestMasterQuoteRechecksPaymentAndPoints(t *testing.T) {
	for _, change := range []string{"payment", "points", "replaced", "valid"} {
		t.Run(change, func(t *testing.T) {
			w, p, m, store := abilityResetTestWorld(t)
			for i := 0; i < 3; i++ {
				p.Char.Inv[i] = model.Item{Index: model.SapphirePack}
			}
			w.onUseNPC(p.Session, useNPCPacket(m.ID))
			settleWrites(w)
			confirm := masterConfirmation(t, p, wire.KibitaActionReset)
			q := p.kibitaQuote.data
			if q.ItemIndex != model.SapphireItem || q.ItemCount != 30 || q.BenefitParam != 160 || store.saves != 0 {
				t.Fatalf("incorrect reset preview %+v", q)
			}
			switch change {
			case "payment":
				p.Char.Inv[3] = model.Item{Index: abilityResetPremiumItem}
			case "points":
				p.Char.Score.Int--
			case "replaced":
				w.onUseNPC(p.Session, useNPCPacket(m.ID))
			}
			before := cloneCharacterState(p.Char)
			w.onKibitaConfirm(p.Session, confirm)
			settleWrites(w)
			w.onKibitaConfirm(p.Session, confirm)
			settleWrites(w)
			if change == "valid" {
				if store.saves != 1 || p.Char.Inv[0].Index != 0 {
					t.Fatal("expected one sapphire charge")
				}
			} else if store.saves != 0 || p.Char.Inv != before.Inv || *p.Char.Score != *before.Score {
				t.Fatal("stale offer changed character")
			}
		})
	}
}

func TestMasterZeroRefundHasNoOffer(t *testing.T) {
	w, p, m, store := abilityResetTestWorld(t)
	p.Char.Inv[0] = model.Item{Index: abilityResetPremiumItem}
	p.Char.Score.Str, p.Char.Score.Int, p.Char.Score.Dex, p.Char.Score.Con = 8, 4, 7, 6
	w.onUseNPC(p.Session, useNPCPacket(m.ID))
	settleWrites(w)
	if p.kibitaQuote != nil || store.saves != 0 || p.Char.Inv[0].Index != abilityResetPremiumItem {
		t.Fatal("zero refund must not quote or spend")
	}
}

package game

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestKingdomCapeIdentityAcrossPaymentsPostgres(t *testing.T) {
	st := final3Database(t)
	w, p, _ := handlerTestWorld(t)
	uid, err := model.NewItemUID()
	if err != nil {
		t.Fatal(err)
	}
	w.unindexPlayerCharacter(p)
	name := "K" + uid[:9]
	p.Account.Name, p.Char.Name, p.Char.UID = name, name, ""
	p.Char.Score.Level = 255
	p.Char.Inv[0] = model.Item{Index: model.SapphirePack}
	p.Char.Inv[1] = model.Item{Index: model.SapphireItem, Eff: [6]byte{effectAmount, 14}}
	applyScore(p.Char)
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	w.store = st
	claimCriticalTestPlayers(t, w, p)
	q := newCriticalTestQueue(t, st, 1, 4)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	var identity string
	for step, index := range []uint16{545, 543, 549} {
		before := cloneCharacterState(p.Char)
		if step == 2 {
			w.leaveKingdom(p.Session, p, time.Date(2026, 7, 27, 12, 0, 0, 0, time.Local))
		} else {
			w.joinKingdom(p.Session, p, model.KingdomHekalotia)
		}
		if len(q.pending) != 1 || before.Inv != p.Char.Inv || before.Equip != p.Char.Equip {
			t.Fatalf("step %d did not stage exactly one payment", step)
		}
		result := awaitCriticalResult(t, q)
		if result.err != nil {
			t.Fatal(result.err)
		}
		w.applyCriticalCompletion(result)
		account, err := st.LoadAccount(name)
		if err != nil || account == nil {
			t.Fatalf("read account at step %d: %v", step, err)
		}
		saved := &account.Chars[p.CharSlot]
		cape := p.Char.Equip[model.CapeSlot]
		if step == 0 {
			identity = cape.UID
		}
		if identity == "" || cape.UID != identity || cape.Index != index || saved.Equip[model.CapeSlot] != cape ||
			saved.Inv != p.Char.Inv || sapphireCount(saved) != [3]uint32{20, 16, 0}[step] {
			t.Fatalf("step %d did not preserve cape identity and exact payment", step)
		}
	}
}

func TestKingdomCapeIdentityBeforeDirectPayment(t *testing.T) {
	w, p, st := handlerTestWorld(t)
	p.Char.Score.Level = 255
	p.Char.Inv[3] = model.Item{Index: model.SapphireItem, Eff: [6]byte{effectAmount, 20}}
	applyScore(p.Char)
	p.Char.Equip[model.CapeSlot] = model.Item{Index: 548, UID: "invalid"}
	w.joinKingdom(p.Session, p, model.KingdomHekalotia)
	if st.saves != 0 || sapphireCount(p.Char) != 20 || p.Char.Equip[model.CapeSlot].Index != 548 {
		t.Fatal("invalid identity consumed payment")
	}
	p.Char.Equip[model.CapeSlot] = model.Item{}
	w.joinKingdom(p.Session, p, model.KingdomHekalotia)
	settleWrites(w)
	cape := p.Char.Equip[model.CapeSlot]
	if cape.UID == "" || cape.Index != 545 || sapphireCount(p.Char) != 16 {
		t.Fatal("first cape has no identity or wrong cost")
	}
	w.leaveKingdom(p.Session, p, time.Date(2026, 7, 27, 12, 0, 0, 0, time.Local))
	settleWrites(w)
	if st.saves != 2 || p.Char.Equip[model.CapeSlot].UID != cape.UID || sapphireCount(p.Char) != 0 {
		t.Fatal("direct conversion lost identity or charged the wrong cost")
	}
}

func TestKingdomJoinPromoteLeaveLifecycle(t *testing.T) {
	w, p, st := handlerTestWorld(t)
	p.Char.Score.Level = 255
	p.Char.Inv[0] = model.Item{Index: model.SapphireItem, Eff: [6]byte{effectAmount, 25}}
	applyScore(p.Char)

	w.joinKingdom(p.Session, p, model.KingdomHekalotia)
	settleWrites(w)
	if characterKingdom(p.Char) != model.KingdomHekalotia ||
		p.Char.Equip[model.CapeSlot].Index != 545 || sapphireCount(p.Char) != 21 {
		t.Fatalf("adesao incorreta: cape=%d kingdom=%d sapphires=%d",
			p.Char.Equip[model.CapeSlot].Index, characterKingdom(p.Char), sapphireCount(p.Char))
	}

	w.joinKingdom(p.Session, p, model.KingdomHekalotia)
	settleWrites(w)
	if p.Char.Equip[model.CapeSlot].Index != 543 || sapphireCount(p.Char) != 17 {
		t.Fatalf("promocao Knight incorreta: cape=%d sapphires=%d",
			p.Char.Equip[model.CapeSlot].Index, sapphireCount(p.Char))
	}

	monday := time.Date(2026, 7, 27, 12, 0, 0, 0, time.Local)
	w.leaveKingdom(p.Session, p, monday)
	settleWrites(w)
	if characterKingdom(p.Char) != model.KingdomNeutral ||
		p.Char.Equip[model.CapeSlot].Index != 549 || sapphireCount(p.Char) != 1 {
		t.Fatalf("saida incorreta: cape=%d kingdom=%d sapphires=%d",
			p.Char.Equip[model.CapeSlot].Index, characterKingdom(p.Char), sapphireCount(p.Char))
	}
	if st.saves != 3 {
		t.Fatalf("join/promote/leave deveriam persistir tres vezes: %d", st.saves)
	}
}

func TestKingdomJoinWithEmblemAndRollback(t *testing.T) {
	w, p, st := handlerTestWorld(t)
	p.Char.Score.Level = kingdomJoinMinLevel
	p.Char.Equip[13] = model.Item{Index: model.KingdomEmblem}
	applyScore(p.Char)

	w.joinKingdom(p.Session, p, model.KingdomAkelonia)
	settleWrites(w)
	if p.Char.Equip[13].Index != 0 || p.Char.Equip[model.CapeSlot].Index != 546 {
		t.Fatalf("pagamento por emblema falhou: emblem=%d cape=%d",
			p.Char.Equip[13].Index, p.Char.Equip[model.CapeSlot].Index)
	}

	p.Char.Equip[model.CapeSlot] = model.Item{}
	p.Char.Equip[13] = model.Item{Index: model.KingdomEmblem}
	w.recalcPlayer(p.Char)
	st.err = errors.New("disk full")
	before := cloneCharacterState(p.Char)
	w.joinKingdom(p.Session, p, model.KingdomAkelonia)
	settleWrites(w)
	if !reflect.DeepEqual(*p.Char, before) {
		t.Fatal("falha de save nao restaurou emblema, capa e score")
	}
}

func TestHandleKingdomNPCAndTeleportCommands(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	p.Char.Score.Level = kingdomJoinMinLevel
	p.Char.Inv[0] = model.Item{Index: model.SapphireItem, Eff: [6]byte{effectAmount, 20}}
	applyScore(p.Char)
	king := &Mob{ID: 1600, Def: &model.NPCDef{Name: "King_Glantuar"}}
	if !settled(w, w.handleKingdomNPC(p.Session, p, king)) ||
		characterKingdom(p.Char) != model.KingdomAkelonia {
		t.Fatal("rei nao roteou a adesao ao reino")
	}

	p.NextKingdomTeleport = time.Time{}
	w.kingdomCommandTeleport(p.Session, p, true)
	settleWrites(w)
	if p.X != 1748 || p.Y != 1880 || p.NextKingdomTeleport.IsZero() {
		t.Fatalf("teleporte do rei incorreto: (%d,%d) cooldown=%v", p.X, p.Y, p.NextKingdomTeleport)
	}
	x, y := p.X, p.Y
	w.kingdomCommandTeleport(p.Session, p, true)
	if p.X != x || p.Y != y {
		t.Fatal("cooldown nao bloqueou segundo teleporte")
	}

	p.NextKingdomTeleport = time.Time{}
	w.kingdomCommandTeleport(p.Session, p, false)
	settleWrites(w)
	if p.X != 1690 || p.Y != 1842 {
		t.Fatalf("teleporte de reino incorreto: (%d,%d)", p.X, p.Y)
	}
	if w.handleKingdomNPC(p.Session, p, &Mob{Def: &model.NPCDef{Name: "Ordinary"}}) {
		t.Fatal("NPC comum foi capturado pelo sistema de reino")
	}
}

func TestKingdomRejectsDeadInsufficientAndSundayLeave(t *testing.T) {
	w, p, st := handlerTestWorld(t)
	p.Char.Score.Level = kingdomJoinMinLevel
	applyScore(p.Char)

	w.joinKingdom(p.Session, p, model.KingdomHekalotia)
	if characterKingdom(p.Char) != model.KingdomNeutral || st.saves != 0 {
		t.Fatal("adesao sem safiras alterou estado")
	}

	p.Char.Equip[model.CapeSlot] = model.Item{Index: 545}
	p.Char.Inv[0] = model.Item{Index: model.SapphireItem, Eff: [6]byte{effectAmount, 20}}
	w.recalcPlayer(p.Char)
	sunday := time.Date(2026, 7, 26, 12, 0, 0, 0, time.Local)
	w.leaveKingdom(p.Session, p, sunday)
	if p.Char.Equip[model.CapeSlot].Index != 545 || st.saves != 0 {
		t.Fatal("broker permitiu saida no domingo")
	}

	setPlayerCurHP(p.Char, 0)
	w.joinKingdom(p.Session, p, model.KingdomHekalotia)
	w.leaveKingdom(p.Session, p, sunday.Add(24*time.Hour))
	if st.saves != 0 {
		t.Fatal("personagem morto alterou o reino")
	}
}

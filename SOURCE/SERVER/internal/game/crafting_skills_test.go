package game

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestSkillCraftRejectsUnauthorizedState(t *testing.T) {
	const skillIndex = 84
	{
		for _, tc := range []struct {
			name   string
			mutate func(*Player)
		}{
			{"unlearned", func(p *Player) { p.Char.LearnedSkill = 0 }},
			{"wrong-class", func(p *Player) { p.Char.Class = 0 }},
			{"dead", func(p *Player) { setPlayerCurHP(p.Char, 0) }},
			{"offline", func(p *Player) { p.InWorld = false }},
			{"poisoned", func(p *Player) { p.PersistencePoisoned = true }},
			{"shop", func(p *Player) { p.GhostShop = &GhostShop{} }},
		} {
			t.Run(fmt.Sprintf("%d/%s", skillIndex, tc.name), func(t *testing.T) {
				w, p, st, items, pos := alquimiaScenario(t)
				pkt := buildCombinePacket(items, pos)
				tc.mutate(p)
				before := p.Char.Inv
				w.onCombineAlquimia(p.Session, pkt)
				settleWrites(w)
				if st.saves != 0 || p.Char.Inv != before {
					t.Fatalf("estado recusado alterou inventario: saves=%d", st.saves)
				}
			})
		}
	}
}

func TestSkillCraftUsesRuntimeMasteryAndRejectsReplay(t *testing.T) {
	const skillIndex = 84
	{
		w, p, st, items, pos := alquimiaScenario(t)
		pkt := buildCombinePacket(items, pos)
		p.Char.RuntimeScore = testScore(*p.Char.Score)
		p.Char.Score.Mastery[2] = 20 // base sozinho tem chance zero
		call := func() {
			w.onCombineAlquimia(p.Session, pkt)
			settleWrites(w)
		}
		call()
		if st.saves != 1 || p.Char.Inv[0].Index == 0 {
			t.Fatalf("skill %d ignorou mastery runtime", skillIndex)
		}
		before := p.Char.Inv
		call() // replay imediato
		p.LastCraft = time.Time{}
		call() // mesmo pacote depois da janela; ingredientes ja consumidos
		if st.saves != 1 || p.Char.Inv != before {
			t.Fatalf("skill %d aceitou replay", skillIndex)
		}
	}
}

func alquimiaScenario(t *testing.T) (*World, *Player, *craftStore, [combineSlots]model.Item, [combineSlots]int8) {
	t.Helper()
	w, p, _, st := newCraftWorld(t, "unused", nil, 0)
	p.Char.Class = 3
	p.Char.LearnedSkill = 1 << (84 - 72)
	p.Char.Score = testScore(model.Score{MaxHP: 100, CurHP: 100, Mastery: [4]uint32{0, 0, 500, 0}})
	p.Char.SecondaryLearnedSkill = 0x10
	w.rng = fixedRNG{value: 0}
	var items [combineSlots]model.Item
	var pos [combineSlots]int8
	items[0] = model.Item{Index: 413, UID: "11111111111141118111111111111111"}
	items[1] = model.Item{Index: 2441, UID: "22222222222242228222222222222222"}
	items[2] = model.Item{Index: 2442, UID: "33333333333343338333333333333333"}
	for i := range pos {
		pos[i] = int8(i)
	}
	placeItems(p.Char, items, pos)
	return w, p, st, items, pos
}

func TestCombineAlquimiaAllowsSagacidadeAndPreservesFirstUID(t *testing.T) {
	w, p, st, items, pos := alquimiaScenario(t)
	// O W2PP casa a receita mesmo com material extra e depois consome todos
	// os slots não vazios. Preservamos esse comportamento.
	items[3] = model.Item{Index: 999, UID: "44444444444444448444444444444444"}
	placeItems(p.Char, items, pos)

	w.onCombineAlquimia(p.Session, buildCombinePacket(items, pos))
	settleWrites(w)

	got := p.Char.Inv[0]
	if st.saves != 1 || got.Index != 3200 || got.UID != items[0].UID {
		t.Fatalf("Sagacidade não foi criada corretamente: saves=%d item=%+v", st.saves, got)
	}
	if got.Eff != [6]byte{effectAmount, 5} {
		t.Fatalf("Ponto Mestre da Alquimia divergente: %+v", got.Eff)
	}
	for _, slot := range []int{1, 2, 3} {
		if p.Char.Inv[slot].Index != 0 {
			t.Fatalf("Alquimia não consumiu ingrediente extra no slot %d: %+v", slot, p.Char.Inv[slot])
		}
	}
}

func TestCombineAlquimiaAllW2PPRecipes(t *testing.T) {
	// GetFunc.cpp::GetMatchCombineAlquimia, resultados 3200..3209.
	recipes := [][4]uint16{
		{413, 2441, 2442}, {413, 2443, 2442}, {4127, 4127, 4127},
		{4127, 4127, 697}, {412, 2441, 2444}, {412, 2444, 2443},
		{612, 2441, 2442}, {612, 613, 614, 615}, {614, 2443, 2444},
		{615, 697, 697, 697},
	}
	for recipe, ingredients := range recipes {
		t.Run(fmt.Sprint(recipe), func(t *testing.T) {
			w, p, st, items, pos := alquimiaScenario(t)
			p.Char.SecondaryLearnedSkill = 0
			items = [combineSlots]model.Item{}
			for i, index := range ingredients {
				if index != 0 {
					items[i] = model.Item{Index: index}
				}
			}
			if recipe == 6 || recipe == 8 || recipe == 9 {
				items[0].Eff = [6]byte{43, 8}
				if _, valid := alquimiaRecipe(combineRequest{Items: items}); valid {
					t.Fatal("receita que exige +9 aceitou +8")
				}
				items[0].Eff[1] = 9
			}
			p.Char.Inv = [model.MaxCarry]model.Item{}
			placeItems(p.Char, items, pos)
			w.onCombineAlquimia(p.Session, buildCombinePacket(items, pos))
			settleWrites(w)
			if st.saves != 1 || p.Char.Inv[0].Index != uint16(3200+recipe) ||
				p.Char.Inv[0].Eff != [6]byte{} {
				t.Fatalf("receita %d: saves=%d resultado=%+v", recipe, st.saves, p.Char.Inv[0])
			}
			for i := 1; i < len(ingredients); i++ {
				if p.Char.Inv[i].Index != 0 {
					t.Fatalf("ingrediente %d nao consumido", i)
				}
			}
		})
	}
}

func TestCombineAlquimiaRejectsAmbiguousAmount(t *testing.T) {
	for _, effects := range [][6]byte{
		{effectAmount, 0},
		{effectAmount, 1, effectAmount, 2},
	} {
		t.Run(fmt.Sprint(effects), func(t *testing.T) {
			w, p, st, items, pos := alquimiaScenario(t)
			items[1].Eff = effects
			p.Char.Inv = [model.MaxCarry]model.Item{}
			placeItems(p.Char, items, pos)
			before := p.Char.Inv

			w.onCombineAlquimia(p.Session, buildCombinePacket(items, pos))
			settleWrites(w)

			if st.saves != 0 || p.Char.Inv != before {
				t.Fatalf("Alquimia aceitou item em pack: saves=%d invMudou=%t", st.saves, p.Char.Inv != before)
			}
		})
	}
}

func TestCombineAlquimiaConsumesIngredientsOnFailedRoll(t *testing.T) {
	w, p, st, items, pos := alquimiaScenario(t)
	p.Char.Score.Mastery[2] = 220 // chance 40
	w.rng = fixedRNG{value: 40}   // dado visível 41

	w.onCombineAlquimia(p.Session, buildCombinePacket(items, pos))
	settleWrites(w)

	if st.saves != 1 {
		t.Fatalf("falha da Alquimia não persistiu: saves=%d", st.saves)
	}
	for slot := 0; slot < 3; slot++ {
		if p.Char.Inv[slot].Index != 0 {
			t.Fatalf("falha da Alquimia preservou ingrediente no slot %d: %+v", slot, p.Char.Inv[slot])
		}
	}
}

func TestCombineAlquimiaRollsBackOnSaveFailure(t *testing.T) {
	w, p, st, items, pos := alquimiaScenario(t)
	before := p.Char.Inv
	st.err = errors.New("postgres indisponivel")

	w.onCombineAlquimia(p.Session, buildCombinePacket(items, pos))
	settleWrites(w)

	if st.saves != 1 || p.Char.Inv != before {
		t.Fatalf("rollback Alquimia incompleto: saves=%d invMudou=%t", st.saves, p.Char.Inv != before)
	}
}

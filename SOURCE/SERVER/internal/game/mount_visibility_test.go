package game

import (
	"testing"

	"wydgo/internal/model"
	gameNet "wydgo/internal/net"
)

// O backstop de montaria roda periodicamente. Uma cria que ja existe deve ser
// reconciliada por identidade, nunca rematerializada a cada tick.
func TestSyncCriaPetDoesNotRecreateExistingPet(t *testing.T) {
	session := gameNet.NewTestSession(1, 8)
	ch := &model.Char{Score: testScore(model.Score{
		Level: 10, MaxHP: 100, CurHP: 100,
	})}
	ch.Equip[mountSlot] = model.Item{Index: model.MountBabyBase}
	ch.Equip[mountSlot].SetMountHP(50)
	p := &Player{ID: 1, X: 2100, Y: 2100, InWorld: true, Char: ch, Session: session}
	w := testSpatialWorld(nil, p)
	w.nextMobID = 1000

	w.syncCriaPet(p)
	pet := w.findCriaPet(p.ID)
	if pet == nil || len(w.mobs) != 1 {
		t.Fatalf("primeiro sync nao criou exatamente uma cria: pet=%v mobs=%d", pet, len(w.mobs))
	}
	if got := session.QueuedPacketsForTest(); got != 1 {
		t.Fatalf("spawn da cria enviou %d pacotes, esperado um CreateMob", got)
	}

	w.syncCriaPet(p)
	if current := w.findCriaPet(p.ID); current != pet || len(w.mobs) != 1 {
		t.Fatalf("segundo sync recriou a cria: antiga=%p atual=%p mobs=%d", pet, current, len(w.mobs))
	}
	if got := session.QueuedPacketsForTest(); got != 1 {
		t.Fatalf("cria existente gerou %d pacotes; nenhum pacote novo era esperado", got)
	}

	w.hatchlings = nil
	w.syncCriaPet(p)
	if w.hatchlings[p.ID] != pet || w.summons[pet.ID] != pet || len(w.mobs) != 1 || session.QueuedPacketsForTest() != 1 {
		t.Fatal("missing index must recover the registered hatchling without publishing another spawn")
	}

	w.hatchlings[p.ID] = &Mob{ID: pet.ID, SummonerID: p.ID, Def: pet.Def}
	p.Char.Equip[mountSlot] = model.Item{}
	w.syncCriaPet(p)
	if w.findCriaPet(p.ID) != nil || len(w.mobs) != 0 || len(w.summons) != 0 || !pet.Dead {
		t.Fatal("desequipar a cria nao removeu o pet da cena")
	}
}

func TestHatchlingIndexRepairsRegisteredOwnersTogether(t *testing.T) {
	w := testSpatialWorld(nil)
	const firstOwner, secondOwner, noPet uint16 = 1, 2, 3
	first := spatialCostActor(3001, 2100, 2100)
	second := spatialCostActor(3002, 2101, 2100)
	for owner, pet := range map[uint16]*Mob{firstOwner: first, secondOwner: second} {
		pet.SummonerID = owner
		pet.SummonKind = summonKindMount
		pet.Def.Equip.Rosto.Index = criaPetFaceBase
		w.registerMobSpatial(pet)
	}

	w.hatchlings = nil
	if w.findCriaPet(noPet) != nil || w.hatchlings[firstOwner] != first || w.hatchlings[secondOwner] != second {
		t.Fatal("the first lookup did not recover all registered hatchlings")
	}
	w.hatchlings[firstOwner] = second
	if w.findCriaPet(firstOwner) != first || w.hatchlings[secondOwner] != second {
		t.Fatal("a stale owner entry did not recover the original actors")
	}
	w.unregisterMobSpatial(first)
	if w.findCriaPet(firstOwner) != nil || w.findCriaPet(secondOwner) != second {
		t.Fatal("removing a hatchling changed the other owner's entry")
	}
}

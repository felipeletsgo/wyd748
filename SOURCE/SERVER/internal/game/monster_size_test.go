package game

import (
	"encoding/binary"
	"path/filepath"
	"testing"

	"wydgo/internal/data"
	"wydgo/internal/model"
)

// The client reads the CON of a monster as its size. A negative one is smaller.
func TestSmallMonstersSendTheirNativeSize(t *testing.T) {
	npcs, err := data.LoadNPCs(filepath.Join("..", "..", "data", "npcs"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int32{
		"Batorero_": -500, "Bazilisk": -800, "CabuncleOrder": -250, "CabuncleOrder@": -250,
		"Carbunkle": -250, "Carbunkle@": -150, "Carbunkle_": -150, "CepraGuard": -1400,
		"CepraGuard@": -1200, "Dragao_Menor": -1050, "Dragao_Menor@": -750, "DragonPappy__": -1050,
		"EfreetBazilisk": -800, "EfreetDracolich": -800, "FunerSickler_": -200, "GrubSwarm": -900,
		"GrubSwarm@": -900, "Iguana@": -1000, "Imp_": -1000, "LeakyZakum": -200,
		"Lizard": -1150, "Lizard@": -1150, "MercCabuncle": -400, "MercZakum": -200,
		"Merc_Carbunkle": -400, "Merc_Zakum": -200, "OrcShaman": -50, "Orc_Shaman": -50,
		"Simio": -200, "Simio@": -200, "Simio_": -200, "Simio_Bleg": -500,
		"Simio__": -200, "WriggleSwarm@": -800, "ZakumImp": -1300,
	}
	w := &World{}
	for i := range npcs {
		size, ok := want[npcs[i].Name]
		if !ok {
			continue
		}
		delete(want, npcs[i].Name)
		m := &Mob{ID: 1500, Def: &npcs[i], HP: npcs[i].Score.MaxHP}
		packet := w.mobCreationPacket(m, w.now())
		if got := int32(binary.LittleEndian.Uint32(packet[140+12*4:])); got != size {
			t.Errorf("%s sends size CON %d, want %d", npcs[i].Name, got, size)
		}
		if got := mobPublicExtendedAt(m, w.now()).Con; int32(got) != size {
			t.Errorf("%s changes its size with an effect: %d", npcs[i].Name, int32(got))
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing definitions: %v", want)
	}
	plain := &model.NPCDef{Score: &model.Score{Con: 700, MaxHP: 1}}
	if got := plain.MakeScore(1).Con; got != 700 {
		t.Fatalf("a monster without sizeCon sends %d", got)
	}
}

package data

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadGeneratorRejectsInvalidEnabledShape(t *testing.T) {
	for _, tc := range []struct{ name, fields, want string }{
		{"missing coordinate", "StartX: 2100\n", "StartX and StartY"},
		{"negative group", "StartX: 2100\nStartY: 2100\nMinGroup: -1\n", "nonnegative MinGroup"},
		{"invalid timer", "StartX: 2100\nStartY: 2100\nMinuteGenerate: -2\n", "invalid MinuteGenerate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "NPCGener.txt")
			const section = "[0]\nLeader: Fixture\n"
			if err := os.WriteFile(path, []byte("# "+section+tc.fields), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadChannelNPCGener(path); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("invalid enabled record was accepted or misclassified: %v", err)
			}
			if err := os.WriteFile(path, []byte("#* "+section+tc.fields), 0600); err != nil {
				t.Fatal(err)
			}
			records, err := LoadChannelNPCGener(path)
			if err != nil || len(records) != 1 || records[0].Enabled {
				t.Fatalf("disabled historical record was rejected: %v", err)
			}
		})
	}
}

func TestLoadNPCGenerStandardFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "NPCGener.txt")
	content := `// comentario
# [ 12 ]
MinuteGenerate: 2
MaxNumMob: 10
MinGroup: 2
MaxGroup: 4
Leader: Gremlin
Follower: Mago_Gremlin
RouteType: 2
Formation: 1
StartX: 2200
StartY: 2100
StartRange: 5
StartWait: 10
Segment1X: 2210
Segment1Y: 2110
DestX: 2220
DestY: 2120
DestAction: voltar
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadNPCGener(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Index != 0 {
		t.Fatalf("indice deve seguir ordem das secoes: %+v", got)
	}
	g := got[0]
	if g.Leader != "Gremlin" || g.Follower != "Mago_Gremlin" || g.MinGroup != 2 || g.MaxGroup != 4 {
		t.Fatalf("grupo parseado incorretamente: %+v", g)
	}
	if g.Segments[0].X != 2200 || g.Segments[1].X != 2210 || g.Segments[4].Action != "voltar" {
		t.Fatalf("segmentos parseados incorretamente: %+v", g.Segments)
	}
}

func TestLoadNPCGenerRespawnSeconds(t *testing.T) {
	for _, value := range []string{"0", "5", "-1", "999999999999999999"} {
		t.Run(value, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "NPCGener.txt")
			if err := os.WriteFile(path, []byte("#[1]\nLeader: Test\nRespawnSeconds: "+value+"\nStartX: 100\nStartY: 100\n"), 0600); err != nil {
				t.Fatal(err)
			}
			generators, err := LoadNPCGener(path)
			if value == "-1" || value == "999999999999999999" {
				if err == nil {
					t.Fatal("invalid respawn duration was accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			if value == "5" {
				want = 5
			}
			if generators[0].RespawnSeconds != want {
				t.Fatal("respawn duration was not retained")
			}
		})
	}
}

func TestGeneralNPCGenerContainsOnlyUsableEntries(t *testing.T) {
	groups, err := LoadChannelNPCGener("../../data/spawns/NPCGener.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) == 0 {
		t.Fatal("general population is empty")
	}
	for _, group := range groups {
		if !group.Enabled {
			t.Errorf("general generator %d (%s) is disabled or outside usable terrain; remove the inactive entry", group.Label, group.Leader)
		}
	}
}

// TestLoadNPCGenerRealWorldQuirks cobre as tolerancias necessarias para carregar
// NPCGener.txt editados a mao (como o do WYD 7.48): linhas fora do vocabulario
// (ex.: comentario malformado com uma barra so) sao ignoradas, e MaxGroup abaixo
// de MinGroup e normalizado em vez de abortar o boot -- comportamento do nativo.
func TestLoadNPCGenerRealWorldQuirks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "NPCGener.txt")
	content := `# [ 0 ]
MinuteGenerate: 1
MaxNumMob: 10
MinGroup: 4
MaxGroup: 2
Leader: Gremlin
/ Capa Verde - Troca
CampoDesconhecido: qualquer_coisa
StartX: 2200
StartY: 2100
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadNPCGener(path)
	if err != nil {
		t.Fatalf("linhas desconhecidas nao deveriam ser erro: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("esperava 1 gerador, veio %d", len(got))
	}
	g := got[0]
	if g.MaxGroup != g.MinGroup || g.MinGroup != 4 {
		t.Fatalf("MaxGroup deveria ser normalizado para MinGroup=4: Min=%d Max=%d", g.MinGroup, g.MaxGroup)
	}
	if g.Follower != "Gremlin" {
		t.Fatalf("Follower vazio deveria herdar o Leader: %q", g.Follower)
	}
	if g.Segments[0].X != 2200 || g.Segments[0].Y != 2100 {
		t.Fatalf("campos validos apos as linhas desconhecidas deveriam parsear: %+v", g.Segments[0])
	}
}

// TestLoadNPCGenerBadValueOnKnownKey garante que a leniencia com chaves
// desconhecidas NAO mascara valor invalido em campo reconhecido.
func TestLoadNPCGenerBadValueOnKnownKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "NPCGener.txt")
	content := "# [ 0 ]\nLeader: Gremlin\nMaxNumMob: abc\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadNPCGener(path); err == nil {
		t.Fatal("valor nao-inteiro em MaxNumMob deveria ser erro")
	}
}

func TestLoadNPCGenerRejectsCoordinatesOutsideTerrain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "NPCGener.txt")
	content := "# [ 0 ]\nLeader: Gremlin\nMaxNumMob: 1\nStartX: 4096\nStartY: 2100\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadNPCGener(path); err == nil {
		t.Fatal("coordenada fora do mapa 4096x4096 foi aceita")
	}
}

func TestLoadNPCGenerDisabledSection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "NPCGener.txt")
	if err := os.WriteFile(path, []byte("#* [ 0 ]\nLeader: Inexistente\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadNPCGener(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Enabled {
		t.Fatalf("secao #* deveria ficar desativada: %+v", got)
	}
}

func TestNative748NPCDatasetMatchesNPCGener(t *testing.T) {
	npcs, err := LoadNPCs("../../data/npcs")
	if err != nil {
		t.Fatalf("carregar NPCs convertidos: %v", err)
	}
	// Piso, nao igualdade: a base convertida do WYD 7.48 tem 476 NPCs e
	// adicionar um novo (ex.: GremlinBIG) e legitimo. O guarda existe para
	// pegar perda em massa -- pasta errada, conversao quebrada --, nao para
	// travar o dataset.
	const native748BaseNPCs = 476
	if len(npcs) < native748BaseNPCs {
		t.Fatalf("NPCs convertidos=%d, esperado ao menos %d", len(npcs), native748BaseNPCs)
	}
	geners, err := LoadChannelNPCGener("../../data/spawns/NPCGener.txt")
	if err != nil {
		t.Fatalf("carregar NPCGener WYD 7.48: %v", err)
	}

	templates := make(map[string]bool, len(npcs)*2)
	for _, npc := range npcs {
		templates[npc.Name] = true
		templates[strings.ReplaceAll(npc.Name, "_", " ")] = true
	}
	for _, gener := range geners {
		if !gener.Enabled {
			continue
		}
		for role, name := range map[string]string{
			"Leader": gener.Leader, "Follower": gener.Follower,
		} {
			if !templates[name] && !templates[strings.ReplaceAll(name, "_", " ")] {
				t.Errorf("NPCGener[%d] %s=%q nao possui template convertido",
					gener.Index, role, name)
			}
		}
	}
}

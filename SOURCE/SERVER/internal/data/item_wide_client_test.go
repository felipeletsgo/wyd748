package data

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The 7.48 ItemList.bin stores catalog effect values in 16 bits. Every server
// catalog value outside that range must reach the client through
// ItemListWide.csv with the same effect id and value. A launch client omits
// reserved QA items from both the binary catalogs and the sidecar.
func TestItemListWideMatchesServerCatalog(t *testing.T) {
	dataRoot := filepath.Join("..", "..", "data")
	catalog, err := LoadCatalog(filepath.Join(dataRoot, "catalog", "itemlist.csv"),
		filepath.Join(dataRoot, "catalog", "Itemname.csv"), filepath.Join(dataRoot, "catalog", "SkillData.csv"))
	if err != nil {
		t.Fatal(err)
	}
	clientRoot := filepath.Join("..", "..", "..", "..", "SOURCE", "CLIENT", "client748")
	policy := loadLaunchCatalogPolicy(t)
	const itemCount, recordSize = 6500, 140
	locales := []string{".", "EN", "PT"}
	blank := bytes.Repeat([]byte{0x5a}, recordSize)
	removed := 0
	for _, locale := range locales {
		binaryCatalog, err := os.ReadFile(filepath.Join(clientRoot, locale, "ItemList.bin"))
		if err != nil || len(binaryCatalog) != itemCount*recordSize+4 {
			t.Fatalf("%s binary catalog: %d bytes, error %v", locale, len(binaryCatalog), err)
		}
		for id := range policy.Items {
			if id >= itemCount {
				t.Fatalf("reserved item %d is outside the binary catalog", id)
			}
			offset := int(id) * recordSize
			if bytes.Equal(binaryCatalog[offset:offset+recordSize], blank) {
				removed++
			}
		}
	}
	launch := removed == len(policy.Items)*len(locales)
	if removed != 0 && !launch {
		t.Fatal("base, EN and PT catalogs contain a partial QA partition")
	}
	effectID := map[string]int{}
	for id, name := range catalog.ItemEffects {
		effectID[name] = int(id)
	}
	want := map[string]bool{}
	for index, def := range catalog.Items {
		if _, reserved := policy.Items[index]; launch && reserved {
			continue
		}
		for _, effect := range def.StaticEffects {
			if effect.Value >= -32768 && effect.Value <= 32767 {
				continue
			}
			id, ok := effectID[effect.Name]
			if !ok {
				if id, err = strconv.Atoi(effect.Name); err != nil {
					t.Fatalf("item %d effect %q has no numeric id", index, effect.Name)
				}
			}
			want[fmt.Sprintf("%d,%d,%d", index, id, effect.Value)] = true
		}
	}
	file, err := os.Open(filepath.Join(clientRoot, "ItemListWide.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	got := map[string]bool{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		got[strings.ReplaceAll(line, " ", "")] = true
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	for row := range want {
		if !got[row] {
			t.Errorf("ItemListWide.csv lacks %s", row)
		}
	}
	for row := range got {
		if !want[row] {
			t.Errorf("ItemListWide.csv row %s is not a wide server catalog value", row)
		}
	}
}

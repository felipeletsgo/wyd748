package staffcontent

import (
	"strings"
	"testing"
	"time"
	"wydgo/internal/data"
)

func TestL22EverySearchIdentity(t *testing.T) {
	ix, _ := loadReal(t)
	names := map[string]map[string]bool{}
	for _, e := range ix.names {
		for _, label := range []string{e.Name, e.Key} {
			if e.Kind == "item" && label == e.Key {
				continue
			}
			q := strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(label, "_", " ")), " "))
			if q == "" || len([]rune(q)) > 48 {
				t.Fatalf("unsearchable %q", label)
			}
			if names[q] == nil {
				names[q] = map[string]bool{}
			}
			names[q][e.Kind+":"+e.Key] = true
		}
	}
	started := time.Now()
	pages := 0
	for q, want := range names {
		seen := map[string]bool{}
		cursor := ""
		for {
			hits, next, valid := ix.SearchPage(q, cursor, 99)
			if !valid || len(hits) > 50 || len(hits) == 0 || next != "" && len(hits) != 50 {
				t.Fatalf("bad page %q", q)
			}
			pages++
			for _, hit := range hits {
				key := hit.Kind + ":" + hit.Key
				if seen[key] || len(seen) < len(want) && !want[key] {
					t.Fatalf("duplicate or misplaced %s under %q", key, q)
				}
				seen[key] = true
			}
			if next == "" {
				break
			}
			cursor = next
		}
		for k := range want {
			if !seen[k] {
				t.Fatalf("missing %s under %q", k, q)
			}
		}
	}
	t.Logf("%d identities, %d normalized queries, %d pages, %v", len(ix.names), len(names), pages, time.Since(started))
	hits := ix.Search("Carbunkle", 50)
	found := 0
	for _, h := range hits {
		if strings.HasPrefix(h.Key, "Carb_Mstr") {
			found++
		}
	}
	if found != 6 {
		t.Fatalf("Carbunkle matches %v", hits)
	}
}

func TestL22QuestLinks(t *testing.T) {
	ix, _ := loadReal(t)
	quests, err := data.LoadQuests("../../data/content/quests.json")
	if err != nil {
		t.Fatal(err)
	}
	direct, extra, pairs := 0, 0, 0
	for id, refs := range ix.items {
		for _, q := range refs.Quests {
			switch q.Role {
			case "required", "consumed", "reward":
				direct++
			case "recharge":
				extra++
				if id != 4127 || q.ID != 18 || q.Counter == "" || q.Quantity == 0 {
					t.Fatal(q)
				}
			case "exchange_input", "exchange_output":
				extra++
				if q.ID != 24 || len(q.Alternatives) == 0 {
					t.Fatal(q)
				}
			default:
				t.Fatal(q)
			}
		}
	}
	for _, quest := range quests.Quests {
		for from, to := range quest.Rewards.WeaponExchange {
			pairs++
			for _, edge := range []struct {
				id, other uint16
				role      string
			}{{from, to, "exchange_input"}, {to, from, "exchange_output"}} {
				hits := 0
				for _, q := range ix.items[edge.id].Quests {
					if q.ID == quest.ID && q.Role == edge.role {
						for _, alt := range q.Alternatives {
							if alt == edge.other {
								hits++
							}
						}
					}
				}
				if hits != 1 {
					t.Fatal(edge, hits)
				}
			}
		}
	}
	t.Logf("direct %d additional %d pairs %d", direct, extra, pairs)
	if direct != 24 || extra != 23 || pairs != 15 {
		t.Fail()
	}
}

func TestL22LargeSearchNavigation(t *testing.T) {
	ix, _ := loadReal(t)
	for _, q := range []string{"Ing", "WYD Lottery", "a"} {
		started := time.Now()
		cursor := ""
		rows, pages := 0, 0
		for {
			hits, next, valid := ix.SearchPage(q, cursor, 50)
			if !valid {
				t.Fatal(q)
			}
			if pages == 0 && q == "Ing" && strings.ToLower(hits[0].Name) != "ing" {
				t.Fatal(hits[0])
			}
			pages++
			rows += len(hits)
			if next == "" {
				break
			}
			cursor = next
		}
		elapsed := time.Since(started)
		if q == "WYD Lottery" && rows < 100 {
			t.Fatal(rows)
		}
		allocs := testing.AllocsPerRun(20, func() { ix.SearchPage(q, "", 50) })
		t.Logf("%s rows %d pages %d elapsed %v first-page allocations %.0f", q, rows, pages, elapsed, allocs)
	}
}

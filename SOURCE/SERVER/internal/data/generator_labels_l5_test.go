package data

import (
	"path/filepath"
	"strings"
	"testing"
	"wydgo/internal/model"
)

func TestL5LabelAdmission(t *testing.T) {
	const block = "\nLeader: Test\nStartX: 100\nStartY: 100\n"
	for _, second := range []string{"# [1]", "# [0]", "# [bad]", "# [1][2]", "#"} {
		path := writeNPCGenerCoverageFile(t, "# [0]"+block+second+block)
		name := filepath.Base(path)
		c := instanceGeneratorCache{dir: filepath.Dir(path), files: map[string][]model.NPCGener{}}
		if all, err := c.spawns(name, nil, ""); err != nil || len(all) != 2 {
			t.Fatal(second, err)
		}
		got, err := c.spawns(name, []int{0}, "")
		if second == "# [1]" {
			if err != nil || len(got) != 1 {
				t.Fatal(err)
			}
		} else if err == nil || !strings.Contains(err.Error(), name) {
			t.Fatal(second, err)
		}
	}
}

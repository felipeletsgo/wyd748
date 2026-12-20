package game

import (
	"strings"
	"testing"

	"wydgo/internal/data"
	"wydgo/internal/model"
)

func TestPreservedNPCFaceActivation(t *testing.T) {
	w := newZoneTestWorld()
	var err error
	w.npcs, err = data.LoadNPCs("../../data/npcs")
	if err != nil {
		t.Fatal(err)
	}
	gen, err := data.LoadChannelNPCGener("../../data/spawns/NPCGener.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.prepareNPCDefinitions(gen); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"AkeProtector", "HekalProtector", "Haden"} {
		if len(w.npcDefinitionState.source[name]) == 0 || w.npcDefinitionState.spawned[name] {
			t.Fatal(name)
		}
		for _, follower := range []bool{false, true} {
			group := model.NPCGener{Enabled: true, Index: 1, Leader: name, Follower: name}
			if follower {
				group.Leader = "Aki"
			}
			if _, err = w.prepareNPCDefinitions([]model.NPCGener{group}); err == nil || !strings.Contains(err.Error(), "face binding") {
				t.Fatalf("%s follower=%t: %v", name, follower, err)
			}
		}
	}
}

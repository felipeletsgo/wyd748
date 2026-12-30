package game

import (
	"testing"
)

func TestUxmalMemberSelectionFiltersInvalidPartyMembers(t *testing.T) {
	w, leader, member, _, _ := uxmalTestWorld()
	if members, ok := w.uxmalMembers(nil); ok || len(members) != 0 {
		t.Fatal("nil leader was accepted")
	}
	if members, ok := w.uxmalMembers(leader); !ok || len(members) != 2 || members[0] != leader || members[1] != member {
		t.Fatalf("valid party membership = %v, %v", members, ok)
	}
	if members, ok := w.uxmalMembers(member); ok || len(members) != 0 {
		t.Fatal("non-leader party member was accepted")
	}

	member.InWorld = false
	if members, ok := w.uxmalMembers(leader); !ok || len(members) != 1 || members[0] != leader {
		t.Fatalf("offline party member was not filtered: %v, %v", members, ok)
	}
	member.InWorld = true
	member.X = 2100
	if members, ok := w.uxmalMembers(leader); !ok || len(members) != 1 {
		t.Fatalf("out-of-entry party member was not filtered: %v, %v", members, ok)
	}

	leader.Party = nil
	if members, ok := w.uxmalMembers(leader); !ok || len(members) != 1 || members[0] != leader {
		t.Fatalf("valid solo entry = %v, %v", members, ok)
	}
	leader.X = 2100
	if members, ok := w.uxmalMembers(leader); ok || len(members) != 0 {
		t.Fatal("leader outside entry area was accepted")
	}
}

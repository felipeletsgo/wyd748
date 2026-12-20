package game

import (
	"testing"

	"wydgo/internal/model"
)

func TestRemB9OriginSelection(t *testing.T) {
	actor := &model.Account{
		Chars: []model.Char{
			{Name: "MortalSrc", UID: "m-1", Evolution: "mortal", Score: &model.Score{Level: 355}},
			{Name: "ArchOne", UID: "a-1", Evolution: "arch", ArchMortalUID: "m-1", ArchMortalLevel: 200, Score: &model.Score{Level: 120}},
			{Name: "ArchTwo", UID: "a-2", Evolution: "arch", ArchMortalUID: "m-1", ArchMortalLevel: 180, Score: &model.Score{Level: 90}},
			{Name: "ArchSelf", UID: "a-self", Evolution: "arch", ArchMortalUID: "a-self", ArchMortalLevel: 210, Score: &model.Score{Level: 399}},
		},
	}

	snap := accountPersistenceSnapshot(actor)
	if snap == nil || snap == actor {
		t.Fatalf("expected detached snapshot, got %p (actor %p)", snap, actor)
	}
	if snap.Chars[1].ArchMortalLevel != 355 || snap.Chars[1].ArchMortalUID != "m-1" {
		t.Fatalf("arch 1 got level=%d uid=%q, want 355 and m-1", snap.Chars[1].ArchMortalLevel, snap.Chars[1].ArchMortalUID)
	}
	if snap.Chars[2].ArchMortalLevel != 355 || snap.Chars[2].ArchMortalUID != "m-1" {
		t.Fatalf("arch 2 got level=%d uid=%q, want 355 and m-1", snap.Chars[2].ArchMortalLevel, snap.Chars[2].ArchMortalUID)
	}
	if snap.Chars[3].ArchMortalLevel != 210 || snap.Chars[3].ArchMortalUID != "" {
		t.Fatalf("self arch got level=%d uid=%q, want 210 and empty", snap.Chars[3].ArchMortalLevel, snap.Chars[3].ArchMortalUID)
	}
	if actor.Chars[1].ArchMortalLevel != 200 || actor.Chars[2].ArchMortalLevel != 180 || actor.Chars[3].ArchMortalLevel != 210 {
		t.Fatalf("actor mutated: levels=%d,%d,%d", actor.Chars[1].ArchMortalLevel, actor.Chars[2].ArchMortalLevel, actor.Chars[3].ArchMortalLevel)
	}

	nonMortal := &model.Account{
		Chars: []model.Char{
			{Name: "ArchSrc", UID: "a-src", Evolution: "arch", Score: &model.Score{Level: 390}},
			{Name: "ArchBadEvo", UID: "a-bad", Evolution: "arch", ArchMortalUID: "a-src", ArchMortalLevel: 250, Score: &model.Score{Level: 100}},
			{Name: "ArchDetached", UID: "a-det", Evolution: "arch", ArchMortalUID: "m-gone", ArchMortalLevel: 300, Score: &model.Score{Level: 150}},
		},
	}
	snap2 := accountPersistenceSnapshot(nonMortal)
	if snap2 == nil || snap2 == nonMortal {
		t.Fatalf("expected detached snapshot for non-mortal case")
	}
	if snap2.Chars[1].ArchMortalLevel != 250 || snap2.Chars[1].ArchMortalUID != "" {
		t.Fatalf("non-mortal origin got level=%d uid=%q, want 250 and empty", snap2.Chars[1].ArchMortalLevel, snap2.Chars[1].ArchMortalUID)
	}
	if snap2.Chars[2].ArchMortalLevel != 300 || snap2.Chars[2].ArchMortalUID != "" {
		t.Fatalf("detached origin got level=%d uid=%q, want 300 and empty", snap2.Chars[2].ArchMortalLevel, snap2.Chars[2].ArchMortalUID)
	}
}

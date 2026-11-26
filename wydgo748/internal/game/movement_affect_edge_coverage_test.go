package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestMovementStepDeadlineRejectsMissingTimelinesAndClampsCatchup(t *testing.T) {
	started := time.Unix(200, 0)
	if !movementStepDeadline(nil, 1).IsZero() {
		t.Fatal("nil player produced a movement deadline")
	}
	base := &Player{MoveAuthorityStartedAt: started, MoveAuthorityStepInterval: 200 * time.Millisecond}
	if !movementStepDeadline(base, 0).IsZero() {
		t.Fatal("nonpositive step produced a movement deadline")
	}
	if !movementStepDeadline(&Player{}, 1).IsZero() {
		t.Fatal("zero start time produced a movement deadline")
	}
	if got := movementStepDeadline(base, 2); !got.Equal(started.Add(400 * time.Millisecond)) {
		t.Fatalf("deadline with no catchup = %v", got)
	}
	negative := *base
	negative.MoveAuthorityRoute = []byte{1, 2}
	negative.MoveAuthorityCatchupSteps = -3
	if got := movementStepDeadline(&negative, 2); !got.Equal(started.Add(400 * time.Millisecond)) {
		t.Fatalf("deadline with negative catchup = %v", got)
	}
	tooMany := *base
	tooMany.MoveAuthorityRoute = []byte{1}
	tooMany.MoveAuthorityCatchupSteps = 5
	want := started.Add(movementCatchupStepInterval()).Add(200 * time.Millisecond)
	if got := movementStepDeadline(&tooMany, 2); !got.Equal(want) {
		t.Fatalf("deadline with catchup beyond route = %v, want %v", got, want)
	}
}

func TestMovementStepsDueRejectsInvalidClocksAndClampsCatchup(t *testing.T) {
	started := time.Unix(300, 0)
	if movementStepsDue(nil, started.Add(time.Second)) != 0 {
		t.Fatal("nil player had due movement steps")
	}
	valid := &Player{MoveAuthorityStartedAt: started, MoveAuthorityStepInterval: 200 * time.Millisecond}
	if movementStepsDue(valid, started.Add(-time.Millisecond)) != 0 {
		t.Fatal("movement before its start time was due")
	}
	invalid := *valid
	invalid.MoveAuthorityStepInterval = 0
	if movementStepsDue(&invalid, started.Add(time.Second)) != 0 {
		t.Fatal("movement with a nonpositive interval was due")
	}
	invalid = *valid
	invalid.MoveAuthorityStartedAt = time.Time{}
	if movementStepsDue(&invalid, started.Add(time.Second)) != 0 {
		t.Fatal("movement with a zero start time was due")
	}
	negative := *valid
	negative.MoveAuthorityRoute = []byte{1, 2}
	negative.MoveAuthorityCatchupSteps = -1
	if got := movementStepsDue(&negative, started.Add(450*time.Millisecond)); got != 2 {
		t.Fatalf("steps due with negative catchup = %d, want 2", got)
	}
	tooMany := *valid
	tooMany.MoveAuthorityRoute = []byte{1}
	tooMany.MoveAuthorityCatchupSteps = 9
	if got := movementStepsDue(&tooMany, started.Add(movementCatchupStepInterval()+200*time.Millisecond)); got != 2 {
		t.Fatalf("steps due with catchup beyond route = %d, want 2", got)
	}
}

func TestFaceAffectRejectsInvalidInputsAndUsesAvailableSlots(t *testing.T) {
	now := time.Unix(400, 0)
	if setFaceAffectAt(nil, 202, 1, now) || setFaceAffectAt(&model.Char{}, 0, 1, now) {
		t.Fatal("face affect accepted a nil character or invalid mesh")
	}
	ch := &model.Char{}
	if !setFaceAffectAt(ch, 202, 0, now) {
		t.Fatal("face affect rejected a zero duration")
	}
	if got := ch.Affects[0].ExpiresAt.Sub(now); got != 8*time.Second {
		t.Fatalf("minimum face duration = %v, want 8s", got)
	}
	replace := &model.Char{}
	replace.Affects[0] = model.Affect{Type: 1, ExpiresAt: now.Add(time.Minute)}
	replace.Affects[2] = model.Affect{Type: affectFaceTransform, Value: 201, ExpiresAt: now.Add(time.Minute)}
	if !setFaceAffectAt(replace, 212, 1, now) || replace.Affects[2].Value != 212 {
		t.Fatal("face affect did not replace the existing transformation")
	}
	full := &model.Char{}
	for i := range full.Affects {
		full.Affects[i] = model.Affect{Type: 1, ExpiresAt: now.Add(time.Minute)}
	}
	if setFaceAffectAt(full, 202, 1, now) {
		t.Fatal("face affect replaced a live affect when no slot was free")
	}
	full.Affects[4].ExpiresAt = now
	if !setFaceAffectAt(full, 202, 1, now) || full.Affects[4].Value != 202 {
		t.Fatal("face affect did not reuse an expired slot")
	}
}

func TestSoulLimitAffectRejectsInvalidInputsAndClampsDuration(t *testing.T) {
	now := time.Unix(500, 0)
	if setSoulLimitAffectAt(nil, 1, 20, 3, 1, now) || setSoulLimitAffectAt(&model.Char{}, 0, 20, 3, 1, now) {
		t.Fatal("soul-limit affect accepted a nil character or zero type")
	}
	ch := &model.Char{}
	if !setSoulLimitAffectAt(ch, 77, 24, 5, -1, now) {
		t.Fatal("soul-limit affect rejected a negative duration")
	}
	affect := ch.Affects[15]
	if affect.Type != 77 || affect.ClientType != 77 || affect.Value != 24 || affect.Level != 5 ||
		!affect.ExpiresAt.Equal(now) || !affect.NextTick.Equal(now.Add(8*time.Second)) {
		t.Fatalf("soul-limit affect = %+v", affect)
	}
}

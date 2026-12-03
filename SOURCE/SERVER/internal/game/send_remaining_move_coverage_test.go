package game

import "testing"

func TestRemainingPlayerMovePacketRejectsInvalidObserversAndRoutes(t *testing.T) {
	observer, _ := networkedTestPlayer(1, "Observer", 2100, 2100)
	subject, _ := networkedTestPlayer(2, "Subject", 2101, 2100)
	tests := []struct {
		name string
		call func() []byte
	}{
		{name: "missing observer", call: func() []byte { return remainingPlayerMovePacket(nil, subject) }},
		{name: "missing subject", call: func() []byte { return remainingPlayerMovePacket(observer, nil) }},
		{name: "self observer", call: func() []byte { return remainingPlayerMovePacket(subject, subject) }},
		{name: "route not published", call: func() []byte { return remainingPlayerMovePacket(observer, subject) }},
		{
			name: "route already consumed",
			call: func() []byte {
				subject.MovePublished = true
				subject.MoveAuthorityStep = len(subject.MoveAuthorityRoute)
				return remainingPlayerMovePacket(observer, subject)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			subject.MovePublished = false
			subject.MoveAuthorityStep = 0
			if test.call() != nil {
				t.Fatal("invalid route produced a movement packet")
			}
		})
	}

	subject.MovePublished = true
	subject.MoveAuthorityStep = 1
	subject.MoveAuthorityRoute = []byte{1, 2}
	subject.MovePublishedTargetX, subject.MovePublishedTargetY = 2104, 2102
	if remainingPlayerMovePacket(observer, subject) == nil {
		t.Fatal("valid remainder did not produce a movement packet")
	}
}

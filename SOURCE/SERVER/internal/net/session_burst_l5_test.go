package net

import (
	"encoding/binary"
	"testing"
	"wydgo/internal/wire"
)

func TestL5PlanBurstFIFO(t *testing.T) {
	s := NewTestSession(1, 4)
	s.burstSlots = 4
	for i := 1; i <= 8; i++ {
		s.Send(wire.RemoveItem(uint32(i)))
	}
	if s.IsClosed() || s.TrySendOptional(0, wire.RemoveItem(9)) {
		t.Fatal("pressure misclassified")
	}
	for i := 1; i <= 8; i++ {
		b, ok := s.DequeuePacketForTest()
		if !ok || !wire.Decrypt(b) || binary.LittleEndian.Uint32(b[12:]) != uint32(i) {
			t.Fatalf("frame %d", i)
		}
	}
	if s.queuedBytes.Load() != 0 || s.QueueFree() != 4 {
		t.Fatal("burst did not drain")
	}
	for i := 0; i < 9; i++ {
		s.Send(wire.RemoveItem(3))
	}
	if !s.IsClosed() || s.CloseCause() != CloseCauseOutputOverflow {
		t.Fatal("bound not enforced")
	}
}

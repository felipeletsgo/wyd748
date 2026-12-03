package net

import (
	"bytes"
	"io"
	"testing"
	"time"

	"wydgo/internal/wire"
)

// W3/D3: the writer joins packets already queued into fewer socket writes,
// keeps their order and frames, and bounds retained bytes per session.
func TestWriterCoalescesQueuedPacketsInOrder(t *testing.T) {
	s, peer := tcpSession(t)
	defer peer.Close()
	const packets = 50
	s.out = make(chan outboundPacket, packets)
	var want [][]byte
	for i := range packets {
		pkt := wire.Build(wire.OpPing, uint16(i), wire.HeaderSize)
		s.Send(pkt)
		want = append(want, pkt) // Send finalizes in place; this is the wire form.
	}
	before := metricOutputWrites.Value()
	go s.writeLoop()
	defer s.Close()
	_ = peer.SetReadDeadline(time.Now().Add(2 * time.Second))
	got := make([]byte, packets*wire.HeaderSize)
	if _, err := io.ReadFull(peer, got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, bytes.Join(want, nil)) {
		t.Fatal("coalesced writes changed packet order or frames")
	}
	deadline := time.Now().Add(time.Second)
	for s.sentPackets.Load() != packets && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if writes := metricOutputWrites.Value() - before; writes < 1 || writes >= packets || s.queuedBytes.Load() != 0 {
		t.Fatalf("writes=%d for %d queued packets, retained bytes=%d", writes, packets, s.queuedBytes.Load())
	}
}

func TestSendBoundsRetainedBytes(t *testing.T) {
	s := &Session{ID: 1, out: make(chan outboundPacket, 64), done: make(chan struct{}), maxQueuedBytes: 3 * wire.HeaderSize}
	for range 3 {
		s.Send(wire.Build(wire.OpPing, 0, wire.HeaderSize))
	}
	if s.IsClosed() || s.QueueFree() != 61 || s.QueueCapacity() != 64 {
		t.Fatal("packets within the byte bound closed the session")
	}
	s.Send(wire.Build(wire.OpPing, 0, wire.HeaderSize))
	if !s.IsClosed() || s.CloseCause() != CloseCauseOutputOverflow || s.queuedBytes.Load() != 3*wire.HeaderSize {
		t.Fatalf("byte bound: closed=%t cause=%s retained=%d", s.IsClosed(), s.CloseCause(), s.queuedBytes.Load())
	}
	if _, ok := s.DequeuePacketForTest(); !ok || s.queuedBytes.Load() != 2*wire.HeaderSize {
		t.Fatal("dequeue did not release retained bytes")
	}
}

func TestOptionalSendDefersWholeSequenceWithinPacketAndByteLimits(t *testing.T) {
	for _, tc := range []struct {
		name    string
		slots   int
		byteCap int64
		prefill int
	}{
		{name: "packet reserve", slots: 5, byteCap: 1024, prefill: 2},
		{name: "byte reserve", slots: 8, byteCap: 4 * wire.HeaderSize, prefill: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewTestSession(1, tc.slots)
			s.maxQueuedBytes = tc.byteCap
			for range tc.prefill {
				s.Send(wire.Build(wire.OpPing, 0, wire.HeaderSize))
			}
			packets := [][]byte{
				wire.Build(wire.OpPing, 1, wire.HeaderSize),
				wire.Build(wire.OpPing, 2, wire.HeaderSize),
				wire.Build(wire.OpPing, 3, wire.HeaderSize),
			}
			original := bytes.Join(packets, nil)
			if s.TrySendOptional(1, packets...) || s.IsClosed() || s.QueuedPacketsForTest() != tc.prefill ||
				!bytes.Equal(bytes.Join(packets, nil), original) {
				t.Fatal("deferral changed the session or a packet in the sequence")
			}
			for range tc.prefill {
				s.DequeuePacketForTest()
			}
			if !s.TrySendOptional(1, packets...) || !s.TrySend(wire.Build(wire.OpPing, 4, wire.HeaderSize)) {
				t.Fatal("complete sequence and required packet did not fit after drain")
			}
			for id := uint16(1); id <= 4; id++ {
				packet, ok := s.DequeuePacketForTest()
				if !ok || !wire.Decrypt(packet) || wire.ParseHeader(packet).ID != id {
					t.Fatalf("missing or disordered packet %d", id)
				}
			}
			if s.IsClosed() || s.queuedBytes.Load() != 0 {
				t.Fatal("queued bytes did not recover after draining")
			}
		})
	}
}

func TestConcurrentOptionalSendsAdmitOneCompleteSequence(t *testing.T) {
	s := NewTestSession(1, 5)
	start := make(chan struct{})
	results := make(chan bool, 2)
	for id := uint16(1); id <= 2; id++ {
		go func() {
			<-start
			results <- s.TrySendOptional(1,
				wire.Build(wire.OpPing, id, wire.HeaderSize),
				wire.Build(wire.OpPing, id, wire.HeaderSize),
				wire.Build(wire.OpPing, id, wire.HeaderSize))
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first == second || s.IsClosed() || s.QueuedPacketsForTest() != 3 {
		t.Fatal("expected exactly one complete sequence at queue capacity")
	}
	var groupID uint16
	for i := range 3 {
		packet, ok := s.DequeuePacketForTest()
		if !ok || !wire.Decrypt(packet) {
			t.Fatal("missing packet in the admitted sequence")
		}
		id := wire.ParseHeader(packet).ID
		if i == 0 {
			groupID = id
		}
		if id != groupID {
			t.Fatal("different producers interleaved their scene packets")
		}
	}
}

func TestWriterBatchWindowHoldsOnlyAnActiveBurst(t *testing.T) {
	for _, size := range []int{1, 2} {
		s, peer := tcpSession(t)
		s.outputBatchWindow = time.Millisecond
		var expected []byte
		for i := range size {
			pkt := wire.Build(wire.OpPing, uint16(i), wire.HeaderSize)
			s.Send(pkt)
			expected = append(expected, pkt...)
		}
		before := metricOutputBatchHolds.Value()
		go s.writeLoop()
		_ = peer.SetReadDeadline(time.Now().Add(time.Second))
		got := make([]byte, len(expected))
		_, err := io.ReadFull(peer, got)
		s.Close()
		peer.Close()
		if err != nil || !bytes.Equal(got, expected) {
			t.Fatalf("%d packets: stream=%x err=%v", size, got, err)
		}
		if holds := metricOutputBatchHolds.Value() - before; holds != int64(size-1) {
			t.Fatalf("%d packets: holds=%d", size, holds)
		}
	}
}

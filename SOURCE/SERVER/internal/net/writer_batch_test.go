package net

import (
	"bytes"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"wydgo/internal/data"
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
	_ = peer.SetReadDeadline(time.Now().Add(10 * time.Second))
	got := make([]byte, packets*wire.HeaderSize)
	if _, err := io.ReadFull(peer, got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, bytes.Join(want, nil)) {
		t.Fatal("coalesced writes changed packet order or frames")
	}
	deadline := time.Now().Add(10 * time.Second)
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

func TestProductionByteReserveKeepsChatAndStaffBatchesAtomic(t *testing.T) {
	configPath := filepath.Join("..", "..", "..", "..", "tools", "deployment", "vps", "server.txt")
	config, err := data.LoadServerConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	capacity := int(config.SessionQueueCapacity)
	for _, batch := range []struct {
		name string
		ops  []uint16
	}{
		{name: "chat", ops: []uint16{wire.OpMessageChat}},
		{name: "staff", ops: []uint16{wire.OpMessagePanel, wire.OpMessageWhisper}},
	} {
		for mix := range 10 {
			for _, over := range []int{-1, 0, 1} {
				t.Run(fmt.Sprintf("%s/%d/%+d", batch.name, mix, over), func(t *testing.T) {
					s := &Session{ID: 1, out: make(chan outboundPacket, capacity), done: make(chan struct{})}
					packets := [][]byte{wire.MessageChat(1, "chat")}
					if batch.name == "staff" {
						packets = [][]byte{wire.MessagePanel("notice"), wire.MessageWhisper(0, "Staff", "notice", 7)}
					}
					bytesNeeded := 0
					for _, packet := range packets {
						bytesNeeded += len(packet)
					}
					limit := int(s.outputByteLimit())
					pending := limit - limit/4 - bytesNeeded + over
					prefill := 0
					for remaining := pending; remaining > 0; prefill++ {
						size := min(remaining, wire.MaxPacketSize-137*mix)
						if tail := remaining - size; tail > 0 && tail < wire.HeaderSize {
							size -= wire.HeaderSize - tail
						}
						if !s.TrySend(wire.Build(wire.OpPing, uint16(prefill), size)) {
							t.Fatal("could not queue the required backlog")
						}
						remaining -= size
					}
					reserve := max(capacity/4, 1)
					if s.QueueFree() < reserve+len(packets) {
						t.Fatal("the fixture must leave packet capacity above the reserve")
					}
					accepted := s.TrySendOptional(reserve, packets...)
					if accepted != (over <= 0) {
						t.Fatalf("optional admission=%t at byte offset %+d", accepted, over)
					}
					if !s.TrySend(wire.RemoveItem(4)) || s.IsClosed() {
						t.Fatal("the required update did not fit after optional admission")
					}
					for range prefill {
						if _, ok := s.DequeuePacketForTest(); !ok {
							t.Fatal("lost a required backlog frame")
						}
					}
					var delivered []uint16
					for packet, ok := s.DequeuePacketForTest(); ok; packet, ok = s.DequeuePacketForTest() {
						if !wire.Decrypt(packet) {
							t.Fatal("outbound checksum differs")
						}
						delivered = append(delivered, wire.ParseHeader(packet).Type)
					}
					var want []uint16
					if accepted {
						want = append(want, batch.ops...)
					}
					want = append(want, wire.ParseHeader(wire.RemoveItem(4)).Type)
					if !slices.Equal(delivered, want) || s.queuedBytes.Load() != 0 {
						t.Fatalf("delivered %v, want %v, remaining bytes=%d", delivered, want, s.queuedBytes.Load())
					}
				})
			}
		}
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
		_ = peer.SetReadDeadline(time.Now().Add(10 * time.Second))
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

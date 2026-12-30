package net

import (
	"encoding/binary"
	"io"
	"testing"
	"time"

	"wydgo/internal/wire"
)

func TestL10TransitionWriterPressure(t *testing.T) {
	for _, stall := range []bool{false, true} {
		name := "healthy"
		if stall {
			name = "stalled"
		}
		t.Run(name, func(t *testing.T) {
			s, reader := pipeSession()
			defer reader.Close()
			defer s.Close()
			s.frameWriteTimeout = time.Second
			if stall {
				s.frameWriteTimeout = 60 * time.Millisecond
			}
			s.maxQueuedBytes = 128 * 1024
			s.burstSlots = cap(s.out)
			const frames = 320
			for i := range frames {
				s.SendTransition(wire.RemoveItem(uint32(6000 + i)))
			}
			s.SendTransition(wire.ActionStop(1, 1820, 1930))
			heavy := wire.Build(wire.OpMessagePanel, 1, wire.MaxPacketSize)
			s.Send(heavy)
			size := frames*16 + 52 + len(heavy)
			if s.CanQueueTransition(1, int(s.maxQueuedBytes)-size+1) || s.CanQueueTransition(maxTransitionPackets, 1) || !s.CanQueueTransition(2, int(s.maxQueuedBytes)-size) || s.IsClosed() {
				t.Fatal("preflight changed admission")
			}
			done := make(chan struct{})
			go func() { defer close(done); s.writeLoop() }()
			if stall {
				select {
				case <-done:
					if s.CloseCause() != CloseCauseWriteTimeout {
						t.Fatalf("wrong timeout %v", s.CloseCause())
					}
				case <-time.After(10 * time.Second):
					t.Fatal("stalled reader retained writer")
				}
				return
			}
			if err := reader.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
				t.Fatal(err)
			}
			stream := make([]byte, size)
			if _, err := io.ReadFull(reader, stream); err != nil {
				t.Fatal(err)
			}
			for i := range frames + 2 {
				n := int(binary.LittleEndian.Uint16(stream))
				pkt := stream[:n]
				stream = stream[n:]
				if !wire.Decrypt(pkt) {
					t.Fatal("invalid frame", i)
				}
				h := wire.ParseHeader(pkt)
				if i < frames && (h.Type != wire.OpRemoveItem || binary.LittleEndian.Uint32(pkt[12:]) != uint32(6000+i)) || i == frames && h.Type != wire.OpAction || i == frames+1 && len(pkt) != wire.MaxPacketSize {
					t.Fatal("out of order", i)
				}
			}
			if len(stream) != 0 || s.IsClosed() || s.QueueFree() != s.QueueCapacity() || !s.CanQueueTransition(maxTransitionPackets, int(s.maxQueuedBytes)) {
				t.Fatal("deferred admission not restored")
			}
			s.Close()
			<-done
		})
	}
}

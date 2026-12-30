package net

import (
	"errors"
	"expvar"
	stdnet "net"
	"testing"
	"time"

	"wydgo/internal/wire"
)

func TestServeFailsHandshakeWhenInitialReadDeadlineFails(t *testing.T) {
	server, client := stdnet.Pipe()
	defer client.Close()
	s := &Session{
		ID:   9,
		conn: readDeadlineErrorConn{Conn: server, err: errors.New("handshake deadline error")},
		out:  make(chan outboundPacket, 1),
		done: make(chan struct{}),
	}
	var disconnects int
	s.Serve(func(_ *Session, pkt []byte) {
		if pkt == nil {
			disconnects++
		}
	})
	if disconnects != 1 || !s.IsClosed() || s.CloseCause() != CloseCauseHandshake {
		t.Fatalf("disconnects=%d closed=%t cause=%s", disconnects, s.IsClosed(), s.CloseCause())
	}
}

func TestDiagnosticsExpvarBatchHoldMaxMicros(t *testing.T) {
	v := expvar.Get("net_output_batch_hold_max_micros")
	if v == nil || v.String() == "" {
		t.Fatal("net_output_batch_hold_max_micros expvar is missing")
	}
}

func TestListenWithConfigAcceptsLoopbackConnection(t *testing.T) {
	accepted := make(chan *Session, 1)
	var dialAddr string
	for range 5 {
		probe, err := stdnet.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := probe.Addr().String()
		_ = probe.Close()

		bindErr := make(chan error, 1)
		go func(listenAddr string) {
			bindErr <- ListenWithConfig(listenAddr, ListenerConfig{OutputQueueSize: 0}, func(s *Session) {
				accepted <- s
				s.Close()
			})
		}(addr)

		deadline := time.Now().Add(250 * time.Millisecond)
		for time.Now().Before(deadline) {
			select {
			case err := <-bindErr:
				if err != nil {
					goto nextAttempt
				}
			default:
			}
			conn, err := stdnet.DialTimeout("tcp4", addr, 50*time.Millisecond)
			if err == nil {
				_ = conn.Close()
				dialAddr = addr
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		if dialAddr != "" {
			break
		}
	nextAttempt:
	}
	if dialAddr == "" {
		t.Fatal("failed to connect to ListenWithConfig loopback listener")
	}
	select {
	case s := <-accepted:
		if s == nil || s.QueueCapacity() != defaultOutputQueueSize {
			t.Fatalf("accepted session=%v capacity=%d, want %d", s, s.QueueCapacity(), defaultOutputQueueSize)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("ListenWithConfig did not invoke connection callback")
	}
}

func TestWriteLoopCoalesceClosedChannelAndOversizedBatchRelease(t *testing.T) {
	t.Run("coalesce exits cleanly when out channel closes mid-batch", func(t *testing.T) {
		conn := &scriptedConn{remote: testAddr("127.0.0.1:9000")}
		s := &Session{
			ID:   10,
			conn: conn,
			out:  make(chan outboundPacket, 4),
			done: make(chan struct{}),
		}
		s.out <- outboundPacket{data: encryptedTestPacket(wire.OpPing)}
		close(s.out)
		s.writeLoop()
		if !s.IsClosed() {
			t.Fatal("writeLoop did not close session when out channel closed during coalescing")
		}
	})

	t.Run("oversized batch resets retained slice capacity", func(t *testing.T) {
		conn := &scriptedConn{remote: testAddr("127.0.0.1:9001")}
		s := &Session{
			ID:   11,
			conn: conn,
			out:  make(chan outboundPacket, 2),
			done: make(chan struct{}),
		}
		oversized := make([]byte, 2*writeBatchBytes+64)
		s.queuedBytes.Store(int64(len(oversized)))
		s.out <- outboundPacket{data: oversized}
		go func() {
			deadline := time.Now().Add(10 * time.Second)
			for s.sentPackets.Load() == 0 && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			s.Close()
		}()
		s.writeLoop()
		if s.sentPackets.Load() != 1 || s.queuedBytes.Load() != 0 {
			t.Fatalf("sent=%d queuedBytes=%d", s.sentPackets.Load(), s.queuedBytes.Load())
		}
	})
}

func TestHoldBurstBranchesAndWriteLoopCancellation(t *testing.T) {
	t.Run("reuses timer and exits when batch reaches writeBatchBytes", func(t *testing.T) {
		s := &Session{
			ID:   12,
			out:  make(chan outboundPacket, 4),
			done: make(chan struct{}),
		}
		timer := time.NewTimer(time.Hour)
		defer timer.Stop()

		chunk1 := make([]byte, writeBatchBytes/2)
		chunk2 := make([]byte, writeBatchBytes)
		s.queuedBytes.Store(int64(len(chunk1) + len(chunk2)))
		s.out <- outboundPacket{data: chunk1}
		s.out <- outboundPacket{data: chunk2}

		batch, packets, keepWriting := s.holdBurst(nil, 1, 50*time.Millisecond, &timer)
		if !keepWriting || packets != 3 || len(batch) < writeBatchBytes || s.queuedBytes.Load() != 0 {
			t.Fatalf("keepWriting=%t packets=%d len=%d queuedBytes=%d", keepWriting, packets, len(batch), s.queuedBytes.Load())
		}
	})

	t.Run("returns false when outbound channel closes during hold", func(t *testing.T) {
		s := &Session{
			ID:   13,
			out:  make(chan outboundPacket),
			done: make(chan struct{}),
		}
		var timer *time.Timer
		close(s.out)
		_, _, keepWriting := s.holdBurst(make([]byte, wire.HeaderSize), 1, 50*time.Millisecond, &timer)
		if keepWriting {
			t.Fatal("holdBurst kept writing after outbound channel closed")
		}
	})

	t.Run("writeLoop aborts when session closes during burst hold", func(t *testing.T) {
		conn := &scriptedConn{remote: testAddr("127.0.0.1:9002")}
		s := &Session{
			ID:                14,
			conn:              conn,
			out:               make(chan outboundPacket, 4),
			done:              make(chan struct{}),
			outputBatchWindow: 50 * time.Millisecond,
		}
		s.Send(wire.Build(wire.OpPing, 1, wire.HeaderSize))
		s.Send(wire.Build(wire.OpPing, 2, wire.HeaderSize))
		finished := make(chan struct{})
		go func() {
			s.writeLoop()
			close(finished)
		}()
		deadline := time.Now().Add(10 * time.Second)
		for len(s.out) > 0 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		s.Close()
		select {
		case <-finished:
		case <-time.After(10 * time.Second):
			t.Fatal("writeLoop did not stop promptly when session closed during holdBurst")
		}
		if s.sentPackets.Load() != 0 {
			t.Fatalf("sentPackets=%d, want 0 after cancellation during holdBurst", s.sentPackets.Load())
		}
	})
}

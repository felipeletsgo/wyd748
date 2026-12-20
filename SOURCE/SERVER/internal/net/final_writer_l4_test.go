package net

import (
	"io"
	"net"
	"testing"
	"time"
	"wydgo/internal/wire"
)

type l4Writer struct {
	net.Conn
	prefix int
}

func (c l4Writer) Write(b []byte) (int, error)      { return min(len(b), c.prefix), io.ErrUnexpectedEOF }
func (c l4Writer) SetWriteDeadline(time.Time) error { return nil }
func (c l4Writer) Close() error                     { return nil }
func TestL4WriterPrefixAndSeal(t *testing.T) {
	for _, tc := range []struct {
		prefix int
		count  int64
		failed bool
	}{{0, 0, true}, {11, 0, true}, {12, 1, true}, {26, 1, true}, {28, 2, false}} {
		s := NewTestSession(1, 4)
		s.conn = l4Writer{prefix: tc.prefix}
		first := wire.Build(wire.OpPing, 1, 12)
		last := wire.Build(wire.OpPing, 1, 16)
		failed := false
		if !s.TrySend(first) || !s.TrySendFinal(last, time.Now().Add(time.Minute), func() { failed = true }) || s.TrySend(first) || s.IsClosed() {
			t.Fatal("seal")
		}
		s.writeLoop()
		if !s.IsClosed() || s.sentPackets.Load() != tc.count || failed != tc.failed {
			t.Fatalf("prefix=%d sent=%d failed=%v", tc.prefix, s.sentPackets.Load(), failed)
		}
	}
}

package net

import (
	stdnet "net"
	"sync/atomic"
	"testing"
	"time"

	"wydgo/internal/wire"
)

func TestAuditReproducerSessionServeDispatchesPacketsDuringRejectAdmissionDelay(t *testing.T) {
	ln, err := stdnet.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	accepted := make(chan stdnet.Conn, 1)
	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr == nil {
			accepted <- conn
		}
	}()

	client, err := stdnet.DialTimeout("tcp4", ln.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	var serverConn stdnet.Conn
	select {
	case serverConn = <-accepted:
	case <-time.After(10 * time.Second):
		t.Fatal("listener did not accept loopback connection")
	}

	session := &Session{
		ID:   700,
		conn: serverConn,
		out:  make(chan outboundPacket, 8),
		done: make(chan struct{}),
	}
	defer session.Close()

	rejectedReady := make(chan struct{})
	postRejectPacket := make(chan uint16, 1)
	serveExited := make(chan struct{})
	var packetCalls atomic.Int32
	var postRejectCalls atomic.Int32

	go func() {
		defer close(serveExited)
		session.Serve(func(s *Session, buf []byte) {
			if buf == nil {
				return
			}
			callNum := packetCalls.Add(1)
			if callNum == 1 {
				s.RejectAdmission(wire.MessagePanel("Client update required."))
				close(rejectedReady)
				return
			}
			if s.AdmissionRejected() {
				postRejectCalls.Add(1)
				select {
				case postRejectPacket <- wire.ParseHeader(buf).Type:
				default:
				}
			}
		})
	}()

	writeInitCode(t, client)
	if _, err := client.Write(encryptedTestPacket(wire.OpPing)); err != nil {
		t.Fatalf("write initial packet: %v", err)
	}

	select {
	case <-rejectedReady:
	case <-time.After(10 * time.Second):
		t.Fatal("initial packet did not reach handler")
	}

	if !session.AdmissionRejected() {
		t.Fatal("session was not marked AdmissionRejected")
	}
	if session.CloseCause() != CloseCauseAdmission {
		t.Fatalf("CloseCause() = %s, want %s", session.CloseCause(), CloseCauseAdmission)
	}

	if err := client.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	rejectionPkt, checksumOK, err := wire.ReadPacket(client)
	if err != nil || !checksumOK || wire.ParseHeader(rejectionPkt).Type != wire.OpMessagePanel {
		t.Fatalf("read rejection packet: ok=%t err=%v", checksumOK, err)
	}

	// Send a second packet during the 300ms RejectAdmission grace window.
	if _, err := client.Write(encryptedTestPacket(wire.OpPing)); err != nil {
		t.Fatalf("write post-rejection packet: %v", err)
	}

	select {
	case <-postRejectPacket:
	case <-serveExited:
	case <-time.After(150 * time.Millisecond):
	}

	_ = client.Close()
	session.Close()
	select {
	case <-serveExited:
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not exit after Close")
	}

	dispatchedAfterReject := postRejectCalls.Load()
	if dispatchedAfterReject > 0 {
		t.Fatalf("Session.Serve invoked handler %d time(s) after RejectAdmission during the 300ms close delay", dispatchedAfterReject)
	}
}

package loadtest

import (
	"context"
	"encoding/binary"
	"net"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestReadLoopAnswersClientIntegrityChallenge(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	bot := &bot{
		conn:     client,
		counters: &loadCounters{},
		config: RunConfig{IntegrityProbes: []model.ClientIntegrityProbe{{
			Category: 4, ByteOffset: 341, ExpectedValue: -12,
		}}},
	}
	readDone := make(chan error, 1)
	go func() { readDone <- bot.readLoop(context.Background()) }()

	challenge := wire.ClientIntegrityChallenge(7, 4, 341)
	wire.FinishPacket(challenge, 1)
	if _, err := server.Write(challenge); err != nil {
		t.Fatal(err)
	}
	responsePacket, checksum, err := wire.ReadPacket(server)
	if err != nil || !checksum {
		t.Fatalf("read challenge response: checksum=%v err=%v", checksum, err)
	}
	response, err := wire.ParseClientIntegrityResponse(responsePacket)
	if err != nil {
		t.Fatal(err)
	}
	if response.ID != 7 || response.Category != 4 || response.ByteOffset != 341 || response.Value != -12 {
		t.Fatalf("integrity response=%+v", response)
	}
	if binary.LittleEndian.Uint32(responsePacket[20:24]) != uint32(response.Value) {
		t.Fatalf("signed probe value was not encoded: %x", responsePacket[20:24])
	}
	_ = server.Close()
	if err := <-readDone; err != nil {
		t.Fatalf("read loop after peer close: %v", err)
	}
}

func TestReadLoopRejectsUnknownClientIntegrityChallenge(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	bot := &bot{conn: client, counters: &loadCounters{}}
	readDone := make(chan error, 1)
	go func() { readDone <- bot.readLoop(context.Background()) }()

	challenge := wire.ClientIntegrityChallenge(7, 4, 341)
	wire.FinishPacket(challenge, 1)
	if _, err := server.Write(challenge); err != nil {
		t.Fatal(err)
	}
	if err := <-readDone; err == nil {
		t.Fatal("unknown integrity probe was accepted")
	}
}

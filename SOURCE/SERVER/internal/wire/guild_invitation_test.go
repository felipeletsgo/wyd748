package wire

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

func TestGuildInvitationPromptLayout(t *testing.T) {
	b := GuildInvitation(77, 0x1122334455667788, "Guild", "Recruiter")
	if len(b) != GuildInvitationPromptSize || binary.LittleEndian.Uint16(b[4:]) != OpGuildInvitation {
		t.Fatalf("prompt = %d bytes, header % x", len(b), b[:12])
	}
	want := []byte{1, GuildInvitationPrompt, 77, 0, 0x88, 0x77, 0x66, 0x55, 0x44, 0x33, 0x22, 0x11}
	if !bytes.Equal(b[12:24], want) {
		t.Fatalf("prompt fields = % x, want % x", b[12:24], want)
	}
	if cStringForTest(b[24:40]) != "Guild" || cStringForTest(b[40:56]) != "Recruiter" {
		t.Fatalf("names = %q, %q", b[24:40], b[40:56])
	}
}

func TestGuildInvitationNamesKeepTheirTerminator(t *testing.T) {
	b := GuildInvitation(1, 1, strings.Repeat("G", 20), strings.Repeat("R", 20))
	if b[39] != 0 || b[55] != 0 || b[38] != 'G' || b[54] != 'R' {
		t.Fatalf("names = %q, %q", b[24:40], b[40:56])
	}
}

func TestParseGuildInvitationReply(t *testing.T) {
	reply := func(answer uint8) []byte {
		b := GuildInvitation(77, 9, "Guild", "Recruiter")[:GuildInvitationReplySize]
		b[13] = answer
		return b
	}
	for _, answer := range []uint8{GuildInvitationAccept, GuildInvitationRefuse, GuildInvitationBusy} {
		got, recruiter, invitation, ok := ParseGuildInvitationReply(reply(answer))
		if !ok || got != answer || recruiter != 77 || invitation != 9 {
			t.Fatalf("answer %d = %d, %d, %d, %v", answer, got, recruiter, invitation, ok)
		}
	}
	wrongVersion := reply(GuildInvitationAccept)
	wrongVersion[12] = 2
	for name, b := range map[string][]byte{
		"empty":         nil,
		"short":         reply(GuildInvitationAccept)[:GuildInvitationReplySize-1],
		"long":          append(reply(GuildInvitationAccept), 0),
		"version":       wrongVersion,
		"prompt echo":   reply(GuildInvitationPrompt),
		"unknown reply": reply(GuildInvitationBusy + 1),
	} {
		if _, _, _, ok := ParseGuildInvitationReply(b); ok {
			t.Errorf("%s reply was accepted", name)
		}
	}
}

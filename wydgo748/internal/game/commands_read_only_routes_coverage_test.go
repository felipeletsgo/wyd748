package game

import (
	"strings"
	"testing"
	"time"

	"wydgo/internal/wire"
)

func TestChatCommandReadOnlyRoutesReturnPrivateNotices(t *testing.T) {
	tests := []struct {
		command  string
		contains string
	}{
		{command: "day", contains: "!#11  2"},
		{command: "time", contains: "13:14:15 | 06-11-2026"},
		{command: "cp", contains: "Chaos Point: 25"},
		{command: "chaos", contains: "Chaos Point: 25"},
		{command: "fame", contains: "Fame: 31"},
		{command: "nig", contains: "!!131415"},
		{command: "balance", contains: "Donate:12 Fame:31 Honor:4 Pass:5 Kefra:6"},
		{command: "saldo", contains: "Donate:12 Fame:31 Honor:4 Pass:5 Kefra:6"},
		{command: "medals", contains: "Medals - Gold:7 Red:8 Blue:9"},
		{command: "medalhas", contains: "Medals - Gold:7 Red:8 Blue:9"},
	}
	for _, tc := range tests {
		t.Run(tc.command, func(t *testing.T) {
			w, p, st := handlerTestWorld(t)
			w.clock = newFakeClock(time.Date(2026, time.November, 6, 13, 14, 15, 0, time.UTC))
			p.Char.CP = 25
			p.Account.Donate = 12
			p.SpecialCoins = map[string]uint32{
				fameCounter: 31, "honor": 4, "event_pass": 5,
				kefraTicketCounter: 6, "game_medal_gold": 7, "game_medal_red": 8, "game_medal_blue": 9,
			}
			beforeInventory, beforeGold, beforeCP := p.Char.Inv, p.Char.Gold, p.Char.CP

			if !w.dispatchChatCommand(p.Session, p, "  "+strings.ToUpper(tc.command)+"  ", "") {
				t.Fatal("read-only command was not consumed")
			}
			packet, ok := p.Session.DequeuePacketForTest()
			if !ok || !wire.Decrypt(packet) || wire.ParseHeader(packet).Type != wire.OpMessagePanel || !strings.Contains(string(packet[12:]), tc.contains) {
				t.Fatalf("private notice for %q missing or incorrect: ok=%t packet=%x", tc.command, ok, packet)
			}
			if p.Session.QueuedPacketsForTest() != 0 {
				t.Fatalf("command %q sent additional packets", tc.command)
			}
			if st.saves != 0 || p.Char.Inv != beforeInventory || p.Char.Gold != beforeGold || p.Char.CP != beforeCP {
				t.Fatalf("read-only command %q changed persistent gameplay state", tc.command)
			}
		})
	}
}

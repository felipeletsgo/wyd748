package game

import (
	"bytes"
	"encoding/binary"
	"testing"

	"wydgo/internal/lang"
	gameNet "wydgo/internal/net"
)

func TestChannelRefusalTextOnly(t *testing.T) {
	catalog, err := lang.Load("../../data/content/language")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []byte{1, 2} {
		p, s := networkedTestPlayer(1, "Reader", 2100, 2100)
		w := worldWithNetworkedPlayers(p)
		target := worldWithNetworkedPlayers()
		w.messages, w.channel = catalog, id
		target.channel = 3 - id
		check := func(want channelRefusal) {
			t.Helper()
			if got := w.channelRefusalFor(p, target); got != want {
				t.Fatalf("reason %q want %q", got, want)
			}
		}
		check("")
		w.shuttingDown = true
		check(transferMaintenance)
		w.shuttingDown = false
		target.shuttingDown = true
		check(transferMaintenance)
		target.shuttingDown = false
		setPlayerCurHP(p.Char, 0)
		check(transferRevive)
		setPlayerCurHP(p.Char, 100)
		w.remoteTransfers = map[*gameNet.Session]*remoteTransfer{s: {}}
		check(transferPending)
		delete(w.remoteTransfers, s)
		p.Trade = &TradeState{}
		check(transferTrade)
		p.Trade = nil
		p.GhostShop = &GhostShop{}
		check(transferShop)
		p.GhostShop = nil
		w.cityFighters = map[*Player]cityFighter{p: {}}
		check(transferBattle)
		delete(w.cityFighters, p)
		check("")
		for _, reason := range []channelRefusal{transferDestination, transferFailed, transferMaintenance, transferRevive, transferPending, transferTrade, transferShop, transferInstance, transferBattle, transferSave} {
			en := catalog.Text(lang.English, string(reason))
			pt := catalog.Text(lang.Portuguese, string(reason))
			if en == pt || en == string(reason) {
				t.Fatal(reason)
			}
			for locale, want := range map[lang.Language]string{lang.English: en, lang.Portuguese: pt, lang.Language(254): en} {
				w.language = locale
				w.sendChannelTransferRefusal(p, reason, 0x31415926)
				frames := readPvPTestPackets(t, p)
				if len(frames) != 1 || string(bytes.TrimRight(frames[0][12:100], "\x00")) != want || string(frames[0][100:104]) != "WYC1" || binary.LittleEndian.Uint32(frames[0][104:]) != 0x31415926 {
					t.Fatalf("receipt %q %d", reason, locale)
				}
			}
		}
		if w.players[s] != p || p.Session != s || !p.InWorld {
			t.Fatal("notice changed player ownership")
		}
	}
}

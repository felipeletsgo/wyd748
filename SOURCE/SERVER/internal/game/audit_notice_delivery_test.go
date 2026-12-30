package game

import (
	"bytes"
	"fmt"
	"path/filepath"
	"testing"

	"wydgo/internal/lang"
	"wydgo/internal/wire"
)

func auditNoticeCatalog(t testing.TB) *lang.Catalog {
	t.Helper()
	catalog, err := lang.Load(filepath.Join("..", "..", "data", "content", "language"))
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func TestAuditNoticeLocalizedFanout(t *testing.T) {
	catalog := auditNoticeCatalog(t)
	const message = "The character TestPlayer has become Celestial!"
	for _, language := range []lang.Language{lang.English, lang.Portuguese} {
		t.Run(language.Code(), func(t *testing.T) {
			first, _ := networkedTestPlayer(1, "FirstViewer", 2100, 2100)
			second, _ := networkedTestPlayer(2, "SecondViewer", 2101, 2100)
			hidden, _ := networkedTestPlayer(3, "HiddenViewer", 2100, 2101)
			w := worldWithNetworkedPlayers(first, second, hidden)
			w.messages, w.language = catalog, language
			expected := wire.MessagePanel(catalog.Text(language, "_WG_Character_Has_Become_Celestial", "TestPlayer"))
			assertPanel := func(p *Player) {
				t.Helper()
				got := nextPacket(t, p)
				if wire.ParseHeader(got).Type != wire.OpMessagePanel || !bytes.Equal(got[12:], expected[12:]) ||
					p.Session.QueuedPacketsForTest() != 0 {
					t.Fatalf("unexpected localized notice for %s", p.Char.Name)
				}
			}
			mob := &Mob{ID: 1200, X: first.X, Y: first.Y, Def: bossTestNPC("Announcement", 100)}
			w.registerMobSpatial(mob)
			first.show(mob.ID)
			second.show(mob.ID)
			w.announceToMobView(mob, message)
			assertPanel(first)
			assertPanel(second)
			if hidden.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("mob notice reached a player without visibility")
			}
			w.warNotice(message)
			for _, player := range []*Player{first, second, hidden} {
				if wire.ParseHeader(nextPacket(t, player)).Type != wire.OpMessageWhisper {
					t.Fatal("war notice omitted the chat delivery")
				}
			}
			w.flushWarNotices(w.now())
			for _, player := range []*Player{first, second, hidden} {
				assertPanel(player)
			}
		})
	}
}

func BenchmarkAuditNoticeFanout(b *testing.B) {
	catalog := auditNoticeCatalog(b)
	const message = "The character TestPlayer has become Celestial!"
	for _, language := range []lang.Language{lang.English, lang.Portuguese} {
		for _, localizedOnce := range []bool{false, true} {
			b.Run(fmt.Sprintf("%s/localize-once-%t", language.Code(), localizedOnce), func(b *testing.B) {
				players := make([]*Player, 64)
				for i := range players {
					players[i], _ = networkedTestPlayer(uint16(i+1), "Viewer", 2100, 2100)
				}
				w := worldWithNetworkedPlayers(players...)
				w.messages, w.language = catalog, language
				send := func() {
					w.broadcast(func() []byte { return wire.MessagePanel(w.tr(message)) })
					settleWrites(w)
				}
				if localizedOnce {
					send = func() { w.broadcastPanel(w.tr(message)); settleWrites(w) }
				}
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					send()
					for _, p := range players {
						if _, ok := p.Session.DequeuePacketForTest(); !ok {
							b.Fatal("dropped packet")
						}
					}
				}
			})
		}
	}
}

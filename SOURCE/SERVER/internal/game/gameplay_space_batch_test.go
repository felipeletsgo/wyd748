package game

import (
	"fmt"
	"testing"
)

func TestBatchCharacterLookupRepairsLiveIdentityWithinChannel(t *testing.T) {
	for _, missingIndex := range []bool{false, true} {
		t.Run(fmt.Sprintf("missing-index-%t", missingIndex), func(t *testing.T) {
			worlds := make([]*World, 2)
			players := make([]*Player, len(worlds))
			for channel := range worlds {
				online := make([]*Player, 0, 40)
				for id := uint16(1); id <= 40; id++ {
					p, _ := networkedTestPlayer(id, fmt.Sprint(id), 2200, 2200)
					online = append(online, p)
				}
				w := worldWithNetworkedPlayers(online...)
				w.channel = byte(channel + 1)
				live := online[0]
				old, _ := networkedTestPlayer(live.ID, live.Char.Name, 2200, 2200)
				offline, _ := networkedTestPlayer(100, "Offline", 2200, 2200)
				if missingIndex {
					w.playersByCharacterUID = nil
					claimPlayers(w)
				} else {
					w.playersByCharacterUID[live.Char.UID] = old
					w.playersByCharacterUID["offline"] = offline
					delete(w.playersByCharacterUID, online[1].Char.UID)
				}
				worlds[channel], players[channel] = w, live
			}
			for channel, w := range worlds {
				find := w.playerLookupForBatch(4)
				if p := find("offline"); p != nil {
					t.Fatalf("channel %d resolved a disconnected player", w.channel)
				}
				p := players[channel]
				if got := find(" " + p.Char.UID + " "); got != p {
					t.Fatalf("channel %d returned a stale or foreign player", w.channel)
				}
				second := w.playersByID[2]
				if got := find(second.Char.UID); got != second ||
					w.playersByCharacterUID[second.Char.UID] != second {
					t.Fatalf("channel %d did not repair the missing online entry", w.channel)
				}
				if got := find(""); got != nil {
					t.Fatalf("channel %d accepted an empty UID", w.channel)
				}
			}
		})
	}
}

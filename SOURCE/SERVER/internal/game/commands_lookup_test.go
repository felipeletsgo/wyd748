package game

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

// A player on another channel answers /nick and /parry like a local player.
func TestCharacterLookupCrossesChannels(t *testing.T) {
	target, _ := networkedTestPlayer(1, "Target", 2100, 2100)
	asker, _ := networkedTestPlayer(2, "Asker", 2100, 2100)
	for _, p := range []*Player{target, asker} {
		p.Char.Score.Dex = 900
	}
	target.StatusMessage = "hunting"
	target.Char.Citizenship = 2
	target.Char.Gold = 777_777
	target.Char.Inv[0] = model.Item{Index: 412, UID: "private-item"}
	target.Char.Affects[0] = model.Affect{Type: affectHaste, Value: 1, ExpiresAt: time.Now().Add(time.Hour)}

	remote := worldWithNetworkedPlayers(target)
	remote.outbox = &ChannelOutbox{process: "remote", channel: 2, queue: make(chan store.ChannelMessage, 4)}
	ask := func(name string) outboxPayload {
		t.Helper()
		deliverChannelMessageForTest(t, remote, outboxCharacterLookup, outboxPayload{Request: "id", ReplyTo: 1, Target: name})
		var reply outboxPayload
		message := <-remote.outbox.queue
		if err := json.Unmarshal(message.Payload, &reply); err != nil || message.Kind != outboxReply || message.Target != 1 {
			t.Fatalf("reply=%+v err=%v", message, err)
		}
		return reply
	}
	if got := ask("Nobody"); got.Outcome != "absent" || got.Body != nil {
		t.Fatalf("missing character = %+v", got)
	}
	reply := ask("target")
	if reply.Outcome != "found" || strings.Contains(string(reply.Body), "777777") || strings.Contains(string(reply.Body), "private-item") {
		t.Fatalf("lookup exposed private data or failed: %s", reply.Body)
	}
	var found characterLookup
	if err := json.Unmarshal(reply.Body, &found); err != nil {
		t.Fatal(err)
	}
	found.Char.RuntimeScore = found.Runtime
	if local := remote.characterInfoLine(target.Char); remote.characterInfoLine(&found.Char) != local || found.Status != "hunting" {
		t.Fatalf("remote summary differs from %q", local)
	}
	if playerVersusPlayerAccuracy(asker.Char, &found.Char) != playerVersusPlayerAccuracy(asker.Char, target.Char) ||
		playerVersusPlayerAccuracy(&found.Char, asker.Char) != playerVersusPlayerAccuracy(target.Char, asker.Char) {
		t.Fatal("remote accuracy differs from the local accuracy")
	}
}

// The matchup of a player on the same channel uses the equipment and buffs.
func TestParryUsesTheRuntimeScoreOfALocalPlayer(t *testing.T) {
	viewer, _ := networkedTestPlayer(1, "Viewer", 2100, 2100)
	target, _ := networkedTestPlayer(2, "Target", 2101, 2100)
	viewer.Char.Score.Dex, target.Char.Score.Dex = 500, 0
	applyScore(viewer.Char)
	applyScore(target.Char)
	base := playerVersusPlayerAccuracy(viewer.Char, target.Char)
	target.Char.RuntimeScore.Dex = 2000
	accuracy := playerVersusPlayerAccuracy(viewer.Char, target.Char)
	if accuracy == base {
		t.Fatalf("the fixture does not separate the scores: %d", accuracy)
	}
	w := worldWithNetworkedPlayers(viewer, target)
	drainPlayerPackets(viewer)
	w.dispatchChatCommand(viewer.Session, viewer, "parry", "Target")
	want := w.msg("_WG_Accuracy_D_Evasion_D_Against_S", accuracy, 100-playerVersusPlayerAccuracy(target.Char, viewer.Char), "Target")
	if got := panelText(t, viewer); got != want {
		t.Fatalf("matchup = %q, want %q", got, want)
	}
}

func TestPlayerNoticesUseNames(t *testing.T) {
	w := worldWithNetworkedPlayers()
	w.items = map[uint16]model.ItemDef{412: {Name: "Oriharukon_Powder"}}
	if got := w.itemDisplayName(412); got != "Oriharukon Powder" {
		t.Fatalf("item name = %q", got)
	}
	if got := w.itemDisplayName(9); got != "#9" {
		t.Fatalf("unknown item = %q", got)
	}
	mount := model.Item{Index: 2360}
	if ok, message := mountLongevityRecoverWithRNG(&mount, func(int) int { return 0 }); ok || message != "This mount has no remaining life points." {
		t.Fatalf("mount without life points: ok=%t message=%q", ok, message)
	}
}

// The panel writes UTF-8; the client reads one Windows-1252 byte per character.
func TestStaffNoticeKeepsAccents(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Player", 2100, 2100)
	w := worldWithNetworkedPlayers(p)
	drainPlayerPackets(p)
	w.staffBroadcast("Manutenção")
	if got := panelText(t, p); got != "Manuten\xe7\xe3o" {
		t.Fatalf("notice = %q", got)
	}
}

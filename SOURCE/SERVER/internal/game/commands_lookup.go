package game

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

// characterLookup is the public part of an online character that another
// channel needs for "/nick" and "/parry". It never holds gold or the bag.
type characterLookup struct {
	Char model.Char `json:"char"`
	// Runtime carries Char.RuntimeScore, which has no JSON form.
	Runtime *model.Score `json:"runtime,omitempty"`
	Status  string       `json:"status,omitempty"`
}

func newCharacterLookup(p *Player) characterLookup {
	ch := p.Char
	return characterLookup{Status: p.StatusMessage, Runtime: ch.RuntimeScore, Char: model.Char{
		Name: ch.Name, Class: ch.Class, Score: ch.Score, RuntimeScore: ch.RuntimeScore, Equip: ch.Equip, Evolution: ch.Evolution,
		LearnedSkill: ch.LearnedSkill, SecondaryLearnedSkill: ch.SecondaryLearnedSkill,
		Affects: ch.Affects, Citizenship: ch.Citizenship}}
}

func (w *World) onRemoteCharacterLookup(payload outboxPayload) {
	target := w.playerByCharacterName(payload.Target)
	if target == nil || target.Char == nil || !target.InWorld {
		w.outbox.reply(payload, outboxPayload{Outcome: "absent"})
		return
	}
	body, err := json.Marshal(newCharacterLookup(target))
	if err != nil {
		log.Printf("character lookup %q: %v", payload.Target, err)
		return
	}
	w.outbox.reply(payload, outboxPayload{Outcome: "found", Body: body})
}

// lookupCharacter finds an online character in this channel, and then in the
// others. show runs on the World actor. absent is the notice without a result.
func (w *World) lookupCharacter(s *net.Session, p *Player, name, absent string, show func(characterLookup)) {
	if found := w.playerByCharacterName(name); found != nil && found.Char != nil && found.InWorld {
		show(newCharacterLookup(found))
		return
	}
	if _, found := w.globalPlayerByName(name); found != nil && found.Char != nil && found.InWorld {
		show(newCharacterLookup(found))
		return
	}
	if w.remotePeers() == 0 {
		s.Send(wire.MessagePanel(absent))
		return
	}
	// Each request writes to the database, so it uses the whisper limit.
	if !w.allowChat(p, chatChannelWhisper, w.now()) {
		return
	}
	sender := p.Char.Name
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), outboxRequestTimeout)
		defer cancel()
		var result *characterLookup
		for _, reply := range w.channelReplies(ctx, outboxCharacterLookup, outboxPayload{Sender: sender, Target: name}) {
			var found characterLookup
			if reply.Outcome == "found" && json.Unmarshal(reply.Body, &found) == nil && found.Char.Score != nil {
				found.Char.RuntimeScore = found.Runtime
				result = &found
			}
		}
		select {
		case w.commands <- command{queuedAt: time.Now(), apply: func() {
			if s.IsClosed() || w.players[s] != p || !p.InWorld || p.Char == nil || p.Char.Name != sender {
				return
			}
			if result == nil {
				queueChat(s, wire.MessagePanel(absent))
				return
			}
			show(*result)
		}}:
		default:
			metricChannelOutbox.Add("lookup_result_omitted", 1)
		}
	}()
}

func (w *World) sendParryMatchup(s *net.Session, p *Player, targetName string) {
	if s == nil || p == nil || p.Char == nil {
		return
	}
	targetName = strings.TrimSpace(targetName)
	if targetName == "" {
		s.Send(wire.MessagePanel(w.msg("_WG_Usage_Parry_Player")))
		return
	}
	w.lookupCharacter(s, p, targetName, w.msg("_NN_Not_Connected"), func(target characterLookup) {
		accuracy := playerVersusPlayerAccuracy(p.Char, &target.Char)
		evasion := 100 - playerVersusPlayerAccuracy(&target.Char, p.Char)
		s.Send(wire.MessagePanel(w.msg("_WG_Accuracy_D_Evasion_D_Against_S", accuracy, evasion, target.Char.Name)))
	})
}

// sendCharacterInfo answers "/nick" without a message with a character
// summary and, when present, the player's SND status in notice-panel packets.
//
// Only connected players can be queried. There is no index from a character to
// its account for an offline lookup.
func (w *World) sendCharacterInfo(s *net.Session, p *Player, target string) {
	if target == "" {
		return
	}
	w.lookupCharacter(s, p, target, w.msg("_WG_S_Not_Online", target), func(found characterLookup) {
		// Put everything in ONE notice (0x101). The native WYD 7.48 inspection
		// window (0x324) was tested in-game, but the 7.48 client opens nothing;
		// it is a later 759 addition. Multiple lines also fail because each new
		// notice replaces the previous one in the panel.
		s.Send(wire.MessagePanel(w.tr(w.characterInfoLine(&found.Char))))
		if found.Status != "" {
			// Native SND is a status returned by an empty-body /player lookup,
			// not an automatic reply to ordinary whispers. The final notice wins.
			w.panel(s, "_WG_Status_Line", found.Status)
		}
	})
}

// itemDisplayName is the catalog name for a player notice.
func (w *World) itemDisplayName(index uint16) string {
	if name := w.itemName(index); name != "" {
		return generName(name)
	}
	return fmt.Sprintf("#%d", index)
}

package game

import (
	"context"
	"encoding/json"
	"log"
	"sort"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

// Staff operations across channel processes (DOCS/server/server-correction-plan.md,
// W9 phase 5). The staff panel talks to one process. Its player list adds the
// players of the other channel processes, and a kick or teleport of a player
// that is not on its channel goes to the other processes; the process that
// holds the session runs it and returns the result. A whisper to a character
// that no process delivers reports "not connected" to the sender.

const (
	outboxStaffOverview = "staff.overview"
	outboxStaffPresence = "staff.presence"
	outboxStaffKick     = "staff.kick"
	outboxStaffTeleport = "staff.teleport"
	outboxStaffMessage  = "staff.message"
	outboxStaffActivity = "staff.activity"
	// remoteTeleportWait bounds how long a peer waits for its teleport to
	// settle before it stops waiting to reply.
	remoteTeleportWait = 10 * time.Second
)

// overviewPart is one process's share of the staff overview.
type overviewPart struct {
	Online        int              `json:"online"`
	Authenticated int              `json:"authenticated"`
	Mobs          int              `json:"mobs"`
	QueueDepth    int              `json:"queueDepth"`
	Players       []control.Player `json:"players"`
}

type remoteStaffCommand struct {
	Actor    string                       `json:"actor"`
	Kick     control.KickCommand          `json:"kick,omitempty"`
	Teleport control.TeleportCommand      `json:"teleport,omitempty"`
	Message  control.PlayerMessageCommand `json:"message,omitempty"`
}

// remotePeers is the number of other channel processes that answer requests.
func (w *World) remotePeers() int {
	if w.outbox == nil {
		return 0
	}
	return len(w.remoteChannels)
}

// Use one request per channel so replies from one channel cannot fill another
// channel's place. The requests share the caller's deadline and run in parallel.
func (w *World) staffReadReplies(ctx context.Context, kind string, body []byte) []outboxPayload {
	return w.channelReplies(ctx, kind, outboxPayload{Body: body})
}
func (w *World) channelReplies(ctx context.Context, kind string, payload outboxPayload) []outboxPayload {
	count := len(w.remoteChannels)
	if w.outbox == nil {
		return nil
	}
	results := make(chan []outboxPayload, count)
	for channel := range w.remoteChannels {
		go func() {
			results <- w.outbox.requestTo(ctx, channel, kind, payload, 1)
		}()
	}
	replies := make([]outboxPayload, 0, count)
	for range count {
		replies = append(replies, (<-results)...)
	}
	return replies
}

// mergeRemoteOverview adds the other processes' players to a complete local
// overview and applies the page of q.
func (w *World) mergeRemoteOverview(ctx context.Context, q control.Query, result control.Overview) control.Overview {
	body, _ := json.Marshal(q)
	responded := 0
	for _, reply := range w.staffReadReplies(ctx, outboxStaffOverview, body) {
		var part overviewPart
		if json.Unmarshal(reply.Body, &part) != nil || part.Players == nil {
			continue
		}
		responded++
		result.Online += part.Online
		result.Authenticated += part.Authenticated
		result.Mobs += part.Mobs
		result.QueueDepth += part.QueueDepth
		result.Players = append(result.Players, part.Players...)
	}
	result.Partial = responded < len(w.remoteChannels)
	sort.Slice(result.Players, func(i, j int) bool { return result.Players[i].UID < result.Players[j].UID })
	result.Matched = len(result.Players)
	start := min(q.Offset, result.Matched)
	end := min(start+control.PageSize, result.Matched)
	result.HasMore = end < result.Matched
	result.Players = result.Players[start:end]
	result.Offset = q.Offset
	return result
}

// A confirmed online account remains online even when another channel is down.
// Absence can be confirmed only after every channel returns a complete reply.
func (w *World) mergeRemotePresence(ctx context.Context, accounts []string, result map[string]bool) {
	body, _ := json.Marshal(accounts)
	responded := 0
	for _, reply := range w.staffReadReplies(ctx, outboxStaffPresence, body) {
		var present map[string]bool
		if json.Unmarshal(reply.Body, &present) != nil {
			continue
		}
		complete := true
		for _, account := range accounts {
			online, known := present[account]
			complete = complete && known
			if online {
				result[account] = true
			}
		}
		if complete {
			responded++
		}
	}
	if responded < len(w.remoteChannels) {
		for account, online := range result {
			if !online {
				delete(result, account)
			}
		}
	}
}

// remoteKick asks the other processes to kick a session that is not here.
func (w *World) remoteKick(ctx context.Context, actor string, c control.KickCommand, local control.KickResult) control.KickResult {
	body, _ := json.Marshal(remoteStaffCommand{Actor: actor, Kick: c})
	for _, reply := range w.outbox.request(ctx, outboxStaffKick, outboxPayload{Body: body}, w.remotePeers()) {
		var result control.KickResult
		if json.Unmarshal(reply.Body, &result) == nil && result.Code != "stale_target" && result.Code != "" {
			return result
		}
	}
	return local
}

// remoteTeleport asks the other processes to teleport a session that is not here.
func (w *World) remoteTeleport(ctx context.Context, actor string, c control.TeleportCommand, local control.TeleportResult) control.TeleportResult {
	body, _ := json.Marshal(remoteStaffCommand{Actor: actor, Teleport: c})
	for _, reply := range w.outbox.request(ctx, outboxStaffTeleport, outboxPayload{Body: body}, w.remotePeers()) {
		var result control.TeleportResult
		if json.Unmarshal(reply.Body, &result) == nil && result.Code != "stale_target" && result.Code != "" {
			return result
		}
	}
	return local
}

func (w *World) remoteMessagePlayer(ctx context.Context, actor string, c control.PlayerMessageCommand, local control.PlayerMessageResult) control.PlayerMessageResult {
	body, _ := json.Marshal(remoteStaffCommand{Actor: actor, Message: c})
	absent := 0
	var failure control.PlayerMessageResult
	for _, reply := range w.staffReadReplies(ctx, outboxStaffMessage, body) {
		var result control.PlayerMessageResult
		if json.Unmarshal(reply.Body, &result) != nil || result.OperationID != c.OperationID {
			continue
		}
		switch result.Code {
		case "ok":
			return result
		case "stale_target":
			absent++
		case "recipient_busy", "operation_conflict", "operation_capacity", "capability_required":
			failure = result
		}
	}
	if failure.Code != "" {
		return failure
	}
	if absent != w.remotePeers() {
		local.Code = "unconfirmed"
	}
	return local
}

// onRemoteStaffRequest runs another process's staff request on the actor and
// replies. The requesting process already authorized the actor and checked
// its moderation epoch; this process checks the session, UID and account.
func (w *World) onRemoteStaffRequest(kind string, payload outboxPayload) {
	switch kind {
	case outboxStaffEvent:
		w.onRemoteEvent(payload)
	case outboxStaffOverview:
		var q control.Query
		if json.Unmarshal(payload.Body, &q) != nil {
			return
		}
		body, _ := json.Marshal(w.overviewPart(q))
		w.outbox.reply(payload, outboxPayload{Body: body})
	case outboxStaffPresence:
		var accounts []string
		if json.Unmarshal(payload.Body, &accounts) != nil || len(accounts) > 50 {
			return
		}
		present := make(map[string]bool, len(accounts))
		for _, player := range w.channelPlayers() {
			if player != nil && player.InWorld && player.Account != nil {
				present[accountSessionKey(player.Account.Name)] = true
			}
		}
		result := make(map[string]bool, len(accounts))
		for _, account := range accounts {
			result[account] = present[account]
		}
		body, _ := json.Marshal(result)
		w.outbox.reply(payload, outboxPayload{Body: body})
	case outboxStaffActivity:
		var account string
		if json.Unmarshal(payload.Body, &account) != nil || account != "" && !control.ValidAccountKey(account) {
			return
		}
		samples, online := w.activitySamples(account)
		outbox := w.outbox
		go func() {
			body, _ := json.Marshal(scoreActivity(samples, online))
			outbox.reply(payload, outboxPayload{Body: body})
		}()
	case outboxStaffKick:
		var cmd remoteStaffCommand
		if json.Unmarshal(payload.Body, &cmd) != nil || cmd.Kick.Validate() != nil {
			return
		}
		req := &kickRequest{ctx: context.Background(), actor: cmd.Actor, command: cmd.Kick, remote: true,
			authorize: func() bool { return true }, reply: make(chan control.KickResult, 1)}
		w.handleKick(req)
		select {
		case result := <-req.reply:
			body, _ := json.Marshal(result)
			w.outbox.reply(payload, outboxPayload{Body: body})
		default:
		}
	case outboxStaffMessage:
		var cmd remoteStaffCommand
		if json.Unmarshal(payload.Body, &cmd) != nil || cmd.Message.Validate() != nil {
			return
		}
		result := w.deliverPlayerMessage(cmd.Actor, cmd.Message, true, func() bool { return true })
		body, _ := json.Marshal(result)
		w.outbox.reply(payload, outboxPayload{Body: body})
	case outboxStaffTeleport:
		var cmd remoteStaffCommand
		if json.Unmarshal(payload.Body, &cmd) != nil || cmd.Teleport.Validate() != nil {
			return
		}
		req := &teleportRequest{ctx: context.Background(), actor: cmd.Actor, command: cmd.Teleport, remote: true,
			authorize: func() bool { return true }, reply: make(chan control.TeleportResult, 1)}
		w.handleTeleport(req)
		outbox := w.outbox
		go func() {
			select {
			case result := <-req.reply:
				body, _ := json.Marshal(result)
				outbox.reply(payload, outboxPayload{Body: body})
			case <-time.After(remoteTeleportWait):
				log.Printf("[web-admin] remote teleport operation=%q did not settle in time", cmd.Teleport.OperationID)
			}
		}()
	}
}

// overviewPart lists every matching player of this process without paging.
func (w *World) overviewPart(q control.Query) overviewPart {
	q.Offset = 0
	overview := w.buildOverview(q, true)
	return overviewPart{Online: overview.Online, Authenticated: overview.Authenticated, Mobs: overview.Mobs,
		QueueDepth: overview.QueueDepth, Players: overview.Players}
}

// Only unanimous negative replies establish absence.
func (w *World) remoteWhisper(s *net.Session, sender, target, message string) {
	peers := w.remotePeers()
	p := w.players[s]
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), outboxRequestTimeout)
		defer cancel()
		absent := 0
		key := "_WG_Whisper_Unconfirmed"
		for _, reply := range w.channelReplies(ctx, outboxWhisper, outboxPayload{Sender: sender, Target: target, Message: message}) {
			switch reply.Outcome {
			case "queued":
				return
			case "absent":
				absent++
			case "recipient_busy":
				key = "_WG_Whisper_Busy"
			}
		}
		if absent == peers {
			key = "_NN_Not_Connected"
		}
		w.queueWhisperFeedback(s, p, sender, key)
	}()
}

// Advisory feedback must never keep a remote worker waiting for the actor.
func (w *World) queueWhisperFeedback(s *net.Session, p *Player, sender, key string) {
	const omitted = "whisper_feedback_omitted"
	if s == nil || p == nil || s.IsClosed() {
		metricChannelOutbox.Add(omitted, 1)
		return
	}
	select {
	case w.commands <- command{queuedAt: time.Now(), apply: func() {
		if s.IsClosed() || w.players[s] != p || !p.InWorld || p.Char == nil || p.Char.Name != sender ||
			!queueChat(s, wire.MessagePanel(w.msgFor(p, key))) {
			metricChannelOutbox.Add(omitted, 1)
		}
	}}:
	default:
		metricChannelOutbox.Add(omitted, 1)
	}
}

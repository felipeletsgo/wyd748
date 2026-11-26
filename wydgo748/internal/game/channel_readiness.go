package game

import (
	"context"
	"encoding/json"
	"fmt"

	"wydgo/internal/store"
)

const outboxChannelReadiness = "channel.readiness"

type channelReadiness struct {
	Channel uint8 `json:"channel"`
	Ready   bool  `json:"ready"`
}

// ServerReadiness verifies the actors configured for this server, including
// those that run in a different process.
func (w *World) ServerReadiness(ctx context.Context) error {
	local := make(chan error, 1)
	if err := w.submitStaff(ctx, "control.readiness", func() {
		for _, world := range w.channelWorlds() {
			if !world.readyForAdmission() {
				local <- fmt.Errorf("channel %d is not admitting players", world.channel)
				return
			}
		}
		local <- nil
	}); err != nil {
		return err
	}
	if err := <-local; err != nil || len(w.remoteChannels) == 0 {
		return err
	}
	seen := make(map[uint8]bool, len(w.remoteChannels))
	for _, reply := range w.outbox.request(ctx, outboxChannelReadiness, outboxPayload{}, len(w.remoteChannels)) {
		var health channelReadiness
		if json.Unmarshal(reply.Body, &health) == nil && w.remoteChannels[health.Channel] {
			seen[health.Channel] = health.Ready
		}
	}
	for channel := range w.remoteChannels {
		if !seen[channel] {
			return fmt.Errorf("channel %d did not confirm readiness", channel)
		}
	}
	return nil
}

func (w *World) readyForAdmission() bool {
	return !w.shuttingDown && !w.shutdownLoginsBlocked(w.now())
}

func (w *World) onChannelReadiness(message *store.ChannelMessage, request outboxPayload) {
	if w.outbox == nil || !w.remoteChannels[request.ReplyTo] || request.Request == "" || message.Target != 0 {
		return
	}
	body, _ := json.Marshal(channelReadiness{Channel: w.channel, Ready: w.readyForAdmission()})
	w.outbox.reply(request, outboxPayload{Body: body})
}

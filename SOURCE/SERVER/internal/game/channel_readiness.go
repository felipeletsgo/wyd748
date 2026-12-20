package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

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

const outboxArrivalReservation = "channel.arrival"

type arrivalReservation struct {
	Source   byte
	Deadline time.Time
	Hash     [32]byte
	Confirm  bool
}

// Only the target actor can acknowledge admission. Send the digest, never
// the transfer credential. The original source deadline bounds both steps.
func (a *channelTicketActivation) requestArrival(confirm bool) error {
	deadline, ok := a.ctx.Deadline()
	if !ok || a.outbox == nil || len(a.ticket.Hash) != 32 || a.ctx.Err() != nil {
		return errors.New("arrival reservation unavailable")
	}
	request := arrivalReservation{a.outbox.channel, deadline, [32]byte(a.ticket.Hash), confirm}
	body, err := json.Marshal(request)
	if err != nil {
		return err
	}
	replies := a.outbox.requestTo(a.ctx, a.ticket.Channel, outboxArrivalReservation, outboxPayload{Body: body}, 1)
	var reply channelReadiness
	if len(replies) != 1 || json.Unmarshal(replies[0].Body, &reply) != nil || reply.Channel != a.ticket.Channel || !reply.Ready {
		return errors.New("destination admission not confirmed")
	}
	return nil
}
func (w *World) onArrivalReservation(message *store.ChannelMessage, payload outboxPayload) {
	if w.outbox == nil || message.Target != w.channel || payload.Request == "" || !w.remoteChannels[payload.ReplyTo] {
		return
	}
	var r arrivalReservation
	if json.Unmarshal(payload.Body, &r) != nil || r.Source != payload.ReplyTo || r.Hash == [32]byte{} {
		return
	}
	now := time.Now()
	for key, old := range w.inboundReservations {
		if !now.Before(old.Deadline) {
			delete(w.inboundReservations, key)
		}
	}
	ready := w.readyForAdmission() && w.durableTickets() && now.Before(r.Deadline) && !r.Deadline.After(now.Add(channelTransferDeadline))
	if r.Confirm {
		prior, exists := w.inboundReservations[r.Hash]
		ready = ready && exists && prior.Source == r.Source && prior.Deadline.Equal(r.Deadline)
		if exists && prior.Source == r.Source {
			delete(w.inboundReservations, r.Hash)
		}
	} else {
		if w.inboundReservations == nil {
			w.inboundReservations = make(map[[32]byte]arrivalReservation)
		}
		_, duplicate := w.inboundReservations[r.Hash]
		ready = ready && !duplicate && len(w.inboundReservations) < 1000
		if ready {
			w.inboundReservations[r.Hash] = r
		}
	}
	body, _ := json.Marshal(channelReadiness{w.channel, ready})
	w.outbox.reply(payload, outboxPayload{Body: body})
}

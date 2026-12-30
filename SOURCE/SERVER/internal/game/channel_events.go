package game

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"wydgo/internal/control"
)

// EXTENSAO_COORDENADA: event controls for every channel. The staff panel talks
// to one process. Each channel still owns its events and checks each command.

const outboxStaffEvent = "staff.event"

var errChannelNoReply = errors.New("the channel did not reply")

type remoteEvent struct {
	Event   string          `json:"event"`
	Actor   string          `json:"actor"`
	Command json.RawMessage `json:"command,omitempty"`
}

// EventChannels lists the channels whose events this process can control.
func (w *World) EventChannels() []byte {
	channels := []byte{w.channel}
	if w.cluster != nil {
		channels = channels[:0]
		for _, world := range w.cluster.worlds {
			channels = append(channels, world.channel)
		}
	}
	if w.outbox != nil {
		for channel := range w.remoteChannels {
			channels = append(channels, channel)
		}
	}
	slices.Sort(channels)
	return slices.Compact(channels)
}

// EventChannel returns the event controls of a channel, or nil.
func (w *World) EventChannel(channel byte) control.EventSources {
	if channel == w.channel {
		return w
	}
	if w.cluster != nil {
		for _, world := range w.cluster.worlds {
			if world.channel == channel {
				return world
			}
		}
	}
	if w.outbox != nil && w.remoteChannels[channel] {
		return remoteEvents{w.outbox, channel}
	}
	return nil
}

// remoteEvents sends the event controls to the process of another channel.
type remoteEvents struct {
	outbox  *ChannelOutbox
	channel byte
}

func remoteEventCall[R any](ctx context.Context, r remoteEvents, event, actor string, command any) (R, error) {
	var result R
	request := remoteEvent{Event: event, Actor: actor}
	if command != nil {
		request.Command, _ = json.Marshal(command)
	}
	body, _ := json.Marshal(request)
	for _, reply := range r.outbox.requestTo(ctx, r.channel, outboxStaffEvent, outboxPayload{Body: body}, 1) {
		return result, json.Unmarshal(reply.Body, &result)
	}
	return result, errChannelNoReply
}

func (r remoteEvents) GlobalDropStatus(ctx context.Context) (control.GlobalDropStatus, error) {
	result, err := remoteEventCall[control.GlobalDropResult](ctx, r, "global-drop", "", nil)
	return result.Status, err
}

func (r remoteEvents) GlobalDropCommand(ctx context.Context, actor string, c control.GlobalDropCommand, authorize func() bool) (control.GlobalDropResult, error) {
	if !authorize() {
		return control.GlobalDropResult{OperationID: c.OperationID, Code: "capability_required"}, nil
	}
	return remoteEventCall[control.GlobalDropResult](ctx, r, "global-drop", actor, c)
}

func (r remoteEvents) QuizStatus(ctx context.Context) (control.QuizStatus, error) {
	result, err := remoteEventCall[control.QuizResult](ctx, r, "quiz", "", nil)
	return result.Status, err
}

func (r remoteEvents) QuizCommand(ctx context.Context, actor string, c control.QuizCommand, authorize func() bool) (control.QuizResult, error) {
	if !authorize() {
		return control.QuizResult{OperationID: c.OperationID, Code: "capability_required"}, nil
	}
	return remoteEventCall[control.QuizResult](ctx, r, "quiz", actor, c)
}

func (r remoteEvents) BossesStatus(ctx context.Context) (control.BossesStatus, error) {
	result, err := remoteEventCall[control.BossesResult](ctx, r, "bosses", "", nil)
	return result.Status, err
}

func (r remoteEvents) BossesCommand(ctx context.Context, actor string, c control.BossesCommand, authorize func() bool) (control.BossesResult, error) {
	if !authorize() {
		status, err := r.BossesStatus(ctx)
		return control.BossesResult{OperationID: c.OperationID, Code: "capability_required", Status: status}, err
	}
	return remoteEventCall[control.BossesResult](ctx, r, "bosses", actor, c)
}

func (r remoteEvents) OXEventStatus(ctx context.Context) (control.OXEventStatus, error) {
	result, err := remoteEventCall[control.OXEventResult](ctx, r, "ox", "", nil)
	return result.Status, err
}

func (r remoteEvents) OXEventCommand(ctx context.Context, actor string, c control.OXEventCommand, authorize func() bool) (control.OXEventResult, error) {
	if !authorize() {
		status, err := r.OXEventStatus(ctx)
		return control.OXEventResult{OperationID: c.OperationID, Code: "capability_required", Status: status}, err
	}
	return remoteEventCall[control.OXEventResult](ctx, r, "ox", actor, c)
}

func (r remoteEvents) ColosseumStatus(ctx context.Context) (control.ColosseumStatus, error) {
	result, err := remoteEventCall[control.ColosseumResult](ctx, r, "colosseum", "", nil)
	return result.Status, err
}

func (r remoteEvents) ColosseumCommand(ctx context.Context, actor string, c control.ColosseumCommand, authorize func() bool) (control.ColosseumResult, error) {
	if !authorize() {
		status, err := r.ColosseumStatus(ctx)
		return control.ColosseumResult{OperationID: c.OperationID, Code: "capability_required", Status: status}, err
	}
	return remoteEventCall[control.ColosseumResult](ctx, r, "colosseum", actor, c)
}

// onRemoteEvent runs an event control of another process on this actor. The
// other process authorized the actor before it sent the request.
func (w *World) onRemoteEvent(payload outboxPayload) {
	var event remoteEvent
	if json.Unmarshal(payload.Body, &event) != nil {
		return
	}
	var body []byte
	switch event.Event {
	case "global-drop":
		body = runRemoteEvent(event, func(c *control.GlobalDropCommand, reply chan control.GlobalDropResult) {
			w.handleGlobalDrop(&globalDropRequest{context.Background(), event.Actor, c, alwaysAuthorized, reply})
		})
	case "quiz":
		body = runRemoteEvent(event, func(c *control.QuizCommand, reply chan control.QuizResult) {
			w.handleQuiz(&quizRequest{context.Background(), event.Actor, c, alwaysAuthorized, reply})
		})
	case "bosses":
		body = runRemoteEvent(event, func(c *control.BossesCommand, reply chan control.BossesResult) {
			w.handleBosses(&bossesRequest{context.Background(), event.Actor, c, alwaysAuthorized, reply})
		})
	case "ox":
		body = runRemoteEvent(event, func(c *control.OXEventCommand, reply chan control.OXEventResult) {
			w.handleOXEvent(&oxEventRequest{context.Background(), event.Actor, c, alwaysAuthorized, reply})
		})
	case "colosseum":
		body = runRemoteEvent(event, func(c *control.ColosseumCommand, reply chan control.ColosseumResult) {
			w.handleColosseum(&colosseumRequest{context.Background(), event.Actor, c, alwaysAuthorized, reply})
		})
	}
	if body != nil {
		w.outbox.reply(payload, outboxPayload{Body: body})
	}
}

func alwaysAuthorized() bool { return true }

func runRemoteEvent[C, R any](event remoteEvent, handle func(*C, chan R)) []byte {
	var command *C
	if len(event.Command) != 0 {
		command = new(C)
		if json.Unmarshal(event.Command, command) != nil {
			return nil
		}
	}
	reply := make(chan R, 1)
	handle(command, reply)
	select {
	case result := <-reply:
		body, _ := json.Marshal(result)
		return body
	default:
		return nil
	}
}

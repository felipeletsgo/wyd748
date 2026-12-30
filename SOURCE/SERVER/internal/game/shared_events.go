package game

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"wydgo/internal/control"
)

// sharedEventWait bounds the reply of one channel, so a stopped channel can
// still be reported before the panel request ends.
const sharedEventWait = time.Second

// SharedEvents runs the global drop and the quiz on every channel. Each channel
// keeps its own event; this type presents them to the panel as one event.
type SharedEvents struct {
	drop sharedEvent[control.GlobalDropCommand, control.GlobalDropStatus]
	quiz sharedEvent[control.QuizCommand, control.QuizStatus]
}

type sharedEventView struct {
	epoch, eventID string
	active         bool
}

// sharedEvent is the part that the drop and the quiz have in common.
type sharedEvent[C comparable, S any] struct {
	mu       sync.Mutex
	plans    map[string]sharedEventPlan[C]
	channels func() []byte
	status   func(context.Context, byte) (S, error)
	run      func(context.Context, byte, string, C, func() bool) (code string, replayed bool, err error)
	view     func(S) sharedEventView
	// request returns the epoch, the event and the action of a command.
	request func(C) (epoch, eventID, action string)
	// share returns the command of one channel. It reports false for no work.
	share func(c C, view sharedEventView, index, count int) (C, bool)
}

type sharedEventPlan[C comparable] struct {
	command C
	steps   []sharedEventStep[C]
	at      time.Time
}

type sharedEventStep[C comparable] struct {
	channel byte
	command C
}

type channelSnapshot[S any] struct {
	channel byte
	status  S
}

// snapshot reads every channel and also lists the channels without a reply.
func (e *sharedEvent[C, S]) snapshot(ctx context.Context) (found []channelSnapshot[S], missing []byte) {
	channels := e.channels()
	statuses, errs := make([]S, len(channels)), make([]error, len(channels))
	ctx, cancel := context.WithTimeout(ctx, sharedEventWait)
	defer cancel()
	var wait sync.WaitGroup
	for i, channel := range channels {
		wait.Go(func() { statuses[i], errs[i] = e.status(ctx, channel) })
	}
	wait.Wait()
	for i, channel := range channels {
		if errs[i] != nil {
			missing = append(missing, channel)
			continue
		}
		found = append(found, channelSnapshot[S]{channel, statuses[i]})
	}
	return found, missing
}

// combined returns one epoch and one event identifier for all the channels.
func (e *sharedEvent[C, S]) combined(found []channelSnapshot[S]) sharedEventView {
	if len(found) == 1 {
		return e.view(found[0].status)
	}
	var result sharedEventView
	var epochs, events strings.Builder
	started := false
	for _, item := range found {
		view := e.view(item.status)
		fmt.Fprintf(&epochs, "%d:%s;", item.channel, view.epoch)
		fmt.Fprintf(&events, "%d:%s;", item.channel, view.eventID)
		started = started || view.eventID != ""
		result.active = result.active || view.active
	}
	digest := func(text string) string {
		sum := sha256.Sum256([]byte(text))
		return hex.EncodeToString(sum[:16])
	}
	result.epoch = digest(epochs.String())
	if started {
		result.eventID = digest(events.String())
	}
	return result
}

// execute applies a command to the channels. After an error the caller must
// send the same operation again; the saved plan then repeats the same steps and
// each channel answers a finished step from its own receipt.
func (e *sharedEvent[C, S]) execute(ctx context.Context, actor, operation string, c C, authorize func() bool) (string, bool, error) {
	if !e.mu.TryLock() {
		return "", false, control.ErrBusy
	}
	defer e.mu.Unlock()
	key := actor + ":" + operation
	plan, planned := e.plans[key]
	planned = planned && !receiptExpired(plan.at, time.Now())
	if planned && plan.command != c {
		return "operation_conflict", false, nil
	}
	if !planned {
		found, missing := e.snapshot(ctx)
		if len(found) == 0 {
			return "", false, errChannelNoReply
		}
		all := e.combined(found)
		epoch, eventID, action := e.request(c)
		switch {
		case epoch != all.epoch || eventID != all.eventID:
			return "stale_event", false, nil
		case action == "start" && len(missing) != 0:
			return "channel_unavailable", false, nil
		case action == "start" && all.active:
			return "event_active", false, nil
		case action == "stop" && !all.active:
			return "event_inactive", false, nil
		}
		plan = sharedEventPlan[C]{command: c, at: time.Now()}
		for i, item := range found {
			view := e.view(item.status)
			if action == "stop" && !view.active {
				continue
			}
			if command, ok := e.share(c, view, i, len(found)); ok {
				plan.steps = append(plan.steps, sharedEventStep[C]{item.channel, command})
			}
		}
		for old, saved := range e.plans {
			if receiptExpired(saved.at, time.Now()) {
				delete(e.plans, old)
			}
		}
		if e.plans == nil {
			e.plans = make(map[string]sharedEventPlan[C])
		}
		e.plans[key] = plan
	}
	result, replayed := "ok", true
	for _, step := range plan.steps {
		code, again, err := e.run(ctx, step.channel, actor, step.command, authorize)
		if err != nil {
			return "", false, err
		}
		replayed = replayed && again
		if code != "ok" {
			result = code
			break
		}
	}
	return result, replayed, nil
}

// NewSharedEvents returns the events that cover every channel of w.
func NewSharedEvents(w *World) *SharedEvents {
	return &SharedEvents{
		drop: sharedEvent[control.GlobalDropCommand, control.GlobalDropStatus]{
			channels: w.EventChannels,
			status: func(ctx context.Context, channel byte) (control.GlobalDropStatus, error) {
				return w.EventChannel(channel).GlobalDropStatus(ctx)
			},
			run: func(ctx context.Context, channel byte, actor string, c control.GlobalDropCommand, authorize func() bool) (string, bool, error) {
				result, err := w.EventChannel(channel).GlobalDropCommand(ctx, actor, c, authorize)
				return result.Code, result.Replayed, err
			},
			view: func(s control.GlobalDropStatus) sharedEventView {
				return sharedEventView{s.Epoch, s.EventID, s.Active}
			},
			request: func(c control.GlobalDropCommand) (string, string, string) {
				return c.Epoch, c.ExpectedEventID, c.Action
			},
			share: shareGlobalDrop,
		},
		quiz: sharedEvent[control.QuizCommand, control.QuizStatus]{
			channels: w.EventChannels,
			status: func(ctx context.Context, channel byte) (control.QuizStatus, error) {
				return w.EventChannel(channel).QuizStatus(ctx)
			},
			run: func(ctx context.Context, channel byte, actor string, c control.QuizCommand, authorize func() bool) (string, bool, error) {
				result, err := w.EventChannel(channel).QuizCommand(ctx, actor, c, authorize)
				return result.Code, result.Replayed, err
			},
			view: func(s control.QuizStatus) sharedEventView {
				return sharedEventView{s.Epoch, s.EventID, s.Active}
			},
			request: func(c control.QuizCommand) (string, string, string) {
				return c.Epoch, c.ExpectedEventID, c.Action
			},
			share: func(c control.QuizCommand, view sharedEventView, _, _ int) (control.QuizCommand, bool) {
				c.Epoch, c.ExpectedEventID = view.epoch, view.eventID
				return c, true
			},
		},
	}
}

// shareGlobalDrop divides the quantity, so the sum of the channels is never
// higher than the limit. Zero means "no quantity limit", so a channel without
// a share does not start.
func shareGlobalDrop(c control.GlobalDropCommand, view sharedEventView, index, count int) (control.GlobalDropCommand, bool) {
	c.Epoch, c.ExpectedEventID = view.epoch, view.eventID
	if c.Action != "start" || c.MaxDrops == 0 {
		return c, true
	}
	total := c.MaxDrops
	c.MaxDrops = total / count
	if index < total%count {
		c.MaxDrops++
	}
	return c, c.MaxDrops > 0
}

func (e *SharedEvents) GlobalDropStatus(ctx context.Context) (control.GlobalDropStatus, error) {
	found, missing := e.drop.snapshot(ctx)
	if len(found) == 0 {
		return control.GlobalDropStatus{}, errChannelNoReply
	}
	result := leadEvent(found, func(s control.GlobalDropStatus) (bool, *time.Time) { return s.Active, s.StartedAt })
	operation := result.OperationID
	result.MaxDrops, result.Dropped, result.Reserved, result.Unresolved = 0, 0, 0, 0
	for _, item := range found {
		if s := item.status; s.OperationID == operation {
			result.MaxDrops += s.MaxDrops
			result.Dropped += s.Dropped
			result.Reserved += s.Reserved
			result.Unresolved += s.Unresolved
		}
	}
	all := e.drop.combined(found)
	result.Epoch, result.EventID, result.Active = all.epoch, all.eventID, all.active
	result.Channels, result.MissingChannels = activeChannels(&e.drop, found), channelNumbers(missing)
	return result, nil
}

func (e *SharedEvents) GlobalDropCommand(ctx context.Context, actor string, c control.GlobalDropCommand, authorize func() bool) (control.GlobalDropResult, error) {
	if err := c.Validate(); err != nil {
		return control.GlobalDropResult{}, err
	}
	code, replayed, err := e.drop.execute(ctx, actor, c.OperationID, c, authorize)
	if err != nil {
		return control.GlobalDropResult{}, err
	}
	status, err := e.GlobalDropStatus(ctx)
	return control.GlobalDropResult{OperationID: c.OperationID, Code: code, Replayed: replayed, Status: status}, err
}

func (e *SharedEvents) QuizStatus(ctx context.Context) (control.QuizStatus, error) {
	found, missing := e.quiz.snapshot(ctx)
	if len(found) == 0 {
		return control.QuizStatus{}, errChannelNoReply
	}
	result := leadEvent(found, func(s control.QuizStatus) (bool, *time.Time) { return s.Active, s.StartedAt })
	operation := result.OperationID
	result.Rounds, result.Correct, result.Rewarded, result.DeliveryFailures = 0, 0, 0, 0
	for _, item := range found {
		if s := item.status; s.OperationID == operation {
			result.Rounds += s.Rounds
			result.Correct += s.Correct
			result.Rewarded += s.Rewarded
			result.DeliveryFailures += s.DeliveryFailures
		}
	}
	all := e.quiz.combined(found)
	result.Epoch, result.EventID, result.Active = all.epoch, all.eventID, all.active
	result.Channels, result.MissingChannels = activeChannels(&e.quiz, found), channelNumbers(missing)
	return result, nil
}

func (e *SharedEvents) QuizCommand(ctx context.Context, actor string, c control.QuizCommand, authorize func() bool) (control.QuizResult, error) {
	if err := c.Validate(); err != nil {
		return control.QuizResult{}, err
	}
	code, replayed, err := e.quiz.execute(ctx, actor, c.OperationID, c, authorize)
	if err != nil {
		return control.QuizResult{}, err
	}
	status, err := e.QuizStatus(ctx)
	return control.QuizResult{OperationID: c.OperationID, Code: code, Replayed: replayed, Status: status}, err
}

// leadEvent returns the active event, or else the event that started last.
func leadEvent[S any](found []channelSnapshot[S], state func(S) (bool, *time.Time)) S {
	lead := found[0].status
	for _, item := range found[1:] {
		active, started := state(item.status)
		leadActive, leadStarted := state(lead)
		if active != leadActive {
			if active {
				lead = item.status
			}
		} else if started != nil && (leadStarted == nil || started.After(*leadStarted)) {
			lead = item.status
		}
	}
	return lead
}

func activeChannels[C comparable, S any](e *sharedEvent[C, S], found []channelSnapshot[S]) []int {
	active := []int{}
	for _, item := range found {
		if e.view(item.status).active {
			active = append(active, int(item.channel))
		}
	}
	return active
}

func channelNumbers(channels []byte) []int {
	numbers := make([]int, len(channels))
	for i, channel := range channels {
		numbers[i] = int(channel)
	}
	return numbers
}

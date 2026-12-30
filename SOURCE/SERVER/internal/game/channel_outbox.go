package game

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"expvar"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"wydgo/internal/store"
	"wydgo/internal/wire"
)

// Cross-process channel messages (DOCS/server/server-correction-plan.md, W9 phase 4).
// When channels run in separate processes, chat, staff notices and sanction
// changes that address other channels go through the channel_messages table.
// The actor queues each message without waiting; one worker stores batches,
// and readers deliver commands and replies from other processes.
// Chat is best effort: a full queue or a database failure drops the message
// and counts it.

type channelMessageStore interface {
	PublishChannelMessages([]store.ChannelMessage) error
	ChannelMessageStart(context.Context) (time.Time, error)
	ReadChannelMessagePage(context.Context, store.ChannelMessageRead) ([]store.ChannelMessage, int64, error)
	CleanupChannelMessages(context.Context) error
	ListenChannelMessages(ctx context.Context, wake func())
}

const (
	channelOutboxCapacity  = 1024
	channelOutboxBatch     = 100
	channelOutboxReadLimit = 500
	channelOutboxPoll      = time.Second
	channelOutboxCleanup   = time.Minute
	channelOutboxSeenTTL   = 2 * time.Minute
)

var metricChannelOutbox = expvar.NewMap("world_channel_outbox_total")

// Message kinds.
const (
	outboxGlobalChat      = "chat.global"
	outboxCitizenshipChat = "chat.citizenship"
	outboxGuildChat       = "chat.guild"
	outboxWhisper         = "chat.whisper"
	outboxCharacterLookup = "chat.character"
	outboxStaffNotice     = "staff.notice"
	outboxSanction        = "staff.sanction"
)

// outboxPayload is the JSON body of every message kind.
type outboxPayload struct {
	Sender      string `json:"sender,omitempty"`
	Target      string `json:"target,omitempty"`
	Message     string `json:"message,omitempty"`
	Citizenship byte   `json:"citizenship,omitempty"`
	GuildID     uint16 `json:"guildId,omitempty"`
	Account     string `json:"account,omitempty"`
	Notify      string `json:"notify,omitempty"`
	// Request and ReplyTo identify a request that expects replies;
	// Body carries a request or reply value; Delivered answers a whisper.
	Request      string          `json:"request,omitempty"`
	ReplyTo      byte            `json:"replyTo,omitempty"`
	Body         json.RawMessage `json:"body,omitempty"`
	MessageBytes []byte          `json:"messageBytes,omitempty"`
	Outcome      string          `json:"outcome,omitempty"`
	Delivered    bool            `json:"delivered,omitempty"`
}

const (
	outboxReply = "reply"
	// outboxRequestTimeout bounds the wait for the replies of a request.
	outboxRequestTimeout = 3 * time.Second
)

// ChannelOutbox is one process's message client for its single channel.
type ChannelOutbox struct {
	store   channelMessageStore
	process string
	channel byte
	queue   chan store.ChannelMessage
	mu      sync.Mutex
	pending map[string]chan outboxPayload
}

// NewChannelOutbox returns nil when the store cannot hold channel messages.
func NewChannelOutbox(backend store.Store, process string, channel byte) *ChannelOutbox {
	messages, ok := backend.(channelMessageStore)
	if !ok || process == "" {
		return nil
	}
	return &ChannelOutbox{store: messages, process: process, channel: channel,
		queue: make(chan store.ChannelMessage, channelOutboxCapacity)}
}

// WithChannelOutbox sends messages for other channels through the outbox.
func WithChannelOutbox(outbox *ChannelOutbox) WorldOption {
	return func(w *World) { w.outbox = outbox }
}

// publish queues one message for every channel without blocking the actor.
func (o *ChannelOutbox) publish(kind string, payload outboxPayload) {
	o.publishTo(0, kind, payload)
}

// publishTo queues one message for one channel, or every channel for 0.
func (o *ChannelOutbox) publishTo(target byte, kind string, payload outboxPayload) bool {
	if o == nil {
		return false
	}
	if len(payload.Message) > 256 || len(payload.MessageBytes) != 0 {
		return false
	}
	if !utf8.ValidString(payload.Message) {
		payload.MessageBytes = []byte(payload.Message)
		payload.Message = ""
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return false
	}
	select {
	case o.queue <- store.ChannelMessage{Source: o.process, Target: target, Kind: kind, Payload: body}:
		metricChannelOutbox.Add("queued", 1)
		return true
	default:
		metricChannelOutbox.Add("dropped_full", 1)
		return false
	}
}

// request sends a request to every other channel and returns the replies
// that arrive before expect replies, the timeout or ctx.
func (o *ChannelOutbox) request(ctx context.Context, kind string, payload outboxPayload, expect int) []outboxPayload {
	return o.requestTo(ctx, 0, kind, payload, expect)
}

func (o *ChannelOutbox) requestTo(ctx context.Context, target byte, kind string, payload outboxPayload, expect int) []outboxPayload {
	if o == nil || expect <= 0 {
		return nil
	}
	var id [12]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil
	}
	payload.Request, payload.ReplyTo = hex.EncodeToString(id[:]), o.channel
	replies := make(chan outboxPayload, expect)
	o.mu.Lock()
	if o.pending == nil {
		o.pending = make(map[string]chan outboxPayload)
	}
	o.pending[payload.Request] = replies
	o.mu.Unlock()
	defer func() {
		o.mu.Lock()
		delete(o.pending, payload.Request)
		o.mu.Unlock()
	}()
	if !o.publishTo(target, kind, payload) {
		return nil
	}
	timeout := time.NewTimer(outboxRequestTimeout)
	defer timeout.Stop()
	var collected []outboxPayload
	for len(collected) < expect {
		select {
		case reply := <-replies:
			collected = append(collected, reply)
		case <-timeout.C:
			metricChannelOutbox.Add("request_timeout", 1)
			return collected
		case <-ctx.Done():
			return collected
		}
	}
	return collected
}

// reply answers a request of another process.
func (o *ChannelOutbox) reply(request outboxPayload, answer outboxPayload) {
	if o == nil || request.Request == "" || request.ReplyTo == 0 {
		return
	}
	answer.Request = request.Request
	o.publishTo(request.ReplyTo, outboxReply, answer)
}

// deliverReply hands a reply to the waiting request, if any.
func (o *ChannelOutbox) deliverReply(raw []byte) {
	var reply outboxPayload
	if json.Unmarshal(raw, &reply) != nil {
		return
	}
	o.mu.Lock()
	waiting := o.pending[reply.Request]
	o.mu.Unlock()
	if waiting == nil {
		return
	}
	select {
	case waiting <- reply:
	default:
	}
}

// Run stores queued messages and delivers other processes' messages to w
// until ctx ends.
func (o *ChannelOutbox) Run(ctx context.Context, w *World) {
	if o == nil {
		return
	}
	go o.runPublisher(ctx)
	o.runReader(ctx, w)
}

func (o *ChannelOutbox) runPublisher(ctx context.Context) {
	for {
		var batch []store.ChannelMessage
		select {
		case <-ctx.Done():
			return
		case message := <-o.queue:
			batch = append(batch, message)
		}
	fill:
		for len(batch) < channelOutboxBatch {
			select {
			case message := <-o.queue:
				batch = append(batch, message)
			default:
				break fill
			}
		}
		if err := o.store.PublishChannelMessages(batch); err != nil {
			metricChannelOutbox.Add("dropped_store", int64(len(batch)))
			log.Printf("channel outbox: store %d message(s) failed: %v", len(batch), err)
			continue
		}
		metricChannelOutbox.Add("published", int64(len(batch)))
	}
}

func (o *ChannelOutbox) runReader(ctx context.Context, w *World) {
	since, err := o.store.ChannelMessageStart(ctx)
	for err != nil {
		if ctx.Err() != nil {
			return
		}
		log.Printf("channel outbox: start failed: %v", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
		since, err = o.store.ChannelMessageStart(ctx)
	}
	commands, replies := make(chan struct{}, 1), make(chan struct{}, 1)
	var readers sync.WaitGroup
	readers.Go(func() {
		o.store.ListenChannelMessages(ctx, func() {
			for _, wake := range []chan struct{}{commands, replies} {
				select {
				case wake <- struct{}{}:
				default:
				}
			}
		})
	})
	readers.Go(func() {
		o.readChannelMessageStream(ctx, w, since, replies, true)
	})
	o.readChannelMessageStream(ctx, w, since, commands, false)
	readers.Wait()
}

// Each stream keeps at most one page in flight. The actor can wait for a
// reply while its command queue is full, so replies have a separate reader.
func (o *ChannelOutbox) readChannelMessageStream(ctx context.Context, w *World, since time.Time, wake <-chan struct{}, replies bool) {
	poll := time.NewTicker(channelOutboxPoll)
	defer poll.Stop()
	now := time.Now()
	cleanup, nextSweep := now.Add(channelOutboxCleanup), now.Add(channelOutboxPoll)
	seen := make(map[int64]time.Time)
	readPage := func(after, recentThrough int64) (int64, bool, error) {
		messages, scannedThrough, err := o.store.ReadChannelMessagePage(ctx, store.ChannelMessageRead{
			Self: o.process, Channel: o.channel, Since: since, AfterID: after,
			RecentThrough: recentThrough, Replies: replies, Limit: channelOutboxReadLimit,
		})
		if err != nil {
			return after, false, err
		}
		now := time.Now()
		for _, msg := range messages {
			if ctx.Err() != nil {
				return after, false, ctx.Err()
			}
			if msg.ID <= after {
				continue
			}
			after = msg.ID
			if _, done := seen[msg.ID]; done {
				continue
			}
			if replies {
				o.deliverReply(msg.Payload)
			} else {
				select {
				case w.commands <- command{queuedAt: now, channelMessage: &msg}:
				case <-ctx.Done():
					return after, false, ctx.Err()
				}
			}
			seen[msg.ID] = time.Now()
			metricChannelOutbox.Add("delivered", 1)
		}
		return scannedThrough, len(messages) == channelOutboxReadLimit, nil
	}
	var lastID, sweepAfter, sweepThrough int64
	more := false
	for ctx.Err() == nil {
		if !more {
			select {
			case <-ctx.Done():
				return
			case <-wake:
			case <-poll.C:
			}
		}
		now = time.Now()
		if now.After(cleanup) {
			cleanup = now.Add(channelOutboxCleanup)
			for id, at := range seen {
				if now.Sub(at) > channelOutboxSeenTTL {
					delete(seen, id)
				}
			}
			if !replies {
				if err := o.store.CleanupChannelMessages(ctx); err != nil && ctx.Err() == nil {
					log.Printf("channel outbox: cleanup failed: %v", err)
				}
			}
		}
		if sweepThrough == 0 && !now.Before(nextSweep) {
			// Freeze the upper bound so new traffic cannot extend this sweep.
			sweepAfter, sweepThrough = 0, lastID
			nextSweep = now.Add(channelOutboxPoll)
		}
		if sweepThrough != 0 {
			next, full, err := readPage(sweepAfter, sweepThrough)
			if err != nil {
				if ctx.Err() == nil {
					log.Printf("channel outbox: recent read failed: %v", err)
				}
				more = false
				continue
			}
			sweepAfter = next
			if !full || sweepAfter >= sweepThrough {
				sweepThrough = 0
			}
		}
		next, full, err := readPage(lastID, 0)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("channel outbox: read failed: %v", err)
			}
			more = false
			continue
		}
		more = (full && next > lastID) || sweepThrough != 0
		lastID = next
	}
}

// onChannelMessage delivers another process's message to this channel.
func (w *World) onChannelMessage(message *store.ChannelMessage) {
	var payload outboxPayload
	if err := json.Unmarshal(message.Payload, &payload); err != nil || len(payload.Message) > 256 || len(payload.MessageBytes) > 256 || (payload.MessageBytes != nil && (payload.Message != "" || len(payload.MessageBytes) == 0)) {
		metricChannelOutbox.Add("invalid", 1)
		return
	}
	if len(payload.MessageBytes) > 0 {
		payload.Message = string(payload.MessageBytes)
	}
	switch message.Kind {
	case outboxGlobalChat, outboxCitizenshipChat:
		for _, observer := range w.players {
			if observer == nil || !observer.InWorld || observer.Session == nil || observer.Char == nil ||
				message.Kind == outboxCitizenshipChat && observer.Char.Citizenship != payload.Citizenship {
				continue
			}
			queueChat(observer.Session, wire.MessageWhisper(0, payload.Sender, payload.Message, 3))
		}
	case outboxGuildChat:
		guild := w.guilds.FindByID(payload.GuildID)
		if guild == nil {
			return
		}
		for _, member := range w.players {
			if member == nil || !member.InWorld || member.Session == nil || member.Char == nil ||
				member.Char.GuildID != payload.GuildID || guild.Member(member.Char.Name) == nil {
				continue
			}
			queueChat(member.Session, wire.MessageWhisper(0, payload.Sender, payload.Message, 3))
		}
	case outboxWhisper:
		recipient := w.playerByCharacterName(payload.Target)
		if recipient == nil || recipient.Session == nil {
			w.outbox.reply(payload, outboxPayload{Outcome: "absent"})
			return
		}
		if !queueChat(recipient.Session, wire.MessageWhisper(0, payload.Sender, payload.Message, 0)) {
			w.outbox.reply(payload, outboxPayload{Outcome: "recipient_busy"})
			return
		}
		w.outbox.reply(payload, outboxPayload{Delivered: true, Outcome: "queued"})
		if !strings.HasPrefix(payload.Message, "!") {
			w.gameplayLogf("chat", "WHISPER %q -> %q (from another channel)", payload.Sender, recipient.Char.Name)
		}
	case outboxCharacterLookup:
		w.onRemoteCharacterLookup(payload)
	case outboxStaffNotice:
		w.staffNotice(func(*World) string { return payload.Message })
	case outboxSanction:
		backend, ok := w.sanctionBackend()
		if !ok {
			return
		}
		account, notify := payload.Account, payload.Notify
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			w.pushSanctionState(ctx, backend, account, notify)
		}()
	case outboxStaffOverview, outboxStaffPresence, outboxStaffKick, outboxStaffTeleport, outboxStaffMessage, outboxStaffActivity, outboxStaffEvent:
		w.onRemoteStaffRequest(message.Kind, payload)
	case outboxNPCCatalog, outboxNPCValidate, outboxNPCWake:
		w.onRemoteNPCDefinition(message.Kind, payload)
	case outboxArrivalReservation:
		w.onArrivalReservation(message, payload)
	case outboxChannelReadiness:
		w.onChannelReadiness(message, payload)
	default:
		metricChannelOutbox.Add("unknown_kind", 1)
	}
}

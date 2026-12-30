package game

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"wydgo/internal/store"
)

type channelOutboxLifecycleStore struct {
	store.Store

	publish func([]store.ChannelMessage) error
	start   func() (time.Time, error)
	read    func(context.Context, store.ChannelMessageRead) ([]store.ChannelMessage, int64, error)
	cleanup func() error
	listen  func(context.Context, func())
}

func (s *channelOutboxLifecycleStore) PublishChannelMessages(messages []store.ChannelMessage) error {
	if s.publish != nil {
		return s.publish(messages)
	}
	return nil
}

func (s *channelOutboxLifecycleStore) ChannelMessageStart(context.Context) (time.Time, error) {
	if s.start != nil {
		return s.start()
	}
	return time.Unix(1, 0), nil
}

func (s *channelOutboxLifecycleStore) ReadChannelMessagePage(ctx context.Context, q store.ChannelMessageRead) ([]store.ChannelMessage, int64, error) {
	if s.read != nil {
		return s.read(ctx, q)
	}
	return nil, q.AfterID, nil
}

func (s *channelOutboxLifecycleStore) CleanupChannelMessages(context.Context) error {
	if s.cleanup != nil {
		return s.cleanup()
	}
	return nil
}

func (s *channelOutboxLifecycleStore) ListenChannelMessages(ctx context.Context, wake func()) {
	if s.listen != nil {
		s.listen(ctx, wake)
	}
}

func TestChannelOutboxCancelsDeliveryWithoutDrainingFullQueue(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	backend := &channelOutboxLifecycleStore{
		read: func(context.Context, store.ChannelMessageRead) ([]store.ChannelMessage, int64, error) {
			return []store.ChannelMessage{{ID: 1}, {ID: 2}}, 2, nil
		},
	}
	w := inlineWorld(&World{commands: make(chan command, 1)})
	outbox := &ChannelOutbox{store: backend, process: "local", channel: 1}
	wake := make(chan struct{}, 1)
	wake <- struct{}{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		outbox.readChannelMessageStream(ctx, w, time.Unix(1, 0), wake, false)
	}()
	deadline := time.After(10 * time.Second)
	poll := time.NewTicker(time.Millisecond)
	defer poll.Stop()
	for len(w.commands) == 0 {
		select {
		case <-poll.C:
		case <-deadline:
			t.Fatal("command reader did not fill the actor queue")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("command reader did not stop while the actor queue was full")
	}
	if first := <-w.commands; first.channelMessage == nil || first.channelMessage.ID != 1 || len(w.commands) != 0 {
		t.Fatal("cancellation changed the actor queue")
	}
}

func TestNewChannelOutboxRequiresMessageStoreAndProcess(t *testing.T) {
	if got := NewChannelOutbox(nil, "process", 1); got != nil {
		t.Fatal("outbox accepted a nil backend")
	}
	backend := &channelOutboxLifecycleStore{}
	if got := NewChannelOutbox(backend, "", 1); got != nil {
		t.Fatal("outbox accepted an empty process identity")
	}
	outbox := NewChannelOutbox(backend, "process", 2)
	if outbox == nil || outbox.store != backend || outbox.process != "process" || outbox.channel != 2 || cap(outbox.queue) != channelOutboxCapacity {
		t.Fatalf("outbox was not initialized from its backend: %+v", outbox)
	}
	var absent *ChannelOutbox
	absent.Run(context.Background(), inlineWorld(&World{}))
}

func TestChannelOutboxQueuesRepliesAndDropsInvalidOrFullMessages(t *testing.T) {
	outbox := &ChannelOutbox{process: "source", channel: 3, queue: make(chan store.ChannelMessage, 1)}
	outbox.publishTo(2, outboxGlobalChat, outboxPayload{Sender: "Sender", Message: "hello"})
	queued := <-outbox.queue
	var payload outboxPayload
	if queued.Source != "source" || queued.Target != 2 || queued.Kind != outboxGlobalChat || json.Unmarshal(queued.Payload, &payload) != nil || payload.Message != "hello" {
		t.Fatalf("published message lost its routing or payload: %+v %+v", queued, payload)
	}

	outbox.publishTo(0, outboxGlobalChat, outboxPayload{Message: "first"})
	outbox.publishTo(0, outboxGlobalChat, outboxPayload{Message: "must be dropped"})
	if len(outbox.queue) != 1 {
		t.Fatalf("full queue changed unexpectedly: len=%d", len(outbox.queue))
	}

	bad := &ChannelOutbox{queue: make(chan store.ChannelMessage, 1)}
	bad.publishTo(0, outboxGlobalChat, outboxPayload{Body: json.RawMessage("{")})
	if len(bad.queue) != 0 {
		t.Fatal("invalid JSON body was queued")
	}

	var absent *ChannelOutbox
	absent.publishTo(0, outboxGlobalChat, outboxPayload{})
	absent.reply(outboxPayload{Request: "request", ReplyTo: 2}, outboxPayload{})
	outbox.reply(outboxPayload{}, outboxPayload{})
	outbox.reply(outboxPayload{Request: "request", ReplyTo: 0}, outboxPayload{})
	if len(outbox.queue) != 1 {
		t.Fatal("invalid reply request was queued")
	}
	<-outbox.queue
	outbox.reply(outboxPayload{Request: "request", ReplyTo: 4}, outboxPayload{Message: "answer"})
	answer := <-outbox.queue
	var reply outboxPayload
	if answer.Target != 4 || answer.Kind != outboxReply || json.Unmarshal(answer.Payload, &reply) != nil || reply.Request != "request" || reply.Message != "answer" {
		t.Fatalf("reply was not routed to the requesting channel: %+v %+v", answer, reply)
	}
}

func TestChannelOutboxRequestCollectsRepliesAndIgnoresInvalidOnes(t *testing.T) {
	outbox := &ChannelOutbox{process: "requester", channel: 1, queue: make(chan store.ChannelMessage, 1)}
	result := make(chan []outboxPayload, 1)
	go func() {
		result <- outbox.request(context.Background(), "staff.query", outboxPayload{Account: "alice"}, 1)
	}()

	var request store.ChannelMessage
	select {
	case request = <-outbox.queue:
	case <-time.After(10 * time.Second):
		t.Fatal("request was not queued")
	}
	var requestPayload outboxPayload
	if request.Target != 0 || request.Kind != "staff.query" || json.Unmarshal(request.Payload, &requestPayload) != nil || requestPayload.Request == "" || requestPayload.ReplyTo != 1 {
		t.Fatalf("request did not include correlation and reply routing: %+v %+v", request, requestPayload)
	}

	outbox.deliverReply([]byte("{"))
	outbox.deliverReply([]byte(`{"request":"unknown"}`))
	var full = make(chan outboxPayload, 1)
	full <- outboxPayload{Request: "already buffered"}
	outbox.mu.Lock()
	outbox.pending["full"] = full
	outbox.mu.Unlock()
	outbox.deliverReply([]byte(`{"request":"full"}`))
	if len(full) != 1 {
		t.Fatal("reply delivery blocked or replaced a reply when the waiter buffer was full")
	}

	encoded, err := json.Marshal(outboxPayload{Request: requestPayload.Request, Message: "done"})
	if err != nil {
		t.Fatal(err)
	}
	outbox.deliverReply(encoded)
	select {
	case replies := <-result:
		if len(replies) != 1 || replies[0].Message != "done" || replies[0].Request != requestPayload.Request {
			t.Fatalf("request returned incorrect replies: %+v", replies)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("request did not finish after its expected reply")
	}
	outbox.mu.Lock()
	_, stillPending := outbox.pending[requestPayload.Request]
	delete(outbox.pending, "full")
	outbox.mu.Unlock()
	if stillPending {
		t.Fatal("completed request remained registered")
	}
}

func TestChannelOutboxRequestCancellationAndTimeout(t *testing.T) {
	if got := (*ChannelOutbox)(nil).request(context.Background(), "query", outboxPayload{}, 1); got != nil {
		t.Fatalf("nil outbox returned replies: %+v", got)
	}
	outbox := &ChannelOutbox{process: "requester", channel: 1, queue: make(chan store.ChannelMessage, 2)}
	if got := outbox.request(context.Background(), "query", outboxPayload{}, 0); got != nil {
		t.Fatalf("request without expected replies returned: %+v", got)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := outbox.request(ctx, "query", outboxPayload{}, 1); got != nil {
		t.Fatalf("canceled request returned replies: %+v", got)
	}
	if len(outbox.queue) != 1 {
		t.Fatalf("request was not published before observing cancellation: len=%d", len(outbox.queue))
	}

	synctest.Test(t, func(t *testing.T) { requireOutboxRequestTimeout(t, outbox) })
	outbox.mu.Lock()
	defer outbox.mu.Unlock()
	if len(outbox.pending) != 0 {
		t.Fatalf("timed out requests remained registered: %+v", outbox.pending)
	}
}

// requireOutboxRequestTimeout runs on the simulated clock.
func requireOutboxRequestTimeout(t *testing.T, outbox *ChannelOutbox) {
	t.Helper()
	outbox.queue = make(chan store.ChannelMessage, 2)
	started := time.Now()
	timedOut := make(chan []outboxPayload, 1)
	go func() { timedOut <- outbox.request(context.Background(), "query", outboxPayload{}, 1) }()
	select {
	case <-outbox.queue:
	case <-time.After(10 * time.Second):
		t.Fatal("timed request was not published")
	}
	select {
	case replies := <-timedOut:
		if len(replies) != 0 || time.Since(started) < outboxRequestTimeout-250*time.Millisecond {
			t.Fatalf("request did not honor its timeout: replies=%+v elapsed=%s", replies, time.Since(started))
		}
	case <-time.After(outboxRequestTimeout + time.Second):
		t.Fatal("request did not stop at its timeout")
	}
	outbox.mu.Lock()
	defer outbox.mu.Unlock()
	if len(outbox.pending) != 0 {
		t.Fatalf("timed out requests remained registered: %+v", outbox.pending)
	}
}

func TestChannelOutboxPublisherBatchesAndContinuesAfterStoreFailure(t *testing.T) {
	storeFailure := errors.New("publish unavailable")
	published := make(chan []store.ChannelMessage, 2)
	var mu sync.Mutex
	attempts := 0
	backend := &channelOutboxLifecycleStore{publish: func(messages []store.ChannelMessage) error {
		copyOfBatch := append([]store.ChannelMessage(nil), messages...)
		published <- copyOfBatch
		mu.Lock()
		defer mu.Unlock()
		attempts++
		if attempts == 1 {
			return storeFailure
		}
		return nil
	}}
	outbox := &ChannelOutbox{store: backend, queue: make(chan store.ChannelMessage, channelOutboxBatch)}
	outbox.queue <- store.ChannelMessage{Source: "one"}
	outbox.queue <- store.ChannelMessage{Source: "two"}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { outbox.runPublisher(ctx); close(done) }()
	select {
	case batch := <-published:
		if len(batch) != 2 || batch[0].Source != "one" || batch[1].Source != "two" {
			t.Fatalf("publisher did not drain the queued batch: %+v", batch)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("publisher did not attempt its first batch")
	}
	outbox.queue <- store.ChannelMessage{Source: "three"}
	select {
	case batch := <-published:
		if len(batch) != 1 || batch[0].Source != "three" {
			t.Fatalf("publisher did not continue after its store error: %+v", batch)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("publisher did not retry queued work after its store error")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("publisher did not stop after cancellation")
	}
}

func TestChannelOutboxRunReadsDeduplicatesAndRoutesReplies(t *testing.T) {
	start := time.Unix(123, 0)
	wakeCallbacks := make(chan func(), 1)
	readCalls := make(chan store.ChannelMessageRead, 8)
	forwardReads := 0
	backend := &channelOutboxLifecycleStore{
		start:  func() (time.Time, error) { return start, nil },
		listen: func(_ context.Context, wake func()) { wakeCallbacks <- wake },
		read: func(ctx context.Context, q store.ChannelMessageRead) ([]store.ChannelMessage, int64, error) {
			if q.Replies {
				if q.AfterID == 0 {
					return []store.ChannelMessage{{ID: 11, Kind: outboxReply, Payload: []byte(`{"request":"pending","message":"answer"}`)}}, 11, nil
				}
				return nil, q.AfterID, nil
			}
			if q.RecentThrough != 0 {
				return []store.ChannelMessage{{ID: 9, Kind: outboxStaffNotice}, {ID: 10, Kind: outboxGlobalChat}}, q.RecentThrough, nil
			}
			select {
			case readCalls <- q:
			case <-ctx.Done():
				return nil, q.AfterID, ctx.Err()
			}
			forwardReads++
			switch forwardReads {
			case 1:
				return nil, q.AfterID, errors.New("temporary read failure")
			case 2:
				return []store.ChannelMessage{{ID: 10, Kind: outboxGlobalChat}}, 10, nil
			default:
				return nil, q.AfterID, nil
			}
		},
	}
	outbox := &ChannelOutbox{store: backend, process: "reader", channel: 2, queue: make(chan store.ChannelMessage, 1),
		pending: map[string]chan outboxPayload{"pending": make(chan outboxPayload, 1)}}
	w := inlineWorld(&World{commands: make(chan command, 2)})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { outbox.Run(ctx, w); settleWrites(w); close(done) }()

	var wake func()
	select {
	case wake = <-wakeCallbacks:
	case <-time.After(10 * time.Second):
		t.Fatal("reader did not subscribe for wake notifications")
	}
	wake()
	first, ok := receiveChannelOutboxRead(t, readCalls)
	if !ok || first.Self != "reader" || first.Channel != 2 || first.AfterID != 0 || !first.Since.Equal(start) || first.Limit != channelOutboxReadLimit {
		t.Fatalf("reader used the wrong initial cursor: %+v", first)
	}

	wake()
	second, ok := receiveChannelOutboxRead(t, readCalls)
	if !ok || second.AfterID != 0 {
		t.Fatalf("reader cursor changed after a failed read: %+v", second)
	}
	var message command
	select {
	case message = <-w.commands:
	case <-time.After(10 * time.Second):
		t.Fatal("reader did not queue the channel message for its world actor")
	}
	if message.channelMessage == nil || message.channelMessage.ID != 10 || message.channelMessage.Kind != outboxGlobalChat {
		t.Fatalf("reader queued the wrong channel message: %+v", message)
	}
	select {
	case reply := <-outbox.pending["pending"]:
		if reply.Message != "answer" || reply.Request != "pending" {
			t.Fatalf("reader delivered the wrong request reply: %+v", reply)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("reader did not deliver the matching request reply")
	}

	wake()
	third, ok := receiveChannelOutboxRead(t, readCalls)
	if !ok || third.AfterID != 10 {
		t.Fatalf("reader did not advance its cursor after messages: %+v", third)
	}
	select {
	case late := <-w.commands:
		if late.channelMessage == nil || late.channelMessage.ID != 9 {
			t.Fatalf("reader did not deliver the late arrival: %+v", late)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("reader did not scan for late arrivals")
	}
	if fourth, received := receiveChannelOutboxRead(t, readCalls); !received || fourth.AfterID != 10 {
		t.Fatalf("reader lost its forward cursor after a late arrival: %+v", fourth)
	}
	select {
	case duplicate := <-w.commands:
		t.Fatalf("reader queued a previously seen message again: %+v", duplicate)
	default:
	}

	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("outbox Run did not stop after cancellation")
	}
}

func TestChannelOutboxReaderRetriesStartTimeAfterStoreFailure(t *testing.T) {
	start := time.Unix(456, 0)
	firstAttempt := make(chan struct{}, 1)
	retryAttempt := make(chan struct{}, 1)
	subscribed := make(chan struct{}, 1)
	startCalls := 0
	backend := &channelOutboxLifecycleStore{
		start: func() (time.Time, error) {
			startCalls++
			if startCalls == 1 {
				firstAttempt <- struct{}{}
				return time.Time{}, errors.New("message clock unavailable")
			}
			retryAttempt <- struct{}{}
			return start, nil
		},
		listen: func(ctx context.Context, _ func()) {
			subscribed <- struct{}{}
			<-ctx.Done()
		},
	}
	outbox := &ChannelOutbox{store: backend, process: "retry-reader", channel: 1, queue: make(chan store.ChannelMessage, 1)}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { outbox.runReader(ctx, inlineWorld(&World{commands: make(chan command, 1)})); close(done) }()
	select {
	case <-firstAttempt:
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("reader did not request its initial message clock")
	}
	select {
	case <-retryAttempt:
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("reader did not retry its message clock")
	}
	select {
	case <-subscribed:
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("reader did not subscribe after recovering its message clock")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("reader did not stop after cancellation")
	}
}

func receiveChannelOutboxRead(t *testing.T, reads <-chan store.ChannelMessageRead) (store.ChannelMessageRead, bool) {
	t.Helper()
	select {
	case call := <-reads:
		return call, true
	case <-time.After(time.Second):
		return store.ChannelMessageRead{}, false
	}
}

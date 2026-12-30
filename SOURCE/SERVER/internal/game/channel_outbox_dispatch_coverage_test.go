package game

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func deliverChannelMessageForTest(t *testing.T, w *World, kind string, payload outboxPayload) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	w.onChannelMessage(&store.ChannelMessage{Kind: kind, Payload: raw})
	settleWrites(w)
}

func TestOnChannelMessageRoutesGlobalAndCitizenshipAudience(t *testing.T) {
	north, _ := networkedTestPlayer(1, "North", 2100, 2100)
	south, _ := networkedTestPlayer(2, "South", 2100, 2100)
	offline, _ := networkedTestPlayer(3, "Offline", 2100, 2100)
	missingChar, _ := networkedTestPlayer(4, "MissingChar", 2100, 2100)
	nilEntry, _ := networkedTestPlayer(5, "NilEntry", 2100, 2100)
	offline.InWorld = false
	missingChar.Char = nil
	w := worldWithNetworkedPlayers(north, south, offline, missingChar)
	w.players[nil] = &Player{InWorld: true, Char: &model.Char{Citizenship: 1}}
	w.players[nilEntry.Session] = nil
	north.Char.Citizenship, south.Char.Citizenship = 1, 2
	for _, p := range []*Player{north, south, offline, missingChar} {
		drainPlayerPackets(p)
	}

	deliverChannelMessageForTest(t, w, outboxGlobalChat,
		outboxPayload{Sender: "Remote", Message: "global"})
	if north.Session.QueuedPacketsForTest() != 1 || south.Session.QueuedPacketsForTest() != 1 ||
		offline.Session.QueuedPacketsForTest() != 0 || missingChar.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("global message did not reach only connected in-world characters")
	}
	drainPlayerPackets(north)
	drainPlayerPackets(south)

	deliverChannelMessageForTest(t, w, outboxCitizenshipChat,
		outboxPayload{Sender: "Citizen", Message: "local", Citizenship: 1})
	if north.Session.QueuedPacketsForTest() != 1 || south.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("citizenship message crossed its citizenship audience")
	}
}

func TestOnChannelMessageRestrictsGuildChatToCanonicalMembers(t *testing.T) {
	alpha, _ := networkedTestPlayer(1, "Alpha", 2100, 2100)
	beta, _ := networkedTestPlayer(2, "Beta", 2100, 2100)
	forged, _ := networkedTestPlayer(3, "NotListed", 2100, 2100)
	w := worldWithNetworkedPlayers(alpha, beta, forged)
	alpha.Char.GuildID, beta.Char.GuildID, forged.Char.GuildID = 1, 1, 1
	w.guilds = &model.GuildRegistry{Guilds: []model.Guild{{
		ID:      1,
		Members: []model.GuildMember{{Character: alpha.Char.Name}, {Character: beta.Char.Name}},
	}}}
	for _, p := range []*Player{alpha, beta, forged} {
		drainPlayerPackets(p)
	}

	deliverChannelMessageForTest(t, w, outboxGuildChat,
		outboxPayload{Sender: "Guildie", Message: "guild", GuildID: 1})
	if alpha.Session.QueuedPacketsForTest() != 1 || beta.Session.QueuedPacketsForTest() != 1 ||
		forged.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("guild chat delivery trusted the character GuildID without registry membership")
	}
	drainPlayerPackets(alpha)
	drainPlayerPackets(beta)
	deliverChannelMessageForTest(t, w, outboxGuildChat,
		outboxPayload{Sender: "Guildie", Message: "guild", GuildID: 999})
	if alpha.Session.QueuedPacketsForTest() != 0 || beta.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("guild chat for a missing guild was delivered")
	}
}

func TestOnChannelMessageWhisperRepliesTrackDelivery(t *testing.T) {
	target, _ := networkedTestPlayer(1, "Target", 2100, 2100)
	w := worldWithNetworkedPlayers(target)
	outbox := &ChannelOutbox{process: "dispatch-test", channel: 1, queue: make(chan store.ChannelMessage, 4)}
	w.outbox = outbox
	drainPlayerPackets(target)

	deliverChannelMessageForTest(t, w, outboxWhisper, outboxPayload{
		Request: "missing-recipient", ReplyTo: 2, Sender: "Remote", Target: "Nobody", Message: "hello",
	})
	missingReply := <-outbox.queue
	var missing outboxPayload
	if missingReply.Kind != outboxReply || missingReply.Target != 2 || json.Unmarshal(missingReply.Payload, &missing) != nil ||
		missing.Request != "missing-recipient" || missing.Delivered {
		t.Fatalf("missing-recipient reply is incorrect: message=%+v payload=%+v", missingReply, missing)
	}

	deliverChannelMessageForTest(t, w, outboxWhisper, outboxPayload{
		Request: "delivered", ReplyTo: 2, Sender: "Remote", Target: "Target", Message: "hello",
	})
	deliveredReply := <-outbox.queue
	var delivered outboxPayload
	if deliveredReply.Kind != outboxReply || deliveredReply.Target != 2 || json.Unmarshal(deliveredReply.Payload, &delivered) != nil ||
		!delivered.Delivered || delivered.Request != "delivered" || target.Session.QueuedPacketsForTest() != 1 {
		t.Fatalf("delivered whisper reply is incorrect: message=%+v payload=%+v packets=%d",
			deliveredReply, delivered, target.Session.QueuedPacketsForTest())
	}

	deliverChannelMessageForTest(t, w, outboxWhisper, outboxPayload{
		Request: "command", ReplyTo: 2, Sender: "Remote", Target: "Target", Message: "!remote-command",
	})
	if commandReply := <-outbox.queue; commandReply.Kind != outboxReply || target.Session.QueuedPacketsForTest() != 2 {
		t.Fatal("whisper command was not delivered or replied to")
	}
}

func TestOnChannelMessageHandlesStaffAndInvalidPayloads(t *testing.T) {
	staff, _ := networkedTestPlayer(1, "Staff", 2100, 2100)
	w := worldWithNetworkedPlayers(staff)
	drainPlayerPackets(staff)

	deliverChannelMessageForTest(t, w, outboxStaffNotice, outboxPayload{Message: "maintenance"})
	if staff.Session.QueuedPacketsForTest() != 2 {
		t.Fatal("staff notice did not send both native notice packets")
	}
	drainPlayerPackets(staff)

	w.onChannelMessage(&store.ChannelMessage{Kind: outboxGlobalChat, Payload: []byte("{")})
	w.onChannelMessage(&store.ChannelMessage{Kind: "unknown", Payload: []byte(`{}`)})
	w.onChannelMessage(&store.ChannelMessage{Kind: outboxSanction, Payload: []byte(`{"account":"missing-backend"}`)})
	if staff.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("invalid, unknown or unsupported sanction message reached a player")
	}
}

type mockOutboxReaderStore struct {
	messages []store.ChannelMessage
}

func (m *mockOutboxReaderStore) PublishChannelMessages([]store.ChannelMessage) error { return nil }
func (m *mockOutboxReaderStore) ChannelMessageStart(context.Context) (time.Time, error) {
	return time.Unix(1_700_000_000, 0), nil
}
func (m *mockOutboxReaderStore) CleanupChannelMessages(context.Context) error { return nil }
func (m *mockOutboxReaderStore) ListenChannelMessages(ctx context.Context, wake func()) {
	wake()
	<-ctx.Done()
}
func (m *mockOutboxReaderStore) ReadChannelMessagePage(_ context.Context, q store.ChannelMessageRead) ([]store.ChannelMessage, int64, error) {
	var out []store.ChannelMessage
	through := q.AfterID
	for _, msg := range m.messages {
		if q.RecentThrough != 0 && msg.ID > q.RecentThrough {
			break
		}
		through = max(through, msg.ID)
		if msg.ID > q.AfterID && (msg.Kind == outboxReply) == q.Replies {
			out = append(out, msg)
			if len(out) == q.Limit {
				break
			}
		}
	}
	return out, through, nil
}

func TestChannelOutboxReaderDeliversRepliesBeforeBlockingCommandsAndPagesBeyondLimit(t *testing.T) {
	mockStore := &mockOutboxReaderStore{}
	commandCount := int64(3*channelOutboxReadLimit + 5)
	for i := int64(1); i <= commandCount; i++ {
		mockStore.messages = append(mockStore.messages, store.ChannelMessage{
			ID:      i,
			Source:  "remote",
			Target:  1,
			Kind:    outboxGlobalChat,
			Payload: []byte(`{"sender":"A","message":"hi"}`),
		})
	}
	replyPayload, err := json.Marshal(outboxPayload{Request: "request", Delivered: true})
	if err != nil {
		t.Fatal(err)
	}
	mockStore.messages = append(mockStore.messages, store.ChannelMessage{
		ID:      commandCount + 1,
		Source:  "remote",
		Target:  1,
		Kind:    outboxReply,
		Payload: replyPayload,
	})

	w := inlineWorld(&World{commands: make(chan command, 1)})
	// Fill w.commands completely to simulate World blocked inside outbox.request().
	w.commands <- command{}

	replyCh := make(chan outboxPayload, 1)
	outbox := &ChannelOutbox{
		store:   mockStore,
		process: "local",
		channel: 1,
		queue:   make(chan store.ChannelMessage, 4),
		pending: map[string]chan outboxPayload{"request": replyCh},
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	defer func() {
		cancel()
		<-done
	}()
	go func() {
		defer close(done)
		outbox.runReader(ctx, w)
	}()

	select {
	case got := <-replyCh:
		if !got.Delivered || got.Request != "request" {
			t.Fatalf("unexpected reply payload: %+v", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("reply starved behind full world commands and multiple pages")
	}

	<-w.commands // Release the actor with its original queued command.
	deadline := time.After(10 * time.Second)
	for id := int64(1); id <= commandCount; id++ {
		select {
		case got := <-w.commands:
			if got.channelMessage == nil || got.channelMessage.ID != id {
				t.Fatalf("expected command %d, got %+v", id, got.channelMessage)
			}
		case <-deadline:
			t.Fatalf("timed out waiting for command %d", id)
		}
	}
}

type gatedOutboxPageStore struct {
	mockOutboxReaderStore
	pageReached chan struct{}
}

func (s *gatedOutboxPageStore) ReadChannelMessagePage(ctx context.Context, q store.ChannelMessageRead) ([]store.ChannelMessage, int64, error) {
	if !q.Replies && q.AfterID == int64(q.Limit) && q.RecentThrough == 0 {
		close(s.pageReached)
		<-ctx.Done()
		return nil, q.AfterID, ctx.Err()
	}
	return s.mockOutboxReaderStore.ReadChannelMessagePage(ctx, q)
}

func TestChannelOutboxPublishesFirstPageBeforeNextRead(t *testing.T) {
	backend := &gatedOutboxPageStore{pageReached: make(chan struct{})}
	for i := range channelOutboxReadLimit {
		backend.messages = append(backend.messages, store.ChannelMessage{ID: int64(i + 1), Kind: outboxGlobalChat})
	}
	w := inlineWorld(&World{commands: make(chan command, channelOutboxReadLimit)})
	o := &ChannelOutbox{store: backend, process: "local", channel: 1}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { o.runReader(ctx, w); settleWrites(w); close(done) }()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("reader did not stop with a read in flight")
		}
	}()
	select {
	case <-backend.pageReached:
	case <-time.After(10 * time.Second):
		t.Fatal("reader did not reach the second page")
	}
	const window = 250 * time.Millisecond
	select {
	case got := <-w.commands:
		if got.channelMessage == nil || got.channelMessage.ID != 1 {
			t.Fatalf("first command was out of order: %+v", got.channelMessage)
		}
		delivered := len(w.commands) + 1
		t.Logf("%d messages delivered while the next read was held", delivered)
		if delivered != channelOutboxReadLimit {
			t.Fatalf("first page delivered %d messages", delivered)
		}
		for id := int64(2); id <= int64(channelOutboxReadLimit); id++ {
			if got := <-w.commands; got.channelMessage == nil || got.channelMessage.ID != id {
				t.Fatalf("expected message %d, got %+v", id, got.channelMessage)
			}
		}
	case <-time.After(window):
		t.Errorf("first delivery still waiting after %v with the next read held", window)
	}
}

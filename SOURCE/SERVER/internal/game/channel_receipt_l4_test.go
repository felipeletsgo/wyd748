package game

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"
	"wydgo/internal/control"
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func TestL4ReceiptNonOwnerAndAtomicQueue(t *testing.T) {
	p, s := networkedTestPlayer(1, "Target", 2100, 2100)
	p.Char.UID = "recipient"
	w := worldWithNetworkedPlayers(p)
	other := worldWithNetworkedPlayers()
	other.staffOps.receiptCount = map[string]int{"message": maxStaffReceiptsPerKind}
	c := control.PlayerMessageCommand{OperationID: "new-owner", UID: p.Char.UID, ExpectedSessionID: s.ID, Account: accountSessionKey(p.Account.Name), Message: "Welcome"}
	permit := func() bool { return true }
	if r := other.deliverPlayerMessage("admin", c, true, permit); r.Code != "stale_target" || len(other.staffOps.receipts) != 0 {
		t.Fatal("nonowner used receipt")
	}
	reserved := sceneQueueReserve(s.QueueCapacity())
	for s.QueueFree() > reserved+1 {
		if !s.TrySend(wire.WarInfo()) {
			t.Fatal("fixture queue")
		}
	}
	before := s.QueuedPacketsForTest()
	if r := w.deliverPlayerMessage("admin", c, true, permit); r.Code != "recipient_busy" || s.IsClosed() || s.QueuedPacketsForTest() != before {
		t.Fatalf("partial admission %+v", r)
	}
	s.DequeuePacketForTest()
	if r := w.deliverPlayerMessage("admin", c, true, permit); r.Code != "recipient_busy" || !r.Replayed {
		t.Fatal("replayed as success")
	}
	c.OperationID = "second"
	if r := w.deliverPlayerMessage("admin", c, true, permit); r.Code != "ok" || s.QueueFree() != reserved {
		t.Fatalf("pair not queued %+v", r)
	}
}
func TestL4ReceiptWhisperOpaqueBody(t *testing.T) {
	p, s := networkedTestPlayer(1, "Target", 2100, 2100)
	w := worldWithNetworkedPlayers(p)
	o := &ChannelOutbox{channel: 1, queue: make(chan store.ChannelMessage, 4)}
	w.outbox = o
	body := []byte{'A', 0xe3, 0x80, 0xfa}
	if !o.publishTo(2, outboxWhisper, outboxPayload{Target: p.Char.Name, Sender: "Remote", Request: "id", ReplyTo: 2, Message: string(body)}) {
		t.Fatal("publish")
	}
	row := <-o.queue
	w.onChannelMessage(&row)
	frame, ok := s.DequeuePacketForTest()
	if !ok || !wire.Decrypt(frame) || !bytes.Equal(frame[28:32], body) {
		t.Fatal("body changed")
	}
	var reply outboxPayload
	if json.Unmarshal((<-o.queue).Payload, &reply) != nil || reply.Outcome != "queued" {
		t.Fatal("bad result")
	}
	row.Payload = []byte(`{"message":"dual","messageBytes":"QQ==","target":"Target"}`)
	w.onChannelMessage(&row)
	if s.QueuedPacketsForTest() != 0 {
		t.Fatal("ambiguous input")
	}
}
func TestL4ReceiptSplitPeers(t *testing.T) {
	w := worldWithNetworkedPlayers()
	w.remoteChannels = map[byte]bool{2: true, 3: true}
	w.outbox = &ChannelOutbox{channel: 1, queue: make(chan store.ChannelMessage, 4)}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	c := control.PlayerMessageCommand{OperationID: "split"}
	done := make(chan control.PlayerMessageResult, 1)
	go func() {
		done <- w.remoteMessagePlayer(ctx, "admin", c, control.PlayerMessageResult{OperationID: c.OperationID, Code: "stale_target"})
	}()
	var ids [4]string
	for range 2 {
		select {
		case row := <-w.outbox.queue:
			var p outboxPayload
			if json.Unmarshal(row.Payload, &p) != nil {
				t.Fatal("json")
			}
			ids[row.Target] = p.Request
		case <-ctx.Done():
			t.Fatal("request timeout")
		}
	}
	if ids[2] == ids[3] || ids[2] == "" || ids[3] == "" {
		t.Fatal("shared receipt")
	}
	for _, i := range []int{2, 2, 3} {
		code := "stale_target"
		if i == 3 {
			code = "ok"
		}
		data, _ := json.Marshal(control.PlayerMessageResult{OperationID: c.OperationID, Code: code})
		raw, _ := json.Marshal(outboxPayload{Request: ids[i], Body: data})
		w.outbox.deliverReply(raw)
	}
	if result := <-done; result.Code != "ok" {
		t.Fatalf("wrong outcome %+v", result)
	}
}
func TestL4ReceiptDeferredRank(t *testing.T) {
	w := newZoneTestWorld()
	p := addZonePlayer(w, 1, 2100, 2100, 1000)
	p.Char.Name = "Leader"
	p.Char.GuildID = 7
	p.Char.GuildRank = 0
	w.guilds = &model.GuildRegistry{Version: model.GuildRegistryVersion, Guilds: []model.Guild{{ID: 7, Name: "Seven", Members: []model.GuildMember{{Character: p.Char.Name, Account: p.Account.Name, Rank: model.GuildRankLeader}}}}}
	w.criticalDisconnects = map[*net.Session]*criticalDisconnect{p.Session: {player: p}}
	w.refreshGuildMembers()
	if len(w.pendingGuildRepairs) != 1 || p.Char.GuildRank != 0 {
		t.Fatal("premature repair")
	}
	delete(w.criticalDisconnects, p.Session)
	w.resumeGuildRepairs()
	if len(w.pendingGuildRepairs) != 0 || p.Char.GuildRank != model.GuildRankLeader || p.Session.QueuedPacketsForTest() < 2 {
		t.Fatal("deferred repair lost")
	}
}

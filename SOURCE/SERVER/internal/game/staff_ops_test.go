package game

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

type sanctionTestStore struct {
	activeBefore int64
	*craftStore
	state         store.SanctionState
	stateErr      error
	listErr       error
	added         []control.SanctionCommand
	revokeChanged bool
}

func (s *sanctionTestStore) AddSanction(_ context.Context, actor string, cmd control.SanctionCommand) (control.Sanction, bool, error) {
	for _, previous := range s.added {
		if previous.RequestID == cmd.RequestID {
			if previous != cmd {
				return control.Sanction{}, false, control.ErrSanctionConflict
			}
			return control.Sanction{ID: 1, Account: cmd.Account, Kind: cmd.Kind, Actor: actor}, true, nil
		}
	}
	s.added = append(s.added, cmd)
	return control.Sanction{ID: int64(len(s.added)), Account: cmd.Account, Kind: cmd.Kind, Actor: actor, Active: true}, false, nil
}

func (s *sanctionTestStore) RevokeSanction(_ context.Context, id int64, account, kind, actor, _ string) (control.Sanction, bool, error) {
	if id != 1 {
		return control.Sanction{}, false, control.ErrUnknownSanction
	}
	return control.Sanction{ID: id, Account: account, Kind: kind, RevokedBy: actor}, s.revokeChanged, nil
}

func (s *sanctionTestStore) ReadSanctions(_ context.Context, account string, before int64) (control.SanctionsView, error) {
	s.activeBefore = before
	return control.SanctionsView{Version: 1, Account: account, AsOf: time.Now(), Sanctions: []control.Sanction{}, Active: []control.Sanction{}}, s.listErr
}

func (s *sanctionTestStore) ActiveSanctionState(context.Context, string) (store.SanctionState, error) {
	return s.state, s.stateErr
}

func panelText(t *testing.T, p *Player) string {
	t.Helper()
	pkt := nextPacket(t, p)
	if wire.ParseHeader(pkt).Type != wire.OpMessagePanel {
		t.Fatalf("expected notice, got opcode 0x%X", wire.ParseHeader(pkt).Type)
	}
	return string(bytes.TrimRight(pkt[12:107], "\x00"))
}

func drainPackets(p *Player) {
	for {
		if _, ok := p.Session.DequeuePacketForTest(); !ok {
			return
		}
	}
}

// runStaffQueue executes queued staff commands like the World loop would.
func runStaffQueue(w *World, stop <-chan struct{}) {
	for {
		select {
		case cmd := <-w.commands:
			w.handle(cmd)
			settleWrites(w)
		case <-stop:
			return
		}
	}
}

func TestSanctionBanDisconnectsAndBlocksLogin(t *testing.T) {
	w, p, base := handlerTestWorld(t)
	p.Account.Name = "player"
	claimPlayers(w)
	w.claimAccountSession(p.Session, p.Account.Name)
	clock := newFakeClock(time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC))
	w.clock = clock
	until := clock.Now().Add(time.Hour)
	if affected := settled(w, w.applySanctionState("player", store.SanctionState{BanUntil: until}, control.SanctionBan)); affected != 1 {
		t.Fatal("ban did not reach the online session", affected)
	}
	if !p.Session.IsClosed() || len(w.players) != 0 || w.accountSessions["player"] != nil || base.saves != 1 {
		t.Fatal("ban must use the authoritative disconnect path", base.saves)
	}
	// A login whose durable read predates the ban is still refused.
	message, banned := w.admitSanctions("Player", store.SanctionState{}, clock.Now())
	if !banned || message != "This account is suspended until "+localMinute(13, 0)+" (Brasilia time)." || len(message) > control.MaxNoticeBytes {
		t.Fatal(message, banned)
	}
	clock.Advance(time.Hour)
	if _, banned := w.admitSanctions("player", store.SanctionState{}, clock.Now()); banned {
		t.Fatal("expired ban still blocks login")
	}
	if message, banned := w.admitSanctions("player", store.SanctionState{BanUntil: store.PermanentSanction}, clock.Now()); !banned || !strings.Contains(message, "permanently") {
		t.Fatal(message)
	}
}

// The final snapshot includes the player. A later save could replace a pending commit.
func TestSanctionBanDuringShutdownOnlyClosesSession(t *testing.T) {
	w, p, base := handlerTestWorld(t)
	p.Account.Name = "player"
	claimPlayers(w)
	w.claimAccountSession(p.Session, p.Account.Name)
	w.shutdownStarted = true
	w.applySanctionState("player", store.SanctionState{BanUntil: store.PermanentSanction}, control.SanctionBan)
	if !p.Session.IsClosed() || base.saves != 0 || w.players[p.Session] != p {
		t.Fatalf("closed=%t saves=%d", p.Session.IsClosed(), base.saves)
	}
}

func TestApplySanctionStateReachesEveryChannel(t *testing.T) {
	first, firstPlayer, _ := handlerTestWorld(t)
	second, secondPlayer, _ := handlerTestWorld(t)
	firstPlayer.Account.Name = "player"
	secondPlayer.Account.Name = "player"
	claimPlayers(second)
	first.channel, second.channel = 1, 2
	bans, mutes := make(map[string]time.Time), make(map[string]time.Time)
	first.staffOps.bans, second.staffOps.bans = bans, bans
	first.staffOps.mutes, second.staffOps.mutes = mutes, mutes
	cluster := &ChannelCluster{worlds: []*World{first, second}, active: first}
	first.cluster, second.cluster = cluster, cluster
	first.clock = newFakeClock(time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC))
	second.clock = first.clock
	until := first.now().Add(30 * time.Minute)

	if affected := first.applySanctionState("PLAYER", store.SanctionState{MuteUntil: until}, control.SanctionMute); affected != 2 {
		t.Fatalf("affected sessions=%d, want both channels", affected)
	}
	if cluster.active != first || firstPlayer.Session.IsClosed() || secondPlayer.Session.IsClosed() ||
		first.staffOps.mutes["player"] != until || second.staffOps.mutes["player"] != until {
		t.Fatal("cluster sanction did not restore ownership or shared mute state")
	}
	if got := panelText(t, firstPlayer); got != "You have been muted until "+localMinute(12, 30)+" (Brasilia time)." {
		t.Fatalf("channel one mute message=%q", got)
	}
	if got := panelText(t, secondPlayer); got != "You have been muted until "+localMinute(12, 30)+" (Brasilia time)." {
		t.Fatalf("channel two mute message=%q", got)
	}
}

func TestSanctionMuteBlocksChatAndLifts(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	p.Account.Name = "player"
	claimPlayers(w)
	clock := newFakeClock(time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC))
	w.clock = clock
	if w.applySanctionState("player", store.SanctionState{MuteUntil: clock.Now().Add(30 * time.Minute)}, control.SanctionMute) != 1 {
		t.Fatal("mute did not reach the player")
	}
	if got := panelText(t, p); got != "You have been muted until "+localMinute(12, 30)+" (Brasilia time)." {
		t.Fatal(got)
	}
	for _, channel := range []string{"local", chatChannelParty, chatChannelGlobal, chatChannelCitizenship, chatChannelServer, chatChannelGuild, chatChannelWhisper} {
		if w.allowChat(p, channel, clock.Now()) {
			t.Fatal("muted channel allowed", channel)
		}
		if got := panelText(t, p); !strings.HasPrefix(got, "You are muted until") {
			t.Fatal(got)
		}
	}
	if !w.allowChat(p, "balance", clock.Now()) {
		t.Fatal("self-only balance query must stay available")
	}
	// Name labels: a muted player cannot set new text but can clear it.
	p.TabText, p.StatusMessage = "Old tab", "Old status"
	w.setPlayerTab(p.Session, p, "Buy gold here", 1)
	if got := panelText(t, p); !strings.HasPrefix(got, "You are muted until") || p.TabText != "Old tab" {
		t.Fatal("muted player set a tab", got, p.TabText)
	}
	w.setPlayerStatus(p.Session, p, "Spam status")
	if got := panelText(t, p); !strings.HasPrefix(got, "You are muted until") || p.StatusMessage != "Old status" {
		t.Fatal("muted player set a status", got)
	}
	w.setPlayerTab(p.Session, p, "", 0)
	w.setPlayerStatus(p.Session, p, "")
	if p.TabText != "" || p.StatusMessage != "" {
		t.Fatal("muted player could not clear labels", p.TabText, p.StatusMessage)
	}
	drainPackets(p)
	w.applySanctionState("player", store.SanctionState{}, "revoke")
	if got := panelText(t, p); got != "Your chat mute has been lifted." {
		t.Fatal(got)
	}
	if !w.allowChat(p, "local", clock.Now()) {
		t.Fatal("revoked mute still blocks chat")
	}
	w.applySanctionState("player", store.SanctionState{MuteUntil: clock.Now().Add(time.Minute)}, "")
	clock.Advance(time.Minute)
	if !w.allowChat(p, "local", clock.Now()) || len(w.staffOps.mutes) != 0 {
		t.Fatal("expired mute still blocks chat")
	}
}

func TestApplySanctionPersistsBeforeLiveEffect(t *testing.T) {
	w, p, base := handlerTestWorld(t)
	p.Account.Name = "player"
	claimPlayers(w)
	backend := &sanctionTestStore{craftStore: base, state: store.SanctionState{MuteUntil: time.Now().Add(time.Hour)}}
	w.store = backend
	w.commands = make(chan command, 4)
	stop := make(chan struct{})
	defer close(stop)
	go runStaffQueue(w, stop)
	cmd := control.SanctionCommand{Version: 1, RequestID: "request-000000001", Account: "player", Kind: control.SanctionMute, DurationMinutes: 60, Reason: "spam in global"}
	if r, err := w.ApplySanction(context.Background(), "operator", cmd, func() bool { return false }); err != nil || r.Code != "capability_required" || len(backend.added) != 0 {
		t.Fatal("revoked staff persisted a sanction", r, err)
	}
	r, err := w.ApplySanction(context.Background(), "operator", cmd, func() bool { return true })
	if err != nil || r.Code != "ok" || r.Replayed || r.Live != "applied" || len(backend.added) != 1 {
		t.Fatal(r, err)
	}
	r, err = w.ApplySanction(context.Background(), "operator", cmd, func() bool { return true })
	if err != nil || !r.Replayed || len(backend.added) != 1 {
		t.Fatal("retry duplicated the sanction", r, err)
	}
	cmd.Reason = "different reason"
	if r, _ := w.ApplySanction(context.Background(), "operator", cmd, func() bool { return true }); r.Code != "operation_conflict" {
		t.Fatal(r)
	}
	backend.stateErr = errors.New("database down")
	cmd.RequestID, cmd.Reason = "request-000000002", "spam in global"
	if r, _ := w.ApplySanction(context.Background(), "operator", cmd, func() bool { return true }); r.Code != "ok" || r.Live != "pending" {
		t.Fatal("unconfirmed live state must be reported", r)
	}
	revoke := control.SanctionRevokeCommand{Version: 1, Account: "player", Kind: control.SanctionMute, Reason: "appeal accepted"}
	if r, _ := w.RevokeSanction(context.Background(), "operator", 9, revoke, func() bool { return true }); r.Code != "unknown_sanction" {
		t.Fatal(r)
	}
}

func TestRevokeSanctionPersistsAndRefreshesLiveMute(t *testing.T) {
	w, p, base := handlerTestWorld(t)
	p.Account.Name = "player"
	claimPlayers(w)
	clock := newFakeClock(time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC))
	w.clock = clock
	setSanctionEntry(&w.staffOps.mutes, "player", clock.Now().Add(time.Hour), clock.Now())
	backend := &sanctionTestStore{craftStore: base, revokeChanged: true}
	w.store = backend
	w.commands = make(chan command, 4)
	stop := make(chan struct{})
	defer close(stop)
	go runStaffQueue(w, stop)
	cmd := control.SanctionRevokeCommand{Version: 1, Account: "player", Kind: control.SanctionMute, Reason: "appeal accepted"}

	result, err := w.RevokeSanction(context.Background(), "operator", 1, cmd, func() bool { return true })
	if err != nil || result.Code != "ok" || result.Replayed || result.Live != "applied" || result.Sanction.ID != 1 {
		t.Fatalf("revoke result=%+v err=%v", result, err)
	}
	if _, muted := activeUntil(w.staffOps.mutes, "player", clock.Now()); muted {
		t.Fatal("live mute remained after revoke refresh")
	}
	if got := panelText(t, p); got != "Your chat mute has been lifted." {
		t.Fatalf("mute lift message=%q", got)
	}
	backend.revokeChanged = false
	result, err = w.RevokeSanction(context.Background(), "operator", 1, cmd, func() bool { return true })
	if err != nil || result.Code != "ok" || !result.Replayed {
		t.Fatalf("replayed revoke result=%+v err=%v", result, err)
	}
}

func TestRevokeSanctionRejectsBeforeStorageWhenInvalidOrUnauthorized(t *testing.T) {
	w, _, _ := handlerTestWorld(t)
	valid := control.SanctionRevokeCommand{Version: 1, Account: "player", Kind: control.SanctionMute, Reason: "reviewed"}
	if _, err := w.RevokeSanction(context.Background(), "operator", 1, control.SanctionRevokeCommand{}, func() bool { return true }); err == nil {
		t.Fatal("accepted invalid revoke command")
	}
	if _, err := w.RevokeSanction(context.Background(), "operator", 0, valid, func() bool { return true }); err == nil {
		t.Fatal("accepted zero sanction ID")
	}
	if result, err := w.RevokeSanction(context.Background(), "operator", 1, valid, func() bool { return true }); err != control.ErrSanctionsUnavailable || result.Code != "" {
		t.Fatalf("missing backend result=%+v err=%v", result, err)
	}
	backend := &sanctionTestStore{craftStore: &craftStore{}}
	w.store = backend
	if result, err := w.RevokeSanction(context.Background(), "operator", 1, valid, func() bool { return false }); err != nil || result.Code != "capability_required" {
		t.Fatalf("unauthorized revoke result=%+v err=%v", result, err)
	}
}

func TestLoginRejectsBannedAndUnverifiedSanctions(t *testing.T) {
	for name, result := range map[string]*loginResult{
		"unverified": {accountName: "Felipe", account: loginTestAccount(), sanctionErr: errors.New("timeout")},
		"banned":     {accountName: "Felipe", account: loginTestAccount(), sanctions: store.SanctionState{BanUntil: store.PermanentSanction}},
	} {
		t.Run(name, func(t *testing.T) {
			session := newLoginTestSession(1, 16)
			st := &loginReloadStore{account: loginTestAccount()}
			w := loginResultWorld(st, session)
			w.onLoginResult(session, result)
			if w.players[session] != nil || w.accountSessions["felipe"] != nil || st.loads != 0 || w.authPending[session] {
				t.Fatal("login admitted")
			}
			pkt, ok := session.DequeuePacketForTest()
			if !ok || !wire.Decrypt(pkt) || wire.ParseHeader(pkt).Type != wire.OpMessagePanel {
				t.Fatal("rejection notice missing")
			}
		})
	}
	session := newLoginTestSession(1, 64)
	st := &loginReloadStore{account: loginTestAccount()}
	w := loginResultWorld(st, session)
	w.onLoginResult(session, &loginResult{accountName: "Felipe", account: loginTestAccount(),
		sanctions: store.SanctionState{MuteUntil: store.PermanentSanction}})
	if w.players[session] == nil || w.staffOps.mutes["felipe"] != store.PermanentSanction {
		t.Fatal("a muted account must log in with its mute loaded")
	}
}

func TestStaffNoticesScheduleRepeatAndCancel(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	clock := newFakeClock(time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC))
	w.clock = clock
	allow := func() bool { return true }
	now := control.NoticeCommand{Version: 1, OperationID: "operation-0000001", Message: "Double EXP starts now!", RepeatCount: 1}
	r := w.scheduleNotice("operator", now, allow)
	if r.Code != "ok" || r.Delivered != 1 || len(r.View.Notices) != 0 || panelText(t, p) != now.Message {
		t.Fatal(r)
	}
	drainPackets(p)
	if replay := w.scheduleNotice("operator", now, allow); !replay.Replayed || replay.Delivered != 1 || p.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("replay delivered the notice again", replay)
	}
	now.Message = "Other"
	if conflict := w.scheduleNotice("operator", now, allow); conflict.Code != "operation_conflict" {
		t.Fatal(conflict)
	}
	repeat := control.NoticeCommand{Version: 1, OperationID: "operation-0000002", Message: "Maintenance tonight", DelaySeconds: 60, RepeatCount: 2, RepeatEverySeconds: 120}
	r = w.scheduleNotice("operator", repeat, allow)
	if r.Code != "ok" || r.Delivered != 0 || len(r.View.Notices) != 1 || r.View.Notices[0].Remaining != 2 {
		t.Fatal(r)
	}
	clock.Advance(59 * time.Second)
	w.tickStaffOps(clock.Now())
	if p.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("notice delivered early")
	}
	clock.Advance(time.Second)
	w.tickStaffOps(clock.Now())
	if panelText(t, p) != repeat.Message || len(w.staffOps.notices) != 1 || w.staffOps.notices[0].remaining != 1 {
		t.Fatal("first repetition missing")
	}
	drainPackets(p)
	id := w.staffOps.notices[0].id
	cancel := control.NoticeCancelCommand{Version: 1, OperationID: "operation-0000003"}
	if denied := w.scheduleNotice("operator", control.NoticeCommand{Version: 1, OperationID: "operation-0000004", Message: "x", RepeatCount: 1}, func() bool { return false }); denied.Code != "capability_required" {
		t.Fatal(denied)
	}
	w.commands = make(chan command, 1)
	stop := make(chan struct{})
	defer close(stop)
	go runStaffQueue(w, stop)
	if r, err := w.CancelNotice(context.Background(), "operator", id, cancel, allow); err != nil || r.Code != "ok" || len(r.View.Notices) != 0 {
		t.Fatal(r, err)
	}
	if r, _ := w.CancelNotice(context.Background(), "operator", id, control.NoticeCancelCommand{Version: 1, OperationID: "operation-0000005"}, allow); r.Code != "unknown_notice" {
		t.Fatal(r)
	}
}

func TestStaffPlayerMessageTargetsObservedSession(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	p.Account.Name = "player"
	claimPlayers(w)
	cmd := control.PlayerMessageCommand{Version: 1, OperationID: "operation-0000001", Epoch: w.moderationEpoch(), UID: p.Char.UID,
		Account: "player", ExpectedSessionID: p.Session.ID, Message: "Please contact staff on Discord."}
	w.commands = make(chan command, 1)
	stop := make(chan struct{})
	defer close(stop)
	go runStaffQueue(w, stop)
	r, err := w.MessagePlayer(context.Background(), "operator", cmd, func() bool { return true })
	if err != nil || r.Code != "ok" || panelText(t, p) != cmd.Message {
		t.Fatal(r, err)
	}
	cmd.OperationID, cmd.ExpectedSessionID = "operation-0000002", p.Session.ID+1
	if r, _ := w.MessagePlayer(context.Background(), "operator", cmd, func() bool { return true }); r.Code != "stale_target" {
		t.Fatal(r)
	}
	cmd.Message = "Bad 🎉"
	if _, err := w.MessagePlayer(context.Background(), "operator", cmd, func() bool { return true }); err == nil {
		t.Fatal("a text that the client cannot show was accepted")
	}
}

func TestScheduledShutdownCountdownAndCancel(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	clock := newFakeClock(time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC))
	w.clock = clock
	allow := func() bool { return true }
	schedule := control.ShutdownCommand{Version: 1, OperationID: "operation-0000001", Action: "schedule", Mode: control.ShutdownModeRestart, DelaySeconds: 300, Reason: "apply patch 10042"}
	if r := w.shutdownCommand("operator", schedule, allow); r.Code != "shutdown_unavailable" {
		t.Fatal("scheduled without a process hook", r)
	}
	requested := make(chan string, 1)
	w.staffOps.request = func(mode string) { requested <- mode }
	schedule.OperationID = "operation-0000002"
	r := w.shutdownCommand("operator", schedule, allow)
	if r.Code != "ok" || !r.Status.Scheduled || r.Status.SecondsRemaining != 300 || !r.Status.Available || r.Status.LoginsBlocked {
		t.Fatal(r)
	}
	if got := panelText(t, p); got != "Server restart in 5 minutes. Please log out safely." {
		t.Fatal(got)
	}
	drainPackets(p)
	schedule.OperationID = "operation-0000003"
	if again := w.shutdownCommand("operator", schedule, allow); again.Code != "already_scheduled" {
		t.Fatal(again)
	}
	// One announcement per crossed mark, even when ticks skip several marks.
	clock.Advance(170 * time.Second)
	w.tickStaffOps(clock.Now())
	if got := panelText(t, p); got != "Server restart in 2 minutes. Please log out safely." {
		t.Fatal(got)
	}
	drainPackets(p)
	w.tickStaffOps(clock.Now())
	if p.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("countdown repeated a mark")
	}
	clock.Advance(70 * time.Second)
	if !w.shutdownLoginsBlocked(clock.Now()) {
		t.Fatal("logins open in the final minute")
	}
	cancel := control.ShutdownCommand{Version: 1, OperationID: "operation-0000004", Action: "cancel", ExpectedRevision: r.Status.Revision, Reason: "patch postponed"}
	if r := w.shutdownCommand("operator", cancel, allow); r.Code != "ok" || r.Status.Scheduled {
		t.Fatal(r)
	}
	drainPackets(p)
	if w.shutdownLoginsBlocked(clock.Now()) {
		t.Fatal("cancel left logins blocked")
	}
	schedule.OperationID, schedule.DelaySeconds, schedule.Mode = "operation-0000005", 60, control.ShutdownModeShutdown
	if r := w.shutdownCommand("operator", schedule, allow); r.Code != "ok" {
		t.Fatal(r)
	}
	clock.Advance(time.Minute)
	w.tickStaffOps(clock.Now())
	select {
	case mode := <-requested:
		if mode != control.ShutdownModeShutdown {
			t.Fatal(mode)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("shutdown hook not called")
	}
	cancel.OperationID = "operation-0000006"
	if r := w.shutdownCommand("operator", cancel, allow); r.Code != "already_started" {
		t.Fatal("started shutdown was cancelled", r)
	}
}

func TestStaffBroadcastsAreCappedAtOnePerTick(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	clock := newFakeClock(time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC))
	w.clock = clock
	w.staffOps.request = func(string) {}
	allow := func() bool { return true }
	for i, message := range []string{"First notice", "Second notice"} {
		cmd := control.NoticeCommand{Version: 1, OperationID: "operation-000000" + string(rune('a'+i)) + "x", Message: message, DelaySeconds: 60, RepeatCount: 1}
		if r := w.scheduleNotice("operator", cmd, allow); r.Code != "ok" {
			t.Fatal(r)
		}
	}
	shutdown := control.ShutdownCommand{Version: 1, OperationID: "operation-0000009", Action: "schedule", Mode: control.ShutdownModeShutdown, DelaySeconds: 180, Reason: "cap test"}
	if r := w.shutdownCommand("operator", shutdown, allow); r.Code != "ok" {
		t.Fatal(r)
	}
	drainPackets(p)
	clock.Advance(time.Minute) // both notices and the 2-minute mark are due
	want := []string{"Server maintenance in 2 minutes. Please log out safely.", "First notice", "Second notice"}
	for _, message := range want {
		w.tickStaffOps(clock.Now())
		if got := panelText(t, p); got != message {
			t.Fatalf("got %q, want %q", got, message)
		}
		if p.Session.QueuedPacketsForTest() != 1 { // the matching [Staff] chat line only
			t.Fatal("more than one broadcast in a tick")
		}
		drainPackets(p)
	}
	w.tickStaffOps(clock.Now())
	if p.Session.QueuedPacketsForTest() != 0 || len(w.staffOps.notices) != 0 {
		t.Fatal("delivered notices were not removed")
	}
}

func TestLoginHistoryIsQueuedWithoutBlocking(t *testing.T) {
	w := inlineWorld(&World{loginHistory: loginHistoryWorker{queue: make(chan loginRecord, 1)}})
	w.recordLogin("Player", "198.51.100.4")
	before := metricLoginHistoryDropped.Value()
	w.recordLogin("Other", "198.51.100.5")
	settleWrites(w) // queue full: dropped, never blocks the World
	if got := <-w.loginHistory.queue; got.account != "Player" || got.clientIP != "198.51.100.4" {
		t.Fatal(got)
	}
	if metricLoginHistoryDropped.Value() != before+1 {
		t.Fatal("dropped record not counted")
	}
	(inlineWorld(&World{})).recordLogin("nobody", "") // stores without history: no-op
}

func TestStaffReceiptBudgetsArePerKindAndExpire(t *testing.T) {
	w, _, _ := handlerTestWorld(t)
	clock := newFakeClock(time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC))
	w.clock = clock
	allow := func() bool { return true }
	for i := range maxStaffReceiptsPerKind {
		cmd := control.NoticeCommand{Version: 1, OperationID: fmt.Sprintf("operation-%010d", i), Message: "spam", RepeatCount: 1}
		if r := w.scheduleNotice("operator", cmd, allow); r.Code != "ok" {
			t.Fatal(i, r.Code)
		}
	}
	extra := control.NoticeCommand{Version: 1, OperationID: "operation-extra-000", Message: "one more", RepeatCount: 1}
	if r := w.scheduleNotice("operator", extra, allow); r.Code != "operation_capacity" {
		t.Fatal("notice budget not enforced", r.Code)
	}
	w.staffOps.request = func(string) {}
	shutdown := control.ShutdownCommand{Version: 1, OperationID: "operation-shutdown1", Action: "schedule", Mode: control.ShutdownModeRestart, DelaySeconds: 600, Reason: "budget test"}
	if r := w.shutdownCommand("operator", shutdown, allow); r.Code != "ok" {
		t.Fatal("notices exhausted the shutdown budget", r.Code)
	}
	// A prompt retry of an old notice still replays instead of resending.
	first := control.NoticeCommand{Version: 1, OperationID: fmt.Sprintf("operation-%010d", 0), Message: "spam", RepeatCount: 1}
	if r := w.scheduleNotice("operator", first, allow); !r.Replayed {
		t.Fatal("young receipt evicted")
	}
	clock.Advance(staffReceiptTTL + time.Minute)
	extra.OperationID = "operation-extra-001"
	if r := w.scheduleNotice("operator", extra, allow); r.Code != "ok" || w.staffOps.receiptCount["notice"] != 1 || w.staffOps.receiptCount["shutdown"] != 1 {
		t.Fatal("expired receipts were not evicted", r.Code, w.staffOps.receiptCount)
	}
}

func TestStaffPublicSanctionAndNoticeRoutes(t *testing.T) {
	w, _, base := handlerTestWorld(t)
	if _, err := w.AccountSanctions(context.Background(), "player", 0); !errors.Is(err, control.ErrSanctionsUnavailable) {
		t.Fatalf("missing sanction backend returned %v", err)
	}
	backend := &sanctionTestStore{craftStore: base}
	w.store = backend
	if _, err := w.AccountSanctions(context.Background(), "", 0); err == nil {
		t.Fatal("invalid account key was accepted")
	}
	listErr := errors.New("sanction database unavailable")
	backend.listErr = listErr
	if _, err := w.AccountSanctions(context.Background(), "player", 0); !errors.Is(err, listErr) {
		t.Fatalf("sanction store error was lost: %v", err)
	}
	backend.listErr = nil

	w.commands = make(chan command, 1)
	stop := make(chan struct{})
	defer close(stop)
	go runStaffQueue(w, stop)

	view, err := w.AccountSanctions(context.Background(), "player", 0)
	if err != nil || view.Version != 1 || view.Account != "player" || view.AsOf.IsZero() || len(view.Sanctions) != 0 {
		t.Fatalf("sanctions view = %+v, err = %v", view, err)
	}
	notices, err := w.Notices(context.Background())
	if err != nil || notices.Version != 1 || notices.AsOf.IsZero() || len(notices.Notices) != 0 {
		t.Fatalf("initial notice view = %+v, err = %v", notices, err)
	}

	if _, err := w.ScheduleNotice(context.Background(), "operator", control.NoticeCommand{}, func() bool { return true }); err == nil {
		t.Fatal("invalid scheduled notice was accepted")
	}
	cmd := control.NoticeCommand{Version: 1, OperationID: "operation-0000001", Message: "Server event starts now!", RepeatCount: 1}
	result, err := w.ScheduleNotice(context.Background(), "operator", cmd, func() bool { return true })
	if err != nil || result.Code != "ok" || result.Delivered != 1 || len(result.View.Notices) != 0 {
		t.Fatalf("schedule notice result = %+v, err = %v", result, err)
	}

	w.staffOps.request = func(string) {}
	status, err := w.ShutdownStatus(context.Background())
	if err != nil || status.Version != 1 || !status.Available || status.Scheduled {
		t.Fatalf("initial shutdown status = %+v, err = %v", status, err)
	}
	shutdown := control.ShutdownCommand{Version: 1, OperationID: "operation-0000008", Action: "schedule",
		Mode: control.ShutdownModeRestart, DelaySeconds: 120, Reason: "public route test"}
	shutdownResult, err := w.ShutdownCommand(context.Background(), "operator", shutdown, func() bool { return true })
	if err != nil || shutdownResult.Code != "ok" || !shutdownResult.Status.Scheduled || shutdownResult.Status.Mode != control.ShutdownModeRestart {
		t.Fatalf("schedule shutdown result = %+v, err = %v", shutdownResult, err)
	}
	status, err = w.ShutdownStatus(context.Background())
	if err != nil || !status.Scheduled || status.SecondsRemaining <= 0 || status.SecondsRemaining > 120 {
		t.Fatalf("scheduled shutdown status = %+v, err = %v", status, err)
	}
	cancel := control.ShutdownCommand{Version: 1, OperationID: "operation-0000009", Action: "cancel", ExpectedRevision: shutdownResult.Status.Revision, Reason: "public route test"}
	shutdownResult, err = w.ShutdownCommand(context.Background(), "operator", cancel, func() bool { return true })
	if err != nil || shutdownResult.Code != "ok" || shutdownResult.Status.Scheduled {
		t.Fatalf("cancel shutdown result = %+v, err = %v", shutdownResult, err)
	}
}

func TestStaffWorldActivePage(t *testing.T) {
	w, _, base := handlerTestWorld(t)
	backend := &sanctionTestStore{craftStore: base}
	w.store = backend
	view, err := w.AccountSanctions(context.Background(), "player", 812)
	if err != nil || backend.activeBefore != 812 || view.Active == nil || view.Account != "player" {
		t.Fatal(view, err)
	}
}

// localMinute is the text of a minute of the fixture day in the game timezone.
func localMinute(hour, minute int) string {
	return time.Date(2026, 10, 21, hour, minute, 0, 0, time.UTC).Local().Format("2006-01-02 15:04")
}

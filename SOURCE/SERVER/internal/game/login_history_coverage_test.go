package game

import (
	"context"
	"errors"
	"testing"
	"time"
)

type loginHistoryCoverageCall struct {
	account  string
	clientIP string
	channel  int
	active   bool
	failed   bool
}

type loginHistoryCoverageStore struct {
	*craftStore
	calls chan loginHistoryCoverageCall
}

func (s *loginHistoryCoverageStore) RecordAccountLogin(ctx context.Context, account, clientIP string, channel int) error {
	failed := account == "failing-account"
	s.calls <- loginHistoryCoverageCall{account: account, clientIP: clientIP, channel: channel,
		active: ctx.Err() == nil, failed: failed}
	if failed {
		return errors.New("injected login-history write failure")
	}
	return nil
}

func TestStartLoginHistorySkipsUnsupportedStoresAndRecordsOnConfiguredChannel(t *testing.T) {
	unsupported := inlineWorld(&World{store: &craftStore{}})
	unsupported.startLoginHistory()
	if unsupported.loginHistory.queue != nil {
		t.Fatal("unsupported store started a login-history worker")
	}

	for _, channelID := range []byte{0, 4} {
		t.Run(map[bool]string{true: "default channel", false: "configured channel"}[channelID == 0], func(t *testing.T) {
			backend := &loginHistoryCoverageStore{craftStore: &craftStore{}, calls: make(chan loginHistoryCoverageCall, 2)}
			w := inlineWorld(&World{store: backend})
			w.operational.ChannelID = channelID
			w.startLoginHistory()
			if w.loginHistory.queue == nil {
				t.Fatal("supported store did not start login-history recording")
			}
			w.recordLogin("failing-account", "198.51.100.10")
			w.recordLogin("normal-account", "198.51.100.11")
			w.loginHistory.startDrain(loginHistoryDrainTimeout)
			t.Cleanup(w.loginHistory.abort)

			wantChannel := int(channelID)
			if wantChannel == 0 {
				wantChannel = 1
			}
			seen := map[string]loginHistoryCoverageCall{}
			for range 2 {
				select {
				case call := <-backend.calls:
					seen[call.account] = call
				case <-time.After(10 * time.Second):
					t.Fatal("login-history worker did not persist queued records")
				}
			}
			if failing := seen["failing-account"]; failing.account == "" || !failing.active || !failing.failed ||
				failing.clientIP != "198.51.100.10" || failing.channel != wantChannel {
				t.Fatalf("failed login record = %+v, want channel %d", failing, wantChannel)
			}
			if normal := seen["normal-account"]; normal.account == "" || !normal.active || normal.failed ||
				normal.clientIP != "198.51.100.11" || normal.channel != wantChannel {
				t.Fatalf("normal login record = %+v, want channel %d", normal, wantChannel)
			}
		})
	}
}

func TestWorldShutdownDrainsLoginHistoryBeforeReply(t *testing.T) {
	w, st := newShutdownWorld()
	backend := &loginHistoryCoverageStore{craftStore: &st.craftStore, calls: make(chan loginHistoryCoverageCall, 2)}
	w.store = backend
	w.startLoginHistory()
	workerDone := w.loginHistory.done
	w.recordLogin("first", "198.51.100.10")
	w.recordLogin("second", "198.51.100.11")

	stop, loopDone := make(chan struct{}), make(chan struct{})
	go func() { defer close(loopDone); w.run(nil, stop); settleWrites(w) }()
	t.Cleanup(func() { close(stop); <-loopDone })
	for range 2 {
		if !w.Shutdown(5 * time.Second) {
			t.Fatal("world shutdown did not complete")
		}
	}
	select {
	case <-workerDone:
	default:
		t.Fatal("world shutdown returned before the login history worker closed")
	}
	for _, want := range []string{"first", "second"} {
		select {
		case call := <-backend.calls:
			if call.account != want || !call.active {
				t.Fatalf("login record = %+v, want active %q", call, want)
			}
		default:
			t.Fatalf("world shutdown lost login record %q", want)
		}
	}
}

type stalledLoginHistoryStore struct {
	*loginHistoryCoverageStore
}

func (s *stalledLoginHistoryStore) RecordAccountLogin(ctx context.Context, account, clientIP string, channel int) error {
	if err := s.loginHistoryCoverageStore.RecordAccountLogin(ctx, account, clientIP, channel); err != nil {
		return err
	}
	if account == "stalled" {
		<-ctx.Done()
		return ctx.Err()
	}
	return nil
}

func TestChannelClusterShutdownCancelsStalledLoginHistoryAndCountsDrops(t *testing.T) {
	backend := &stalledLoginHistoryStore{&loginHistoryCoverageStore{craftStore: &craftStore{},
		calls: make(chan loginHistoryCoverageCall, 4)}}
	cluster, err := NewChannelCluster(backend)
	if err != nil {
		t.Fatal(err)
	}
	var workerDone []<-chan struct{}
	for _, id := range []byte{1, 2} {
		w, _ := newShutdownWorld()
		w.channel, w.operational.ChannelID, w.store = id, id, backend
		if err := cluster.attach(w); err != nil {
			t.Fatal(err)
		}
		w.startLoginHistory()
		workerDone = append(workerDone, w.loginHistory.done)
	}
	droppedBefore := metricLoginHistoryShutdownDropped.Value()
	cluster.worlds[0].recordLogin("stalled", "198.51.100.10")
	cluster.worlds[0].recordLogin("queued", "198.51.100.11")
	cluster.worlds[1].recordLogin("other-channel", "198.51.100.12")

	stop, loopDone := make(chan struct{}), make(chan struct{})
	go func() { defer close(loopDone); cluster.run(nil, stop) }()
	t.Cleanup(func() { close(stop); <-loopDone })
	if !cluster.Shutdown(5 * time.Second) {
		t.Fatal("cluster shutdown did not complete after cancelling the stalled history write")
	}
	for i, done := range workerDone {
		select {
		case <-done:
		default:
			t.Fatalf("channel %d still has a login history worker", i+1)
		}
	}
	close(backend.calls)
	seen := map[string]int{}
	for call := range backend.calls {
		seen[call.account] = call.channel
	}
	if len(seen) != 2 || seen["stalled"] != 1 || seen["other-channel"] != 2 {
		t.Fatalf("history write attempts = %v, want stalled on channel 1 and success on channel 2", seen)
	}
	if dropped := metricLoginHistoryShutdownDropped.Value() - droppedBefore; dropped != 2 {
		t.Fatalf("shutdown dropped %d records, want 2", dropped)
	}
}

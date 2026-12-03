package game

import (
	"context"
	"expvar"
	"log"
	"time"
)

// MODERNIZACAO_COMPATIVEL: admitted logins are recorded for the staff account
// page. The World only enqueues a record; one goroutine writes it, so login
// latency and the tick never wait for PostgreSQL.

const (
	loginHistoryQueue        = 256
	loginHistoryWriteTimeout = 3 * time.Second
	loginHistoryDrainTimeout = 2 * time.Second
)

var (
	metricLoginHistoryDropped         = expvar.NewInt("world_login_history_dropped_total")
	metricLoginHistoryShutdownDropped = expvar.NewInt("world_login_history_shutdown_dropped_total")
)

// The World actor owns the queue and the transition to draining.
type loginHistoryWorker struct {
	queue  chan loginRecord
	done   <-chan struct{}
	cancel context.CancelFunc
	timer  *time.Timer
}

type loginRecord struct {
	account  string
	clientIP string
}

type loginHistoryStore interface {
	RecordAccountLogin(context.Context, string, string, int) error
}

// startLoginHistory runs only for stores that keep login history.
func (w *World) startLoginHistory() {
	backend, ok := w.store.(loginHistoryStore)
	if !ok {
		return
	}
	queue := make(chan loginRecord, loginHistoryQueue)
	done := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	w.loginHistory = loginHistoryWorker{queue: queue, done: done, cancel: cancel}
	channel := int(w.operational.ChannelID)
	if channel == 0 {
		channel = 1
	}
	cluster := w.cluster
	go func() {
		defer func() {
			cancel()
			close(done)
			if cluster != nil {
				cluster.notify()
			}
		}()
		dropped := 0
		for record := range queue {
			if ctx.Err() != nil {
				dropped++
				continue
			}
			writeCtx, cancelWrite := context.WithTimeout(ctx, loginHistoryWriteTimeout)
			err := backend.RecordAccountLogin(writeCtx, record.account, record.clientIP, channel)
			cancelWrite()
			if err != nil && ctx.Err() != nil {
				dropped++
			} else if err != nil {
				log.Printf("login history account=%q: %v", record.account, err)
			}
		}
		if dropped != 0 {
			metricLoginHistoryShutdownDropped.Add(int64(dropped))
			log.Printf("login history channel=%d: %d record(s) dropped during shutdown", channel, dropped)
		}
	}()
}

func (h *loginHistoryWorker) startDrain(timeout time.Duration) {
	if h.queue != nil {
		close(h.queue)
		h.queue = nil
		h.timer = time.AfterFunc(timeout, h.cancel)
	}
}

func (h *loginHistoryWorker) drained() bool {
	if h.done == nil {
		return true
	}
	select {
	case <-h.done:
		h.timer.Stop()
		*h = loginHistoryWorker{}
		return true
	default:
		return false
	}
}

func (h *loginHistoryWorker) abort() {
	if h.cancel == nil {
		return
	}
	h.cancel()
	if h.queue != nil {
		close(h.queue)
		h.queue = nil
	}
	if h.timer != nil {
		h.timer.Stop()
	}
}

// recordLogin runs on the World goroutine and never blocks.
func (w *World) recordLogin(account, clientIP string) {
	if w.loginHistory.queue == nil {
		return
	}
	select {
	case w.loginHistory.queue <- loginRecord{account: account, clientIP: clientIP}:
	default:
		metricLoginHistoryDropped.Add(1)
	}
}

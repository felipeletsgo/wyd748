package main

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"wydgo/internal/store"
)

const capacityEpoch = 1700000000

type observation struct {
	count, limit int
	stamp        int64
}
type channelFeed struct {
	mu    sync.Mutex
	slots [10]observation
}

func (f *channelFeed) put(id int, o observation, now time.Time) {
	age := now.Unix() - capacityEpoch - o.stamp
	if id < 1 || id >= len(f.slots) || o.count < 0 || o.limit < 1 || o.limit > 10000 || o.count > o.limit || age < 0 || age >= 15 {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.slots[id].stamp <= o.stamp {
		f.slots[id] = o
	}
}

func (f *channelFeed) receive(peers []byte, s string, now time.Time) {
	var id byte
	var o observation
	var extra string
	if n, _ := fmt.Sscan(s, &id, &o.count, &o.limit, &o.stamp, &extra); n == 4 && slices.Contains(peers, id) {
		f.put(int(id), o, now)
	}
}

func (f *channelFeed) sample(ctx context.Context, id int, read func() (int, int), db *store.PostgresStore, shared bool) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		count, limit := read()
		now := time.Now()
		o := observation{count, limit, now.Unix() - capacityEpoch}
		f.put(id, o, now)
		if shared && db != nil {
			send, cancel := context.WithTimeout(ctx, time.Second)
			_ = db.PublishChannelCapacity(send, fmt.Sprint(id, " ", count, " ", limit, " ", o.stamp))
			cancel()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (f *channelFeed) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var slots [10]observation
	if f != nil {
		f.mu.Lock()
		slots = f.slots
		f.mu.Unlock()
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintln(w, -101)
	now := time.Now().Unix() - capacityEpoch
	for _, o := range slots[1:] {
		if o.limit == 0 || now < o.stamp || now-o.stamp >= 15 {
			fmt.Fprintln(w, -1, 0, 0)
			continue
		}
		fmt.Fprintln(w, o.count, o.limit, o.stamp)
	}
}

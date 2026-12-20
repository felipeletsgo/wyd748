package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestChannelCapacityFeed(t *testing.T) {
	f := &channelFeed{}
	now := time.Now()
	stamp := now.Unix() - capacityEpoch
	f.put(1, observation{0, 400, stamp}, now)
	remote := func(payload string) { f.receive([]byte{2, 3, 4}, payload, now) }
	remote(fmt.Sprintf("2 700 700 %d", stamp))
	for _, bad := range []string{"1 99 400", "2 701 700", "2 -1 700", "2 4 0", "3 0 10001", "bad", "4 0 5 1"} {
		remote(fmt.Sprintf("%s %d", bad, stamp))
	}
	remote(fmt.Sprintf("2 699 700 %d", stamp-1))
	remote(fmt.Sprintf("3 0 700 %d", stamp-15))
	remote(fmt.Sprintf("4 0 700 %d", stamp+1))
	f.put(5, observation{701, 800, stamp}, now)
	f.put(6, observation{699, 700, stamp}, now)
	f.put(7, observation{400, 400, stamp - 20}, now.Add(-20*time.Second))
	w := httptest.NewRecorder()
	f.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/channel-status", nil))
	want := fmt.Sprintf("-101\n0 400 %[1]d\n700 700 %[1]d\n-1 0 0\n-1 0 0\n701 800 %[1]d\n699 700 %[1]d\n", stamp) + strings.Repeat("-1 0 0\n", 3)
	if w.Body.String() != want || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected feed %q", w.Body.String())
	}
}

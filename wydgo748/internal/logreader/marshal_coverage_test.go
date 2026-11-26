package logreader

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestServerSkipsUnencodableEntryAndClientHandlesRequestEncodeFailure(t *testing.T) {
	journal := &fakeJournal{
		entries: []Entry{
			{Cursor: "bad-time", Time: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC), Priority: 6, Message: "unmarshalable year"},
			{Cursor: "good-time", Time: time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC), Priority: 6, Message: "kept entry"},
		},
	}
	client := serveTest(t, &Server{
		Journal:   journal,
		Authorize: func(net.Conn) error { return nil },
	})

	resp, err := client.Do(context.Background(), validRequest())
	if err != nil || resp.Error != "" || len(resp.Entries) != 1 || resp.Entries[0].Cursor != "good-time" {
		t.Fatalf("Server.logs response = %+v, err = %v", resp, err)
	}

	unencodableReq := Request{
		Version:  1,
		Kind:     KindLogs,
		Source:   "game",
		Since:    time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC),
		Priority: 6,
		Limit:    10,
	}
	if _, err := client.Do(context.Background(), unencodableReq); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Client.Do with unencodable Since = %v, want ErrUnavailable", err)
	}
}

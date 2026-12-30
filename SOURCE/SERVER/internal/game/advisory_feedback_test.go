package game

import (
	"bytes"
	"encoding/binary"
	"expvar"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/lang"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestWhisperFeedbackQueueLifetime(t *testing.T) {
	p, s := networkedTestPlayer(1, "Source", 2100, 2100)
	w := worldWithNetworkedPlayers(p)
	w.commands = make(chan command, 1)
	metric := func() int64 {
		if v, ok := metricChannelOutbox.Get("whisper_feedback_omitted").(*expvar.Int); ok {
			return v.Value()
		}
		return 0
	}
	start := metric()
	send := func() {
		done := make(chan struct{})
		go func() { w.queueWhisperFeedback(s, p, "Source", "_NN_Not_Connected"); settleWrites(w); close(done) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("feedback worker blocked")
		}
	}
	send()
	send()
	(<-w.commands).apply()
	packets := readPvPTestPackets(t, p)
	if len(packets) != 1 || !bytes.Equal(packets[0][12:], wire.MessagePanel(w.msgFor(p, "_NN_Not_Connected"))[12:]) {
		t.Fatal("offline notice")
	}
	send()
	s.Close()
	send()
	(<-w.commands).apply()
	send()
	if len(w.commands) != 0 || metric()-start != 4 {
		t.Fatalf("omissions %d", metric()-start)
	}
}

func TestCrystalRecoveryLabels(t *testing.T) {
	catalog, err := lang.Load("../../data/content/language")
	if err != nil {
		t.Fatal(err)
	}
	for locale, expected := range map[lang.Language][]string{lang.English: {"Large Crystal", "Medium Crystal", "Small Crystal"}, lang.Portuguese: {"Cristal Grande", "Cristal M\xe9dio", "Cristal Pequeno"}} {
		for n, role := range []crystalPhase{crystalLarge, crystalMedium, crystalSmall} {
			p, s := networkedTestPlayer(1, "Observer", 2100, 2100)
			w := worldWithNetworkedPlayers(p)
			w.language, w.messages = locale, catalog
			m := &Mob{ID: 1000, X: 2102, Y: 2100, crystalRole: role, Def: testNPCDef(model.Score{MaxHP: 100, CurHP: 100})}
			w.registerMobSpatial(m)
			w.showMob(p, m)
			req := make([]byte, 16)
			binary.LittleEndian.PutUint16(req[12:], m.ID)
			w.onREQMobByID(s, req)
			frames := readPvPTestPackets(t, p)
			if len(frames) != 2 {
				t.Fatalf("frames %d", len(frames))
			}
			for _, frame := range frames {
				if wire.ParseHeader(frame).Type != wire.OpCreateMob || string(bytes.TrimRight(frame[18:34], "\x00")) != expected[n] {
					t.Fatalf("locale %d tier %d label %q", locale, n, frame[18:34])
				}
			}
		}
	}
}

func TestPortalArrivalMatchesClient(t *testing.T) {
	catalog, err := lang.Load("../../data/content/language")
	if err != nil {
		t.Fatal(err)
	}
	routes, err := data.LoadTeleports("../../data/world/teleports.ini")
	if err != nil || len(routes) != 41 {
		t.Fatalf("routes %d %v", len(routes), err)
	}
	header, err := os.ReadFile("../../../CLIENT/TMProject748/internal/application/PortalRoutes.h")
	if err != nil {
		t.Fatal(err)
	}
	p, _ := networkedTestPlayer(1, "Traveler", 2100, 2100)
	w := worldWithNetworkedPlayers(p)
	w.messages = catalog
	for _, r := range routes {
		en, pt := lang.PortalDestination(r.Name, lang.English), lang.PortalDestination(r.Name, lang.Portuguese)
		row := fmt.Sprintf("{ %d, %d, %d, %q, %q,", r.SourceX&^3, r.SourceY&^3, r.Price, en, pt)
		if en == "" || pt == "" || !bytes.Contains(header, []byte(row)) {
			t.Fatal(row)
		}
		for locale, want := range map[lang.Language]string{lang.English: "You arrived at " + en + ".", lang.Portuguese: "Voc\xea chegou a " + pt + "."} {
			w.language = locale
			w.sendPortalArrival(p, r)
			frames := readPvPTestPackets(t, p)
			if len(frames) != 1 || string(bytes.TrimRight(frames[0][12:], "\x00")) != want || strings.Contains(want, "server-only") {
				t.Fatalf("%s: %q", r.Name, frames)
			}
		}
	}
}

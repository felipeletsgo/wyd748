package webadmin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/staffcontent"
)

type testWorldReads struct {
	calls       int
	err         error
	instanceErr error
}

func (r *testWorldReads) MapSnapshot(_ context.Context, x, y uint16, radius int) (control.MapSnapshot, error) {
	r.calls++
	if r.err != nil {
		return control.MapSnapshot{}, r.err
	}
	return control.MapSnapshot{Version: 1, X: x, Y: y, Radius: radius, Players: []control.MapPlayer{}, Mobs: []control.MapMob{}}, nil
}

func (r *testWorldReads) Instances(context.Context) (control.InstancesView, error) {
	r.calls++
	return control.InstancesView{Version: 1, Instances: []control.InstanceStatus{}}, r.instanceErr
}

type testNotes struct {
	added   []control.AccountNoteCommand
	listErr error
	addErr  error
}

func (n *testNotes) ListAccountNotes(context.Context, string, int) ([]control.AccountNote, time.Time, error) {
	if n.listErr != nil {
		return nil, time.Time{}, n.listErr
	}
	return []control.AccountNote{}, time.Now(), nil
}

func (n *testNotes) AddAccountNote(_ context.Context, _ string, actor string, cmd control.AccountNoteCommand) (control.AccountNote, error) {
	if n.addErr != nil {
		return control.AccountNote{}, n.addErr
	}
	n.added = append(n.added, cmd)
	return control.AccountNote{ID: 5, Actor: actor, Body: cmd.Body, BugRefs: cmd.BugRefs}, nil
}

func stage3Handler(t *testing.T) (*Handler, map[string]Staff) {
	h, entries, _, _ := newTestHandler(t)
	catalog := model.Catalog{Items: map[uint16]model.ItemDef{400: {Index: 400, Name: "Small_Potion"}}}
	h.cfg.Content = staffcontent.Build([]model.NPCDef{{Name: "Wolf", Tipo: model.TipoMonstro, Carry: []model.Item{{Index: 400}}}},
		nil, catalog, model.QuestFile{}, model.QuestZoneFile{}, [model.MaxCarry]int{}, 100, nil, time.Now())
	h.cfg.Zones = staffcontent.NewZones(model.TerrainMap{}, []model.Teleport{{SourceX: 100, SourceY: 100, DestX: 1, DestY: 2, Name: "Gate"}},
		model.QuestZoneFile{}, model.VolatileCatalog{})
	return h, entries
}

func TestContentAndZoneEndpoints(t *testing.T) {
	h, entries := stage3Handler(t)
	entries["operator"] = Staff{Capabilities: []string{StatusCapability}}
	cookie, _, _ := loginTest(t, h)
	if r := request(h, "GET", "/api/v1/staff/content/search?q=potion", "", cookie, ""); r.Code != 200 || !strings.Contains(r.Body.String(), `"Small Potion"`) {
		t.Fatal(r.Code, r.Body.String())
	}
	for _, query := range []string{
		"q=" + strings.Repeat("a", 49),
		"q=%00",
	} {
		if r := request(h, "GET", "/api/v1/staff/content/search?"+query, "", cookie, ""); r.Code != 400 || !strings.Contains(r.Body.String(), "invalid_query") {
			t.Fatalf("accepted invalid content search %q: %d %s", query, r.Code, r.Body.String())
		}
	}
	if r := request(h, "GET", "/api/v1/staff/content/items/400", "", cookie, ""); r.Code != 200 || !strings.Contains(r.Body.String(), `"mob":"Wolf"`) {
		t.Fatal(r.Code, r.Body.String())
	}
	if r := request(h, "GET", "/api/v1/staff/content/mobs/Wolf", "", cookie, ""); r.Code != 200 || !strings.Contains(r.Body.String(), `"name":"Wolf"`) {
		t.Fatal(r.Code, r.Body.String())
	}
	for _, path := range []string{"/api/v1/staff/content/items/9999", "/api/v1/staff/content/items/x", "/api/v1/staff/content/mobs/Nobody",
		"/api/v1/staff/content/mobs/" + strings.Repeat("x", 65)} {
		if r := request(h, "GET", path, "", cookie, ""); r.Code != 404 {
			t.Fatal(path, r.Code)
		}
	}
	if r := request(h, "GET", "/api/v1/staff/world/zone?x=101&y=102", "", cookie, ""); r.Code != 200 || !strings.Contains(r.Body.String(), `"name":"Gate"`) {
		t.Fatal(r.Code, r.Body.String())
	}
	if r := request(h, "GET", "/api/v1/staff/world/zone?x=5000&y=1", "", cookie, ""); r.Code != 400 {
		t.Fatal(r.Code)
	}
	if r := request(h, "GET", "/api/v1/staff/world/terrain", "", cookie, ""); r.Code != 200 || r.Header().Get("Content-Type") != "image/png" || !strings.HasPrefix(r.Body.String(), "\x89PNG") {
		t.Fatal(r.Code, r.Header().Get("Content-Type"))
	}
	if r := request(h, "GET", "/api/v1/staff/content/issues", "", cookie, ""); r.Code != 200 {
		t.Fatal(r.Code)
	}
	h.cfg.Content = nil
	if r := request(h, "GET", "/api/v1/staff/content/items/400", "", cookie, ""); r.Code != 503 || !strings.Contains(r.Body.String(), "content_unavailable") {
		t.Fatalf("unavailable content item status=%d body=%s", r.Code, r.Body.String())
	}
	if r := request(h, "GET", "/api/v1/staff/content/mobs/Wolf", "", cookie, ""); r.Code != 503 || !strings.Contains(r.Body.String(), "content_unavailable") {
		t.Fatalf("unavailable mob index status=%d body=%s", r.Code, r.Body.String())
	}
	if r := request(h, "GET", "/api/v1/staff/content/search?q=potion", "", cookie, ""); r.Code != 503 || !strings.Contains(r.Body.String(), "content_unavailable") {
		t.Fatalf("unavailable content index status=%d body=%s", r.Code, r.Body.String())
	}
	if r := request(h, "GET", "/api/v1/staff/content/issues", "", cookie, ""); r.Code != 503 || !strings.Contains(r.Body.String(), "content_unavailable") {
		t.Fatalf("unavailable content issues status=%d body=%s", r.Code, r.Body.String())
	}
}

func TestZoneEndpointUsesServerPortalSelection(t *testing.T) {
	h, entries := stage3Handler(t)
	entries["operator"] = Staff{Capabilities: []string{StatusCapability}}
	cookie, _, _ := loginTest(t, h)
	portals, err := data.LoadTeleports("../../data/world/teleports.ini")
	if err != nil {
		t.Fatal(err)
	}
	portals = append(portals, model.Teleport{SourceX: 1050, SourceY: 1717, DestX: 2200, DestY: 2201, Name: "Neighbor"})
	h.cfg.Zones = staffcontent.NewZones(model.TerrainMap{}, portals, model.QuestZoneFile{}, model.VolatileCatalog{})
	noatum := staffcontent.ZoneTeleport{Name: "Noatum to Azran", DestX: 2481, DestY: 1717, Price: 700}
	neighbor := staffcontent.ZoneTeleport{Name: "Neighbor", DestX: 2200, DestY: 2201}
	for _, tc := range []struct {
		name string
		x, y uint16
		want staffcontent.ZoneTeleport
	}{
		{"configured source", 1044, 1717, noatum},
		{"aligned block edge", 1044, 1716, noatum},
		{"diagonal margin", 1043, 1715, noatum},
		{"neighbor exact before margin", 1048, 1717, neighbor},
		{"outside margin", 1043, 1714, staffcontent.ZoneTeleport{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := fmt.Sprintf("/api/v1/staff/world/zone?x=%d&y=%d", tc.x, tc.y)
			response := request(h, "GET", path, "", cookie, "")
			if response.Code != 200 {
				t.Fatalf("zone status=%d body=%s", response.Code, response.Body.String())
			}
			var zone staffcontent.ZoneInfo
			if err := json.Unmarshal(response.Body.Bytes(), &zone); err != nil {
				t.Fatal(err)
			}
			if tc.want.Name == "" {
				if zone.Teleports == nil || len(zone.Teleports) != 0 {
					t.Fatalf("teleports = %+v, want an empty list", zone.Teleports)
				}
			} else if len(zone.Teleports) != 1 || zone.Teleports[0] != tc.want {
				t.Fatalf("teleports = %+v, want %v", zone.Teleports, tc.want)
			}
		})
	}
}

func TestTerrainRequiresStatusCapability(t *testing.T) {
	h, entries := stage3Handler(t)
	entries["operator"] = Staff{Capabilities: []string{PlayersCapability}}
	cookie, _, _ := loginTest(t, h)
	response := request(h, "GET", "/api/v1/staff/world/terrain", "", cookie, "")
	if response.Code != 403 || response.Header().Get("Content-Type") == "image/png" {
		t.Fatalf("terrain was served without status capability: status=%d content-type=%q", response.Code, response.Header().Get("Content-Type"))
	}
}

func TestMapAndInstancesAreOptionalBoundedReads(t *testing.T) {
	h, entries := stage3Handler(t)
	reads := &testWorldReads{}
	h.cfg.WorldReads = reads
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, PlayersCapability}}
	cookie, _, _ := loginTest(t, h)
	if r := request(h, "GET", "/api/v1/staff/world/map?x=1&y=1&radius=129", "", cookie, ""); r.Code != 400 || reads.calls != 0 {
		t.Fatal(r.Code)
	}
	beforeInstances := reads.calls
	if r := request(h, "GET", "/api/v1/staff/world/instances", "", cookie, ""); r.Code != 200 || reads.calls != beforeInstances+1 || !strings.Contains(r.Body.String(), `"version":1`) {
		t.Fatal("instance view did not return", r.Code, r.Body.String())
	}
	reads.instanceErr = control.ErrBusy
	if r := request(h, "GET", "/api/v1/staff/world/instances", "", cookie, ""); r.Code != 429 || !strings.Contains(r.Body.String(), "control_busy") {
		t.Fatal("instance read error was not reported", r.Code, r.Body.String())
	}
	reads.instanceErr = nil
	// Reads the World did not serve do not consume the quota.
	reads.err = control.ErrBusy
	for i := range 20 {
		if r := request(h, "GET", "/api/v1/staff/world/map?x=1&y=1&radius=32", "", cookie, ""); r.Code != 429 || !strings.Contains(r.Body.String(), "control_busy") {
			t.Fatal(i, r.Code, r.Body.String())
		}
	}
	reads.err = nil
	for i := range 12 {
		if r := request(h, "GET", "/api/v1/staff/world/map?x=1&y=1&radius=32", "", cookie, ""); r.Code != 200 {
			t.Fatal(i, r.Code)
		}
	}
	if r := request(h, "GET", "/api/v1/staff/world/map?x=1&y=1&radius=32", "", cookie, ""); r.Code != 429 {
		t.Fatal("map reads not limited", r.Code)
	}
	feed := &metricsFeed{reading: control.RuntimeReading{At: time.Now().UTC()}}
	h.cfg.Metrics = feed.read
	h.startMetricsSampler()
	defer h.Close()
	feed.advance(6, 10)
	h.sampler.observe(feed.reading)
	before := reads.calls
	if r := request(h, "GET", "/api/v1/staff/world/instances", "", cookie, ""); r.Code != 503 || reads.calls != before {
		t.Fatal("instances read under load", r.Code)
	}
	if r := request(h, "GET", "/api/v1/staff/world/map?x=1&y=1&radius=32", "", cookie, ""); r.Code != 503 || reads.calls != before {
		t.Fatal("map read under load", r.Code)
	}
}

func TestWorldReadRoutesRejectMissingSourcesAndBadCoordinates(t *testing.T) {
	h, entries := stage3Handler(t)
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, PlayersCapability}}
	cookie, _, _ := loginTest(t, h)

	h.cfg.Zones = nil
	if response := request(h, "GET", "/api/v1/staff/world/zone?x=1&y=1", "", cookie, ""); response.Code != 503 || !strings.Contains(response.Body.String(), "content_unavailable") {
		t.Fatalf("zone source missing: %d %s", response.Code, response.Body.String())
	}
	if response := request(h, "GET", "/api/v1/staff/world/terrain", "", cookie, ""); response.Code != 503 || !strings.Contains(response.Body.String(), "content_unavailable") {
		t.Fatalf("terrain source missing: %d %s", response.Code, response.Body.String())
	}

	h.cfg.WorldReads = &testWorldReads{}
	if response := request(h, "GET", "/api/v1/staff/world/map?x=invalid&y=1&radius=2", "", cookie, ""); response.Code != 400 || !strings.Contains(response.Body.String(), "invalid_query") {
		t.Fatalf("invalid map coordinate: %d %s", response.Code, response.Body.String())
	}
	h.cfg.WorldReads = nil
	if response := request(h, "GET", "/api/v1/staff/world/map?x=1&y=1&radius=2", "", cookie, ""); response.Code != 503 || !strings.Contains(response.Body.String(), "world_unavailable") {
		t.Fatalf("map source missing: %d %s", response.Code, response.Body.String())
	}
	if response := request(h, "GET", "/api/v1/staff/world/instances", "", cookie, ""); response.Code != 503 || !strings.Contains(response.Body.String(), "world_unavailable") {
		t.Fatalf("instance source missing: %d %s", response.Code, response.Body.String())
	}
}

func TestCaseNotesNeedModerationToWrite(t *testing.T) {
	h, entries := stage3Handler(t)
	notes := &testNotes{}
	h.cfg.Notes = notes
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, PlayersCapability}}
	cookie, session, _ := loginTest(t, h)
	body := `{"version":1,"body":"Reported item loss, checked logs","bugRefs":["BUG-004"]}`
	if r := request(h, "GET", "/api/v1/staff/accounts/fixture/notes", "", cookie, ""); r.Code != 200 {
		t.Fatal(r.Code)
	}
	if r := request(h, "POST", "/api/v1/staff/accounts/fixture/notes", body, cookie, session.CSRF); r.Code != 403 || len(notes.added) != 0 {
		t.Fatal("note written without moderation permission", r.Code)
	}
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, PlayersCapability, control.MuteCapability}}
	cookie, session, _ = loginTest(t, h)
	for _, bad := range []string{`{"version":1,"body":"ok","bugRefs":[]}`, `{"version":1,"body":"valid note","bugRefs":["BUG-4"]}`,
		`{"version":1,"body":"valid\u0007note","bugRefs":[]}`} {
		if r := request(h, "POST", "/api/v1/staff/accounts/fixture/notes", bad, cookie, session.CSRF); r.Code != 400 {
			t.Fatal("accepted", bad, r.Code)
		}
	}
	if r := request(h, "POST", "/api/v1/staff/accounts/fixture/notes", body, cookie, session.CSRF); r.Code != 200 || len(notes.added) != 1 {
		t.Fatal(r.Code, r.Body.String())
	}
	// A revocation while the body is read is honored at the write.
	revoking := &revokeOnRead{body: strings.NewReader(body), revoke: func() {
		entries["operator"] = Staff{Capabilities: []string{StatusCapability, PlayersCapability}}
	}}
	r := httptest.NewRequest("POST", "https://admin.test/api/v1/staff/accounts/fixture/notes", revoking)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Origin", "https://admin.test")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-CSRF-Token", session.CSRF)
	r.AddCookie(cookie)
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, r)
	if recorder.Code != 403 || len(notes.added) != 1 {
		t.Fatal("note written after revocation", recorder.Code, recorder.Body.String())
	}
}

func TestAccountNotesHideBackendFailures(t *testing.T) {
	h, entries := stage3Handler(t)
	h.cfg.Notes = &testNotes{
		listErr: errors.New("private notes read detail"),
		addErr:  errors.New("private notes write detail"),
	}
	entries["operator"] = Staff{Capabilities: []string{
		StatusCapability, PlayersCapability, control.MuteCapability,
	}}
	cookie, session, _ := loginTest(t, h)
	if response := request(h, "GET", "/api/v1/staff/accounts/fixture/notes", "", cookie, ""); response.Code != 503 || !strings.Contains(response.Body.String(), "history_unavailable") ||
		strings.Contains(response.Body.String(), "private ") {
		t.Fatalf("notes read leaked its backend failure: status=%d body=%s", response.Code, response.Body.String())
	}
	body := `{"version":1,"body":"Checked report and preserved evidence","bugRefs":["BUG-004"]}`
	response := request(h, "POST", "/api/v1/staff/accounts/fixture/notes", body, cookie, session.CSRF)
	if response.Code != 503 || !strings.Contains(response.Body.String(), "history_unavailable") ||
		strings.Contains(response.Body.String(), "private ") {
		t.Fatalf("notes write leaked its backend failure: status=%d body=%s", response.Code, response.Body.String())
	}
}

type missingAccountNoteError struct{}

func (missingAccountNoteError) Error() string { return "account missing" }
func (missingAccountNoteError) Is(target error) bool {
	return target.Error() == "store: account does not exist"
}

func TestAccountNotesRejectUnavailableInvalidAndUnknownTargets(t *testing.T) {
	h, entries := stage3Handler(t)
	entries["operator"] = Staff{Capabilities: []string{StatusCapability, PlayersCapability, control.MuteCapability}}
	cookie, session, _ := loginTest(t, h)

	if response := request(h, "GET", "/api/v1/staff/accounts/fixture/notes", "", cookie, ""); response.Code != 503 || !strings.Contains(response.Body.String(), "history_unavailable") {
		t.Fatalf("missing notes store: %d %s", response.Code, response.Body.String())
	}
	h.cfg.Notes = &testNotes{}
	if response := request(h, "GET", "/api/v1/staff/accounts/bad_name/notes", "", cookie, ""); response.Code != 400 || !strings.Contains(response.Body.String(), "invalid_account") {
		t.Fatalf("invalid account path: %d %s", response.Code, response.Body.String())
	}

	notes := &testNotes{addErr: missingAccountNoteError{}}
	h.cfg.Notes = notes
	path := "/api/v1/staff/accounts/fixture/notes"
	if response := request(h, "POST", path, `{"version":`, cookie, session.CSRF); response.Code != 400 || !strings.Contains(response.Body.String(), "invalid_command") {
		t.Fatalf("malformed note command: %d %s", response.Code, response.Body.String())
	}
	body := `{"version":1,"body":"Account was not found","bugRefs":["BUG-004"]}`
	if response := request(h, "POST", path, body, cookie, session.CSRF); response.Code != 404 || !strings.Contains(response.Body.String(), "unknown_account") {
		t.Fatalf("unknown note account: %d %s", response.Code, response.Body.String())
	}
}

type revokeOnRead struct {
	body   io.Reader
	revoke func()
	done   bool
}

func (r *revokeOnRead) Read(p []byte) (int, error) {
	if !r.done {
		r.done = true
		r.revoke()
	}
	return r.body.Read(p)
}

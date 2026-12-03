package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/control"
	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

type npcProcessRequest struct {
	Channel     uint8
	Edit        *control.NPCDefinitionCommand
	Deny        bool
	Readiness   bool
	Maintenance *bool
}

type npcProcessReply struct {
	Catalog control.NPCDefinitionCatalogView
	Result  control.NPCDefinitionResult
	Error   string
}

func TestNPCDefinitionProcessWorker(t *testing.T) {
	channel := uint8(1)
	switch os.Getenv("WYD_NPC_PROCESS_CHANNEL") {
	case "1":
	case "2":
		channel = 2
	default:
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pg, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: os.Getenv("WYD_NPC_PROCESS_DB"), MaxConns: 6})
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	w := newZoneTestWorld()
	w.store, w.channel, w.commands = pg, channel, make(chan command, 64)
	w.npcs, err = data.LoadNPCs("../../data/npcs/Aki.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := data.LoadCatalog("../../data/catalog/itemlist.csv", "../../data/catalog/Itemname.csv", "../../data/catalog/SkillData.csv")
	if err != nil {
		t.Fatal(err)
	}
	w.items = catalog.Items
	loadTestNPCDefinitions(t, w, []model.NPCGener{{Enabled: true, Leader: "Aki"}})
	WithRemoteChannels(3 - channel)(w)
	w.outbox = NewChannelOutbox(pg, fmt.Sprintf("npc-test/%d/%d", channel, os.Getpid()), channel)
	go w.outbox.Run(ctx, w)
	actorDone := make(chan struct{})
	ticker := time.NewTicker(worldTickInterval)
	defer ticker.Stop()
	go func() {
		defer close(actorDone)
		w.run(ticker.C, ctx.Done())
	}()
	defer func() { cancel(); <-actorDone }()

	log.SetOutput(os.Stderr)
	in, out := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	if err := out.Encode(os.Getpid()); err != nil {
		t.Fatal(err)
	}
	for {
		var req npcProcessRequest
		if err := in.Decode(&req); errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			t.Fatal(err)
		}
		reply, err := runNPCProcessRequest(ctx, w, req)
		if err != nil {
			// The parent verifies the database error without logging connection details.
			reply.Error = err.Error()
		}
		if err := out.Encode(reply); err != nil {
			t.Fatal(err)
		}
	}
}

func runNPCProcessRequest(ctx context.Context, w *World, req npcProcessRequest) (reply npcProcessReply, err error) {
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	switch {
	case req.Readiness:
		err = w.ServerReadiness(ctx)
	case req.Maintenance != nil:
		err = w.submitStaff(ctx, "test.readiness", func() {
			if *req.Maintenance {
				w.staffOps.shutdown = &shutdownPlan{at: w.now().Add(45 * time.Second)}
			} else {
				w.staffOps.shutdown = nil
			}
		})
	case req.Edit == nil:
		reply.Catalog, err = w.NPCDefinitions(ctx, req.Channel)
	default:
		reply.Result, err = w.SaveNPCDefinition(ctx, "npc-test-editor", *req.Edit, func() bool { return !req.Deny })
	}
	return reply, err
}

type npcTestProcess struct {
	cmd   *exec.Cmd
	input io.WriteCloser
	in    *json.Encoder
	out   *json.Decoder
}

func startNPCTestProcess(t *testing.T, ctx context.Context, database string, channel uint8) *npcTestProcess {
	t.Helper()
	return startAuditChannelProcess(t, ctx, channel, "TestNPCDefinitionProcessWorker",
		"WYD_NPC_PROCESS_DB="+database, fmt.Sprintf("WYD_NPC_PROCESS_CHANNEL=%d", channel))
}

func startAuditChannelProcess(t *testing.T, ctx context.Context, channel uint8, worker string, env ...string) *npcTestProcess {
	t.Helper()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+worker+"$")
	cmd.Env = append(os.Environ(), env...)
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p := &npcTestProcess{cmd: cmd, input: input, in: json.NewEncoder(input), out: json.NewDecoder(output)}
	t.Cleanup(p.stop)
	var pid int
	if err := p.out.Decode(&pid); err != nil || pid != cmd.Process.Pid {
		t.Fatalf("channel %d did not start: pid=%d error=%v", channel, pid, err)
	}
	return p
}

func (p *npcTestProcess) stop() {
	if p.cmd.ProcessState == nil {
		_ = p.input.Close()
		_ = p.cmd.Wait()
	}
}

func (p *npcTestProcess) request(req npcProcessRequest) (npcProcessReply, error) {
	var reply npcProcessReply
	err := p.exchange(req, &reply)
	return reply, err
}

func (p *npcTestProcess) exchange(req, reply any) error {
	if err := p.in.Encode(req); err != nil {
		return err
	}
	return p.out.Decode(reply)
}

func isolatedNPCProcessSchema(t *testing.T, ctx context.Context) (*pgx.Conn, string) {
	t.Helper()
	return isolatedAuditProcessSchema(t, ctx, `
		CREATE TABLE npc_definitions (LIKE public.npc_definitions INCLUDING ALL);
		CREATE TABLE npc_definition_revisions (LIKE public.npc_definition_revisions INCLUDING ALL);
		CREATE TABLE channel_messages (LIKE public.channel_messages INCLUDING ALL);
		ALTER TABLE npc_definition_revisions ALTER COLUMN id DROP DEFAULT, ALTER COLUMN id ADD GENERATED BY DEFAULT AS IDENTITY;
		ALTER TABLE channel_messages ALTER COLUMN id DROP DEFAULT, ALTER COLUMN id ADD GENERATED BY DEFAULT AS IDENTITY;`)
}

func isolatedAuditProcessSchema(t *testing.T, ctx context.Context, fixtures string) (*pgx.Conn, string) {
	t.Helper()
	dsn := os.Getenv("WYD_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated database")
	}
	// Prepare the test database through the normal bootstrap. All worker
	// reads, writes and generated IDs below then use a dedicated schema.
	pg, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: dsn, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	pg.Close()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schemaName := fmt.Sprintf("channel_process_%d_%d", os.Getpid(), time.Now().UnixNano())
	schema := pgx.Identifier{schemaName}.Sanitize()
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		_ = conn.Close(ctx)
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
		_ = conn.Close(context.Background())
	})
	if _, err := conn.Exec(ctx, "SET search_path TO "+schema); err != nil {
		t.Fatal(err)
	}
	isolated, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	query := isolated.Query()
	query.Set("search_path", schemaName)
	isolated.RawQuery = query.Encode()
	if fixtures == "" {
		pg, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: isolated.String(), MaxConns: 2})
		if err != nil {
			t.Fatal(err)
		}
		pg.Close()
	} else if _, err := conn.Exec(ctx, `CREATE TABLE schema_migrations AS TABLE public.schema_migrations;`+fixtures); err != nil {
		t.Fatal(err)
	}
	return conn, isolated.String()
}

func TestNPCDefinitionsAcrossOSProcessesPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	conn, database := isolatedNPCProcessSchema(t, ctx)
	first := startNPCTestProcess(t, ctx, database, 1)
	second := startNPCTestProcess(t, ctx, database, 2)
	call := func(p *npcTestProcess, req npcProcessRequest) npcProcessReply {
		t.Helper()
		reply, err := p.request(req)
		if err != nil {
			t.Fatal(err)
		}
		return reply
	}
	snapshot := func(p *npcTestProcess, channel uint8, version, applied uint32) control.NPCDefinitionView {
		t.Helper()
		deadline := time.Now().Add(12 * time.Second)
		for {
			reply := call(p, npcProcessRequest{Channel: channel})
			if reply.Error != "" {
				t.Fatal(reply.Error)
			}
			if c := reply.Catalog; c.Available && len(c.NPCs) == 1 && c.NPCs[0].Active &&
				c.NPCs[0].Version == version && c.NPCs[0].AppliedVersion == applied {
				return c.NPCs[0]
			}
			if time.Now().After(deadline) {
				t.Fatalf("channel %d did not reach version %d (applied %d): %+v", channel, version, applied, reply.Catalog)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	edit := func(channel uint8, v1, v2 uint32, gold uint32) *control.NPCDefinitionCommand {
		npc, err := data.LoadNPCs("../../data/npcs/Aki.json")
		if err != nil {
			t.Fatal(err)
		}
		npc[0].Gold = gold
		raw, err := json.Marshal(npc[0])
		if err != nil {
			t.Fatal(err)
		}
		versions := [3]uint32{0, v1, v2}
		cmd := &control.NPCDefinitionCommand{Version: 1, Channel: channel, ExpectedVersion: versions[channel], Name: "Aki", Reason: "Cross-process audit", Definition: raw}
		if v1 != 0 && v2 != 0 {
			cmd.Targets = []control.NPCDefinitionTarget{{Channel: 1, ExpectedVersion: v1}, {Channel: 2, ExpectedVersion: v2}}
		}
		return cmd
	}
	check := func(reply npcProcessReply, code string) {
		t.Helper()
		if reply.Error != "" || reply.Result.Code != code {
			t.Fatalf("expected %s, got %s (%s)", code, reply.Result.Code, reply.Error)
		}
	}
	snapshot(first, 2, 1, 1)
	snapshot(second, 1, 1, 1)
	if reply := call(first, npcProcessRequest{Readiness: true}); reply.Error != "" {
		t.Fatal(reply.Error)
	}
	maintenance := true
	call(second, npcProcessRequest{Maintenance: &maintenance})
	if reply := call(first, npcProcessRequest{Readiness: true}); reply.Error == "" {
		t.Fatal("readiness accepted a live peer with closed admission")
	}
	maintenance = false
	call(second, npcProcessRequest{Maintenance: &maintenance})
	check(call(first, npcProcessRequest{Edit: edit(2, 0, 1, 51), Deny: true}), "capability_required")
	check(call(first, npcProcessRequest{Edit: edit(2, 0, 1, 51)}), "saved_pending")
	snapshot(second, 2, 2, 2)
	check(call(second, npcProcessRequest{Edit: edit(1, 1, 0, 52)}), "saved_pending")
	snapshot(first, 1, 2, 2)

	// Two independently authorized writers race with the same version pair.
	requests := []npcProcessRequest{{Edit: edit(1, 2, 2, 60)}, {Edit: edit(2, 2, 2, 61)}}
	results := make(chan npcProcessReply, 2)
	for i, p := range []*npcTestProcess{first, second} {
		go func() {
			reply, err := p.request(requests[i])
			if err != nil {
				reply.Error = err.Error()
			}
			results <- reply
		}()
	}
	one, two := <-results, <-results
	if one.Result.Code == "stale_version" {
		one, two = two, one
	}
	check(one, "saved_pending")
	check(two, "stale_version")
	oneNPC, twoNPC := snapshot(first, 1, 3, 3), snapshot(second, 2, 3, 3)
	if string(oneNPC.Definition) != string(twoNPC.Definition) {
		t.Fatal("the winning update did not affect both channels")
	}

	// Break the second target's revision insert. The first target must roll back.
	_, err := conn.Exec(ctx, `ALTER TABLE npc_definition_revisions ADD CONSTRAINT npc_test_failure CHECK (channel_id <> 2 OR version <> 4)`)
	if err != nil {
		t.Fatal(err)
	}
	retry := edit(1, 3, 3, 70)
	if failed := call(first, npcProcessRequest{Edit: retry}); failed.Error == "" {
		t.Fatal("the injected persistence failure was ignored")
	}
	snapshot(first, 1, 3, 3)
	snapshot(second, 2, 3, 3)
	if _, err := conn.Exec(ctx, `ALTER TABLE npc_definition_revisions DROP CONSTRAINT npc_test_failure;
		ALTER TABLE channel_messages ADD CONSTRAINT npc_test_drop_wake CHECK (kind <> 'npc.wake') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	check(call(first, npcProcessRequest{Edit: retry}), "saved_pending")
	snapshot(second, 2, 4, 4) // Polling alone must recover the missed hint.

	second.stop()
	if reply := call(first, npcProcessRequest{Readiness: true}); reply.Error == "" {
		t.Fatal("readiness accepted an absent peer")
	}
	check(call(first, npcProcessRequest{Edit: edit(1, 4, 4, 71)}), "unavailable")
	snapshot(first, 1, 4, 4)
	second = startNPCTestProcess(t, ctx, database, 2)
	snapshot(second, 2, 4, 4)
	snapshot(first, 2, 4, 4)
	if reply := call(first, npcProcessRequest{Readiness: true}); reply.Error != "" {
		t.Fatal(reply.Error)
	}
}

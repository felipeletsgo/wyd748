package playerportal

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
	"wydgo/internal/store"
)

func TestGuildMark41SelectedOperation(t *testing.T) {
	h, b := testHandler(t)
	dir := t.TempDir()
	cookie, auth := guildMarkTestSession(t, h, b, dir)
	b.characters["owner"] = append(b.characters["owner"], Character{Name: "OtherLeader", Slot: 1})
	a, z := b.guildSnapshot.Guilds[0], b.guildSnapshot.Guilds[1]
	a.CreatedAt = time.Unix(5000, 1)
	z.CreatedAt = a.CreatedAt
	first, second := markTarget(a), markTarget(z)
	sel := request(h, "GET", "/api/player/v1/guild?target="+second, "", cookie, "")
	var result struct {
		Target  string
		Choices []struct{ Target string }
		Guild   struct{ ID int }
	}
	if json.Unmarshal(sel.Body.Bytes(), &result) != nil || result.Target != second || result.Guild.ID != 2 || len(result.Choices) != 2 {
		t.Fatal(sel.Body.String())
	}
	bmp := nativeMarkFixture()
	upload := func(token string) string {
		return fmt.Sprintf(`{"target":%q,"image":%q}`, token, base64.StdEncoding.EncodeToString(bmp))
	}
	remove := func(token string) string { return fmt.Sprintf(`{"target":%q}`, token) }
	post := func(path, body string, status int) {
		t.Helper()
		w := request(h, "POST", "/api/player/v1/guild/mark"+path, body, cookie, auth.CSRF)
		if w.Code != status {
			t.Fatalf("got %d want %d %s", w.Code, status, w.Body.String())
		}
		if status == 200 {
			var receipt struct {
				GuildID int
				Target  string
			}
			if json.Unmarshal(w.Body.Bytes(), &receipt) != nil || !bytes.Contains([]byte(body), []byte(receipt.Target)) || receipt.Target[:4] != fmt.Sprintf("%04d", receipt.GuildID) {
				t.Fatal("receipt", w.Body.String())
			}
		}
	}
	public := func(id int, status int) {
		t.Helper()
		w := request(h, "GET", fmt.Sprintf("/patch/guildmark/b0102%04d.bmp", id), "", nil, "")
		if w.Code != status || status == 200 && !bytes.Equal(w.Body.Bytes(), bmp) {
			t.Fatal(id, w.Code)
		}
	}
	post("", upload(""), 400)
	post("/delete", "{}", 400)
	post("", upload(first), 200)
	b.guildSnapshot.Guilds = []SavedPublicGuild{z, a}
	post("", upload(second), 200)
	public(1, 200)
	public(2, 200)
	post("/delete", remove(second), 200)
	public(1, 200)
	public(2, 404)
	post("", upload(second), 200)
	// Keep an older exported directory while replacing the authoritative row.
	h.guildSnapshot = publicGuildFixture()
	h.guildAt = h.now().Add(time.Minute)
	b.guildSnapshot.Guilds = []SavedPublicGuild{a}
	public(2, 404)
	post("/delete", remove(second), 409)
	post("", upload(second), 409)
	z.Incarnation = "replacement"
	b.guildSnapshot.Guilds = append(b.guildSnapshot.Guilds, z)
	public(2, 404)
	post("", upload(markTarget(z)), 200)
	post("/delete", remove(second), 409)
	post("", upload(second), 409)
	public(2, 200)
	b.guildSnapshot.Guilds[1].Members = []PublicGuildMember{{Name: "OtherLeader", Rank: 0}, {Name: "NewLeader", Rank: 9}}
	post("/delete", remove(markTarget(z)), 403)
	post("", upload(markTarget(z)), 403)
	public(1, 200)
	public(2, 200)
	if err := os.WriteFile(filepath.Join(dir, "0002.bmp"), bmp, 0600); err != nil {
		t.Fatal(err)
	}
	z.Incarnation = ""
	b.guildSnapshot.Guilds[1] = z
	public(2, 404)
	post("", upload(markTarget(z)), 200)
	z.CreatedAt = z.CreatedAt.Add(time.Millisecond)
	b.guildSnapshot.Guilds[1] = z
	public(2, 404)
	if w := request(h, "GET", "/api/player/v1/guild?target="+second, "", cookie, ""); w.Code != 409 {
		t.Fatal(w.Code)
	}
}

func TestGuildMarkUploadChecksLeadershipBeforeImage(t *testing.T) {
	h, b := testHandler(t)
	cookie, auth := guildMarkTestSession(t, h, b, t.TempDir())
	g := b.guildSnapshot.Guilds[0]
	body := fmt.Sprintf(`{"target":%q,"image":"invalid image"}`, markTarget(g))
	post := func() int {
		return request(h, "POST", "/api/player/v1/guild/mark", body, cookie, auth.CSRF).Code
	}
	if code := post(); code != 400 {
		t.Fatalf("leader with invalid image: got %d, want 400", code)
	}
	for i := range b.guildSnapshot.Guilds[0].Members {
		b.guildSnapshot.Guilds[0].Members[i].Rank = 0
	}
	if code := post(); code != 403 {
		t.Fatalf("nonleader with invalid image: got %d, want 403", code)
	}
}

func TestGuildMark41ConcurrentPublication(t *testing.T) {
	h, b := testHandler(t)
	cookie, auth := guildMarkTestSession(t, h, b, t.TempDir())
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			path, body := "/api/player/v1/guild/mark", guildMarkUpload(nativeMarkFixture())
			if i%2 == 1 {
				path += "/delete"
				body = deleteFixtureMark()
			}
			w := request(h, "POST", path, body, cookie, auth.CSRF)
			if w.Code != 200 {
				t.Errorf("write %d", w.Code)
			}
			read := request(h, "GET", GuildMarkURL(1), "", nil, "")
			if read.Code != 404 && (read.Code != 200 || !bytes.Equal(read.Body.Bytes(), nativeMarkFixture())) {
				t.Errorf("partial response %d", read.Code)
			}
		}(i)
	}
	wg.Wait()
}

func TestGuildMark41RowsBeforeExport(t *testing.T) {
	url := loopbackDatabaseTestURL(t, "WYD_TEST_GUILD_MARK_DATABASE_URL")
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var name string
	if err = pool.QueryRow(ctx, "select current_database()").Scan(&name); err != nil || name != "fixture_marks41" {
		t.Fatal("use a disposable fixture_marks41 database")
	}
	writer, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: url, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	defer func() {
		_, err := pool.Exec(ctx, "DELETE FROM guild_rows WHERE guild_id=1; DELETE FROM guild_state WHERE singleton; DELETE FROM accounts WHERE name_key='owner'")
		if err != nil {
			t.Error(err)
		}
	}()
	db := &Database{pool: pool}
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO accounts(name_key,payload) VALUES ('owner','{}');
 INSERT INTO character_names(name_key,account_key) VALUES ('leader','owner');
 INSERT INTO guild_rows(guild_id,payload) VALUES (1,'{"id":1,"name":"First","incarnation":"v1","members":[{"account":"Owner","character":"Leader","rank":9}]}');
 INSERT INTO guild_state(singleton,payload) VALUES(true,'{"version":1,"guilds":[]}')`)
	lookup := func(id uint16, expected string) {
		t.Helper()
		s, err := db.MarkGuilds(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if expected == "" {
			if len(s.Guilds) != 0 {
				t.Fatal("stale row")
			}
			return
		}
		if len(s.Guilds) != 1 || s.Guilds[0].Incarnation != expected || s.Guilds[0].Members[0].Name != "Leader" {
			t.Fatal("wrong target")
		}
	}
	lookup(0, "v1")
	lookup(2, "")
	exec(`UPDATE guild_rows SET payload=jsonb_set(payload,'{incarnation}','"v2"') WHERE guild_id=1`)
	lookup(1, "v2")
	exec(`UPDATE guild_rows SET payload=jsonb_set(payload,'{members,0,account}','"Other"') WHERE guild_id=1`)
	if _, err = db.MarkGuilds(ctx, 1); err == nil {
		t.Fatal("inconsistent leader account accepted")
	}
	exec("DELETE FROM guild_rows WHERE guild_id=1")
	lookup(1, "")
}

func TestGuildMark41CleanupWithDelayedExport(t *testing.T) {
	h, b := testHandler(t)
	dir := t.TempDir()
	guildMarkTestSession(t, h, b, dir)
	live := b.guildSnapshot.Guilds[0]
	stale := live
	stale.Incarnation = "retired"
	path := func(g SavedPublicGuild) string { return filepath.Join(dir, markTarget(g), GuildMarkFileName(g.ID)) }
	for _, g := range []SavedPublicGuild{stale, live} {
		d := filepath.Dir(path(g))
		if err := os.Mkdir(d, 0700); err != nil {
			t.Fatal(err)
		}
		if err := writeGuildMark(d, g.ID, nativeMarkFixture()); err != nil {
			t.Fatal(err)
		}
	}
	other := filepath.Join(filepath.Dir(path(stale)), "keep")
	if err := os.WriteFile(other, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	h.guildSnapshot = PublicGuildSnapshot{Guilds: []SavedPublicGuild{stale}}
	b.fail = true
	h.pruneRetiredMarks(context.Background())
	if _, err := os.Stat(path(stale)); err != nil {
		t.Fatal("cleanup on unavailable source")
	}
	b.fail = false
	h.pruneRetiredMarks(context.Background())
	if _, err := os.Stat(path(stale)); !os.IsNotExist(err) {
		t.Fatal("retired file")
	}
	if _, err := os.Stat(path(live)); err != nil {
		t.Fatal("live file", err)
	}
	if raw, err := os.ReadFile(other); err != nil || string(raw) != "unchanged" {
		t.Fatal("unrelated file")
	}
	b.guildSnapshot.Guilds = []SavedPublicGuild{}
	h.pruneRetiredMarks(context.Background())
	if _, err := os.Stat(path(live)); !os.IsNotExist(err) {
		t.Fatal("dissolved file")
	}
}

// A request that will be refused must not wait for the lock of the marks.
func TestGuildMarkDeleteChecksLeadershipBeforeTheLock(t *testing.T) {
	h, b := testHandler(t)
	cookie, auth := guildMarkTestSession(t, h, b, t.TempDir())
	g := b.guildSnapshot.Guilds[0]
	for i := range b.guildSnapshot.Guilds[0].Members {
		b.guildSnapshot.Guilds[0].Members[i].Rank = 0
	}
	h.markMu.Lock()
	defer h.markMu.Unlock()
	done := make(chan int, 1)
	go func() {
		done <- request(h, "POST", "/api/player/v1/guild/mark/delete", fmt.Sprintf(`{"target":%q}`, markTarget(g)), cookie, auth.CSRF).Code
	}()
	select {
	case code := <-done:
		if code != 403 {
			t.Fatalf("got %d, want 403", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the refusal waited for the lock")
	}
}

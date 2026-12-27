package playerportal

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"wydgo/internal/model"
)

// MarkGuilds bypasses the exported directory. A nonzero ID reads one indexed row.
func (d *Database) MarkGuilds(ctx context.Context, id uint16) (PublicGuildSnapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	query := "SELECT projection FROM public.player_guild_mark_targets"
	var args []any
	if id != 0 {
		query += " WHERE guild_id=$1"
		args = append(args, int(id))
	}
	rows, err := d.pool.Query(ctx, query+" ORDER BY guild_id", args...)
	if err != nil {
		return PublicGuildSnapshot{}, err
	}
	defer rows.Close()
	s := PublicGuildSnapshot{Version: model.GuildRegistryVersion, AsOf: time.Now(), Guilds: []SavedPublicGuild{}}
	total := 0
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return PublicGuildSnapshot{}, err
		}
		total += len(raw)
		if total > 8<<20 {
			return PublicGuildSnapshot{}, errors.New("guild projection too large")
		}
		var g SavedPublicGuild
		if err := json.Unmarshal(raw, &g); err != nil {
			return PublicGuildSnapshot{}, err
		}
		s.Guilds = append(s.Guilds, g)
	}
	if err := rows.Err(); err != nil {
		return PublicGuildSnapshot{}, err
	}
	return s, validatePublicGuilds(s)
}

// Legacy rows use the full creation instant. Never infer ownership from a file date.
func markTarget(g SavedPublicGuild) string {
	identity := "id:" + g.Incarnation
	if g.Incarnation == "" {
		if g.CreatedAt.IsZero() {
			return ""
		}
		identity = "legacy:" + g.CreatedAt.UTC().Format(time.RFC3339Nano)
	}
	return fmt.Sprintf("%04d-%x", g.ID, sha256.Sum256([]byte(identity)))
}

var markName = regexp.MustCompile(`^b[0-9]{4}([0-9]{4})\.bmp$`)
var targetName = regexp.MustCompile(`^([0-9]{4})-[0-9a-f]{64}$`)

func (h *Handler) serveGuildMark(w http.ResponseWriter, r *http.Request) {
	match := markName.FindStringSubmatch(r.PathValue("file"))
	if match == nil || h.cfg.GuildMarkDir == "" {
		http.NotFound(w, r)
		return
	}
	id, _ := strconv.Atoi(match[1])
	if id < model.MinGuildID || id > model.MaxGuildID {
		http.NotFound(w, r)
		return
	}
	s, err := h.cfg.Backend.MarkGuilds(r.Context(), uint16(id))
	if err != nil {
		failure(w, 503, "Guild unavailable")
		return
	}
	if len(s.Guilds) != 1 || int(s.Guilds[0].ID) != id || markTarget(s.Guilds[0]) == "" {
		http.NotFound(w, r)
		return
	}
	target := markTarget(s.Guilds[0])
	if expected := r.URL.Query().Get("target"); expected != "" && expected != target {
		http.NotFound(w, r)
		return
	}
	h.markMu.RLock()
	raw, err := os.ReadFile(filepath.Join(h.cfg.GuildMarkDir, target, GuildMarkFileName(uint16(id))))
	h.markMu.RUnlock()
	if err != nil || ValidateGuildMark(raw) != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/bmp")
	_, _ = w.Write(raw)
}

func (h *Handler) markInfo(g SavedPublicGuild) map[string]any {
	if h.cfg.GuildMarkDir == "" || markTarget(g) == "" {
		return nil
	}
	return guildMarkInfo(filepath.Join(h.cfg.GuildMarkDir, markTarget(g)), g.ID)
}

func (h *Handler) memberships(w http.ResponseWriter, r *http.Request, id uint16) ([]guildMembership, bool) {
	s, _, ok := h.current(r)
	if !ok || s.Account == "" {
		failure(w, 401, "Sign in to manage your guild")
		return nil, false
	}
	profile, err := h.cfg.Backend.Profile(r.Context(), s.Account)
	if err != nil {
		failure(w, 503, "Profile unavailable")
		return nil, false
	}
	snapshot, err := h.cfg.Backend.MarkGuilds(r.Context(), id)
	if err != nil {
		failure(w, 503, "Guild unavailable")
		return nil, false
	}
	var choices []guildMembership
	for _, g := range snapshot.Guilds {
		if id != 0 && g.ID != id {
			continue
		}
		if m, found := accountGuild(profile, PublicGuildSnapshot{Guilds: []SavedPublicGuild{g}}); found {
			choices = append(choices, m)
		}
	}
	if len(choices) == 0 {
		if id != 0 {
			failure(w, 409, "Guild selection changed")
		} else {
			failure(w, 404, "None of your characters belongs to a guild")
		}
		return nil, false
	}
	return choices, true
}

func (h *Handler) guildManage(w http.ResponseWriter, r *http.Request) {
	choices, ok := h.memberships(w, r, 0)
	if !ok {
		return
	}
	requested := r.URL.Query().Get("target")
	var selected guildMembership
	list := make([]map[string]any, 0, len(choices))
	for _, m := range choices {
		token := markTarget(m.Guild)
		list = append(list, map[string]any{"name": m.Guild.Name, "target": token, "character": m.Character})
		if requested != "" && token == requested || requested == "" && (selected.Guild.ID == 0 || selected.Rank != model.GuildRankLeader && m.Rank == model.GuildRankLeader) {
			selected = m
		}
	}
	g := selected.Guild
	if g.ID == 0 {
		failure(w, 409, "Guild selection changed")
		return
	}
	reply(w, 200, map[string]any{"version": 1, "target": markTarget(g), "choices": list,
		"guild":     map[string]any{"id": g.ID, "name": g.Name, "kingdom": g.Kingdom, "fame": g.Fame, "members": g.Members},
		"character": selected.Character, "rank": selected.Rank, "leader": selected.Rank == model.GuildRankLeader,
		"marksEnabled": h.cfg.GuildMarkDir != "" && markTarget(g) != "", "mark": h.markInfo(g), "source": "persisted snapshot"})
}

func (h *Handler) guildMarkLeader(w http.ResponseWriter, r *http.Request, id uint16, target string) (guildMembership, bool) {
	choices, ok := h.memberships(w, r, id)
	if !ok {
		return guildMembership{}, false
	}
	m := choices[0]
	if markTarget(m.Guild) != target {
		failure(w, 409, "Guild selection changed")
		return guildMembership{}, false
	}
	if m.Rank != model.GuildRankLeader {
		failure(w, 403, "Only the guild leader can change the guild mark")
		return guildMembership{}, false
	}
	return m, true
}

func (h *Handler) commitMark(w http.ResponseWriter, r *http.Request, target string, image *string) {
	match := targetName.FindStringSubmatch(target)
	if match == nil {
		failure(w, 400, "Select a guild")
		return
	}
	id, _ := strconv.Atoi(match[1])
	if id < model.MinGuildID || id > model.MaxGuildID {
		failure(w, 400, "Select a guild")
		return
	}
	var bmp []byte
	// Refuse other accounts before the lock, which stops the mark downloads.
	if _, ok := h.guildMarkLeader(w, r, uint16(id), target); !ok {
		return
	}
	if image != nil {
		if !h.allow(fmt.Sprintf("guildmark:%d", id), 6) {
			failure(w, 429, "Please wait before changing the mark again")
			return
		}
		raw, err := base64.StdEncoding.DecodeString(*image)
		if err != nil {
			failure(w, 400, errGuildMarkImage.Error())
			return
		}
		bmp, err = PrepareGuildMark(raw)
		if err != nil {
			failure(w, 400, err.Error())
			return
		}
	}
	h.markMu.Lock()
	defer h.markMu.Unlock()
	m, ok := h.guildMarkLeader(w, r, uint16(id), target)
	if !ok {
		return
	}
	if h.cfg.GuildMarkDir == "" {
		failure(w, 503, "Guild marks are not available")
		return
	}
	dir := filepath.Join(h.cfg.GuildMarkDir, target)
	if image == nil {
		err := os.Remove(filepath.Join(dir, GuildMarkFileName(m.Guild.ID)))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			failure(w, 503, "The guild mark could not be removed")
			return
		}
	} else {
		if err := os.MkdirAll(dir, 0755); err != nil || writeGuildMark(dir, m.Guild.ID, bmp) != nil {
			failure(w, 503, "The guild mark could not be saved")
			return
		}
	}
	reply(w, 200, map[string]any{"version": 1, "guildId": id, "target": target, "mark": h.markInfo(m.Guild)})
}

func (h *Handler) uploadGuildMark(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Image  string `json:"image"`
		Target string `json:"target"`
	}
	if !decodeLimited(w, r, &body, 96<<10) {
		return
	}
	h.commitMark(w, r, body.Target, &body.Image)
}

func (h *Handler) deleteGuildMark(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Target string `json:"target"`
	}
	if !decode(w, r, &body) {
		return
	}
	h.commitMark(w, r, body.Target, nil)
}

// Reclaim only generation-bound files. The exported guild directory may lag.
func (h *Handler) pruneRetiredMarks(ctx context.Context) {
	dir := h.cfg.GuildMarkDir
	if dir == "" || !h.markMu.TryLock() {
		return
	}
	defer h.markMu.Unlock()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		return
	}
	live, err := h.cfg.Backend.MarkGuilds(ctx, 0)
	if err != nil || validatePublicGuilds(live) != nil {
		return
	}
	targets := make(map[int]string, len(live.Guilds))
	for _, g := range live.Guilds {
		targets[int(g.ID)] = markTarget(g)
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			return
		}
		match := targetName.FindStringSubmatch(entry.Name())
		if !entry.IsDir() || match == nil {
			continue
		}
		id, _ := strconv.Atoi(match[1])
		if id < model.MinGuildID || id > model.MaxGuildID {
			continue
		}
		if current, ok := targets[id]; ok && (current == "" || current == entry.Name()) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		file := filepath.Join(path, GuildMarkFileName(uint16(id)))
		if stat, err := os.Lstat(file); err == nil && stat.Mode().IsRegular() {
			_ = os.Remove(file)
		}
		_ = os.Remove(path) // Only remove an empty directory.
	}
}

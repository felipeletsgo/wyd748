package playerportal

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
)

// Test-only reference of the original per-request map allocation path for PERF-12.
func buildPublicGuildProfileMapRef(guilds []SavedPublicGuild, name string) (PublicGuildProfile, bool) {
	byID := make(map[uint16]string, len(guilds))
	var selected *SavedPublicGuild
	for i := range guilds {
		guild := &guilds[i]
		byID[guild.ID] = guild.Name
		if strings.EqualFold(guild.Name, name) {
			selected = guild
		}
	}
	if selected == nil {
		return PublicGuildProfile{}, false
	}
	members := append([]PublicGuildMember(nil), selected.Members...)
	sort.Slice(members, func(i, j int) bool {
		if members[i].Rank != members[j].Rank {
			return members[i].Rank > members[j].Rank
		}
		return strings.ToLower(members[i].Name) < strings.ToLower(members[j].Name)
	})
	profile := PublicGuildProfile{
		Name:      selected.Name,
		Kingdom:   selected.Kingdom,
		Fame:      selected.Fame,
		CreatedAt: selected.CreatedAt,
		Members:   members,
	}
	if value, ok := byID[selected.Ally]; ok {
		profile.Ally = &value
	}
	if value, ok := byID[selected.WarTarget]; ok {
		profile.WarTarget = &value
	}
	return profile, true
}

func makeL16GuildSnapshot(count int) PublicGuildSnapshot {
	kingdoms := [3]byte{model.KingdomNeutral, model.KingdomHekalotia, model.KingdomAkelonia}
	guilds := make([]SavedPublicGuild, count)
	baseTime := time.Date(2026, 10, 13, 12, 0, 0, 0, time.UTC)
	for i := 0; i < count; i++ {
		id := uint16(i + 1)
		var ally, war uint16
		if count > 1 {
			switch i % 5 {
			case 1:
				ally = uint16((i+1)%count + 1)
			case 2:
				war = uint16((i+1)%count + 1)
			case 3:
				ally = uint16((i+1)%count + 1)
				war = ally
			case 4:
				ally = uint16((i+1)%count + 1)
				if count > 2 {
					war = uint16((i+2)%count + 1)
				} else {
					war = ally
				}
			}
		}
		guilds[i] = SavedPublicGuild{
			ID:        id,
			Name:      fmt.Sprintf("Guild %04d", id),
			Kingdom:   kingdoms[i%len(kingdoms)],
			Fame:      uint32(id) * 10,
			Ally:      ally,
			WarTarget: war,
			CreatedAt: baseTime.Add(time.Duration(i) * time.Minute),
			Members: []PublicGuildMember{
				{Name: fmt.Sprintf("zM%04d", id), Rank: model.GuildRankMember},
				{Name: fmt.Sprintf("S%04d", id), Rank: model.GuildRankSubFirst},
				{Name: fmt.Sprintf("aM%04d", id), Rank: model.GuildRankMember},
				{Name: fmt.Sprintf("L%04d", id), Rank: model.GuildRankLeader},
			},
		}
	}
	return PublicGuildSnapshot{
		Version: model.GuildRegistryVersion,
		Guilds:  guilds,
		AsOf:    baseTime,
	}
}

func TestL16GuildProfileMatchesMapReference(t *testing.T) {
	for _, size := range []int{1, 100, 1000, 4095} {
		t.Run(fmt.Sprintf("size=%d", size), func(t *testing.T) {
			snapshot := makeL16GuildSnapshot(size)
			if err := validatePublicGuilds(snapshot); err != nil {
				t.Fatalf("invalid snapshot fixture: %v", err)
			}
			for i, guild := range snapshot.Guilds {
				query := guild.Name
				if i%3 == 0 {
					query = strings.ToUpper(query)
				} else if i%2 == 1 {
					query = strings.ToLower(query)
				}
				got, gotOK := buildPublicGuildProfile(snapshot.Guilds, query)
				want, wantOK := buildPublicGuildProfileMapRef(snapshot.Guilds, query)
				if !gotOK || !wantOK || !reflect.DeepEqual(got, want) {
					t.Fatalf("guild %q mismatch: got=(%v,%+v) want=(%v,%+v)", query, gotOK, got, wantOK, want)
				}
				if snapshot.Guilds[i].Members[0].Rank != model.GuildRankMember {
					t.Fatalf("guild %q mutated snapshot member order", guild.Name)
				}
			}
			got, gotOK := buildPublicGuildProfile(snapshot.Guilds, "MissingGuild")
			want, wantOK := buildPublicGuildProfileMapRef(snapshot.Guilds, "MissingGuild")
			if gotOK || wantOK || !reflect.DeepEqual(got, want) {
				t.Fatalf("miss mismatch: got=(%v,%+v) want=(%v,%+v)", gotOK, got, wantOK, want)
			}
		})
	}
}

func TestL16GuildProfileHTTPStatusAndPayload(t *testing.T) {
	h, b := testHandler(t)
	b.guildSnapshot = makeL16GuildSnapshot(100)
	w := request(h, "GET", "/api/player/v1/guilds/guild%200005", "", nil, "")
	if w.Code != 200 {
		t.Fatalf("hit status = %d %s", w.Code, w.Body.String())
	}
	var got struct {
		Version int
		Guild   PublicGuildProfile
		Source  string
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Version != 1 || got.Source != "persisted snapshot" || got.Guild.Name != "Guild 0005" {
		t.Fatalf("unexpected payload: %+v", got)
	}
	if got.Guild.Ally == nil || *got.Guild.Ally != "Guild 0006" || got.Guild.WarTarget == nil || *got.Guild.WarTarget != "Guild 0007" {
		t.Fatalf("unexpected relations: ally=%v war=%v", got.Guild.Ally, got.Guild.WarTarget)
	}
	if got.Guild.Members[0].Name != "L0005" || got.Guild.Members[1].Name != "S0005" || got.Guild.Members[2].Name != "aM0005" || got.Guild.Members[3].Name != "zM0005" {
		t.Fatalf("unexpected member sorting: %+v", got.Guild.Members)
	}
	if miss := request(h, "GET", "/api/player/v1/guilds/MissingGuild", "", nil, ""); miss.Code != 404 {
		t.Fatalf("miss status = %d %s", miss.Code, miss.Body.String())
	}
	if invalid := request(h, "GET", "/api/player/v1/guilds/Bad!", "", nil, ""); invalid.Code != 400 {
		t.Fatalf("invalid status = %d %s", invalid.Code, invalid.Body.String())
	}
}

var (
	benchL16ProfileSink PublicGuildProfile
	benchL16FoundSink   bool
)

func BenchmarkL16GuildProfile(b *testing.B) {
	for _, size := range []int{1, 100, 1000, 4095} {
		snapshot := makeL16GuildSnapshot(size)
		if err := validatePublicGuilds(snapshot); err != nil {
			b.Fatalf("size %d invalid fixture: %v", size, err)
		}
		hitIdx := size - 1
		if size >= 5 {
			hitIdx = ((size-1)/5)*5 + 4
			if hitIdx >= size {
				hitIdx -= 5
			}
		}
		hitName := snapshot.Guilds[hitIdx].Name
		b.Run(fmt.Sprintf("size=%d/hit/new", size), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				benchL16ProfileSink, benchL16FoundSink = buildPublicGuildProfile(snapshot.Guilds, hitName)
			}
		})
		b.Run(fmt.Sprintf("size=%d/hit/old_map", size), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				benchL16ProfileSink, benchL16FoundSink = buildPublicGuildProfileMapRef(snapshot.Guilds, hitName)
			}
		})
		b.Run(fmt.Sprintf("size=%d/miss/new", size), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				benchL16ProfileSink, benchL16FoundSink = buildPublicGuildProfile(snapshot.Guilds, "MissingGuild")
			}
		})
		b.Run(fmt.Sprintf("size=%d/miss/old_map", size), func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				benchL16ProfileSink, benchL16FoundSink = buildPublicGuildProfileMapRef(snapshot.Guilds, "MissingGuild")
			}
		})
	}
}

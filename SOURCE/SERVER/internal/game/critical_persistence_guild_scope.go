package game

import (
	"reflect"
	"slices"
	"strings"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

// Per-guild ownership (DOCS/server/server-correction-plan.md, W8). A keyed
// guild plan changes only the guilds, and the registry header, that differ
// between its retained and proposed registries. A guild referenced by a
// changed guild (alliance or war target) joins the scope, so a concurrent
// dissolution of that target conflicts instead of leaving a stale reference.

type criticalGuildPlan struct {
	registry      *model.GuildRegistry // live registry pointer when planned
	retained      *model.GuildRegistry
	proposed      *model.GuildRegistry
	guilds        map[uint16]bool
	readGuilds    map[uint16]bool
	absentMembers []string
	header        bool
	readHeader    bool
	keyed         bool
}

func registryHeader(r *model.GuildRegistry) model.GuildRegistry {
	header := *r
	header.Guilds = nil
	return header
}

func guildByID(r *model.GuildRegistry, id uint16) (model.Guild, bool) {
	for _, guild := range r.Guilds {
		if guild.ID == id {
			return guild, true
		}
	}
	return model.Guild{}, false
}

// guildPlanLookup uses a short scan for small snapshots and an index for
// larger ones. A lookup returns the first row with the requested ID.
func guildPlanLookup(guilds []model.Guild) func(uint16) *model.Guild {
	if len(guilds) < 32 {
		return func(id uint16) *model.Guild {
			for i := range guilds {
				if guilds[i].ID == id {
					return &guilds[i]
				}
			}
			return nil
		}
	}
	byID := make(map[uint16]*model.Guild, len(guilds))
	for i := range guilds {
		guild := &guilds[i]
		if byID[guild.ID] == nil {
			byID[guild.ID] = guild
		}
	}
	return func(id uint16) *model.Guild { return byID[id] }
}

// newCriticalGuildPlan computes the scope of a proposal. keyed false keeps
// the whole-registry semantics for producers that read across guilds.
func newCriticalGuildPlan(registry, retained, proposed *model.GuildRegistry, keyed bool) *criticalGuildPlan {
	plan := &criticalGuildPlan{registry: registry, retained: retained, proposed: proposed,
		guilds: make(map[uint16]bool), keyed: keyed}
	if !keyed {
		return plan
	}
	findRetained, findProposed := guildPlanLookup(retained.Guilds), guildPlanLookup(proposed.Guilds)
	for i := range retained.Guilds {
		guild := &retained.Guilds[i]
		if next := findProposed(guild.ID); next == nil || !reflect.DeepEqual(guild, next) {
			plan.guilds[guild.ID] = true
		}
	}
	for _, guild := range proposed.Guilds {
		if findRetained(guild.ID) == nil {
			plan.guilds[guild.ID] = true
		}
	}
	for _, id := range maps2Keys(plan.guilds) {
		if guild := findProposed(id); guild != nil {
			for _, target := range []uint16{guild.Ally, guild.WarTarget} {
				if target != 0 {
					plan.readGuild(target)
				}
			}
		}
	}
	plan.header = !reflect.DeepEqual(registryHeader(retained), registryHeader(proposed))
	return plan
}

func (plan *criticalGuildPlan) readGuild(id uint16) {
	if plan == nil || !plan.keyed || id == 0 || plan.guilds[id] {
		return
	}
	if plan.readGuilds == nil {
		plan.readGuilds = make(map[uint16]bool)
	}
	plan.readGuilds[id] = true
}

func (plan *criticalGuildPlan) readHeaderRow() {
	if plan == nil || !plan.keyed || plan.header {
		return
	}
	plan.readHeader = true
}

func (plan *criticalGuildPlan) requireNoGuild(character string) {
	character = strings.TrimSpace(character)
	if plan == nil || !plan.keyed || character == "" {
		return
	}
	for _, existing := range plan.absentMembers {
		if strings.EqualFold(existing, character) {
			return
		}
	}
	plan.absentMembers = append(plan.absentMembers, character)
}

func maps2Keys(m map[uint16]bool) []uint16 {
	keys := make([]uint16, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	return keys
}

// keys returns the declared participants, or nil for a whole-registry plan.
func (plan *criticalGuildPlan) keys() []store.GuildParticipant {
	if !plan.keyed {
		return nil
	}
	keys := make([]store.GuildParticipant, 0, len(plan.guilds)+len(plan.readGuilds)+len(plan.absentMembers)+1)
	if plan.header {
		keys = append(keys, store.GuildParticipant{})
	} else if plan.readHeader {
		keys = append(keys, store.GuildParticipant{ReadOnly: true})
	}
	for _, id := range maps2Keys(plan.guilds) {
		key := store.GuildParticipant{GuildID: id}
		if _, existed := guildByID(plan.retained, id); !existed {
			if _, present := guildByID(plan.proposed, id); present {
				key.Version = -1
			}
		}
		keys = append(keys, key)
	}
	for _, id := range maps2Keys(plan.readGuilds) {
		if plan.guilds[id] {
			continue
		}
		keys = append(keys, store.GuildParticipant{GuildID: id, ReadOnly: true})
	}
	slices.SortFunc(keys, func(a, b store.GuildParticipant) int { return int(a.GuildID) - int(b.GuildID) })
	absent := slices.Clone(plan.absentMembers)
	slices.SortFunc(absent, func(a, b string) int {
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})
	for _, character := range absent {
		keys = append(keys, store.GuildParticipant{ReadOnly: true, AbsentMember: character})
	}
	return keys
}

// matches reports whether the live registry equals want within the scope.
func (plan *criticalGuildPlan) matches(w *World, want *model.GuildRegistry) bool {
	if w.guilds != plan.registry {
		return false
	}
	live := w.criticalGuildSnapshot()
	if !plan.keyed {
		return reflect.DeepEqual(live, want)
	}
	for id := range plan.guilds {
		a, okA := guildByID(live, id)
		b, okB := guildByID(want, id)
		if okA != okB || okA && !reflect.DeepEqual(a, b) {
			return false
		}
	}
	for id := range plan.readGuilds {
		if plan.guilds[id] {
			continue
		}
		a, okA := guildByID(live, id)
		b, okB := guildByID(want, id)
		if okA != okB || okA && !reflect.DeepEqual(a, b) {
			return false
		}
	}
	return !(plan.header || plan.readHeader) || reflect.DeepEqual(registryHeader(live), registryHeader(want))
}

// unchanged checks the retained participants before installing a commit.
func (plan *criticalGuildPlan) unchanged(w *World) bool {
	if !plan.matches(w, plan.retained) {
		return false
	}
	if !plan.keyed {
		return true
	}
	for _, character := range plan.absentMembers {
		if guild, _ := w.guilds.FindByCharacter(character); guild != nil {
			return false
		}
	}
	for id := range plan.guilds {
		if _, existed := guildByID(plan.retained, id); existed {
			continue
		}
		if next, present := guildByID(plan.proposed, id); present && w.guilds.FindByName(next.Name) != nil {
			return false
		}
	}
	return true
}

// installed checks the committed participants before publication.
func (plan *criticalGuildPlan) installed(w *World) bool { return plan.matches(w, plan.proposed) }

// install applies the proposal. A keyed plan changes only its participants
// and keeps every other guild's live state.
func (plan *criticalGuildPlan) install(w *World) {
	if !plan.keyed {
		*w.guilds = *plan.proposed
		return
	}
	for id := range plan.guilds {
		next, present := guildByID(plan.proposed, id)
		index := slices.IndexFunc(w.guilds.Guilds, func(g model.Guild) bool { return g.ID == id })
		switch {
		case present && index >= 0:
			w.guilds.Guilds[index] = next
		case present:
			w.guilds.Guilds = append(w.guilds.Guilds, next)
		case index >= 0:
			w.guilds.Guilds = slices.Delete(w.guilds.Guilds, index, index+1)
		}
	}
	if plan.header {
		guilds := w.guilds.Guilds
		*w.guilds = registryHeader(plan.proposed)
		w.guilds.Guilds = guilds
	}
}

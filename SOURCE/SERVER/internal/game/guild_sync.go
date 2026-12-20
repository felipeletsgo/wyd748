package game

import (
	"errors"
	"expvar"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

// Guild synchronization between game processes (DOCS/server/server-correction-plan.md,
// W9 phase 3). With row versions enabled, every guild write carries the version
// of each row that it changes; a row that another process changed rejects the
// write. A notification from another process, or a rejected write, reloads the
// changed rows. A row whose guild has a write in flight is reloaded after it.

type guildRowStore interface {
	LoadGuildRowStates(ids []uint16) ([]store.GuildRowState, error)
}

var metricGuildSync = expvar.NewMap("world_guild_sync_total")

// guildSyncEvent is a notification (states nil) or a reload result.
type guildSyncEvent struct {
	ids    []uint16
	all    bool
	loaded bool
	states []store.GuildRowState
	err    error
}

// WithGuildRowVersions enables versioned guild writes and reloads. Enable it
// when other game processes write the same guild rows.
func WithGuildRowVersions() WorldOption {
	return func(w *World) { w.guildVersioning = true }
}

// NotifyGuildRows queues a reload of guild rows that another process
// changed; nil ids reloads every row. It may run on any goroutine.
func (w *World) NotifyGuildRows(ids []uint16) {
	w.commands <- command{queuedAt: time.Now(), guildSync: &guildSyncEvent{ids: ids, all: ids == nil}}
}

// loadGuildRowVersions replaces the boot registry with the rows and their
// versions, read together so that no version is newer than its content.
func (w *World) loadGuildRowVersions() error {
	rows, ok := w.store.(guildRowStore)
	if !ok {
		return errors.New("guild row versions need a PostgreSQL store")
	}
	states, err := rows.LoadGuildRowStates(nil)
	if err != nil {
		return err
	}
	registry := &model.GuildRegistry{Version: model.GuildRegistryVersion}
	w.guildVersions = make(map[uint16]int64, len(states))
	for _, state := range states {
		if state.GuildID == 0 {
			registry = state.Header
			registry.Guilds = nil
			w.guildVersions[0] = state.Version
		}
	}
	for _, state := range states {
		if state.GuildID != 0 && state.Present {
			registry.Guilds = append(registry.Guilds, state.Guild)
			w.guildVersions[state.GuildID] = state.Version
		}
	}
	if registry.Guilds == nil {
		registry.Guilds = []model.Guild{}
	}
	if err := registry.Validate(); err != nil {
		return fmt.Errorf("guild rows: %w", err)
	}
	registry.BindStoredWars(w.channel)
	if w.guilds == nil {
		w.guilds = registry
	} else {
		*w.guilds = *registry
	}
	return nil
}

// versionedGuildKeys lists the rows that a guild write changes or validates,
// each with the version this process holds: -1 for a row without a stored
// version. A whole-registry write names every known guild.
func (w *World) versionedGuildKeys(write criticalWrite) []store.GuildParticipant {
	if write.guildKeys != nil {
		readOnly := make(map[uint16]bool, len(write.guildKeys))
		absent := make([]string, 0)
		seenAbsent := make(map[string]bool)
		for _, key := range write.guildKeys {
			if key.AbsentMember != "" {
				name := strings.TrimSpace(key.AbsentMember)
				lower := strings.ToLower(name)
				if lower != "" && !seenAbsent[lower] {
					seenAbsent[lower] = true
					absent = append(absent, name)
				}
				continue
			}
			if prev, exists := readOnly[key.GuildID]; !exists || (prev && !key.ReadOnly) {
				readOnly[key.GuildID] = key.ReadOnly
			}
		}
		ids := make([]uint16, 0, len(readOnly))
		for id := range readOnly {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		keys := make([]store.GuildParticipant, 0, len(ids)+len(absent))
		for _, id := range ids {
			version, known := w.guildVersions[id]
			if !known {
				version = -1
			}
			keys = append(keys, store.GuildParticipant{GuildID: id, Version: version, ReadOnly: readOnly[id]})
		}
		slices.SortFunc(absent, func(a, b string) int {
			return strings.Compare(strings.ToLower(a), strings.ToLower(b))
		})
		for _, name := range absent {
			keys = append(keys, store.GuildParticipant{ReadOnly: true, AbsentMember: name})
		}
		return keys
	}
	ids := make([]uint16, 0, len(write.guilds.Guilds)+len(w.guildVersions)+1)
	ids = append(ids, 0)
	for _, guild := range write.guilds.Guilds {
		ids = append(ids, guild.ID)
	}
	for id := range w.guildVersions {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	keys := make([]store.GuildParticipant, 0, len(ids))
	for _, id := range ids {
		version, known := w.guildVersions[id]
		if !known {
			version = -1
		}
		keys = append(keys, store.GuildParticipant{GuildID: id, Version: version})
	}
	return keys
}

// advanceGuildVersions records the versions that a committed write made.
func (w *World) advanceGuildVersions(write criticalWrite) {
	for _, key := range write.guildVersionKeys {
		if key.ReadOnly || key.AbsentMember != "" {
			continue
		}
		if w.guildRefreshInFlight && w.guildRefreshCommitted == nil {
			w.guildRefreshCommitted = make(map[uint16]bool)
		}
		if w.guildRefreshCommitted != nil {
			w.guildRefreshCommitted[key.GuildID] = true
		}
		if key.GuildID != 0 {
			if _, present := guildByID(write.guilds, key.GuildID); !present {
				delete(w.guildVersions, key.GuildID)
				continue
			}
		}
		next := int64(1)
		if key.Version > 0 {
			next = key.Version + 1
		}
		if w.guildVersions == nil {
			w.guildVersions = make(map[uint16]int64)
		}
		w.guildVersions[key.GuildID] = next
	}
}

// guildConflict reloads the rows of a write that another process changed.
func (w *World) guildConflict(write criticalWrite, err error) {
	if !errors.Is(err, store.ErrGuildRowConflict) {
		return
	}
	metricGuildSync.Add("conflicts", 1)
	ids := make([]uint16, 0, len(write.guildVersionKeys))
	all := false
	for _, key := range write.guildVersionKeys {
		if key.AbsentMember != "" {
			all = true
			continue
		}
		ids = append(ids, key.GuildID)
	}
	w.requestGuildRefresh(ids, all)
}

func (w *World) requestGuildRefresh(ids []uint16, all bool) {
	if !w.guildVersioning {
		return
	}
	if w.guildRefreshPending == nil {
		w.guildRefreshPending = make(map[uint16]bool)
	}
	w.guildRefreshAll = w.guildRefreshAll || all
	for _, id := range ids {
		w.guildRefreshPending[id] = true
	}
	w.startGuildRefresh()
}

// startGuildRefresh reads the pending rows off the actor, one read at a time.
func (w *World) startGuildRefresh() {
	if w.guildRefreshInFlight || !w.guildRefreshAll && len(w.guildRefreshPending) == 0 {
		return
	}
	rows, ok := w.store.(guildRowStore)
	if !ok {
		return
	}
	var ids []uint16
	all := w.guildRefreshAll
	if !all {
		ids = make([]uint16, 0, len(w.guildRefreshPending))
		for id := range w.guildRefreshPending {
			ids = append(ids, id)
		}
	}
	w.guildRefreshPending, w.guildRefreshAll, w.guildRefreshInFlight = nil, false, true
	go func() {
		states, err := rows.LoadGuildRowStates(ids)
		w.commands <- command{queuedAt: time.Now(), guildSync: &guildSyncEvent{ids: ids, all: all, loaded: true, states: states, err: err}}
	}()
}

func (w *World) onGuildSync(event *guildSyncEvent) {
	if !event.loaded {
		w.requestGuildRefresh(event.ids, event.all)
		return
	}
	w.guildRefreshInFlight = false
	committed := w.guildRefreshCommitted
	w.guildRefreshCommitted = nil
	if event.err != nil {
		log.Printf("guild sync: reload failed: %v", event.err)
		w.requestGuildRefreshLater(event.ids, event.all)
		return
	}
	seen := make(map[uint16]bool, len(event.states))
	var deferred []uint16
	// A read that overlaps an acknowledged local write can return an old
	// row or an old absence. Row versions alone cannot order either case.
	for _, state := range event.states {
		seen[state.GuildID] = true
		if committed[state.GuildID] || !w.installGuildRow(state) {
			deferred = append(deferred, state.GuildID)
		}
	}
	if event.all {
		// A whole reload also removes guilds that no longer have a row.
		for _, guild := range slices.Clone(w.guilds.Guilds) {
			if !seen[guild.ID] && (committed[guild.ID] || !w.installGuildRow(store.GuildRowState{GuildID: guild.ID})) {
				deferred = append(deferred, guild.ID)
			}
		}
	}
	if len(deferred) > 0 {
		w.requestGuildRefreshLater(deferred, false)
	}
	w.refreshGuildMembers()
}

// Hold identity repairs across account writes. The latest installed roster
// remains authoritative even if several refreshes precede the acknowledgement.
func (w *World) refreshGuildMembers() {
	// Below the measured crossover, direct scans avoid the temporary map.
	if len(w.playersByID) >= 16 && w.guilds != nil {
		members := 0
		for i := range w.guilds.Guilds {
			members += len(w.guilds.Guilds[i].Members)
			if members >= 100 {
				w.refreshGuildRoster(true)
				return
			}
		}
	}
	w.refreshGuildRoster(false)
}

type guildMembership struct {
	guild  *model.Guild
	member *model.GuildMember
}

// Keep the common ASCII lookup allocation-free. Legacy names outside this
// representation use the registry's full EqualFold comparison.
type guildRefreshName [model.CharacterNameMaxLength]byte

func guildRefreshKey(name string) (guildRefreshName, bool) {
	var key guildRefreshName
	if len(name) > len(key) {
		return key, false
	}
	for i := 0; i < len(name); i++ {
		b := name[i]
		if b == 0 || b >= 128 {
			return key, false
		}
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		key[i] = b
	}
	return key, true
}

// Build a lookup for this refresh only. Do not retain pointers across registry swaps.
func (w *World) onlineMemberships() map[guildRefreshName]guildMembership {
	online := make(map[guildRefreshName]guildMembership, len(w.players))
	for _, p := range w.players {
		if p != nil && p.InWorld && p.Char != nil && p.Char.Name != "" && p.Session != nil {
			key, ok := guildRefreshKey(p.Char.Name)
			if !ok {
				return nil
			}
			online[key] = guildMembership{}
		}
	}
	left := len(online)
	if left == 0 {
		return nil
	}
	for i := range w.guilds.Guilds {
		guild := &w.guilds.Guilds[i]
		for j := range guild.Members {
			member := &guild.Members[j]
			key, ok := guildRefreshKey(member.Character)
			if !ok {
				return nil
			}
			if old, ok := online[key]; ok && old.guild == nil {
				online[key] = guildMembership{guild, member}
				left--
				if left == 0 {
					return online
				}
			}
		}
	}
	return online
}

func (w *World) refreshGuildRoster(batch bool) {
	var online map[guildRefreshName]guildMembership
	if batch {
		online = w.onlineMemberships()
	}
	for _, p := range w.players {
		if p == nil || !p.InWorld || p.Char == nil || p.Session == nil {
			continue
		}
		if w.criticalPlayerReserved(p) {
			if w.pendingGuildRepairs == nil {
				w.pendingGuildRepairs = make(map[*Player]*model.Char)
			}
			w.pendingGuildRepairs[p] = p.Char
			continue
		}
		delete(w.pendingGuildRepairs, p)
		w.repairConnectedGuildMember(p, online)
	}
}
func (w *World) repairConnectedGuildMember(p *Player, online map[guildRefreshName]guildMembership) {
	if w.shuttingDown || p.PersistencePoisoned || p.Session.IsClosed() || w.players[p.Session] != p || !p.InWorld {
		return
	}
	if p.Char.Name == "" {
		return
	}
	var match guildMembership
	if online == nil {
		match.guild, match.member = w.guildOf(p.Char)
	} else {
		key, _ := guildRefreshKey(p.Char.Name)
		match = online[key]
	}
	if w.repairResolvedMembership(p.Char, strings.TrimSpace(playerAccountName(p)), match.guild, match.member) {
		metricGuildSync.Add("members_repaired", 1)
		w.publishGuildIdentity(p)
	}
}
func (w *World) resumeGuildRepairs() {
	for p, ch := range w.pendingGuildRepairs {
		if p.Session == nil || p.Session.IsClosed() || w.players[p.Session] != p || p.Char != ch || !p.InWorld || p.PersistencePoisoned {
			delete(w.pendingGuildRepairs, p)
			continue
		}
		if !w.criticalPlayerReserved(p) {
			delete(w.pendingGuildRepairs, p)
			w.repairConnectedGuildMember(p, nil)
		}
	}
}

// requestGuildRefreshLater keeps rows pending; the tick retries them.
func (w *World) requestGuildRefreshLater(ids []uint16, all bool) {
	if w.guildRefreshPending == nil {
		w.guildRefreshPending = make(map[uint16]bool)
	}
	w.guildRefreshAll = w.guildRefreshAll || all
	for _, id := range ids {
		w.guildRefreshPending[id] = true
	}
}

// installGuildRow applies a newer row. It returns false while a write of the
// row is in flight; the row is then reloaded after that write.
func (w *World) installGuildRow(state store.GuildRowState) bool {
	if w.criticalGuildWholeReserved() || state.GuildID != 0 && w.criticalGuildIDReserved(state.GuildID) ||
		state.GuildID == 0 && w.criticalGuildReserved() {
		return false
	}
	if state.GuildID != 0 && state.Present {
		if w.criticalGuildNameReserved(state.Guild.Name) {
			return false
		}
		for _, member := range state.Guild.Members {
			if w.criticalGuildMemberReserved(member.Character) {
				return false
			}
		}
	}
	local, known := w.guildVersions[state.GuildID]
	if state.GuildID == 0 {
		if state.Present && state.Version > local {
			guilds := w.guilds.Guilds
			*w.guilds = *state.Header
			w.guilds.Guilds = guilds
			w.guilds.BindStoredWars(w.channel)
			w.guildVersions[0] = state.Version
			metricGuildSync.Add("installed", 1)
		}
		return true
	}
	index := slices.IndexFunc(w.guilds.Guilds, func(g model.Guild) bool { return g.ID == state.GuildID })
	recreated := false
	if state.Present && state.Version > 0 {
		if index < 0 {
			recreated = true
		} else {
			recreated = incarnationOf(&w.guilds.Guilds[index]) != incarnationOf(&state.Guild)
		}
	}
	switch {
	case state.Present && (state.Version > local || recreated):
		if recreated && index >= 0 {
			w.clearGuildInvitations(state.GuildID)
		}
		if index >= 0 {
			w.guilds.Guilds[index] = state.Guild
		} else {
			w.guilds.Guilds = append(w.guilds.Guilds, state.Guild)
		}
		if w.guildVersions == nil {
			w.guildVersions = make(map[uint16]int64)
		}
		w.guildVersions[state.GuildID] = state.Version
		metricGuildSync.Add("installed", 1)
	case !state.Present && (known || index >= 0):
		w.clearGuildInvitations(state.GuildID)
		if index >= 0 {
			w.guilds.Guilds = slices.Delete(w.guilds.Guilds, index, index+1)
		}
		delete(w.guildVersions, state.GuildID)
		metricGuildSync.Add("removed", 1)
	}
	return true
}

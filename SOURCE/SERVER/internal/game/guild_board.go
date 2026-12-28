package game

import (
	"cmp"
	"context"
	"log"
	"math"
	"slices"
	"strings"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

const (
	guildBoardInterval = 400 * time.Millisecond
	guildBoardTimeout  = 3 * time.Second
)

// guildPresenceStore reads online accounts of every channel process and the
// login history. Other stores report only the sessions of this process.
type guildPresenceStore interface {
	GuildAccountsOnline(ctx context.Context, accounts []string) (map[string]bool, error)
	GuildLastLogins(ctx context.Context, accounts []string) (map[string]time.Duration, error)
}

func (w *World) onGuildBoardRequest(s *net.Session, pkt []byte) {
	p := w.players[s]
	q, ok := wire.ParseGuildBoardRequest(pkt)
	if !ok || p == nil || !p.InWorld || p.Char == nil || p.PersistencePoisoned {
		return
	}
	if p.lastGuildBoardID != 0 && int32(q.ID-p.lastGuildBoardID) <= 0 {
		return
	}
	p.lastGuildBoardID = q.ID
	now := w.now()
	if now.Before(p.nextGuildBoard) || p.guildBoardRead != nil {
		s.Send(wire.BuildGuildBoardState(wire.GuildBoardState{ID: q.ID, Status: wire.GuildBusy}))
		return
	}
	p.nextGuildBoard = now.Add(guildBoardInterval)
	w.sendGuildBoard(s, p, q, w.applyGuildBoardRequest(s, p, q))
}

// applyGuildBoardRequest starts one action. The existing guild operations
// report the durable result in the message panel after the acknowledgement.
func (w *World) applyGuildBoardRequest(s *net.Session, p *Player, q wire.GuildBoardRequest) byte {
	guild, actor := w.guildOf(p.Char)
	if guild == nil {
		return wire.GuildNone
	}
	if q.Action == wire.GuildBrowse {
		return wire.GuildOK
	}
	if w.criticalGuildMutationReserved(p) {
		return wire.GuildBusy
	}
	if q.Action == wire.GuildLeave {
		if w.guildLeaveReserved(p) {
			return wire.GuildBusy
		}
		w.guildCommandLeave(s, p, "")
		return wire.GuildOK
	}
	if actor.Rank != model.GuildRankLeader && (q.Action != wire.GuildExpel || !model.IsSubLeader(actor.Rank)) {
		return wire.GuildNotAllowed
	}
	switch q.Action {
	case wire.GuildEndAlliance:
		if guild.Ally == 0 {
			return wire.GuildUnavailable
		}
		w.endGuildAlliance(s, p, guild)
		return wire.GuildOK
	case wire.GuildCancelWar:
		if guild.WarTarget == 0 {
			return wire.GuildUnavailable
		}
		w.cancelGuildWar(s, guild)
		return wire.GuildOK
	}

	target := guild.Member(q.Target)
	if target == nil || target == actor {
		return wire.GuildUnavailable
	}
	online := w.guildPlayerByName(target.Character)
	if online != nil && (!online.InWorld || online.Char == nil || online.Session == nil || online.Session.IsClosed()) {
		online = nil
	}
	if online != nil && w.criticalGuildMutationReserved(online) {
		return wire.GuildBusy
	}
	switch q.Action {
	case wire.GuildExpel:
		if !model.CanDeprivate(actor.Rank, target.Rank) {
			return wire.GuildNotAllowed
		}
		if online != nil {
			w.expelGuildMember(s, p, guild, online)
		} else {
			w.changeAbsentGuildMember(p, guild.ID, target.Character, func(private *World, guild *model.Guild) {
				private.removeGuildMember(guild, target.Character)
			}, "_WG_S_Was_Expelled_From_Guild", "Save failed. Nobody was expelled.")
		}
	case wire.GuildPromote:
		rank, free := guild.FreeSubLeaderRank()
		if target.Rank != model.GuildRankMember || !free {
			return wire.GuildUnavailable
		}
		if online != nil {
			w.guildCommandSubLeader(s, p, target.Character)
		} else {
			w.setAbsentGuildRank(p, guild.ID, target.Character, rank, "_WG_S_Now_Sub_Leader",
				"Save failed. The promotion was not applied.")
		}
	case wire.GuildDemote:
		if !model.IsSubLeader(target.Rank) {
			return wire.GuildUnavailable
		}
		// The registry owns the rank. The commit repairs an online character.
		w.setAbsentGuildRank(p, guild.ID, target.Character, model.GuildRankMember, "_WG_S_No_Longer_Sub_Leader",
			"Save failed. The sub-leader was not changed.")
	default:
		return wire.GuildUnavailable
	}
	return wire.GuildOK
}

func (w *World) endGuildAlliance(s *net.Session, p *Player, guild *model.Guild) {
	if w.criticalWrites != nil {
		w.guildChangeAdmission(p, w.queueGuildAlliance(p, guild, 0))
		return
	}
	snapshot := w.snapshotGuilds()
	guild.Ally = 0
	if err := w.saveGuildState(p.Account); err != nil {
		w.restoreGuilds(snapshot)
		s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_Alliance_Was_Not_Changed")))
		return
	}
	s.Send(wire.MessagePanel(w.msg("_NN_Ally_Stop")))
}

func (w *World) setAbsentGuildRank(p *Player, id uint16, character string, rank byte, done, failure string) {
	w.changeAbsentGuildMember(p, id, character, func(_ *World, guild *model.Guild) {
		guild.Member(character).Rank = rank
	}, done, failure)
}

// changeAbsentGuildMember changes only the canonical registry. The character
// can be offline or in another process. World entry and the guild row refresh
// repair the copied GuildID and GuildRank.
func (w *World) changeAbsentGuildMember(p *Player, id uint16, character string,
	change func(private *World, guild *model.Guild), done, failure string) {
	publish := func() {
		p.Session.Send(wire.MessagePanel(w.msgFor(p, done, character)))
		w.repairGuildCharacter(character)
		log.Printf("[#%d] GUILD board guild=%d character=%q change=%s", p.Session.ID, id, character, done)
	}
	if w.criticalWrites != nil {
		proposed := w.criticalGuildSnapshot()
		change(&World{guilds: proposed}, proposed.FindByID(id))
		w.guildChangeAdmission(p, w.queueGuildRegistryChange(p, []*Player{p}, proposed, nil, failure, publish))
		return
	}
	snapshot := w.snapshotGuilds()
	change(w, w.guilds.FindByID(id))
	if err := w.saveGuildState(p.Account); err != nil {
		w.restoreGuilds(snapshot)
		p.Session.Send(wire.MessagePanel(w.trFor(p, failure)))
		log.Printf("[#%d] ERROR guild board: %v", p.Session.ID, err)
		return
	}
	publish()
}

// repairGuildCharacter updates a character of this process after a registry
// change. A character with a pending write waits for its acknowledgement.
func (w *World) repairGuildCharacter(character string) {
	owner, member := w.globalPlayerByName(character)
	if member == nil || member.Char == nil || member.Session == nil || !member.InWorld {
		return
	}
	repair := func() {
		if owner.criticalPlayerReserved(member) {
			if owner.pendingGuildRepairs == nil {
				owner.pendingGuildRepairs = make(map[*Player]*model.Char)
			}
			owner.pendingGuildRepairs[member] = member.Char
			return
		}
		owner.repairConnectedGuildMember(member, nil)
	}
	if owner != w {
		w.cluster.inWorld(owner, repair)
		return
	}
	repair()
}

// sendGuildBoard reads presence off the actor and answers on the actor.
func (w *World) sendGuildBoard(s *net.Session, p *Player, q wire.GuildBoardRequest, status byte) {
	guild, actor := w.guildOf(p.Char)
	state := wire.GuildBoardState{ID: q.ID, Status: status}
	if guild == nil {
		state.Status = wire.GuildNone
		s.Send(wire.BuildGuildBoardState(state))
		return
	}
	state.Guild, state.Name, state.Rank = guild.ID, guild.Name, actor.Rank
	state.Kingdom, state.Fame = guild.Kingdom, guild.Fame
	if ally := w.guilds.FindByID(guild.Ally); ally != nil {
		state.Ally = ally.Name
	}
	if target := w.guilds.FindByID(guild.WarTarget); target != nil {
		state.War = target.Name
	}
	members := slices.Clone(guild.Members)
	online := make(map[string]bool)
	for i := range members {
		members[i].Account = accountSessionKey(members[i].Account)
		if w.accountSessions[members[i].Account] != nil {
			online[members[i].Account] = true
		}
	}
	reader, ok := w.store.(guildPresenceStore)
	if !ok {
		s.Send(wire.BuildGuildBoardState(guildBoardPage(state, q.Offset, members, online, nil)))
		return
	}
	read := &q
	p.guildBoardRead = read
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), guildBoardTimeout)
		defer cancel()
		result, err := readGuildBoard(ctx, reader, state, q.Offset, members, online)
		w.commands <- command{queuedAt: time.Now(), apply: func() {
			// A return to character selection clears the read, also for the same slot.
			if w.players[s] != p || p.guildBoardRead != read {
				return
			}
			p.guildBoardRead = nil
			if err != nil {
				log.Printf("[#%d] guild board guild=%d: %v", s.ID, state.Guild, err)
				result = wire.GuildBoardState{ID: q.ID, Status: wire.GuildBusy}
			} else if guild, actor := w.guildOf(p.Char); guild == nil {
				result = wire.GuildBoardState{ID: q.ID, Status: wire.GuildNone}
			} else if guild.ID != state.Guild {
				result = wire.GuildBoardState{ID: q.ID, Status: wire.GuildBusy}
			} else {
				result.Rank = actor.Rank
			}
			s.Send(wire.BuildGuildBoardState(result))
		}}
	}()
}

func readGuildBoard(ctx context.Context, reader guildPresenceStore, state wire.GuildBoardState, offset uint32,
	members []model.GuildMember, online map[string]bool) (wire.GuildBoardState, error) {
	accounts := make([]string, len(members))
	for i := range members {
		accounts[i] = members[i].Account
	}
	remote, err := reader.GuildAccountsOnline(ctx, accounts)
	if err != nil {
		return state, err
	}
	for account := range remote {
		online[account] = true
	}
	sortGuildBoard(members, online)
	start, end := guildBoardRange(len(members), offset)
	accounts = accounts[:0]
	for _, member := range members[start:end] {
		accounts = append(accounts, member.Account)
	}
	logins, err := reader.GuildLastLogins(ctx, accounts)
	if err != nil {
		return state, err
	}
	return guildBoardPage(state, offset, members, online, logins), nil
}

// sortGuildBoard lists online members first, then the higher rank.
func sortGuildBoard(members []model.GuildMember, online map[string]bool) {
	slices.SortFunc(members, func(a, b model.GuildMember) int {
		if online[a.Account] != online[b.Account] {
			if online[a.Account] {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.Rank, a.Rank),
			strings.Compare(strings.ToLower(a.Character), strings.ToLower(b.Character)))
	})
}

func guildBoardRange(total int, offset uint32) (int, int) {
	if total == 0 {
		return 0, 0
	}
	last := (total - 1) / wire.GuildBoardPage * wire.GuildBoardPage
	start := int(min(uint64(offset), uint64(last)))
	return start, min(start+wire.GuildBoardPage, total)
}

func guildBoardPage(state wire.GuildBoardState, offset uint32, members []model.GuildMember,
	online map[string]bool, logins map[string]time.Duration) wire.GuildBoardState {
	sortGuildBoard(members, online)
	start, end := guildBoardRange(len(members), offset)
	state.Offset, state.Total = uint32(start), uint32(len(members))
	for _, member := range members {
		if online[member.Account] && state.Online < math.MaxUint16 {
			state.Online++
		}
	}
	for _, member := range members[start:end] {
		row := wire.GuildBoardRow{Name: member.Character, Rank: member.Rank,
			Online: online[member.Account], LoginAge: wire.GuildLoginUnknown}
		if age, ok := logins[member.Account]; ok {
			row.LoginAge = uint32(min(max(age/time.Second, 0), math.MaxUint32-1))
		}
		state.Rows = append(state.Rows, row)
	}
	return state
}

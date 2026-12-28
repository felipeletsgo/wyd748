package game

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

// guildStore exposes transactional guild/account persistence through a minimal
// optional interface, following the tradeBatchStore pattern.
type guildStore interface {
	LoadGuilds() (*model.GuildRegistry, error)
	SaveGameState(guilds *model.GuildRegistry, accounts ...*model.Account) error
}

// guildInviteTTL follows party invitations: forgotten invitations must expire.
const guildInviteTTL = 30 * time.Second

// saveGuildState saves the registry and affected accounts in one transaction.
// An unavailable transaction is rejected rather than persisting half a change.
func (w *World) saveGuildState(accounts ...*model.Account) error {
	if w.criticalGuildReserved() {
		return guildConflict.busy()
	}
	if err := w.syncPersistenceAllowed("guild state"); err != nil {
		return err
	}
	gs, ok := w.store.(guildStore)
	if !ok {
		return fmt.Errorf("current store does not support guild persistence")
	}
	warsBefore, channelsBefore := w.guilds.Wars.Clone(), maps.Clone(w.guilds.ChannelWars)
	w.pruneGuildWarReferences()
	err := gs.SaveGameState(w.guilds, w.durableAccounts(accounts...)...)
	if err != nil {
		w.guilds.Wars, w.guilds.ChannelWars = warsBefore, channelsBefore
	}
	return err
}

// Authorization errors are separate from presentation for tests without a session.
var (
	errGuildMissing   = errors.New("character does not belong to a guild")
	errGuildNotLeader = errors.New("action allowed only for the leader")
)

// requireGuildLeader resolves membership and requires leadership. Invite and
// expel commands share this rule and translate its errors into panel messages.
func (w *World) requireGuildLeader(ch *model.Char) (*model.Guild, error) {
	guild, member := w.guildOf(ch)
	if guild == nil {
		return nil, errGuildMissing
	}
	if member.Rank != model.GuildRankLeader {
		return nil, errGuildNotLeader
	}
	return guild, nil
}

// guildAuthMessageKey selects a complete localized authorization notice.
func guildAuthMessageKey(err error, leaderNotice string) string {
	if errors.Is(err, errGuildNotLeader) {
		return leaderNotice
	}
	return "_WG_Do_Not_Belong_Guild"
}

// guildOf resolves membership through the canonical registry.
func (w *World) guildOf(ch *model.Char) (*model.Guild, *model.GuildMember) {
	if w.guilds == nil || ch == nil || ch.Name == "" {
		return nil, nil
	}
	return w.guilds.FindByCharacter(ch.Name)
}

func playerAccountName(p *Player) string {
	if p == nil || p.Account == nil {
		return ""
	}
	return p.Account.Name
}

func accountOtherSlotUsesName(account *model.Account, excludedSlot int, name string) bool {
	if account == nil || strings.TrimSpace(name) == "" {
		return false
	}
	for i := range account.Chars {
		if i != excludedSlot && strings.EqualFold(account.Chars[i].Name, name) {
			return true
		}
	}
	return false
}

// characterHoldsGuildMembership reports whether removing ch from account slot
// would orphan or abandon an active guild membership. A Mortal/Arch twin on the
// same account that retains the shared name keeps the membership bound.
func (w *World) characterHoldsGuildMembership(account *model.Account, slot int, ch *model.Char) bool {
	if ch == nil || strings.TrimSpace(ch.Name) == "" {
		return false
	}
	if slot >= 0 && accountOtherSlotUsesName(account, slot, ch.Name) {
		return false
	}
	if w.guilds == nil {
		return ch.GuildID != 0
	}
	guild, member := w.guildOf(ch)
	if guild == nil {
		return false
	}
	if member != nil && account != nil && strings.TrimSpace(member.Account) != "" &&
		strings.TrimSpace(account.Name) != "" &&
		!strings.EqualFold(strings.TrimSpace(member.Account), strings.TrimSpace(account.Name)) {
		return false
	}
	return true
}

// repairGuildState reconciles denormalized character fields at login with the
// canonical registry, including offline dissolution or rank changes. It returns
// whether the caller needs to persist the repair.
func (w *World) repairGuildState(ch *model.Char, accountName ...string) bool {
	if ch == nil || ch.Name == "" {
		return false
	}
	acct := ""
	if len(accountName) > 0 {
		acct = strings.TrimSpace(accountName[0])
	}
	guild, member := w.guildOf(ch)
	return w.repairResolvedMembership(ch, acct, guild, member)
}

func (w *World) repairResolvedMembership(ch *model.Char, acct string, guild *model.Guild, member *model.GuildMember) bool {
	if guild != nil && member != nil && acct != "" &&
		strings.TrimSpace(member.Account) != "" &&
		!strings.EqualFold(strings.TrimSpace(member.Account), acct) {
		guild, member = nil, nil
	}
	if guild == nil {
		if ch.GuildID == 0 && ch.GuildRank == 0 {
			return false
		}
		log.Printf("guild: %q referenced missing guild %d; state cleared",
			ch.Name, ch.GuildID)
		ch.GuildID, ch.GuildRank = 0, 0
		return true
	}
	capeChanged := alignGuildCape(ch, guild.Kingdom)
	if capeChanged && ch.Score != nil {
		w.recalcPlayer(ch)
	}
	if ch.GuildID == guild.ID && ch.GuildRank == member.Rank {
		return capeChanged
	}
	log.Printf("guild: %q repaired to guild=%d rank=%d (previous guild=%d rank=%d)",
		ch.Name, guild.ID, member.Rank, ch.GuildID, ch.GuildRank)
	ch.GuildID, ch.GuildRank = guild.ID, member.Rank
	return true
}

// onlineGuildMembers returns connected players belonging to the given guild.
func (w *World) onlineGuildMembers(guildID uint16) []*Player {
	if guildID == 0 {
		return nil
	}
	var members []*Player
	for _, p := range w.globalPlayers() {
		if p.InWorld && p.Char != nil && p.Char.GuildID == guildID {
			members = append(members, p)
		}
	}
	return members
}

// publishGuildIdentity sends only the updates needed after GuildID/GuildLevel
// changes. Guild mark/rank changes must not recreate movement or coordinates.
func (w *World) publishGuildIdentity(p *Player) {
	if p == nil || p.Char == nil || !p.InWorld || p.Session == nil {
		return
	}
	owner := w.playerWorld(p)
	if owner == nil {
		return
	}
	if owner != w {
		w.cluster.inWorld(owner, func() { owner.publishGuildIdentity(p) })
		return
	}
	w.syncPlayerChaos(p)
	p.Session.Send(playerScorePacket(p))
	p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
}

// sendGuildChat delivers '-' channel text only to online members. Preserve the
// prefix: the client uses its first character for color and text offset.
func (w *World) sendGuildChat(sender *Player, message string) {
	if sender == nil || sender.Char == nil || message == "" {
		return
	}
	guild, _ := w.guildOf(sender.Char)
	if guild == nil {
		sender.Session.Send(wire.MessagePanel(w.msgFor(sender, "_WG_Do_Not_Belong_Guild")))
		log.Printf("[#%d] guild chat rejected: %q does not belong to a guild",
			sender.Session.ID, sender.Char.Name)
		return
	}
	delivered := 0
	for _, member := range w.globalPlayers() {
		if member == sender || member.Char.GuildID != guild.ID || guild.Member(member.Char.Name) == nil {
			continue // The sender's client already inserted the local line.
		}
		queueChat(member.Session, wire.MessageWhisper(0, sender.Char.Name, message, 3))
		delivered++
	}
	w.outbox.publish(outboxGuildChat, outboxPayload{Sender: sender.Char.Name, Message: message, GuildID: guild.ID})
	// Record delivery count; the sender's local line alone does not prove delivery.
	log.Printf("[#%d] GUILD chat %q -> guild %d (%d online member(s) excluding sender)",
		sender.Session.ID, sender.Char.Name, guild.ID, delivered)
}

// ---------------------------------------------------------------------------
// Commands
// ---------------------------------------------------------------------------

func newGuild(id uint16, name string, leader *Player, now time.Time) model.Guild {
	return model.Guild{
		ID: id, Name: name, Kingdom: characterKingdom(leader.Char), Citizenship: leader.Char.Citizenship,
		CreatedAt: now, Incarnation: rand.Text(),
		Members: []model.GuildMember{{Character: leader.Char.Name, Account: leader.Account.Name,
			Rank: model.GuildRankLeader, JoinedAt: now}},
	}
}

func (w *World) guildCommandCreate(s *net.Session, p *Player, arg string) {
	if w.criticalGuildMutationReserved(p) {
		return
	}
	name := strings.TrimSpace(arg)
	if name == "" {
		s.Send(wire.MessagePanel(w.msg("_WG_Usage_Create_Guild_Name")))
		return
	}
	if err := model.ValidateGuildName(name); err != nil {
		s.Send(wire.MessagePanel(w.msg("_WG_Invalid_Guild_Name")))
		log.Printf("[#%d] /create rejected: %v", s.ID, err)
		return
	}
	if guild, _ := w.guildOf(p.Char); guild != nil {
		s.Send(wire.MessagePanel(w.msg("_WG_Already_Belong_Guild")))
		return
	}
	if w.guilds.FindByName(name) != nil {
		s.Send(wire.MessagePanel(w.msg("_WG_Guild_Name_Already_Exists")))
		return
	}
	id, err := w.guilds.NextGuildID()
	if err != nil {
		s.Send(wire.MessagePanel(w.msg("_WG_Guild_Limit_Reached")))
		log.Printf("[#%d] /create: %v", s.ID, err)
		return
	}
	if w.criticalWrites != nil {
		if err := w.queueGuildCreate(p, name); err != nil {
			s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_Guild_Was_Not_Created")))
			log.Printf("[#%d] ERROR /create admission %q: %v", s.ID, name, err)
		}
		return
	}

	previousGuilds := w.guilds.Guilds
	oldID, oldRank := p.Char.GuildID, p.Char.GuildRank
	w.guilds.Guilds = append(w.guilds.Guilds, newGuild(id, name, p, w.now().UTC()))
	p.Char.GuildID, p.Char.GuildRank = id, model.GuildRankLeader

	if err := w.saveGuildState(p.Account); err != nil {
		w.guilds.Guilds = previousGuilds
		p.Char.GuildID, p.Char.GuildRank = oldID, oldRank
		s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_Guild_Was_Not_Created")))
		log.Printf("[#%d] ERROR /create %q: %v", s.ID, name, err)
		return
	}
	s.Send(wire.MessagePanel(w.msg("_WG_Guild_Q_Created", name)))
	w.publishGuildIdentity(p)
	log.Printf("[#%d] GUILD created id=%d %q by %q", s.ID, id, name, p.Char.Name)
}

func (w *World) guildCommandInvite(s *net.Session, p *Player, arg string) {
	if w.criticalGuildMutationReserved(p) {
		return
	}
	target := strings.TrimSpace(arg)
	if target == "" {
		s.Send(wire.MessagePanel(w.msg("_WG_Usage_Invite_Name")))
		return
	}
	guild, err := w.requireGuildLeader(p.Char)
	if err != nil {
		w.panel(s, guildAuthMessageKey(err, "_WG_Only_Leader_Can_Invite"))
		return
	}
	if strings.EqualFold(target, p.Char.Name) {
		s.Send(wire.MessagePanel(w.msg("_WG_Already_Guild")))
		return
	}
	// Without a character/account index, only online players can be invited.
	// Offline invitations would require scanning every account.
	invited := w.guildPlayerByName(target)
	if invited == nil || invited.Char == nil {
		s.Send(wire.MessagePanel(w.msg("_NN_Not_Connected")))
		return
	}
	if other, _ := w.guildOf(invited.Char); other != nil {
		s.Send(wire.MessagePanel(w.msg("_WG_Player_Already_Belongs_Guild")))
		return
	}
	if w.criticalGuildMutationReserved(invited) {
		return
	}
	if characterKingdom(invited.Char) != guild.Kingdom {
		s.Send(wire.MessagePanel(w.msg("_WG_Player_Belongs_Another_Kingdom")))
		return
	}
	invited.setGuildInvitation(guild, w.now().Add(guildInviteTTL))
	invited.Session.Send(wire.MessagePanel(w.msgFor(invited, "_WG_S_Invited_Guild_S_Type_Accept", p.Char.Name, guild.Name)))
	s.Send(wire.MessagePanel(w.msg("_WG_Invitation_Sent_S", invited.Char.Name)))
	log.Printf("[#%d] GUILD invitation %q -> %q (guild %d)", s.ID, p.Char.Name, invited.Char.Name, guild.ID)
}

func (w *World) guildCommandAccept(s *net.Session, p *Player, _ string) {
	if w.criticalGuildMutationReserved(p) {
		return
	}
	if p.GuildInviteFrom == 0 || w.now().After(p.GuildInviteUntil) {
		p.clearGuildInvitation()
		s.Send(wire.MessagePanel(w.msg("_WG_Have_No_Valid_Guild_Invitation")))
		return
	}
	if guild, _ := w.guildOf(p.Char); guild != nil {
		p.clearGuildInvitation()
		s.Send(wire.MessagePanel(w.msg("_WG_Already_Belong_Guild")))
		return
	}
	guild := w.guilds.FindByID(p.GuildInviteFrom)
	if guild == nil || incarnationOf(guild) != p.guildInviteInstance {
		p.clearGuildInvitation()
		s.Send(wire.MessagePanel(w.msg("_WG_Guild_No_Longer_Exists")))
		return
	}
	if characterKingdom(p.Char) != guild.Kingdom {
		p.clearGuildInvitation()
		s.Send(wire.MessagePanel(w.msg("_WG_Do_Not_Belong_Guilds_Kingdom")))
		return
	}
	if w.criticalWrites != nil {
		if err := w.queueGuildJoin(p, p, guild, 0, 0, true); err != nil {
			s.Send(wire.MessagePanel(w.msg("_WG_Guild_Persistence_Unavailable_Try_Again_Later")))
			log.Printf("[#%d] ERROR /accept admission: %v", s.ID, err)
		}
		return
	}

	previousMembers := append([]model.GuildMember(nil), guild.Members...)
	oldID, oldRank := p.Char.GuildID, p.Char.GuildRank
	guild.Members = append(guild.Members, model.GuildMember{
		Character: p.Char.Name,
		Account:   p.Account.Name,
		Rank:      model.GuildRankMember,
		JoinedAt:  w.now().UTC(),
	})
	p.Char.GuildID, p.Char.GuildRank = guild.ID, model.GuildRankMember

	if err := w.saveGuildState(p.Account); err != nil {
		guild.Members = previousMembers
		p.Char.GuildID, p.Char.GuildRank = oldID, oldRank
		s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_Did_Not_Join_Guild")))
		log.Printf("[#%d] ERROR /accept: %v", s.ID, err)
		return
	}
	p.clearGuildInvitation()
	w.publishGuildIdentity(p)
	s.Send(wire.MessagePanel(w.msg("_WG_Joined_Guild_S", guild.Name)))
	w.announceToGuild(guild.ID, fmt.Sprintf("%s joined the guild.", p.Char.Name), p)
	log.Printf("[#%d] GUILD %q joined guild %d", s.ID, p.Char.Name, guild.ID)
}

// removeGuildMember removes canonical membership and resolves succession,
// returning whether the guild dissolved and the promoted character, if any.
func (w *World) removeGuildMember(guild *model.Guild, character string) (dissolved bool, promoted string) {
	kept := guild.Members[:0:0]
	var removedRank byte
	for _, member := range guild.Members {
		if strings.EqualFold(member.Character, character) {
			removedRank = member.Rank
			continue
		}
		kept = append(kept, member)
	}
	guild.Members = kept
	if len(guild.Members) == 0 {
		// The last member left: dissolve rather than leave an orphan guild.
		id := guild.ID
		for i := range w.guilds.Guilds {
			if w.guilds.Guilds[i].ID == id {
				w.guilds.Guilds = slices.Delete(w.guilds.Guilds, i, i+1)
				break
			}
		}
		for i := range w.guilds.Guilds {
			remaining := &w.guilds.Guilds[i]
			if remaining.Ally == id {
				remaining.Ally = 0
			}
			if remaining.WarTarget == id {
				remaining.WarTarget = 0
			}
		}
		return true, ""
	}
	if removedRank == model.GuildRankLeader {
		// The oldest member, first in the list, succeeds the leader.
		guild.Members[0].Rank = model.GuildRankLeader
		return false, guild.Members[0].Character
	}
	return false, ""
}

// applyGuildMembership synchronizes online character fields after a registry change.
func (w *World) applyGuildMembership(character string, guildID uint16, rank byte) *Player {
	target := w.guildPlayerByName(character)
	if target == nil || target.Char == nil {
		return nil
	}
	target.Char.GuildID, target.Char.GuildRank = guildID, rank
	return target
}

// guildLeaveReserved reports a pending write of a participant. The departure of
// the leader also updates the account of the first remaining member.
func (w *World) guildLeaveReserved(p *Player) bool {
	if w.criticalGuildMutationReserved(p) {
		return true
	}
	guild, actor := w.guildOf(p.Char)
	if guild == nil || actor.Rank != model.GuildRankLeader {
		return false
	}
	for _, successor := range guild.Members {
		if !strings.EqualFold(successor.Character, p.Char.Name) {
			return w.criticalGuildMutationReserved(w.guildPlayerByName(successor.Character))
		}
	}
	return false
}

func (w *World) guildCommandLeave(s *net.Session, p *Player, _ string) {
	if w.guildLeaveReserved(p) {
		return
	}
	guild, _ := w.guildOf(p.Char)
	if guild == nil {
		s.Send(wire.MessagePanel(w.msg("_WG_Do_Not_Belong_Guild")))
		return
	}
	guildID, guildName := guild.ID, guild.Name
	if w.criticalWrites != nil {
		w.guildChangeAdmission(p, w.queueGuildDeparture(p, p, guild, true))
		return
	}
	snapshot := w.snapshotGuilds()
	oldID, oldRank := p.Char.GuildID, p.Char.GuildRank

	dissolved, promoted := w.removeGuildMember(guild, p.Char.Name)
	p.Char.GuildID, p.Char.GuildRank = 0, 0

	accounts := []*model.Account{p.Account}
	var promotedPlayer *Player
	if promoted != "" {
		promotedPlayer = w.applyGuildMembership(promoted, guildID, model.GuildRankLeader)
		if promotedPlayer != nil && promotedPlayer.Account != p.Account {
			accounts = append(accounts, promotedPlayer.Account)
		}
	}
	if err := w.saveGuildState(accounts...); err != nil {
		w.restoreGuilds(snapshot)
		p.Char.GuildID, p.Char.GuildRank = oldID, oldRank
		if promotedPlayer != nil {
			w.repairGuildState(promotedPlayer.Char, playerAccountName(promotedPlayer))
		}
		s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_Still_Guild")))
		log.Printf("[#%d] ERROR /leave: %v", s.ID, err)
		return
	}
	if dissolved {
		w.clearGuildInvitations(guildID)
		log.Printf("[#%d] GUILD %d %q dissolved (last member left)", s.ID, guildID, guildName)
	}
	s.Send(wire.MessagePanel(w.msg("_WG_Left_Guild_S", guildName)))
	w.publishGuildIdentity(p)
	if promoted != "" {
		w.publishGuildIdentity(promotedPlayer)
		w.announceToGuild(guildID, fmt.Sprintf("%s now leads the guild.", promoted), nil)
	}
	log.Printf("[#%d] GUILD %q left guild %d", s.ID, p.Char.Name, guildID)
}

func (w *World) guildCommandExpel(s *net.Session, p *Player, arg string) {
	if w.criticalGuildMutationReserved(p) {
		return
	}
	target := strings.TrimSpace(arg)
	if target == "" {
		s.Send(wire.MessagePanel(w.msg("_WG_Usage_Expel_Name")))
		return
	}
	guild, err := w.requireGuildLeader(p.Char)
	if err != nil {
		w.panel(s, guildAuthMessageKey(err, "_WG_Only_Leader_Can_Remove_Members"))
		return
	}
	if strings.EqualFold(target, p.Char.Name) {
		s.Send(wire.MessagePanel(w.msg("_WG_Type_Leave_Leave_Guild")))
		return
	}
	victim := guild.Member(target)
	if victim == nil {
		s.Send(wire.MessagePanel(w.msg("_WG_Player_Not_Guild")))
		return
	}
	// Only online members can be expelled without a character/account index
	// for updating the persisted account of an offline member.
	victimPlayer := w.guildPlayerByName(victim.Character)
	if victimPlayer == nil || victimPlayer.Char == nil {
		s.Send(wire.MessagePanel(w.msg("_WG_Can_Only_Expel_Members_Who_Online")))
		return
	}
	// The native packet requires a strictly higher rank.
	if _, actor := w.guildOf(p.Char); actor != nil && !model.CanDeprivate(actor.Rank, victim.Rank) {
		s.Send(wire.MessagePanel(w.msg("_WG_Cannot_Expel_Member")))
		return
	}
	w.expelGuildMember(s, p, guild, victimPlayer)
}

// onGuildDeprivate handles 0x28C _MSG_Deprivate, the UI expel button. Unlike
// /expel's character-name lookup, it carries the target client ID in Parm@12.
// DoDeprivate requires a strictly higher rank: sub-leaders may expel ordinary
// members and the leader may expel anyone below them, never peers or the leader.
func (w *World) onGuildDeprivate(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || p.Char == nil || !p.InWorld || len(pkt) < 16 {
		return
	}
	if w.criticalGuildMutationReserved(p) {
		return
	}
	targetID := uint16(binary.LittleEndian.Uint32(pkt[12:16]))
	guild, actor := w.guildOf(p.Char)
	if guild == nil {
		s.Send(wire.MessagePanel(w.msg("_WG_Do_Not_Belong_Guild")))
		return
	}
	target := w.playerByID(targetID)
	if target == nil || target.Char == nil || !w.playersShareGameplaySpace(p, target) {
		s.Send(wire.MessagePanel(w.msg("_NN_Not_Connected")))
		log.Printf("[#%d] 0x28C target %d not found", s.ID, targetID)
		return
	}
	if target == p {
		s.Send(wire.MessagePanel(w.msg("_WG_Type_Leave_Leave_Guild")))
		return
	}
	victim := guild.Member(target.Char.Name)
	if victim == nil {
		s.Send(wire.MessagePanel(w.msg("_WG_Player_Not_Guild")))
		return
	}
	if !model.CanDeprivate(actor.Rank, victim.Rank) {
		s.Send(wire.MessagePanel(w.msg("_WG_Cannot_Expel_Member")))
		log.Printf("[#%d] 0x28C rejected: rank %d cannot expel rank %d",
			s.ID, actor.Rank, victim.Rank)
		return
	}
	w.expelGuildMember(s, p, guild, target)
}

// expelGuildMember is shared by packet 0x28C and the /expel command.
func (w *World) expelGuildMember(s *net.Session, actor *Player, guild *model.Guild, victim *Player) {
	if w.criticalGuildMutationReserved(actor, victim) {
		return
	}
	if w.criticalWrites != nil {
		w.guildChangeAdmission(actor, w.queueGuildDeparture(actor, victim, guild, false))
		return
	}
	guildID, victimName := guild.ID, victim.Char.Name
	snapshot := w.snapshotGuilds()
	oldID, oldRank := victim.Char.GuildID, victim.Char.GuildRank

	dissolved, promoted := w.removeGuildMember(guild, victimName)
	victim.Char.GuildID, victim.Char.GuildRank = 0, 0
	var promotedPlayer *Player
	if promoted != "" {
		promotedPlayer = w.applyGuildMembership(promoted, guildID, model.GuildRankLeader)
	}

	accounts := []*model.Account{actor.Account}
	if victim.Account != actor.Account {
		accounts = append(accounts, victim.Account)
	}
	if err := w.saveGuildState(accounts...); err != nil {
		w.restoreGuilds(snapshot)
		victim.Char.GuildID, victim.Char.GuildRank = oldID, oldRank
		if promotedPlayer != nil {
			w.repairGuildState(promotedPlayer.Char, playerAccountName(promotedPlayer))
		}
		s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_Nobody_Was_Expelled")))
		log.Printf("[#%d] ERROR expelling %q: %v", s.ID, victimName, err)
		return
	}
	if dissolved {
		w.clearGuildInvitations(guildID)
	}
	s.Send(wire.MessagePanel(w.msg("_WG_S_Was_Expelled_From_Guild", victimName)))
	victim.Session.Send(wire.MessagePanel(w.msgFor(victim, "_WG_Were_Expelled_From_Guild")))
	w.publishGuildIdentity(victim)
	w.publishGuildIdentity(promotedPlayer)
	log.Printf("[#%d] GUILD %q expelled %q from guild %d", s.ID, actor.Char.Name, victimName, guildID)
}

// guildCommandSubLeader promotes a member to the lowest available sub-leader
// slot (6, 7 or 8), matching native Sub1/Sub2/Sub3.
func (w *World) guildCommandSubLeader(s *net.Session, p *Player, arg string) {
	if w.criticalGuildMutationReserved(p) {
		return
	}
	target := strings.TrimSpace(arg)
	if target == "" {
		s.Send(wire.MessagePanel(w.msg("_WG_Usage_Subcreate_Name")))
		return
	}
	guild, err := w.requireGuildLeader(p.Char)
	if err != nil {
		w.panel(s, guildAuthMessageKey(err, "_WG_Only_Leader_Can_Promote"))
		return
	}
	promoted := w.guildPlayerByName(target)
	if promoted == nil || promoted.Char == nil {
		s.Send(wire.MessagePanel(w.msg("_NN_Not_Connected")))
		return
	}
	member := guild.Member(promoted.Char.Name)
	if w.criticalGuildMutationReserved(promoted) {
		return
	}
	if member == nil {
		s.Send(wire.MessagePanel(w.msg("_WG_Player_Not_Guild")))
		return
	}
	if member.Rank != model.GuildRankMember {
		s.Send(wire.MessagePanel(w.msg("_WG_Member_Already_Holds_Rank")))
		return
	}
	rank, ok := guild.FreeSubLeaderRank()
	if !ok {
		s.Send(wire.MessagePanel(w.msg("_WG_Guild_Already_Has_Three_Sub_Leaders")))
		return
	}
	if w.criticalWrites != nil {
		w.guildChangeAdmission(p, w.queueGuildPromotion(p, promoted, guild, rank))
		return
	}

	snapshot := w.snapshotGuilds()
	oldRank := promoted.Char.GuildRank
	member.Rank = rank
	promoted.Char.GuildRank = rank

	accounts := []*model.Account{p.Account}
	if promoted.Account != p.Account {
		accounts = append(accounts, promoted.Account)
	}
	if err := w.saveGuildState(accounts...); err != nil {
		w.restoreGuilds(snapshot)
		promoted.Char.GuildRank = oldRank
		s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_Promotion_Was_Not_Applied")))
		log.Printf("[#%d] ERROR /subcreate: %v", s.ID, err)
		return
	}
	s.Send(wire.MessagePanel(w.msg("_WG_S_Now_Sub_Leader", promoted.Char.Name)))
	promoted.Session.Send(wire.MessagePanel(w.msgFor(promoted, "_WG_Were_Promoted_Sub_Leader")))
	w.publishGuildIdentity(promoted)
	log.Printf("[#%d] GUILD %q promoted to sub-leader (rank %d) in guild %d",
		s.ID, promoted.Char.Name, rank, guild.ID)
}

// onGuildAlly handles 0xE12 _MSG_GuildAlly. The sender must lead the claimed
// guild; the target is a guild ID, not a character.
func (w *World) onGuildAlly(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || p.Char == nil || !p.InWorld || len(pkt) < 20 {
		return
	}
	if w.criticalGuildMutationReserved(p) {
		return
	}
	claimed := uint16(binary.LittleEndian.Uint32(pkt[12:16]))
	allyID := uint16(binary.LittleEndian.Uint32(pkt[16:20]))
	guild, err := w.requireGuildLeader(p.Char)
	if err != nil {
		w.panel(s, guildAuthMessageKey(err, "_WG_Only_Leader_Can_Form_Alliance"))
		return
	}
	// The client claims its own guild in the first field; do not trust it.
	if claimed != 0 && claimed != guild.ID {
		log.Printf("[#%d] 0xE12 guild mismatch: packet=%d actual=%d", s.ID, claimed, guild.ID)
	}
	if w.criticalWrites != nil {
		if allyID == guild.ID {
			s.Send(wire.MessagePanel(w.msg("_NN_Cant_Declare_Ally")))
			return
		}
		if allyID != 0 && w.guilds.FindByID(allyID) == nil {
			s.Send(wire.MessagePanel(w.msg("_WG_Allied_Guild_Not_Found")))
			return
		}
		w.guildChangeAdmission(p, w.queueGuildAlliance(p, guild, allyID))
		return
	}
	// Snapshot before mutation so a failed save restores the previous alliance
	// rather than preserving an uncommitted change in memory.
	snapshot := w.snapshotGuilds()
	if allyID == 0 {
		guild.Ally = 0
	} else {
		if allyID == guild.ID {
			s.Send(wire.MessagePanel(w.msg("_NN_Cant_Declare_Ally")))
			return
		}
		if w.guilds.FindByID(allyID) == nil {
			s.Send(wire.MessagePanel(w.msg("_WG_Allied_Guild_Not_Found")))
			return
		}
		guild.Ally = allyID
	}

	if err := w.saveGuildState(p.Account); err != nil {
		w.restoreGuilds(snapshot)
		s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_Alliance_Was_Not_Changed")))
		log.Printf("[#%d] ERROR 0xE12: %v", s.ID, err)
		return
	}
	if guild.Ally == 0 {
		s.Send(wire.MessagePanel(w.msg("_NN_Ally_Stop")))
	} else {
		s.Send(wire.MessagePanel(w.msg("_WG_Alliance_Formed")))
	}
	log.Printf("[#%d] GUILD %d alliance -> %d", s.ID, guild.ID, guild.Ally)
}

// onGuildWar handles 0xE0E _MSG_War. Native g_pGuildWar holds a unilateral
// declaration; a reciprocal declaration starts the war. This handler persists
// the guild boundary only; zone/siege scheduling is handled elsewhere.
func (w *World) onGuildWar(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || p.Char == nil || !p.InWorld || len(pkt) != 20 {
		return
	}
	if w.criticalGuildMutationReserved(p) {
		return
	}
	if wire.ParseHeader(pkt).ID != p.ID {
		w.recordSecurityViolation(s, wire.OpGuildWar, "declarer ID does not match session")
		return
	}
	guild, err := w.requireGuildLeader(p.Char)
	if err != nil {
		w.panel(s, guildAuthMessageKey(err, "_WG_Only_Leader_Can_Declare_War"))
		return
	}
	claimed := binary.LittleEndian.Uint32(pkt[12:16])
	if claimed != 0 && claimed != uint32(guild.ID) {
		log.Printf("[#%d] 0xE0E guild mismatch: packet=%d actual=%d", s.ID, claimed, guild.ID)
	}
	targetRaw := binary.LittleEndian.Uint32(pkt[16:20])
	if targetRaw > uint32(model.MaxGuildID) {
		w.recordSecurityViolation(s, wire.OpGuildWar, "target guild outside allowed range")
		return
	}
	targetID := uint16(targetRaw)
	if targetID == guild.ID {
		s.Send(wire.MessagePanel(w.msg("_NN_Cant_Declare_War")))
		return
	}
	if targetID != 0 && w.guilds.FindByID(targetID) == nil {
		s.Send(wire.MessagePanel(w.msg("_WG_Target_Guild_Not_Found")))
		return
	}
	if targetID == 0 {
		w.cancelGuildWar(s, guild)
		return
	}
	if guild.WarTarget != 0 {
		s.Send(wire.MessagePanel(w.msg("_WG_Guild_Already_Has_War_Declaration")))
		return
	}
	if w.criticalWrites != nil {
		w.guildChangeAdmission(p, w.queueGuildWarDeclaration(p, guild, targetID))
		return
	}

	target := w.guilds.FindByID(targetID)
	reciprocal := target.WarTarget == guild.ID
	snapshot := w.snapshotGuilds()
	guild.WarTarget = targetID
	if err := w.saveGuildState(); err != nil {
		w.restoreGuilds(snapshot)
		s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_War_Declaration_Was_Not")))
		log.Printf("[#%d] ERROR 0xE0E declaring war guild=%d target=%d: %v", s.ID, guild.ID, targetID, err)
		return
	}
	if reciprocal {
		w.announceToGuild(guild.ID, fmt.Sprintf("War started against guild %s.", target.Name), nil)
		w.announceToGuild(target.ID, fmt.Sprintf("War started against guild %s.", guild.Name), nil)
	} else {
		w.announceToGuild(guild.ID, fmt.Sprintf("War declared against guild %s.", target.Name), nil)
		w.announceToGuild(target.ID, fmt.Sprintf("Guild %s declared war on your guild.", guild.Name), nil)
	}
	log.Printf("[#%d] 0xE0E guild=%d war -> %d reciprocal=%t", s.ID, guild.ID, targetID, reciprocal)
}

func (w *World) cancelGuildWar(s *net.Session, guild *model.Guild) {
	if w.criticalGuildMutationReserved(w.players[s]) {
		return
	}
	if guild.WarTarget == 0 {
		return
	}
	if w.criticalWrites != nil {
		p := w.players[s]
		if p != nil {
			w.guildChangeAdmission(p, w.queueGuildWarDeclaration(p, guild, 0))
		}
		return
	}
	target := w.guilds.FindByID(guild.WarTarget)
	reciprocal := target != nil && target.WarTarget == guild.ID
	snapshot := w.snapshotGuilds()
	targetID := guild.WarTarget
	guild.WarTarget = 0
	if reciprocal {
		target.WarTarget = 0
	}
	if err := w.saveGuildState(); err != nil {
		w.restoreGuilds(snapshot)
		s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_War_Declaration_Was_Not_2")))
		log.Printf("[#%d] ERROR 0xE0E canceling war guild=%d target=%d: %v", s.ID, guild.ID, targetID, err)
		return
	}
	message := "War declaration canceled."
	if reciprocal {
		message = "War canceled."
	}
	w.announceToGuild(guild.ID, message, nil)
	if target != nil {
		w.announceToGuild(target.ID, message, nil)
	}
	log.Printf("[#%d] 0xE0E guild=%d canceled war target=%d reciprocal=%t", s.ID, guild.ID, targetID, reciprocal)
}

// announceToGuild sends a panel notice to online members, optionally skipping
// the actor who already received the response.
func (w *World) announceToGuild(guildID uint16, message string, skip *Player) {
	for _, member := range w.onlineGuildMembers(guildID) {
		if member == skip {
			continue
		}
		member.Session.Send(wire.MessagePanel(w.trFor(member, message)))
	}
}

// snapshotGuilds/restoreGuilds roll back memory after a failed save. Clone
// member lists deeply because commands mutate them in place.
func (w *World) snapshotGuilds() []model.Guild {
	out := make([]model.Guild, len(w.guilds.Guilds))
	for i, guild := range w.guilds.Guilds {
		out[i] = guild
		out[i].Members = append([]model.GuildMember(nil), guild.Members...)
	}
	return out
}

func (w *World) restoreGuilds(snapshot []model.Guild) {
	w.guilds.Guilds = snapshot
}

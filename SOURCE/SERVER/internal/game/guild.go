package game

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"log"
	"slices"
	"strings"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

// guildStore reads the guild registry when the channel starts.
type guildStore interface {
	LoadGuilds() (*model.GuildRegistry, error)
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
	// A guild keeps the citizenship of its founder. Without citizenship it can
	// never enter a city war.
	if p.Char.Citizenship == 0 {
		s.Send(wire.MessagePanel(w.msg("_WG_Guild_Requires_Citizenship")))
		return
	}
	if w.guilds.FindByName(name) != nil {
		s.Send(wire.MessagePanel(w.msg("_WG_Guild_Name_Already_Exists")))
		return
	}
	if _, err := w.guilds.NextGuildID(); err != nil {
		s.Send(wire.MessagePanel(w.msg("_WG_Guild_Limit_Reached")))
		log.Printf("[#%d] /create: %v", s.ID, err)
		return
	}
	if err := w.queueGuildCreate(p, name); err != nil {
		s.Send(wire.MessagePanel(w.msg("_WG_Save_Failed_Guild_Was_Not_Created")))
		log.Printf("[#%d] ERROR /create admission %q: %v", s.ID, name, err)
	}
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
	w.guildChangeAdmission(p, w.queueGuildDeparture(p, p, guild, true))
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
	w.guildChangeAdmission(actor, w.queueGuildDeparture(actor, victim, guild, false))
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
	w.guildChangeAdmission(p, w.queueGuildPromotion(p, promoted, guild, rank))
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
	if allyID == guild.ID {
		s.Send(wire.MessagePanel(w.msg("_NN_Cant_Declare_Ally")))
		return
	}
	if allyID != 0 && w.guilds.FindByID(allyID) == nil {
		s.Send(wire.MessagePanel(w.msg("_WG_Allied_Guild_Not_Found")))
		return
	}
	w.guildChangeAdmission(p, w.queueGuildAlliance(p, guild, allyID))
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
	w.guildChangeAdmission(p, w.queueGuildWarDeclaration(p, guild, targetID))
}

func (w *World) cancelGuildWar(s *net.Session, guild *model.Guild) {
	if w.criticalGuildMutationReserved(w.players[s]) {
		return
	}
	if guild.WarTarget == 0 {
		return
	}
	p := w.players[s]
	if p != nil {
		w.guildChangeAdmission(p, w.queueGuildWarDeclaration(p, guild, 0))
	}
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

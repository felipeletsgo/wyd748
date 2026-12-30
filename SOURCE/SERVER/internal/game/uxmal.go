package game

import (
	"fmt"
	"log"
	"strings"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
)

// uxmalScheduleAllowed reproduces TMSrv's three four-minute windows: 16-19,
// 36-39 and 56-59. Validation uses the World clock so tests stay deterministic
// and never accepts a minute sent by the client.
func uxmalScheduleAllowed(cfg *model.VolatileInstance, now time.Time) bool {
	if cfg == nil || len(cfg.Schedule) == 0 {
		return true
	}
	_, ok := instanceScheduleEnd(cfg, now)
	return ok
}

func uxmalInsideEntry(cfg *model.VolatileInstance, x, y uint16) bool {
	if cfg == nil || cfg.Uxmal == nil {
		return false
	}
	for _, area := range cfg.Uxmal.EntryAreas {
		if x >= area.MinX && x <= area.MaxX && y >= area.MinY && y <= area.MaxY {
			return true
		}
	}
	return false
}

func (w *World) validateUxmalConfig() error {
	cfg := w.uxmal
	if cfg == nil || cfg.Uxmal == nil {
		return fmt.Errorf("missing template")
	}
	if cfg.Uxmal.Version != 759 {
		return fmt.Errorf("unsupported Rune Track version %d", cfg.Uxmal.Version)
	}
	seen := map[int]bool{}
	for _, g := range cfg.Uxmal.Generators {
		if runeGeneratorRoom(g.Label) < 0 || seen[g.Label] || g.MaxNumMob <= 0 || g.MinGroup < 0 || g.MaxGroup < g.MinGroup || g.Segments[0].X == 0 || g.Segments[0].Y == 0 {
			return fmt.Errorf("invalid Rune Track generator %d", g.Label)
		}
		seen[g.Label] = true
		for role, name := range []string{g.Leader, g.Follower} {
			if name == "" && role == 1 {
				continue
			}
			def := w.npcDefByName(name)
			if def == nil || def.Score == nil || def.Score.MaxHP == 0 || len(def.VisibleName()) > model.MaxNPCDisplayNameBytes {
				return fmt.Errorf("generator %d requires a valid NPC template: %q", g.Label, name)
			}
		}
	}
	if len(seen) != 327 {
		return fmt.Errorf("Rune Track requires all 327 generators, got %d", len(seen))
	}
	if !strings.EqualFold(strings.TrimSpace(cfg.StateMachine), "uxmal") {
		return fmt.Errorf("stateMachine must be uxmal")
	}
	if strings.TrimSpace(cfg.Uxmal.NPC) == "" {
		return fmt.Errorf("missing entry NPC")
	}
	entryNPC := w.npcDefByName(cfg.Uxmal.NPC)
	if entryNPC == nil || entryNPC.IsMonster() || entryNPC.Score == nil {
		return fmt.Errorf("invalid entry NPC %q", cfg.Uxmal.NPC)
	}
	if cfg.Uxmal.TicketItem == 0 {
		return fmt.Errorf("missing ticket")
	}
	if _, ok := w.items[cfg.Uxmal.TicketItem]; !ok {
		return fmt.Errorf("ticket %d does not exist in the catalog", cfg.Uxmal.TicketItem)
	}
	if len(cfg.Uxmal.EntryAreas) == 0 {
		return fmt.Errorf("missing entry area")
	}
	for i, area := range cfg.Uxmal.EntryAreas {
		if area.MinX == 0 || area.MinY == 0 || area.MaxX < area.MinX || area.MaxY < area.MinY {
			return fmt.Errorf("invalid entry area %d", i)
		}
	}
	if len(cfg.Stages) != 7 || len(cfg.Uxmal.RoomPositions) != 7 ||
		len(cfg.Uxmal.MaxParties) != 7 || len(cfg.Uxmal.Runes) != 7 ||
		len(cfg.Uxmal.TicketNextSanc) != 7 {
		return fmt.Errorf("seven rooms are required")
	}
	for room, stage := range cfg.Stages {
		if stage.AreaRadius <= 0 || stage.SpawnX == 0 || stage.SpawnY == 0 {
			return fmt.Errorf("room %d is incomplete", room)
		}
		if !w.terrain.Walkable(stage.SpawnX, stage.SpawnY) {
			return fmt.Errorf("room %d has a blocked spawn", room)
		}
		limit := 3
		if room == 4 {
			limit = 4
		}
		if len(cfg.Uxmal.RoomPositions[room]) < cfg.Uxmal.MaxParties[room] || cfg.Uxmal.MaxParties[room] < 1 || cfg.Uxmal.MaxParties[room] > limit {
			return fmt.Errorf("room %d has insufficient slots or invalid maxParties", room)
		}
		for slot, pos := range cfg.Uxmal.RoomPositions[room] {
			if pos.X == 0 || pos.Y == 0 || (slot == 2 && cfg.Uxmal.MaxParties[room] < 3) {
				// The third coordinate of room +0 stays filled to keep the
				// format, but its capacity remains two parties.
				if slot < cfg.Uxmal.MaxParties[room] {
					return fmt.Errorf("room %d slot %d is invalid", room, slot)
				}
			}
			if slot < cfg.Uxmal.MaxParties[room] && !w.terrain.Walkable(pos.X, pos.Y) {
				return fmt.Errorf("room %d slot %d uses blocked terrain", room, slot)
			}
		}
		if len(cfg.Uxmal.Runes[room]) == 0 {
			return fmt.Errorf("room %d has no runes", room)
		}
		for _, runeItem := range cfg.Uxmal.Runes[room] {
			if runeItem == 0 {
				return fmt.Errorf("room %d has an empty rune", room)
			}
			if _, ok := w.items[runeItem]; !ok {
				return fmt.Errorf("room %d uses nonexistent rune %d", room, runeItem)
			}
		}
		if next := cfg.Uxmal.TicketNextSanc[room]; next < 0 || next > 6 {
			return fmt.Errorf("room %d has invalid track refinement %d", room, next)
		}
	}
	return nil
}

func (w *World) isUxmalNPC(m *Mob) bool {
	return w != nil && w.uxmal != nil && w.uxmal.Uxmal != nil && m != nil && m.Def != nil &&
		strings.EqualFold(m.Def.Name, w.uxmal.Uxmal.NPC)
}

// handleUxmalNPC runs before the ordinary quest allowlist. Clicking Uxmal
// consumes a Rune Track server-side and never opens the generic shop/quest.
func (w *World) handleUxmalNPC(s *net.Session, p *Player, m *Mob) bool {
	if !w.isUxmalNPC(m) {
		return false
	}
	w.startUxmal(s, p)
	return true
}

func (w *World) uxmalMembers(leader *Player) ([]*Player, bool) {
	if leader == nil || leader.Char == nil || !leader.InWorld || playerCurHP(leader.Char) == 0 {
		return nil, false
	}
	if !uxmalInsideEntry(w.uxmal, leader.X, leader.Y) {
		return nil, false
	}
	if leader.Party == nil {
		return []*Player{leader}, true
	}
	if leader.Party.leader() != leader {
		return nil, false
	}
	members := make([]*Player, 0, len(leader.Party.Members))
	for _, member := range leader.Party.Members {
		if member == nil || !member.InWorld || member.Char == nil || playerCurHP(member.Char) == 0 ||
			!uxmalInsideEntry(w.uxmal, member.X, member.Y) {
			continue
		}
		members = append(members, member)
	}
	return members, len(members) > 0 && members[0] == leader
}

func (w *World) startUxmal(s *net.Session, p *Player) {
	if s == nil || p == nil || p.Char == nil || w.uxmal == nil || w.uxmal.Uxmal == nil {
		return
	}
	w.registerRuneTrack(s, p)
}

// grantRuneRewards persists one party's complete grant, including any floor
// fallback, without completing the other parties sharing its room.
func (w *World) grantRuneRewards(inst *ItemInstance, now time.Time, memberIDs []uint16,
	leaderID uint16, runes []uint16, gold uint32, complete func()) bool {
	if len(runes) == 0 || w.criticalInstanceRuntimeReserved(inst.RuntimeID) {
		return false
	}
	leader := w.playersByID[leaderID]
	validLeader := false
	uniqueMembers := make(map[uint16]bool, len(memberIDs))
	for _, id := range memberIDs {
		p := w.playersByID[id]
		if uniqueMembers[id] || p == nil || !p.InWorld || p.Char == nil || p.Account == nil || w.criticalPlayerReserved(p) {
			return false
		}
		uniqueMembers[id] = true
		validLeader = validLeader || p == leader
	}
	if !validLeader {
		return false
	}
	type snapshot struct {
		player *Player
		char   model.Char
	}
	snapshots := make([]snapshot, 0, len(inst.MemberIDs))
	oldInstance := cloneRuneInstance(inst)
	accounts := make([]*model.Account, 0, len(inst.MemberIDs))
	seen := make(map[*model.Account]struct{})
	rollback := func() {
		*inst = *oldInstance
		for _, old := range snapshots {
			*old.player.Char = old.char
		}
	}
	ground := make([]struct {
		p    *Player
		item model.Item
	}, 0)
	for _, id := range memberIDs {
		member := w.playersByID[id]
		if member == nil || !member.InWorld || member.Char == nil || member.Account == nil {
			continue
		}
		snapshots = append(snapshots, snapshot{player: member, char: cloneCharacterState(member.Char)})
		if _, exists := seen[member.Account]; !exists {
			seen[member.Account] = struct{}{}
			accounts = append(accounts, member.Account)
		}
		rune, err := materializeItem(model.Item{Index: runes[w.intn(len(runes))]})
		if err != nil {
			rollback()
			return false
		}
		if slot := firstFreeVisibleInventorySlot(member.Char); slot >= 0 {
			member.Char.Inv[slot] = rune
		} else {
			ground = append(ground, struct {
				p    *Player
				item model.Item
			}{member, rune})
		}
	}
	if inst.UxmalRoom < 6 {
		leader := w.playersByID[leaderID]
		if leader == nil || leader.Char == nil {
			rollback()
			return false
		}
		leaderSnapshot := false
		for _, old := range snapshots {
			if old.player == leader {
				leaderSnapshot = true
				break
			}
		}
		if !leaderSnapshot {
			rollback()
			return false
		}
		if leader != nil && leader.Char != nil {
			next := model.Item{Index: w.uxmal.Uxmal.TicketItem}
			if !setItemSanc(&next, w.uxmal.Uxmal.TicketNextSanc[inst.UxmalRoom]) {
				rollback()
				return false
			}
			next, err := materializeItem(next)
			if err != nil {
				rollback()
				return false
			}
			if slot := firstFreeVisibleInventorySlot(leader.Char); slot >= 0 {
				leader.Char.Inv[slot] = next
			} else {
				ground = append(ground, struct {
					p    *Player
					item model.Item
				}{leader, next})
			}
		}
	}
	if gold != 0 {
		leader := w.playersByID[leaderID]
		if leader == nil || leader.Char == nil {
			rollback()
			return false
		}
		leader.Char.Gold = goldAfterCredit(leader.Char.Gold, goldReward(leader.Char.Gold, gold))
	}
	// Ground rewards are part of the same authoritative transition as the
	// inventory rewards.  Materialize them before the account commit, but do
	// not publish them yet.  That lets us abort the whole reward if one floor
	// item cannot be allocated (invalid catalog entry or exhausted ground-ID
	// range) instead of consuming the room reward and merely logging a loss.
	createdGround := make([]*GroundItem, 0, len(ground))
	rollbackGround := func() {
		for _, item := range createdGround {
			if item != nil {
				item.criticalDrop = 0
				w.unregisterGroundItem(item)
			}
		}
		createdGround = nil
	}
	for _, drop := range ground {
		item := w.createGroundDropCell(drop.p.X, drop.p.Y, drop.item, false, inst.RuntimeID, ownerOf(drop.p))
		if item == nil {
			rollbackGround()
			rollback()
			return false
		}
		createdGround = append(createdGround, item)
		// Reserve the unpublished allocation before actor visibility can
		// discover it. No client may pick it up before commit confirmation.
		item.criticalDrop = 1
	}
	groundContexts := make([]GroundItem, len(createdGround))
	for i, item := range createdGround {
		groundContexts[i] = *item
	}
	checkGround := func() error {
		for i, item := range createdGround {
			if w.groundItems[item.ID] != item || *item != groundContexts[i] {
				return errCriticalPersistenceIdentity
			}
		}
		return nil
	}
	// Stage the runtime completion marker with the detached grant. Uxmal is
	// process-local, so this does not make it a restart-resumable event.
	complete()
	// Unpublished ground rewards stay registered but invisible while pending.
	admitted := w.commitInstanceMutation("Uxmal reward", accounts, rollback, func() {
		w.publishRuneDrops(createdGround)
		for _, old := range snapshots {
			w.publishRuneReward(old.player, &old.char, createdGround)
		}
	}, func() {
		// Keep the room open.
		rollbackGround()
		if inst.RuneTrack == nil {
			inst.Remaining = 1
		}
		log.Printf("UXMAL room=%d: reward pending after persistence rejection", inst.UxmalRoom)
	}, checkGround)
	if !admitted {
		rollbackGround()
	}
	return admitted
}

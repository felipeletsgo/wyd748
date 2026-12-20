package game

import (
	"strings"
	"time"
)

const spatialCellSize = 16

func spatialKey(x, y uint16) uint32 {
	return uint32(x/spatialCellSize)<<16 | uint32(y/spatialCellSize)
}

func spatialCellXY(key uint32) (int, int) { return int(key >> 16), int(key & 0xffff) }

func (w *World) registerMobSpatial(m *Mob) {
	if m == nil {
		return
	}
	if current := w.mobsByID[m.ID]; w.criticalGuildMobReserved(current) {
		return
	} else if current != nil && current != m {
		w.unregisterMobSpatial(current)
	}
	if w.mobsByID == nil {
		w.mobsByID = make(map[uint16]*Mob)
	}
	if w.mobCells == nil {
		w.mobCells = make(map[uint32]map[uint16]*Mob)
	}
	if w.mobCell == nil {
		w.mobCell = make(map[uint16]uint32)
	}
	if w.activeMobs == nil {
		w.activeMobs = make(map[uint16]*Mob)
	}
	key := spatialKey(m.X, m.Y)
	cell := w.mobCells[key]
	if cell == nil {
		cell = make(map[uint16]*Mob)
		w.mobCells[key] = cell
	}
	cell[m.ID], w.mobsByID[m.ID], w.mobCell[m.ID] = m, m, key
	if m.SummonerID != 0 {
		if w.summons == nil {
			w.summons = make(map[uint16]*Mob)
		}
		w.summons[m.ID] = m
		if m.Def != nil && isCriaPetFace(m.Def.Equip.Rosto.Index) {
			if w.hatchlings == nil {
				w.hatchlings = make(map[uint16]*Mob)
			}
			w.hatchlings[m.SummonerID] = m
		}
	}
	if m.SummonKind == summonKindThornWall {
		if w.sephiraObjects == nil {
			w.sephiraObjects = make(map[uint16]*Mob)
		}
		w.sephiraObjects[m.ID] = m
	}
	w.recomputeMobActive(m)
}

func (w *World) unregisterMobSpatial(m *Mob) {
	if m == nil || w.criticalGuildMobReserved(m) {
		return
	}
	if current := w.mobsByID[m.ID]; current != nil && current != m {
		return
	}
	if w.hatchlings[m.SummonerID] == m {
		delete(w.hatchlings, m.SummonerID)
	}
	w.detachMobCell(m)
	delete(w.poisonDeadlines, m)
	delete(w.mobsByID, m.ID)
	delete(w.activeMobs, m.ID)
	delete(w.summons, m.ID)
	delete(w.sephiraObjects, m.ID)
}

// Release position ownership while a detached death still holds the entity ID.
func (w *World) detachMobCell(m *Mob) {
	if key, ok := w.mobCell[m.ID]; ok {
		delete(w.mobCells[key], m.ID)
		if len(w.mobCells[key]) == 0 {
			delete(w.mobCells, key)
		}
		delete(w.mobCell, m.ID)
	}
}

func (w *World) moveMobSpatial(m *Mob, oldX, oldY uint16) {
	if m == nil {
		return
	}
	oldKey, newKey := spatialKey(oldX, oldY), spatialKey(m.X, m.Y)
	if oldKey != newKey {
		delete(w.mobCells[oldKey], m.ID)
		if len(w.mobCells[oldKey]) == 0 {
			delete(w.mobCells, oldKey)
		}
		cell := w.mobCells[newKey]
		if cell == nil {
			cell = make(map[uint16]*Mob)
			w.mobCells[newKey] = cell
		}
		cell[m.ID], w.mobCell[m.ID] = m, newKey
	}
	w.recomputeMobActive(m)
}

func (w *World) nearbyMobs(x, y uint16, radius int) []*Mob {
	if radius < 0 {
		return nil
	}
	return w.appendNearbyMobs(make([]*Mob, 0, 64), x, y, radius)
}

func (w *World) appendNearbyMobs(result []*Mob, x, y uint16, radius int) []*Mob {
	cx, cy := int(x)/spatialCellSize, int(y)/spatialCellSize
	cr := radius/spatialCellSize + 1
	for yy := cy - cr; yy <= cy+cr; yy++ {
		for xx := cx - cr; xx <= cx+cr; xx++ {
			if xx < 0 || yy < 0 {
				continue
			}
			for _, m := range w.mobCells[uint32(xx)<<16|uint32(yy)] {
				if !m.Dead && chebyshev(x, y, m.X, m.Y) <= radius {
					result = append(result, m)
				}
			}
		}
	}
	return result
}

func (w *World) nearbyPlayersInGameplaySpace(x, y uint16, radius int, space string) []*Player {
	space = strings.TrimSpace(space)
	all := w.nearbyWorldPlayers(x, y, radius)
	result := all[:0]
	now := w.now()
	for _, p := range all {
		if validMobTargetAt(p, now) && w.gameplaySpaceForPlayer(p) == space {
			result = append(result, p)
		}
	}
	return result
}

func playerPresentInWorld(p *Player) bool {
	return p != nil && p.InWorld && p.Char != nil
}

// hasNearbyPlayerInGameplaySpace checks presence for mob activation without
// building a player slice. Dead and hidden players still count as present.
func (w *World) hasNearbyPlayerInGameplaySpace(x, y uint16, radius int, space string) bool {
	if radius < 0 {
		return false
	}
	space = strings.TrimSpace(space)
	cx, cy := int(x)/spatialCellSize, int(y)/spatialCellSize
	cr := radius/spatialCellSize + 1
	for yy := cy - cr; yy <= cy+cr; yy++ {
		for xx := cx - cr; xx <= cx+cr; xx++ {
			if xx < 0 || yy < 0 {
				continue
			}
			for _, p := range w.playerCells[uint32(xx)<<16|uint32(yy)] {
				// Reject by exact distance first (W6/P7). The runtime lookup can
				// scan every item instance; its index repair is only a cache.
				if p != nil && chebyshev(x, y, p.X, p.Y) <= radius &&
					playerPresentInWorld(p) && w.gameplaySpaceForPlayer(p) == space {
					return true
				}
			}
		}
	}
	return false
}

func (w *World) publicWorldPlayer(p *Player) bool {
	return playerPresentInWorld(p) && p.Session != nil && !p.Session.IsClosed() &&
		w.players[p.Session] == p && w.gameplaySpaceForPlayer(p) == ""
}

type viewCells struct {
	left, top, right, bottom int
}

func cellsInView(x, y uint16) viewCells {
	return viewCells{
		max(0, int(x)-viewHalfX) / spatialCellSize,
		max(0, int(y)-viewHalfY) / spatialCellSize,
		min(65535, int(x)+viewHalfX) / spatialCellSize,
		min(65535, int(y)+viewHalfY) / spatialCellSize,
	}
}

// Each player owns one cell. A shared cell can contain players visible only at
// the destination, so test both rectangles even during the first traversal.
func (w *World) visitMoveObservers(oldX, oldY, x, y uint16, visit func(*Player)) {
	old := cellsInView(oldX, oldY)
	for pass, area := range [2]viewCells{old, cellsInView(x, y)} {
		if pass == 1 && area == old {
			return
		}
		for cy := area.top; cy <= area.bottom; cy++ {
			for cx := area.left; cx <= area.right; cx++ {
				if pass == 1 && cy >= old.top && cy <= old.bottom && cx >= old.left && cx <= old.right {
					continue
				}
				for _, p := range w.playerCells[uint32(cx)<<16|uint32(cy)] {
					if p != nil && p.InWorld && p.Char != nil && (inView(p.X, p.Y, oldX, oldY) || inView(p.X, p.Y, x, y)) {
						visit(p)
					}
				}
			}
		}
	}
}

// nearbyWorldPlayers serves visibility and transport and, unlike AI target
// search, includes dead or hidden players still in the world.
func (w *World) nearbyWorldPlayers(x, y uint16, radius int) []*Player {
	cx, cy := int(x)/spatialCellSize, int(y)/spatialCellSize
	cr := radius/spatialCellSize + 1
	result := make([]*Player, 0, 16)
	for yy := cy - cr; yy <= cy+cr; yy++ {
		for xx := cx - cr; xx <= cx+cr; xx++ {
			if xx < 0 || yy < 0 {
				continue
			}
			for _, p := range w.playerCells[uint32(xx)<<16|uint32(yy)] {
				if p != nil && p.InWorld && p.Char != nil && chebyshev(x, y, p.X, p.Y) <= radius {
					result = append(result, p)
				}
			}
		}
	}
	return result
}

func (w *World) recomputeMobActive(m *Mob) {
	w.recomputeMobActiveIn(m, nil)
}

// recomputeMobActiveIn uses a pass neighborhood for public-world activation
// when one is supplied; the result equals recomputeMobActive.
func (w *World) recomputeMobActiveIn(m *Mob, neighborhood *activationNeighborhood) {
	if w.criticalGuildMobReserved(m) {
		return
	}
	if m == nil || m.Dead || m.Def == nil || (!m.Def.IsMonster() && !m.Def.IsCityGuard()) || m.SummonerID != 0 {
		if m != nil {
			m.Awake = false
			m.TargetID = 0
			delete(w.activeMobs, m.ID)
		}
		return
	}
	// City defense remains active even when no player is nearby.
	awake := m.Def.IsCityGuard()
	if !awake && m.InstanceID != "" {
		// Instance content never acquires outside players. Check membership
		// and the room area, not just spatial proximity.
		awake = w.instanceMobHasNearbyMember(m, mobActivationRange) ||
			w.nightmareProtectorTarget(m, mobInstanceCombatRange) != nil || w.hellGateMarchTarget(m) != nil
	} else if !awake && neighborhood != nil {
		awake = w.hasNearbyPublicPlayer(neighborhood, m.X, m.Y, mobActivationRange)
	} else if !awake {
		awake = w.hasNearbyPlayerInGameplaySpace(m.X, m.Y, mobActivationRange, "")
	}
	if !awake {
		awake = w.retainedContractTank(m, mobRetentionRange) != nil
	}
	m.Awake = awake
	if awake {
		w.activeMobs[m.ID] = m
	} else {
		m.TargetID = 0
		delete(w.activeMobs, m.ID)
	}
}

// recomputeMobsNearCell walks the same cell neighborhood as nearbyMobsAtCell
// without materializing a temporary slice. Player movement inside one 16-tile
// cell is the common path, so keeping this walk allocation-free avoids a burst
// of short-lived slices while preserving immediate mob wake/sleep updates.
func (w *World) recomputeMobsNearCell(key uint32, radius int) {
	cx, cy := spatialCellXY(key)
	cr := radius/spatialCellSize + 1
	// One window covers every activation scan of a mob in these cells.
	neighborhood := &w.activationScratch
	neighborhood.reset(cx, cy, cr+mobActivationRange/spatialCellSize+1)
	for yy := cy - cr; yy <= cy+cr; yy++ {
		for xx := cx - cr; xx <= cx+cr; xx++ {
			if xx < 0 || yy < 0 {
				continue
			}
			for _, m := range w.mobCells[uint32(xx)<<16|uint32(yy)] {
				w.recomputeMobActiveIn(m, neighborhood)
			}
		}
	}
}

func (w *World) resetMobActivationScratch() map[uint16]*Mob {
	if w.mobActivationScratch == nil {
		w.mobActivationScratch = make(map[uint16]*Mob)
	} else {
		clear(w.mobActivationScratch)
	}
	return w.mobActivationScratch
}

func (w *World) collectMobsNearCell(key uint32, radius int, dst map[uint16]*Mob) {
	cx, cy := spatialCellXY(key)
	cr := radius/spatialCellSize + 1
	for yy := cy - cr; yy <= cy+cr; yy++ {
		for xx := cx - cr; xx <= cx+cr; xx++ {
			if xx < 0 || yy < 0 {
				continue
			}
			for id, m := range w.mobCells[uint32(xx)<<16|uint32(yy)] {
				dst[id] = m
			}
		}
	}
}

func (w *World) recomputeMobActivationScratch(affected map[uint16]*Mob) {
	for _, m := range affected {
		w.recomputeMobActive(m)
	}
	// World is the single writer. Clearing retains capacity for the next cell
	// transition without keeping mob references between commands.
	clear(affected)
}

func (w *World) updatePlayerSpatial(p *Player) {
	if p == nil || !p.InWorld || p.ID == 0 {
		return
	}
	w.clearQuestZoneRecallOnExit(p)
	if _, pending := w.noatumEvictions[p]; pending &&
		(!noatumArena.contains(p.X, p.Y) || w.gameplaySpaceForPlayer(p) != "") {
		delete(w.noatumEvictions, p)
	}
	if w.playerCells == nil {
		w.playerCells = make(map[uint32]map[uint16]*Player)
	}
	if w.playerCell == nil {
		w.playerCell = make(map[uint16]uint32)
	}
	newKey := spatialKey(p.X, p.Y)
	oldKey, existed := w.playerCell[p.ID]
	if existed && oldKey == newKey {
		w.recomputeMobsNearCell(newKey, mobActivationRange)
		return
	}

	// A cell transition recalculates the union of old and new neighborhoods.
	// Keep scratch storage on World to avoid temporary slices/maps per crossing.
	affected := w.resetMobActivationScratch()
	if existed {
		w.collectMobsNearCell(oldKey, mobActivationRange, affected)
		delete(w.playerCells[oldKey], p.ID)
		if len(w.playerCells[oldKey]) == 0 {
			delete(w.playerCells, oldKey)
		}
	}
	cell := w.playerCells[newKey]
	if cell == nil {
		cell = make(map[uint16]*Player)
		w.playerCells[newKey] = cell
	}
	cell[p.ID], w.playerCell[p.ID] = p, newKey
	w.collectMobsNearCell(newKey, mobActivationRange, affected)
	w.recomputeMobActivationScratch(affected)
}

func (w *World) unregisterPlayerSpatial(p *Player) {
	if p == nil || p.ID == 0 {
		return
	}
	key, ok := w.playerCell[p.ID]
	if !ok {
		return
	}
	affected := w.resetMobActivationScratch()
	w.collectMobsNearCell(key, mobActivationRange, affected)
	delete(w.playerCells[key], p.ID)
	if len(w.playerCells[key]) == 0 {
		delete(w.playerCells, key)
	}
	delete(w.playerCell, p.ID)
	w.recomputeMobActivationScratch(affected)
}

func (w *World) registerGroundItem(item *GroundItem) {
	if item == nil {
		return
	}
	if current := w.groundItems[item.ID]; current != nil && current != item && current.criticalReserved() {
		return
	}
	if w.groundItems == nil {
		w.groundItems = make(map[uint16]*GroundItem)
	}
	if w.groundItemCells == nil {
		w.groundItemCells = make(map[uint32]map[uint16]*GroundItem)
	}
	if w.groundItemCell == nil {
		w.groundItemCell = make(map[uint16]uint32)
	}
	key := spatialKey(item.X, item.Y)
	if oldKey, indexed := w.groundItemCell[item.ID]; indexed && oldKey != key {
		delete(w.groundItemCells[oldKey], item.ID)
		if len(w.groundItemCells[oldKey]) == 0 {
			delete(w.groundItemCells, oldKey)
		}
	}
	cell := w.groundItemCells[key]
	if cell == nil {
		cell = make(map[uint16]*GroundItem)
		w.groundItemCells[key] = cell
	}
	w.groundItems[item.ID], cell[item.ID], w.groundItemCell[item.ID] = item, item, key
	w.scheduleGroundItemExpiry(item)
}

func (w *World) unregisterGroundItem(item *GroundItem) {
	if item == nil || item.criticalReserved() {
		return
	}
	if current := w.groundItems[item.ID]; current != nil && current != item {
		return
	}
	if key, ok := w.groundItemCell[item.ID]; ok {
		delete(w.groundItemCells[key], item.ID)
		if len(w.groundItemCells[key]) == 0 {
			delete(w.groundItemCells, key)
		}
	}
	delete(w.groundItemCell, item.ID)
	delete(w.groundExpiryByID, item.ID)
	if pending, ok := w.pendingPublicGroundReleases[item.ID]; ok && pending.item == item {
		delete(w.pendingPublicGroundReleases, item.ID)
	}
	delete(w.groundItems, item.ID)
}

func (w *World) repairGroundItemIndex() {
	// Test fixtures and import repair may populate the canonical map directly.
	// Rebuild only on cardinality mismatch; the production hot path remains a
	// pure local-cell query.
	if len(w.groundItemCell) != len(w.groundItems) {
		for _, item := range w.groundItems {
			if item == nil {
				continue
			}
			if _, indexed := w.groundItemCell[item.ID]; !indexed {
				w.registerGroundItem(item)
			}
		}
	}
}

func (w *World) nearbyGroundItems(x, y uint16, radius int) []*GroundItem {
	w.repairGroundItemIndex()
	cx, cy := int(x)/spatialCellSize, int(y)/spatialCellSize
	cr := radius/spatialCellSize + 1
	result := make([]*GroundItem, 0, 16)
	for yy := cy - cr; yy <= cy+cr; yy++ {
		for xx := cx - cr; xx <= cx+cr; xx++ {
			if xx < 0 || yy < 0 {
				continue
			}
			for _, item := range w.groundItemCells[uint32(xx)<<16|uint32(yy)] {
				if w.groundItems[item.ID] == item && chebyshev(x, y, item.X, item.Y) <= radius {
					result = append(result, item)
				}
			}
		}
	}
	return result
}

func (w *World) registerGhostShop(shop *GhostShop) {
	if shop == nil {
		return
	}
	if w.ghostShops == nil {
		w.ghostShops = make(map[uint16]*GhostShop)
	}
	if w.ghostShopCells == nil {
		w.ghostShopCells = make(map[uint32]map[uint16]*GhostShop)
	}
	if w.ghostShopCell == nil {
		w.ghostShopCell = make(map[uint16]uint32)
	}
	if previous := w.ghostShops[shop.ID]; previous != nil && previous != shop {
		delete(w.ghostShopHonorAt, previous)
		w.clearGhostShopHonorState(previous)
	}
	if w.ghostShopHonorAt == nil {
		w.ghostShopHonorAt = make(map[*GhostShop]time.Time)
	}
	if _, scheduled := w.ghostShopHonorAt[shop]; !scheduled {
		w.ghostShopHonorAt[shop] = w.now().Add(ghostShopHonorInterval)
	}
	key := spatialKey(shop.X, shop.Y)
	if oldKey, indexed := w.ghostShopCell[shop.ID]; indexed && oldKey != key {
		delete(w.ghostShopCells[oldKey], shop.ID)
		if len(w.ghostShopCells[oldKey]) == 0 {
			delete(w.ghostShopCells, oldKey)
		}
	}
	cell := w.ghostShopCells[key]
	if cell == nil {
		cell = make(map[uint16]*GhostShop)
		w.ghostShopCells[key] = cell
	}
	w.ghostShops[shop.ID], cell[shop.ID], w.ghostShopCell[shop.ID] = shop, shop, key
}

func (w *World) unregisterGhostShop(shop *GhostShop) {
	if shop == nil {
		return
	}
	delete(w.ghostShopHonorAt, shop)
	w.clearGhostShopHonorState(shop)
	if current := w.ghostShops[shop.ID]; current != nil && current != shop {
		return
	}
	if key, ok := w.ghostShopCell[shop.ID]; ok {
		delete(w.ghostShopCells[key], shop.ID)
		if len(w.ghostShopCells[key]) == 0 {
			delete(w.ghostShopCells, key)
		}
	}
	delete(w.ghostShopCell, shop.ID)
	delete(w.ghostShops, shop.ID)
}

func (w *World) nearbyGhostShops(x, y uint16, radius int) []*GhostShop {
	if len(w.ghostShopCell) != len(w.ghostShops) {
		for _, shop := range w.ghostShops {
			if _, indexed := w.ghostShopCell[shop.ID]; !indexed {
				w.registerGhostShop(shop)
			}
		}
	}
	cx, cy := int(x)/spatialCellSize, int(y)/spatialCellSize
	cr := radius/spatialCellSize + 1
	result := make([]*GhostShop, 0, 8)
	for yy := cy - cr; yy <= cy+cr; yy++ {
		for xx := cx - cr; xx <= cx+cr; xx++ {
			if xx < 0 || yy < 0 {
				continue
			}
			for _, shop := range w.ghostShopCells[uint32(xx)<<16|uint32(yy)] {
				if w.ghostShops[shop.ID] == shop && chebyshev(x, y, shop.X, shop.Y) <= radius {
					result = append(result, shop)
				}
			}
		}
	}
	return result
}

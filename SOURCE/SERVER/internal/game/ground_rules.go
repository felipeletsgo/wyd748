package game

import (
	"strings"
	"time"

	"wydgo/internal/model"
)

// Ground-item rules (DOCS/server/ground-items.md).
//
// The native 7.48 client draws a ground item at its cell + 0.5 and ignores the
// Owner field of 0x26E, so lifetime, placement and pickup rights are server
// rules. Placement follows the legacy GetEmptyItemGrid: the requested cell if
// no item occupies it, otherwise the first free cell of the 3x3 ring around
// it. Ownership is an owner decision (2026-10-07): for groundItemProtection
// only the owner and the owner's party may pick the item up; afterwards anyone
// can, until groundItemLifetime removes it.
const (
	groundItemLifetime   = 2 * time.Minute
	groundItemProtection = 60 * time.Second
)

const groundProtectedMessage = "This item belongs to another player for now."

// groundOwner identifies who may pick an item up while it is protected.
type groundOwner struct {
	uid string
}

func ownerOf(p *Player) groundOwner {
	if p == nil || p.Char == nil {
		return groundOwner{}
	}
	return groundOwner{uid: p.Char.UID}
}

func (item *GroundItem) occupiesGroundSpace(instanceID string) bool {
	return item.Permanent || strings.TrimSpace(item.InstanceID) == instanceID
}

// groundCellOccupied reports an item already on the exact cell in the same
// gameplay space. Permanent fixtures occupy their cell for every space.
func (w *World) groundCellOccupied(x, y uint16, instanceID string) bool {
	w.repairGroundItemIndex()
	for _, item := range w.groundItemCells[spatialKey(x, y)] {
		if w.groundItems[item.ID] == item && item.X == x && item.Y == y && item.occupiesGroundSpace(instanceID) {
			return true
		}
	}
	return false
}

// emptyGroundCell ports the legacy GetEmptyItemGrid: the cell itself when it
// is free, else the first free walkable cell of the surrounding 3x3 in row
// order. ok is false when every candidate is taken.
func (w *World) emptyGroundCell(x, y uint16, instanceID string) (uint16, uint16, bool) {
	instanceID = strings.TrimSpace(instanceID)
	if !w.groundCellOccupied(x, y, instanceID) {
		return x, y, true
	}
	for yy := int(y) - 1; yy <= int(y)+1; yy++ {
		for xx := int(x) - 1; xx <= int(x)+1; xx++ {
			if xx < 1 || yy < 1 || xx >= model.TerrainWidth || yy >= model.TerrainHeight {
				continue
			}
			cx, cy := uint16(xx), uint16(yy)
			if w.terrain.Walkable(cx, cy) && !w.groundCellOccupied(cx, cy, instanceID) {
				return cx, cy, true
			}
		}
	}
	return 0, 0, false
}

// groundItemExpired reports whether a non-permanent ground item has a nonzero
// expiry deadline at or before now.
func groundItemExpired(g *GroundItem, now time.Time) bool {
	return g != nil && !g.Permanent && !g.Expire.IsZero() && !now.Before(g.Expire)
}

// findGroundPlacementCell chooses the first free permitted cell in space using
// the standard 3x3 ground placement rule.
func (w *World) findGroundPlacementCell(x, y uint16, space string, itemIndex uint16) (uint16, uint16, bool) {
	space = strings.TrimSpace(space)
	if itemIndex == 746 {
		if w.groundCellOccupied(x, y, space) {
			return 0, 0, false
		}
		return x, y, true
	}
	return w.emptyGroundCell(x, y, space)
}

// startGroundProtectionOnPublish starts the protection window once at first
// acknowledged publication for newly issued drops while preserving Expire.
func (w *World) startGroundProtectionOnPublish(g *GroundItem, now time.Time) {
	if g == nil || !g.deferProtectionStart {
		return
	}
	g.deferProtectionStart = false
	if g.OwnerUID == "" {
		return
	}
	until := now.Add(groundItemProtection)
	if !g.Expire.IsZero() && until.After(g.Expire) {
		until = g.Expire
	}
	g.ProtectedUntil = until
	w.syncWaterGroundReward(g)
}

func (w *World) groundPickupAllowed(p *Player, item *GroundItem, now time.Time) bool {
	if item == nil || groundItemExpired(item, now) {
		return false
	}
	if item.OwnerUID == "" || !now.Before(item.ProtectedUntil) {
		return true
	}
	if p == nil || p.Char == nil {
		return false
	}
	if p.Char.UID == item.OwnerUID {
		return true
	}
	if w == nil || p.Party == nil {
		return false
	}
	owner := w.indexedPlayerByCharacterUID(strings.TrimSpace(item.OwnerUID))
	return owner != nil && owner.Party == p.Party && p.Party.indexOf(owner) >= 0 && p.Party.indexOf(p) >= 0
}

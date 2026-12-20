package model

const (
	portalAttributeBlockSize = 4
	portalActivationMargin   = 1
)

// SamePortalAttributeBlock compares two positions on the 4x4 attribute grid.
func SamePortalAttributeBlock(x, y, sourceX, sourceY uint16) bool {
	const blockMask = ^uint16(portalAttributeBlockSize - 1)
	return x&blockMask == sourceX&blockMask && y&blockMask == sourceY&blockMask
}

// TeleportAt selects the configured route at a tile. Exact blocks take
// precedence over the one-tile margin. Keep configured order for ties.
func TeleportAt(teleports []Teleport, x, y uint16) (Teleport, bool) {
	for _, portal := range teleports {
		if SamePortalAttributeBlock(x, y, portal.SourceX, portal.SourceY) {
			return portal, true
		}
	}
	for _, portal := range teleports {
		// Use signed bounds to avoid wraparound at the coordinate limits.
		minX := int(portal.SourceX) / portalAttributeBlockSize * portalAttributeBlockSize
		minY := int(portal.SourceY) / portalAttributeBlockSize * portalAttributeBlockSize
		if int(x) >= minX-portalActivationMargin && int(x) <= minX+portalAttributeBlockSize-1+portalActivationMargin &&
			int(y) >= minY-portalActivationMargin && int(y) <= minY+portalAttributeBlockSize-1+portalActivationMargin {
			return portal, true
		}
	}
	return Teleport{}, false
}

// PublicTeleportAt maps the three marked Hall blocks to one ticket gate.
// Preserve the one-tile tolerance for movement drift after prompt selection.
func PublicTeleportAt(routes []Teleport, x, y uint16) (Teleport, bool) {
	if y&^3 == 3892 && (x&^3 == 2360 || x&^3 == 2368) {
		for _, route := range routes {
			if SamePortalAttributeBlock(route.SourceX, route.SourceY, 2366, 3893) {
				return route, true
			}
		}
	}
	return TeleportAt(routes, x, y)
}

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

package model

// RouteStepAllowed checks an adjacent destination. A diagonal also needs one
// orthogonal step from the same origin within the route height limit.
func (m TerrainMap) RouteStepAllowed(fromX, fromY, toX, toY uint16) bool {
	return m.RouteHeightCompatible(fromX, fromY, toX, toY) &&
		(fromX == toX || fromY == toY || m.RouteHeightCompatible(fromX, fromY, toX, fromY) ||
			m.RouteHeightCompatible(fromX, fromY, fromX, toY))
}

// RouteStepAllowedWithHeights checks an adjacent step and its diagonal corner.
// Visible fixture heights replace base heights at their terrain cell indexes.
func (m TerrainMap) RouteStepAllowedWithHeights(fromX, fromY, toX, toY uint16, heights map[int]byte) bool {
	if len(heights) == 0 {
		return m.Walkable(fromX, fromY) && m.RouteStepAllowed(fromX, fromY, toX, toY)
	}
	if !m.Loaded() {
		return true
	}
	if !m.walkableWithHeights(fromX, fromY, heights) {
		return false
	}
	from := m.heightWithOverrides(fromX, fromY, heights)
	canStep := func(x, y uint16) bool {
		return m.walkableWithHeights(x, y, heights) &&
			absTerrain(int(int8(from))-int(int8(m.heightWithOverrides(x, y, heights)))) < RouteHeightRange
	}
	return canStep(toX, toY) && (fromX == toX || fromY == toY || canStep(toX, fromY) || canStep(fromX, toY))
}

func (m TerrainMap) heightWithOverrides(x, y uint16, heights map[int]byte) byte {
	index := int(y)*TerrainWidth + int(x)
	if height, overridden := heights[index]; overridden {
		return height
	}
	return m.Height[index]
}

func (m TerrainMap) walkableWithHeights(x, y uint16, heights map[int]byte) bool {
	return int(x) < TerrainWidth && int(y) < TerrainHeight &&
		m.heightWithOverrides(x, y, heights) != TerrainBlockedByte && m.AttributeAt(x, y)&0x02 == 0
}

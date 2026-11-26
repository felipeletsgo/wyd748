package model

// RouteStepAllowedWithHeights checks an adjacent step and its diagonal corner.
// Visible fixture heights replace base heights at their terrain cell indexes.
func (m TerrainMap) RouteStepAllowedWithHeights(fromX, fromY, toX, toY uint16, heights map[int]byte) bool {
	if len(heights) == 0 {
		return m.Walkable(fromX, fromY) && m.RouteHeightCompatible(fromX, fromY, toX, toY) &&
			(fromX == toX || fromY == toY || m.Walkable(toX, fromY) || m.Walkable(fromX, toY))
	}
	if !m.Loaded() {
		return true
	}
	if !m.walkableWithHeights(fromX, fromY, heights) || !m.walkableWithHeights(toX, toY, heights) {
		return false
	}
	from := m.heightWithOverrides(fromX, fromY, heights)
	to := m.heightWithOverrides(toX, toY, heights)
	return absTerrain(int(int8(from))-int(int8(to))) < RouteHeightRange &&
		(fromX == toX || fromY == toY || m.walkableWithHeights(toX, fromY, heights) ||
			m.walkableWithHeights(fromX, toY, heights))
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

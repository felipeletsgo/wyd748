package model

// Each bit is a nonzero cell in the client's 6x6 g_pGroundMask[mask][rotation]
// (Basedef.h). The fixture positions and rotations come from init_items.csv;
// this table describes only the client-side collision contract.
var groundMaskBits = [10][4]uint64{
	{},
	{0x00000e000, 0x000104100, 0x00000e000, 0x000104100},
	{0x00000f000, 0x004104100, 0x00001e000, 0x004104100},
	{0x00000c000, 0x000104000, 0x00000c000, 0x000104000},
	{0x00000f000, 0x004104100, 0x00001e000, 0x004104100},
	{0xfc0000fc0, 0x492492492, 0x03f00003f, 0x492492492},
	{0x000004000, 0x000008000, 0x000200000, 0x000100000},
	{0x000004000, 0x000004000, 0x000004000, 0x000004000},
	{0x01e79e780, 0x01e79e780, 0x01e79e780, 0x01e79e780},
	{0x00001f000, 0x004104104, 0x00001f000, 0x004104104},
}

// GroundFixtureMask returns the selected 6x6 cells for a fixture rotation.
func GroundFixtureMask(mask int, rotation byte) uint64 {
	if mask <= 0 || mask >= len(groundMaskBits) || rotation >= 4 {
		return 0
	}
	return groundMaskBits[mask][rotation]
}

// VisitGroundFixtureCells visits the terrain indexes stamped by a fixture.
func VisitGroundFixtureCells(x, y uint16, mask int, rotation byte, visit func(index int)) {
	bits := GroundFixtureMask(mask, rotation)
	for cell := 0; cell < 36; cell++ {
		if bits&(uint64(1)<<cell) == 0 {
			continue
		}
		cellX, cellY := int(x)+cell%6-2, int(y)+cell/6-2
		if cellX >= 0 && cellX < TerrainWidth && cellY >= 0 && cellY < TerrainHeight {
			visit(cellY*TerrainWidth + cellX)
		}
	}
}

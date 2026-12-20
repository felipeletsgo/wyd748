package model

// Client field coverage v1, 7.48.2 revision 7. Each row uses one bit per
// 128-cell field with both Env/FieldXXYY.trn and Env/FieldXXYY.dat.
func ClientFieldAvailable(x, y uint16) bool {
	if x >= TerrainWidth || y >= TerrainHeight {
		return false
	}
	rows := [32]uint32{
		0x00000000,
		0x00000202,
		0x00010504,
		0x00000000,
		0x00000002,
		0x00000000,
		0x00000000,
		0x00000000,
		0x04000000,
		0x04020000,
		0x04020000,
		0x0c020580,
		0x040fa000,
		0x021eff00,
		0x00082400,
		0x00190300,
		0x001f0300,
		0x00040000,
		0x00000000,
		0x00000000,
		0x00000000,
		0x10000000,
		0x78000000,
		0x38000000,
		0x100000b6,
		0x00000000,
		0x40000000,
		0x20000500,
		0x50026240,
		0x00000dbe,
		0x238e4048,
		0xbb8eaeee,
	}
	return rows[y>>7]&(uint32(1)<<(x>>7)) != 0
}

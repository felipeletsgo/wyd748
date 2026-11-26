package game

import "testing"

func TestNativeSummonDistanceMatchesNativeTableAndCapsOutsideRange(t *testing.T) {
	for dy := range bmSummonDistanceTable {
		for dx, want := range bmSummonDistanceTable[dy] {
			if got := nativeSummonDistance(100, 100, uint16(100+dx), uint16(100+dy)); got != int(want) {
				t.Fatalf("distance (%d,%d) = %d, want %d", dx, dy, got, want)
			}
		}
	}
	for _, tc := range []struct {
		name   string
		x, y   uint16
		tx, ty uint16
		want   int
	}{
		{name: "horizontal beyond table", x: 10, y: 10, tx: 17, ty: 10, want: 8},
		{name: "vertical beyond table", x: 10, y: 10, tx: 10, ty: 18, want: 9},
		{name: "uint16 coordinate boundary", x: 0, y: 0, tx: 65535, ty: 65535, want: 65536},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := nativeSummonDistance(tc.x, tc.y, tc.tx, tc.ty); got != tc.want {
				t.Fatalf("distance = %d, want %d", got, tc.want)
			}
		})
	}
}

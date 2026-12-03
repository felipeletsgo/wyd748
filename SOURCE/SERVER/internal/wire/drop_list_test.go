package wire

import (
	"encoding/binary"
	"testing"
)

func validDropQuery() []byte {
	b := Build(OpDropListQuery, 1, DropListQuerySize)
	binary.LittleEndian.PutUint16(b[0:2], DropListQuerySize)
	binary.LittleEndian.PutUint16(b[12:14], 1)
	binary.LittleEndian.PutUint32(b[16:20], 77)
	copy(b[24:], "Skeleton")
	return b
}

func TestDropListQueryRejectsMalformedFrames(t *testing.T) {
	b := validDropQuery()
	if q, ok := ParseDropListQuery(b); !ok || q.Query != "Skeleton" || q.ID != 77 {
		t.Fatal("valid request rejected")
	}
	for n := 0; n < len(b); n++ {
		if _, ok := ParseDropListQuery(b[:n]); ok {
			t.Fatalf("truncated length %d accepted", n)
		}
	}
	for _, mutate := range []func([]byte){
		func(p []byte) { p[12] = 3 }, func(p []byte) { p[14] = 2 }, func(p []byte) { p[15] = 1 },
		func(p []byte) { p[16] = 0 }, func(p []byte) { p[20] = 1 }, func(p []byte) { p[35] = 1 },
		func(p []byte) { p[88] = 2 }, func(p []byte) { p[14] = 1; p[903] = 128 },
	} {
		p := append([]byte(nil), b...)
		mutate(p)
		if _, ok := ParseDropListQuery(p); ok {
			t.Fatal("malformed request accepted")
		}
	}
	b[14] = 1
	b[88+6499/8] |= 1 << uint(6499%8)
	if _, ok := ParseDropListQuery(b); !ok {
		t.Fatal("highest item ID rejected")
	}
}

func TestDropListResultWireLayout(t *testing.T) {
	q := DropListQuery{Version: DropListLegacy, ID: 9, Mode: DropListItems, Offset: 10}
	b := DropListResult(q, 21, 32, 0, []DropListRow{{Item: 412, Flags: 1, Base: 1000, Current: 2000, Monster: "Skeleton"}})
	if len(b) != 716 || binary.LittleEndian.Uint16(b[4:6]) != OpDropListResult || binary.LittleEndian.Uint16(b[6:8]) != SceneField ||
		binary.LittleEndian.Uint32(b[20:24]) != 10 || binary.LittleEndian.Uint16(b[32:34]) != 1 ||
		binary.LittleEndian.Uint16(b[36:38]) != 412 || string(b[56:64]) != "Skeleton" {
		t.Fatal("result ABI changed")
	}
}

func TestDropListQuerySingleBitMasks(t *testing.T) {
	for _, version := range []byte{DropListLegacy, DropListCatalog} {
		for _, mode := range []byte{DropListMonsters, DropListItems} {
			b := validDropQuery()
			b[12], b[14] = version, mode
			for id := range (len(b) - 88) * 8 {
				bit := byte(1 << (id % 8))
				b[88+id/8] = bit
				q, ok := ParseDropListQuery(b)
				want := mode == DropListItems && id > 0 && id < 6500
				if ok != want || ok && q.Items[id/8] != bit {
					t.Fatalf("version=%d mode=%d item=%d accepted=%v, want %v", version, mode, id, ok, want)
				}
				b[88+id/8] = 0
			}
		}
	}
}

func BenchmarkOptimizationDropListQuery(b *testing.B) {
	for _, tc := range []struct {
		name string
		mode byte
		ids  []int
		want bool
	}{
		{name: "monsters", mode: DropListMonsters, want: true},
		{name: "items", mode: DropListItems, ids: []int{412, 6499}, want: true},
		{name: "reserved_bit", mode: DropListItems, ids: []int{6527}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			pkt := validDropQuery()
			pkt[12], pkt[14] = DropListCatalog, tc.mode
			for _, id := range tc.ids {
				pkt[88+id/8] |= 1 << (id % 8)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				if _, ok := ParseDropListQuery(pkt); ok != tc.want {
					b.Fatalf("accepted=%v, want %v", ok, tc.want)
				}
			}
		})
	}
}

func TestDropListCatalogWire(t *testing.T) {
	for _, scenario := range []struct {
		mode      byte
		selection uint64
	}{
		{DropListMonster, 0x12345678_ABCDEF01},
		{DropListItem, 6499},
	} {
		b := validDropQuery()
		clear(b[24:])
		b[12], b[14] = DropListCatalog, scenario.mode
		binary.LittleEndian.PutUint64(b[24:32], scenario.selection)
		q, ok := ParseDropListQuery(b)
		if !ok || q.Version != DropListCatalog || q.Mode != scenario.mode || q.Selection != scenario.selection || q.Query != "" {
			t.Fatalf("exact selection rejected: %+v", q)
		}
		for _, mutate := range []func([]byte){
			func(b []byte) { clear(b[24:32]) },
			func(b []byte) { b[32] = 1 },
			func(b []byte) { b[88+412/8] = 1 },
			func(b []byte) { b[12] = DropListLegacy },
			func(b []byte) { binary.LittleEndian.PutUint64(b[24:32], 6500) },
		} {
			bad := append([]byte(nil), b...)
			mutate(bad)
			if _, ok := ParseDropListQuery(bad); ok {
				t.Fatalf("invalid selection accepted in mode %d", scenario.mode)
			}
		}
	}
	q := DropListQuery{Version: DropListCatalog, ID: 77, Mode: DropListMonsters}
	pkt := DropListResult(q, 1, 0, 0, []DropListRow{{Selection: 0x12345678_ABCDEF01, Monster: "Skeleton"}})
	if binary.LittleEndian.Uint16(pkt[12:14]) != DropListCatalog ||
		binary.LittleEndian.Uint32(pkt[40:44]) != 0xABCDEF01 || binary.LittleEndian.Uint32(pkt[52:56]) != 0x12345678 ||
		string(pkt[56:64]) != "Skeleton" {
		t.Fatalf("monster selection layout: %x", pkt[36:68])
	}
}

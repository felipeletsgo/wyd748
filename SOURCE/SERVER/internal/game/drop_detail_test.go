package game

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/data"
	"wydgo/internal/wire"
)

func detailCatalog(t testing.TB, channel uint8) (*World, *Player) {
	t.Helper()
	catalog, err := data.LoadCatalog("../../data/catalog/itemlist.csv", "../../data/catalog/Itemname.csv", "../../data/catalog/SkillData.csv")
	if err != nil {
		t.Fatal(err)
	}
	w := newZoneTestWorld()
	w.channel = channel
	w.items = catalog.Items
	w.volatiles, err = data.LoadVolatilesWithInstances("../../data/content/volatiles.json", "../../data/content/instances.json", "../../data/spawns/instances", catalog.Items, catalog.Skills)
	if err != nil {
		t.Fatal(err)
	}
	w.npcs, err = data.LoadNPCs("../../data/npcs")
	if err != nil {
		t.Fatal(err)
	}
	w.bossCatalog, err = data.LoadBossCatalog("../../data/content/boss")
	if err != nil {
		t.Fatal(err)
	}
	generators, err := data.LoadChannelNPCGener("../../data/spawns/NPCGener.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.prepareNPCDefinitions(generators); err != nil {
		t.Fatal(err)
	}
	for i := range w.dropRates {
		w.dropRates[i] = 1000
	}
	p, s := networkedTestPlayer(1, "Reader", 2100, 2100)
	w.players[s] = p
	claimPlayers(w)
	w.rebuildDropListData()
	settleWrites(w)
	return w, p
}

func detailPacket(mode byte, selection uint64, offset uint32) []byte {
	b := dropQueryPacket(mode, "", offset)
	b[12] = wire.DropListCatalog
	binary.LittleEndian.PutUint64(b[24:], selection)
	return b
}

func TestDropDetailBodies(t *testing.T) {
	w, p := detailCatalog(t, 1)
	sum := sha256.New()
	pages := 0
	for _, event := range []bool{false, true} {
		if event {
			w.globalDrop = &globalDropState{status: control.GlobalDropStatus{Active: true, ItemID: 419, RatePercent: 20}}
		}
		d := w.dropListData(w.now())
		for kind, rows := range d.catalog {
			for _, row := range rows {
				mode, selection := byte(wire.DropListMonster), w.dropListMonsterSelection(row.source)
				if kind == wire.DropListItems {
					mode, selection = wire.DropListItem, uint64(row.item)
				}
				for offset := uint32(0); ; offset += wire.DropListPageSize {
					p.LastDropList = time.Time{}
					w.onDropListQuery(p.Session, detailPacket(mode, selection, offset))
					b, ok := p.Session.DequeuePacketForTest()
					if !ok || !wire.Decrypt(b) || len(b) != wire.DropListResultSize || b[15] != 0 {
						t.Fatal("invalid detail page")
					}
					sum.Write(b[12:])
					pages++
					total := binary.LittleEndian.Uint32(b[24:])
					if total == 0 {
						t.Fatal("missing rows")
					}
					if offset >= total {
						if binary.LittleEndian.Uint32(b[20:]) != 0 {
							t.Fatal("offset not reset")
						}
						break
					}
				}
			}
		}
		t.Logf("event=%v rows=%d cumulative pages=%d digest=%x", event, len(d.relations), pages, sum.Sum(nil))
	}
	stale := w.dropListMonsterSelection(1)
	w.globalDrop = nil
	w.rebuildDropListData()
	p.LastDropList = time.Time{}
	w.onDropListQuery(p.Session, detailPacket(wire.DropListMonster, stale, 10))
	b, ok := p.Session.DequeuePacketForTest()
	if !ok || !wire.Decrypt(b) || binary.LittleEndian.Uint64(b[20:]) != 0 {
		t.Fatal("stale selection")
	}
}

func TestDropPageBodiesStableAcrossChannelRebuilds(t *testing.T) {
	for _, channel := range []struct {
		name string
		id   uint8
	}{{"channel-1", 1}, {"channel-2", 2}} {
		t.Run(channel.name, func(t *testing.T) {
			w, p := detailCatalog(t, channel.id)
			read := func(request []byte) []byte {
				t.Helper()
				p.LastDropList = time.Time{}
				w.handle(command{s: p.Session, pkt: request})
				frame, ok := p.Session.DequeuePacketForTest()
				if !ok || !wire.Decrypt(frame) || len(frame) != wire.DropListResultSize ||
					wire.ParseHeader(frame).Type != wire.OpDropListResult ||
					frame[15] != 0 || !bytes.Equal(frame[12:15], request[12:15]) ||
					!bytes.Equal(frame[16:20], request[16:20]) || p.Session.QueuedPacketsForTest() != 0 {
					t.Fatal("dispatcher did not return exactly one matching page")
				}
				return frame
			}
			for _, phase := range []string{"ordinary", "event"} {
				t.Run(phase, func(t *testing.T) {
					if phase == "event" {
						w.globalDrop = &globalDropState{status: control.GlobalDropStatus{Active: true, ItemID: 419, RatePercent: 20}}
					}
					capture := func() ([][]byte, uint64) {
						t.Helper()
						var pages [][]byte
						var firstSelection uint64
						readPages := func(mode byte, selection uint64, total int) {
							t.Helper()
							for offset := 0; offset < total; offset += wire.DropListPageSize {
								frame := read(detailPacket(mode, selection, uint32(offset)))
								count := min(wire.DropListPageSize, total-offset)
								if int(binary.LittleEndian.Uint32(frame[20:])) != offset ||
									int(binary.LittleEndian.Uint32(frame[24:])) != total ||
									int(binary.LittleEndian.Uint16(frame[32:])) != count {
									t.Fatalf("mode %d selection %d offset %d: unexpected page counts", mode, selection, offset)
								}
								if mode == wire.DropListMonsters {
									for ordinal := 0; ordinal < count; ordinal++ {
										row := frame[36+68*ordinal:]
										generation := binary.LittleEndian.Uint32(row[16:])
										source := binary.LittleEndian.Uint32(row[4:])
										if generation != w.dropListGeneration || source == 0 {
											t.Fatalf("invalid selection at page %d row %d", offset, ordinal)
										}
										if firstSelection == 0 {
											firstSelection = uint64(generation)<<32 | uint64(source)
										}
										// Generation is the only expected difference after a rebuild.
										clear(row[16:20])
									}
								}
								pages = append(pages, frame[12:])
							}
						}
						catalog := w.dropListData(w.now())
						for mode, rows := range catalog.catalog {
							readPages(byte(mode), 0, len(rows))
							for _, row := range rows {
								if mode == wire.DropListItems {
									readPages(wire.DropListItem, uint64(row.item), len(catalog.byItem[row.item]))
								} else {
									readPages(wire.DropListMonster, w.dropListMonsterSelection(row.source), len(catalog.bySource[row.source]))
								}
							}
						}
						return pages, firstSelection
					}
					before, selection := capture()
					if len(before) < 2 || selection == 0 {
						t.Fatal("catalog fixture did not exercise populated pages")
					}
					for rebuild := 1; rebuild <= 3; rebuild++ {
						w.rebuildDropListData()
						stale := read(detailPacket(wire.DropListMonster, selection, 0))
						if binary.LittleEndian.Uint32(stale[24:]) != 0 || binary.LittleEndian.Uint16(stale[32:]) != 0 {
							t.Fatal("the previous generation still resolves")
						}
						after, nextSelection := capture()
						if len(after) != len(before) {
							t.Fatalf("rebuild %d changed the page count: %d to %d", rebuild, len(before), len(after))
						}
						for i, page := range before {
							if !bytes.Equal(page, after[i]) {
								t.Fatalf("rebuild %d changed the serialized body of page %d", rebuild, i)
							}
						}
						selection = nextSelection
					}
					t.Logf("compared %d page bodies across three rebuilds", len(before))
				})
			}
		})
	}
}

func BenchmarkDropDetail(b *testing.B) {
	w, p := detailCatalog(b, 1)
	d := w.dropListIndex
	b.Run("build", func(b *testing.B) {
		for n := 0; n < b.N; n++ {
			w.dropListIndex = newDropListData(d.relations)
		}
	})
	for _, event := range []bool{false, true} {
		label := "ordinary"
		if event {
			label = "event"
			w.globalDrop = &globalDropState{status: control.GlobalDropStatus{Active: true, ItemID: 419, RatePercent: 20}}
		}
		rows := w.dropListData(w.now()).relations
		settleWrites(w)
		for _, kind := range []string{"source", "item"} {
			b.Run(label+"/"+kind, func(b *testing.B) {
				pkt := detailPacket(wire.DropListMonster, 1, 0)
				if kind == "item" {
					pkt[14] = wire.DropListItem
				}
				for n := 0; n < b.N; n++ {
					row := rows[n%len(rows)]
					selection := w.dropListMonsterSelection(row.source)
					settleWrites(w)
					if kind == "item" {
						selection = uint64(row.item)
					}
					binary.LittleEndian.PutUint64(pkt[24:], selection)
					p.LastDropList = time.Time{}
					w.onDropListQuery(p.Session, pkt)
					settleWrites(w)
					if _, ok := p.Session.DequeuePacketForTest(); !ok {
						b.Fatal("missing reply")
					}
				}
			})
		}
	}
}

func TestDropDetailBonusAndInvalidation(t *testing.T) {
	p, s := networkedTestPlayer(1, "Reader", 2100, 2100)
	w := worldWithNetworkedPlayers(p)
	w.dropListGeneration = 8
	w.dropListIndex = newDropListData([]dropListRelation{{source: 7, item: 419, monster: "A", rates: []int{100}}})
	read := func() []byte {
		p.LastDropList = time.Time{}
		w.onDropListQuery(s, detailPacket(wire.DropListItem, 419, 0))
		b, ok := s.DequeuePacketForTest()
		if !ok || !wire.Decrypt(b) {
			t.Fatal("no reply")
		}
		return b
	}
	base := read()
	p.Char.Class, p.Char.LearnedSkill = 3, 1<<19
	boosted := read()
	if binary.LittleEndian.Uint32(base[44:]) != binary.LittleEndian.Uint32(boosted[44:]) ||
		binary.LittleEndian.Uint32(base[48:]) >= binary.LittleEndian.Uint32(boosted[48:]) {
		t.Fatal("stale bonus")
	}
	w.dropListIndex = nil
	if binary.LittleEndian.Uint32(read()[24:]) != 0 || w.dropListGeneration != 9 {
		t.Fatal("stale item index")
	}
}

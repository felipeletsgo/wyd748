package loadtest

import (
	"encoding/binary"
	"slices"

	"wydgo/internal/model"
)

const loadtestGroundClosedHeight byte = 16

type loadtestGroundItem struct {
	cells []int
}

type fixtureHeight struct {
	itemID uint16
	height byte
}

func (b *bot) trackGroundItemCreate(pkt []byte) {
	if len(pkt) != 32 {
		return
	}
	id := binary.LittleEndian.Uint16(pkt[16:18])
	index := binary.LittleEndian.Uint16(pkt[18:20])
	mask, rotation := int(b.config.GroundMasks[index]), pkt[26]
	if id == 0 || model.GroundFixtureMask(mask, rotation) == 0 {
		return
	}
	x, y := binary.LittleEndian.Uint16(pkt[12:14]), binary.LittleEndian.Uint16(pkt[14:16])
	var item loadtestGroundItem
	model.VisitGroundFixtureCells(x, y, mask, rotation, func(cell int) {
		item.cells = append(item.cells, cell)
	})
	b.moveMu.Lock()
	defer b.moveMu.Unlock()
	if b.groundItems == nil {
		b.groundItems = make(map[uint16]loadtestGroundItem)
		b.fixtureLayers = make(map[int][]fixtureHeight)
		b.fixtureHeights = make(map[int]byte)
	}
	b.removeGroundItemLocked(id)
	b.groundItems[id] = item
	// Open fixtures do not stamp terrain on creation. Updates stamp either height.
	if pkt[28] == loadtestGroundClosedHeight && (pkt[27] == 2 || pkt[27] == 3) {
		b.stampGroundItemLocked(id, item, pkt[28])
	}
}

func (b *bot) trackGroundItemUpdate(pkt []byte) {
	if len(pkt) != 20 {
		return
	}
	id := binary.LittleEndian.Uint32(pkt[12:16])
	if id == 0 || id > 0xffff {
		return
	}
	b.moveMu.Lock()
	defer b.moveMu.Unlock()
	if item, visible := b.groundItems[uint16(id)]; visible {
		b.stampGroundItemLocked(uint16(id), item, pkt[18])
	}
}

func (b *bot) trackGroundItemRemove(pkt []byte) {
	if len(pkt) != 16 {
		return
	}
	id := binary.LittleEndian.Uint32(pkt[12:16])
	if id == 0 || id > 0xffff {
		return
	}
	b.moveMu.Lock()
	defer b.moveMu.Unlock()
	b.removeGroundItemLocked(uint16(id))
}

func (b *bot) stampGroundItemLocked(id uint16, item loadtestGroundItem, height byte) {
	for _, cell := range item.cells {
		layers := removeFixtureLayer(b.fixtureLayers[cell], id)
		b.fixtureLayers[cell] = append(layers, fixtureHeight{id, height})
		b.fixtureHeights[cell] = height
	}
}

func (b *bot) removeGroundItemLocked(id uint16) {
	item, visible := b.groundItems[id]
	if !visible {
		return
	}
	for _, cell := range item.cells {
		layers := removeFixtureLayer(b.fixtureLayers[cell], id)
		if len(layers) == 0 {
			delete(b.fixtureLayers, cell)
			delete(b.fixtureHeights, cell)
			continue
		}
		b.fixtureLayers[cell] = layers
		b.fixtureHeights[cell] = layers[len(layers)-1].height
	}
	delete(b.groundItems, id)
}

func removeFixtureLayer(layers []fixtureHeight, id uint16) []fixtureHeight {
	for i, layer := range layers {
		if layer.itemID == id {
			return slices.Delete(layers, i, i+1)
		}
	}
	return layers
}

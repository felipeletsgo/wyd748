package game

import "wydgo/internal/model"

// applyGroundItemHeight mirrors BASE_UpdateItem2: every selected height cell
// becomes 16 for a closed object or 0 for an opened one. The world owns a
// private Height slice so opening a gate cannot mutate the loaded base map.
func (w *World) applyGroundItemHeight(item *GroundItem) {
	if item == nil || !w.terrain.Loaded() {
		return
	}
	def, ok := w.items[item.Item.Index]
	if !ok {
		return
	}
	mask := staticEffect(def, "EF_GROUND")
	height := byte(0)
	if item.State == gateClosed {
		height = clientGateHeight
	}
	model.VisitGroundFixtureCells(item.X, item.Y, mask, item.Rotate, func(index int) {
		w.terrain.Height[index] = height
	})
}

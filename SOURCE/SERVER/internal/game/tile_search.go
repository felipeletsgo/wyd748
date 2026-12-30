package game

import (
	"iter"

	"wydgo/internal/model"
)

// ringSearch returns the first accepted tile around (x, y). It visits rings
// from first to last, each one row by row, and never leaves the map.
func ringSearch(x, y uint16, first, last int, accept func(x, y uint16) bool) (uint16, uint16, bool) {
	for distance := max(0, first); distance <= last; distance++ {
		for dy := -distance; dy <= distance; dy++ {
			step := 1
			if absInt(dy) != distance {
				step = 2 * distance // Only the ends of this row are on the ring.
			}
			for dx := -distance; dx <= distance; dx += max(1, step) {
				nx, ny := int(x)+dx, int(y)+dy
				if nx <= 0 || ny <= 0 || nx >= model.TerrainWidth || ny >= model.TerrainHeight {
					continue
				}
				if accept(uint16(nx), uint16(ny)) {
					return uint16(nx), uint16(ny), true
				}
			}
		}
	}
	return 0, 0, false
}

// cellsIn yields the occupied spatial cells of a rectangle of cells.
func cellsIn[T any](cells map[uint32]T, left, top, right, bottom int) iter.Seq[T] {
	return func(yield func(T) bool) {
		for cy := max(0, top); cy <= bottom; cy++ {
			for cx := max(0, left); cx <= right; cx++ {
				if cell, occupied := cells[uint32(cx)<<16|uint32(cy)]; occupied && !yield(cell) {
					return
				}
			}
		}
	}
}

// cellsNear yields every cell that can hold an entity within radius of (x, y).
// The caller still checks the exact distance.
func cellsNear[T any](cells map[uint32]T, x, y uint16, radius int) iter.Seq[T] {
	cx, cy := int(x)/spatialCellSize, int(y)/spatialCellSize
	reach := radius/spatialCellSize + 1
	return cellsIn(cells, cx-reach, cy-reach, cx+reach, cy+reach)
}

// regionCells yields the cells of each visibility region with that region.
func regionCells[T any](cells map[uint32]T, regions []visibilityBounds) iter.Seq2[visibilityBounds, T] {
	return func(yield func(visibilityBounds, T) bool) {
		for _, r := range regions {
			for cell := range cellsIn(cells, r.minX/spatialCellSize, r.minY/spatialCellSize,
				r.maxX/spatialCellSize, r.maxY/spatialCellSize) {
				if !yield(r, cell) {
					return
				}
			}
		}
	}
}

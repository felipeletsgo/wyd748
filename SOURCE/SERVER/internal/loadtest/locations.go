package loadtest

import "sort"

const loadtestLocationRadius = 16

// LocationReport records authoritative entry positions for one spawn group.
type LocationReport struct {
	Group                  int
	Address                string
	Entered                int
	MinX, MinY, MaxX, MaxY uint16
}

func (c *loadCounters) recordLocation(group int, address string, x, y uint16) {
	c.spawnMu.Lock()
	defer c.spawnMu.Unlock()
	if c.locations == nil {
		c.locations = make(map[int]*LocationReport)
	}
	entry := c.locations[group]
	if entry == nil {
		entry = &LocationReport{Group: group + 1, Address: address, MinX: x, MinY: y, MaxX: x, MaxY: y}
		c.locations[group] = entry
	}
	entry.Entered++
	entry.MinX, entry.MinY = min(entry.MinX, x), min(entry.MinY, y)
	entry.MaxX, entry.MaxY = max(entry.MaxX, x), max(entry.MaxY, y)
}

func (c *loadCounters) locationReports() []LocationReport {
	c.spawnMu.Lock()
	defer c.spawnMu.Unlock()
	reports := make([]LocationReport, 0, len(c.locations))
	for _, entry := range c.locations {
		reports = append(reports, *entry)
	}
	sort.Slice(reports, func(i, j int) bool { return reports[i].Group < reports[j].Group })
	return reports
}

func (b *bot) withinLocation(pos targetPosition) bool {
	anchor := b.spawnAnchor.Load()
	if anchor == 0 {
		return true
	}
	return chebyshevDistance(uint16(anchor), uint16(anchor>>16), pos.x, pos.y) <= loadtestLocationRadius
}

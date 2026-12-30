package game

import "time"

const cityWarInteractionTTL = 30 * time.Second

// cityCollectorCity identifies the city collectors. A collector starts
// the city-war challenge and opens no shop. The city is taken from the NPC definition and its position is checked against the same
// four 7.48 city rectangles used by the war scheduler; a client cannot select
// a collector ID from another map or city.
func cityCollectorCity(m *Mob) (int, bool) {
	if m == nil || m.Def == nil || m.Def.Score == nil || m.Def.Score.Merchant != 6 {
		return 0, false
	}
	city := int(m.Def.Score.Level)
	if city < 0 || city >= len(cityWarZones) || !cityWarZones[city].city.contains(m.X, m.Y) {
		return 0, false
	}
	return city, true
}

func clearCityWarContext(p *Player) {
	if p == nil {
		return
	}
	p.CityWarNPC = 0
	p.CityWarCity = 0
	p.CityWarGuild = 0
	p.CityWarUntil = time.Time{}
}

func setCityWarContext(p *Player, npc uint16, city int, guild uint16, now time.Time) {
	if p == nil {
		return
	}
	p.CityWarNPC = npc
	p.CityWarCity = city
	p.CityWarGuild = guild
	p.CityWarUntil = now.Add(cityWarInteractionTTL)
}

func (w *World) cityWarLocal(now time.Time) time.Time {
	if w != nil && w.warLocation != nil {
		return now.In(w.warLocation)
	}
	return now
}

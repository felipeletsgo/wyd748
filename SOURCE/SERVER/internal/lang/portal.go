package lang

import "strings"

// PortalDestination shares the approved client labels with travel receipts.
// Never expose a diagnostic route or an unrecognized suffix.
func PortalDestination(route string, language Language) string {
	_, key, ok := strings.Cut(route, " to ")
	if !ok {
		return ""
	}
	key, _, _ = strings.Cut(key, " (")
	if language != Portuguese {
		language = English
	}
	return portalLabels[key][language]
}

var portalLabels = map[string][2]string{
	"Armia": {"Armia", "Armia"}, "Armia Field": {"Armia Field", "Campo de Armia"},
	"Armia Field 2": {"Armia Field 2", "Campo de Armia 2"},
	"Azran":         {"Azran", "Azran"}, "Azran Field": {"Azran Field", "Campo de Azran"},
	"Azran Field 2": {"Azran Field 2", "Campo de Azran 2"},
	"Big Cube":      {"Big Cube", "Cubo Gigante"}, "Desert": {"Desert", "Deserto"},
	"Dungeon": {"Dungeon", "Masmorra"}, "Dungeon 1": {"Dungeon 1", "Masmorra 1"},
	"Dungeon 2": {"Dungeon 2", "Masmorra 2"}, "Dungeon 3": {"Dungeon 3", "Masmorra 3"},
	"Erion": {"Erion", "Erion"}, "Hall": {"Kefra Hall", "Sala de Kefra"},
	"Hidden Valley": {"Hidden Valley", "Vale Oculto"}, "Karden": {"Karden", "Karden"},
	"Kefra": {"Kefra", "Kefra"}, "Kefra City": {"Uxmal", "Uxmal"},
	"Neutral Zone": {"Neutral Zone", "Zona Neutra"}, "Noatum": {"Noatum", "Noatum"},
	"Underworld": {"Underworld", "Submundo"}, "Underworld 1": {"Underworld 1", "Submundo 1"},
	"Underworld 2": {"Underworld 2", "Submundo 2"}, "War Area": {"War Area", "Zona de Guerra"},
}

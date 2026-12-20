package model

import "strings"

// NormalizeArchOrigins keeps ArchMortalUID only on named Arch characters linked
// to a distinct named Mortal on the same account, syncing ArchMortalLevel from
// Score when present. Invalid, self, non-Arch, and capsule links clear
// ArchMortalUID while preserving the last known ArchMortalLevel.
func (acc *Account) NormalizeArchOrigins() bool {
	if acc == nil {
		return false
	}
	changed := false
	for i := range acc.Chars {
		ch := &acc.Chars[i]
		if ch.ArchMortalUID == "" {
			continue
		}
		if ch.Name == "" || !strings.EqualFold(strings.TrimSpace(ch.Evolution), "arch") || ch.ArchMortalUID == ch.UID {
			ch.ArchMortalUID = ""
			changed = true
			continue
		}
		var mortal *Char
		for j := range acc.Chars {
			candidate := &acc.Chars[j]
			if j == i || candidate.Name == "" || !strings.EqualFold(candidate.UID, ch.ArchMortalUID) {
				continue
			}
			evo := strings.TrimSpace(candidate.Evolution)
			if evo == "" || strings.EqualFold(evo, "mortal") {
				mortal = candidate
				break
			}
		}
		if mortal == nil {
			ch.ArchMortalUID = ""
			changed = true
			continue
		}
		if ch.ArchMortalUID != mortal.UID {
			ch.ArchMortalUID = mortal.UID
			changed = true
		}
		if mortal.Score != nil && ch.ArchMortalLevel != mortal.Score.Level {
			ch.ArchMortalLevel = mortal.Score.Level
			changed = true
		}
	}
	for i := range acc.CelestialCapsules {
		if acc.CelestialCapsules[i].Character.ArchMortalUID != "" {
			acc.CelestialCapsules[i].Character.ArchMortalUID = ""
			changed = true
		}
	}
	return changed
}

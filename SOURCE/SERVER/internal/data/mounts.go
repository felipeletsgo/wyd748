package data

import (
	"fmt"
	"strconv"

	"wydgo/internal/model"
)

// LoadMounts reads data/content/mounts.json: base attributes per mount TYPE (0..29),
// mirrored in the TMProject g_pMountBonus[30][6] table, and the timed premium
// horses keyed by item index. An empty path
// disables the bonuses; a missing file is an error.
func LoadMounts(path string) (model.MountCatalog, error) {
	if path == "" {
		return model.MountCatalog{Types: map[int]model.MountStats{}}, nil
	}
	var file struct {
		Comment string                             `json:"_comment"`
		Types   map[int]model.MountStats           `json:"types"`
		Premium map[string]model.PremiumMountStats `json:"premium"`
	}
	if err := readStrict(path, &file); err != nil {
		return model.MountCatalog{}, err
	}
	if file.Types == nil {
		file.Types = map[int]model.MountStats{}
	}
	for t := range file.Types {
		if t < 0 || t >= model.MountTypeCount {
			return model.MountCatalog{}, fmt.Errorf("data: %s invalid mount type %d (0..%d)", path, t, model.MountTypeCount-1)
		}
	}
	premium := make(map[uint16]model.PremiumMountStats, len(file.Premium))
	for key, stats := range file.Premium {
		index, err := strconv.ParseUint(key, 10, 16)
		if err != nil || index < 3980 || index > 3999 {
			return model.MountCatalog{}, fmt.Errorf("data: %s invalid premium horse %q (3980..3999)", path, key)
		}
		if stats.Speed < 1 || stats.Speed > 6 || stats.DurationDays <= 0 || stats.Attack < 0 ||
			stats.MagicPercent < 0 || stats.Evasion < 0 || stats.Resist < 0 ||
			stats.RiderDamagePct < 0 || stats.RiderDamagePct > 100 {
			return model.MountCatalog{}, fmt.Errorf("data: %s premium horse %d needs speed 1..6, a positive lifetime, non-negative stats and riderDamagePct 0..100", path, index)
		}
		premium[uint16(index)] = stats
	}
	return model.MountCatalog{Types: file.Types, Premium: premium}, nil
}

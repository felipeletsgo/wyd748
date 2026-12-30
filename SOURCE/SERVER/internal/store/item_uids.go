package store

import (
	"fmt"
	"iter"

	"wydgo/internal/model"
)

type accountItemRef struct {
	item     *model.Item
	location string
}

func accountItemLocationNeeded(item *model.Item) bool {
	// Keep malformed empty slots in the traversal so callers can reject them.
	return item.Index != 0 || item.UID != "" || item.ActivatedUnix != 0 || item.ExpiresUnix != 0 || item.PausedUnix != 0
}

func accountItemRefs(acc *model.Account) iter.Seq[accountItemRef] {
	return func(yield func(accountItemRef) bool) {
		visitAccountItemRefs(acc, yield)
	}
}

func repairLegacyAlternateFaceUIDs(acc *model.Account) {
	if acc == nil {
		return
	}
	repairChar := func(ch *model.Char) {
		if ch != nil && ch.AlternateCelestial != nil && ch.AlternateCelestial.Face.UID != "" &&
			ch.AlternateCelestial.Face.UID == ch.Equip[0].UID {
			ch.AlternateCelestial.Face.UID = ""
		}
	}
	for i := range acc.Chars {
		repairChar(&acc.Chars[i])
	}
	for i := range acc.CelestialCapsules {
		repairChar(&acc.CelestialCapsules[i].Character)
	}
}

func visitCharItemRefs(ch *model.Char, resolvePrefix func() string, yield func(accountItemRef) bool) bool {
	prefix := ""
	visit := func(item *model.Item, section string, slot int) bool {
		if !accountItemLocationNeeded(item) {
			return true
		}
		if prefix == "" {
			prefix = resolvePrefix()
		}
		return yield(accountItemRef{item: item, location: fmt.Sprintf("%s/%s[%d]", prefix, section, slot)})
	}
	for slot := range ch.Equip {
		if !visit(&ch.Equip[slot], "equip", slot) {
			return false
		}
	}
	for slot := range ch.Inv {
		if !visit(&ch.Inv[slot], "inv", slot) {
			return false
		}
	}
	if ch.AlternateCelestial != nil {
		if !visit(&ch.AlternateCelestial.Face, "alt-face", 0) {
			return false
		}
	}
	return true
}

func visitAccountItemRefs(acc *model.Account, yield func(accountItemRef) bool) {
	if acc == nil {
		return
	}
	for charIndex := range acc.Chars {
		ch := &acc.Chars[charIndex]
		if !visitCharItemRefs(ch, func() string {
			if ch.UID != "" {
				return "char[" + ch.UID + "]"
			}
			return fmt.Sprintf("char-slot[%d]", charIndex)
		}, yield) {
			return
		}
	}
	for capIndex := range acc.CelestialCapsules {
		capsule := &acc.CelestialCapsules[capIndex]
		if !visitCharItemRefs(&capsule.Character, func() string {
			if capsule.ID != 0 {
				return fmt.Sprintf("capsule[%d]", capsule.ID)
			}
			return fmt.Sprintf("capsule-slot[%d]", capIndex)
		}, yield) {
			return
		}
	}
	for slot := range acc.Cargo {
		item := &acc.Cargo[slot]
		if accountItemLocationNeeded(item) && !yield(accountItemRef{item: item, location: fmt.Sprintf("cargo[%d]", slot)}) {
			return
		}
	}
}

package store

import (
	"encoding/json"
	"fmt"
	"iter"
	"log"
	"os"
	"path/filepath"
	"strings"

	"wydgo/internal/model"
)

type itemUIDOwner struct {
	Account  string
	Location string
}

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

func cloneItemOwners(src map[string]itemUIDOwner) map[string]itemUIDOwner {
	dst := make(map[string]itemUIDOwner, len(src))
	for uid, owner := range src {
		dst[uid] = owner
	}
	return dst
}

// prepareAccountItemUIDs monta o proximo indice sem publica-lo. Contas presentes
// no lote sao removidas primeiro para permitir moves entre slots/contas dentro
// da mesma transacao. Blueprints nunca passam por este caminho.
func (s *JSONStore) prepareAccountItemUIDs(accounts ...*model.Account) (
	map[string]itemUIDOwner, int, error,
) {
	if _, err := prepareAccountCharacterUIDs(accounts...); err != nil {
		return nil, 0, err
	}
	next := cloneItemOwners(s.itemOwners)
	targets := make(map[string]struct{}, len(accounts))
	for _, acc := range accounts {
		if acc == nil || acc.Name == "" {
			return nil, 0, fmt.Errorf("store: conta invalida ao preparar UIDs")
		}
		targets[strings.ToLower(acc.Name)] = struct{}{}
	}
	for uid, owner := range next {
		if _, replacing := targets[owner.Account]; replacing {
			delete(next, uid)
		}
	}

	changed := 0
	generated := make([]*model.Item, 0)
	rollbackGenerated := func() {
		for _, item := range generated {
			item.UID = ""
		}
	}
	for _, acc := range accounts {
		acc.NormalizeArchOrigins()
		repairLegacyAlternateFaceUIDs(acc)
		accountKey := strings.ToLower(acc.Name)
		for ref := range accountItemRefs(acc) {
			item := ref.item
			if item.Index == 0 {
				if item.UID != "" || item.ActivatedUnix != 0 || item.ExpiresUnix != 0 || item.PausedUnix != 0 {
					rollbackGenerated()
					return nil, 0, fmt.Errorf("store: conta %q %s vazio possui identidade/prazo",
						acc.Name, ref.location)
				}
				continue
			}
			normalized, err := model.NormalizeItemUID(item.UID)
			if err != nil {
				rollbackGenerated()
				return nil, 0, fmt.Errorf("store: conta %q %s: %w",
					acc.Name, ref.location, err)
			}
			if normalized == "" {
				for {
					normalized, err = model.NewItemUID()
					if err != nil {
						rollbackGenerated()
						return nil, 0, err
					}
					if _, collision := next[normalized]; !collision {
						break
					}
				}
				item.UID = normalized
				generated = append(generated, item)
				changed++
			} else if item.UID != normalized {
				item.UID = normalized
				changed++
			}
			if previous, duplicate := next[item.UID]; duplicate {
				rollbackGenerated()
				return nil, 0, fmt.Errorf(
					"store: UID duplicado %s em %s/%s e %s/%s",
					item.UID, previous.Account, previous.Location, accountKey, ref.location)
			}
			next[item.UID] = itemUIDOwner{Account: accountKey, Location: ref.location}
		}
	}
	return next, changed, nil
}

// initializeItemUIDs faz a migracao unica das contas legadas no boot e constroi
// o indice global dos itens offline. Duplicidade preexistente interrompe o store:
// escolher silenciosamente uma copia destruiria evidencia de dupe.
func (s *JSONStore) initializeItemUIDs() error {
	s.itemOwners = make(map[string]itemUIDOwner)
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	migratedAccounts, migratedItems, migratedCharacters := 0, 0, 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
			continue
		}
		path := filepath.Join(s.dir, entry.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("store: ler %q para indexar UIDs: %w", entry.Name(), err)
		}
		var acc model.Account
		if err := decodeAccountJSON(raw, &acc); err != nil {
			return fmt.Errorf("store: indexar UIDs em %q: %w", entry.Name(), err)
		}
		charactersChanged, err := prepareAccountCharacterUIDs(&acc)
		if err != nil {
			return err
		}
		// An origin-only repair must reach disk even if every UID is canonical.
		originsChanged := acc.NormalizeArchOrigins()
		if err := acc.Validate(); err != nil {
			return fmt.Errorf("store: indexar UIDs em %q: %w", entry.Name(), err)
		}
		next, changed, err := s.prepareAccountItemUIDs(&acc)
		if err != nil {
			return err
		}
		if originsChanged || charactersChanged != 0 || changed != 0 {
			encoded, err := json.MarshalIndent(&acc, "", "  ")
			if err != nil {
				return err
			}
			if err := s.writeAccountFile(path, encoded); err != nil {
				return fmt.Errorf("store: migrar UIDs em %q: %w", entry.Name(), err)
			}
			migratedAccounts++
			migratedItems += changed
			migratedCharacters += charactersChanged
		}
		if err := s.migrateNamedCharStates(&acc); err != nil {
			return err
		}
		s.itemOwners = next
	}
	if migratedItems != 0 {
		log.Printf("UID de itens: %d item(ns) migrados em %d conta(s)",
			migratedItems, migratedAccounts)
	}
	if migratedCharacters != 0 {
		log.Printf("UID de personagens: %d personagem(ns) migrados em %d conta(s)",
			migratedCharacters, migratedAccounts)
	}
	return nil
}

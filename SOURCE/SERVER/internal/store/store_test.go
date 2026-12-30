package store

import (
	"bytes"
	"testing"

	"wydgo/internal/model"
)

func validStoredChar(name string, gold uint32) model.Char {
	return model.Char{
		Name: name, Gold: gold,
		Score: &model.Score{Version: model.ScoreVersion},
	}
}

// reloadedAccount encodes an account for storage and reads it as a login does.
func reloadedAccount(t *testing.T, account *model.Account) *model.Account {
	t.Helper()
	snapshot, err := snapshotAccount(account)
	if err != nil {
		t.Fatal(err)
	}
	var loaded model.Account
	if err := decodeAccountJSON(snapshot.payload, &loaded); err != nil {
		t.Fatal(err)
	}
	if err := loaded.Validate(); err != nil {
		t.Fatal(err)
	}
	return &loaded
}

func TestAccountPayloadKeepsStoredState(t *testing.T) {
	cosmetic := validStoredChar("Cosmetic", 10)
	cosmetic.Citizenship, cosmetic.CapeEmblem = 1, 10
	cosmetic.Equip[model.CapeSlot] = model.Item{Index: 545}
	account := &model.Account{Name: "state", PasswordHash: "hash", CargoGold: 123456, Chars: []model.Char{{}, cosmetic}}
	account.Cargo[0] = model.Item{Index: 4011, Eff: [6]byte{43, 9}}
	account.Cargo[model.PlayerCargoSlots-1] = model.Item{Index: 4012}
	snapshot, err := snapshotAccount(account)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(snapshot.payload, []byte(`"chars":[null,`)) {
		t.Fatal("an empty character slot was not stored as null")
	}
	loaded := reloadedAccount(t, account)
	if loaded.CargoGold != account.CargoGold || loaded.Cargo != account.Cargo {
		t.Fatal("the payload lost the Cargo")
	}
	if len(loaded.Chars) != 2 || !loaded.Chars[0].IsEmpty() || loaded.Chars[1].Name != "Cosmetic" ||
		loaded.Chars[1].CapeEmblem != 10 || loaded.Chars[1].Citizenship != 1 || loaded.Chars[1].Equip[model.CapeSlot].Index != 545 {
		t.Fatal("the payload lost a character slot or the independent cape symbol")
	}
}

func TestAccountPayloadNormalizesCharacterIdentity(t *testing.T) {
	arch, fresh := validStoredChar("Arch", 0), validStoredChar("New", 0)
	arch.UID, arch.Evolution = "00112233445566778899AABBCCDDEEFF", "arch"
	account := &model.Account{Name: "identity", PasswordHash: "hash", Chars: []model.Char{arch, fresh}}
	loaded := reloadedAccount(t, account)
	if loaded.Chars[0].UID != "00112233445566778899aabbccddeeff" || loaded.Chars[1].UID == "" || loaded.Chars[1].UID != account.Chars[1].UID {
		t.Fatalf("identities=%q,%q", loaded.Chars[0].UID, loaded.Chars[1].UID)
	}
}

func TestAccountPayloadRejectsInvalidState(t *testing.T) {
	const uid, itemUID = "00112233445566778899aabbccddeeff", "11111111111141118111111111110414"
	for name, change := range map[string]func(*model.Account){
		"reserved Cargo slot": func(a *model.Account) { a.Cargo[model.PlayerCargoSlots] = model.Item{Index: 4011} },
		"character identity":  func(a *model.Account) { a.Chars[0].UID = "bad" },
		"repeated character":  func(a *model.Account) { a.Chars[0].UID, a.Chars[1].UID = uid, uid },
		"item identity":       func(a *model.Account) { a.Cargo[0] = model.Item{Index: 4011, UID: "bad"} },
		"repeated item": func(a *model.Account) {
			a.Cargo[0], a.Cargo[1] = model.Item{Index: 4011, UID: itemUID}, model.Item{Index: 4011, UID: itemUID}
		},
		"identity without object": func(a *model.Account) { a.Cargo[0] = model.Item{UID: itemUID} },
		"missing password":        func(a *model.Account) { a.PasswordHash = "" },
	} {
		account := &model.Account{Name: "invalid", PasswordHash: "hash", Chars: []model.Char{validStoredChar("One", 0), validStoredChar("Two", 0)}}
		change(account)
		if _, err := snapshotAccount(account); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for name, payload := range map[string]string{
		"plain password":  `{"name":"old","pass":"plaintext","passwordHash":"hash","chars":[]}`,
		"old score field": `{"name":"old","passwordHash":"hash","chars":[{"name":"OldChar","score":{"level":1},"equip":{},"inv":[]}]}`,
	} {
		var account model.Account
		if err := decodeAccountJSON([]byte(payload), &account); err == nil && account.Validate() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestCharStatePayloadRejectsInvalidFractions(t *testing.T) {
	const uid = "00112233445566778899aabbccddeeff"
	for name, affect := range map[string]model.PersistedAffect{
		"negative expiry":      {ExpiresUnix: 10, ExpiresNanos: -1},
		"overflow expiry":      {ExpiresUnix: 10, ExpiresNanos: 1_000_000_000},
		"tick without seconds": {ExpiresUnix: 10, NextTickNanos: 1},
	} {
		if _, err := charStatePayload(uid, &model.CharState{Affects: []model.PersistedAffect{affect}}); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	valid := model.PersistedAffect{ExpiresUnix: 10, ExpiresNanos: 999_999_999, NextTickUnix: 9, NextTickNanos: 1}
	if payload, err := charStatePayload(uid, &model.CharState{Affects: []model.PersistedAffect{valid}}); err != nil || payload == nil {
		t.Fatalf("a valid fraction was refused: %v", err)
	}
}

func TestPostgresTransfersFilledCelestialSealWithItsCharacter(t *testing.T) {
	st, accounts := criticalAccountsPostgresFixture(t)
	a, b := accounts[0], accounts[1]
	itemUID, err := model.NewItemUID()
	if err != nil {
		t.Fatal(err)
	}
	sourceUID, err := model.NewCharacterUID()
	if err != nil {
		t.Fatal(err)
	}
	stored := validStoredChar("ReadyCelestial", 0)
	stored.UID, stored.Class, stored.Evolution = sourceUID, 1, "celestial"
	seal := model.NewCelestialSeal(itemUID, 7)
	a.Chars[0].Inv[1] = seal
	a.CelestialCapsules = []model.CelestialCapsule{{ID: 7, ItemUID: itemUID, SourceUID: sourceUID, Character: stored}}
	if err := st.SaveCriticalAccounts(a, b); err != nil {
		t.Fatal(err)
	}
	a.Chars[0].Inv[1], b.Chars[0].Inv[1] = model.Item{}, seal
	a.CelestialCapsules, b.CelestialCapsules = nil, a.CelestialCapsules
	if err := st.SaveCriticalAccounts(a, b); err != nil {
		t.Fatal(err)
	}
	gotA, errA := st.LoadAccount(a.Name)
	gotB, errB := st.LoadAccount(b.Name)
	if errA != nil || errB != nil || gotA.Chars[0].Inv[1].Index != 0 || len(gotA.CelestialCapsules) != 0 ||
		gotB.Chars[0].Inv[1].UID != itemUID || len(gotB.CelestialCapsules) != 1 || gotB.CelestialCapsules[0].ItemUID != itemUID {
		t.Fatalf("the seal and its character did not move together: %v %v", errA, errB)
	}
}

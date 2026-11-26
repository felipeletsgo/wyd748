package store

import (
	"strings"
	"testing"

	"wydgo/internal/model"
)

func TestSnapshotAccountRejectsInvalidCharacterAndItemIdentities(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*model.Account)
		want   string
	}{
		{
			name:   "invalid character UID",
			mutate: func(a *model.Account) { a.Chars[0].UID = "invalid" },
			want:   "character UID",
		},
		{
			name: "duplicate character UID",
			mutate: func(a *model.Account) {
				second := a.Chars[0]
				second.Name = "SecondCharacter"
				a.Chars = append(a.Chars, second)
			},
			want: "character UID",
		},
		{
			name: "empty slot with identity",
			mutate: func(a *model.Account) {
				a.Chars[0].Inv[1] = model.Item{UID: strings.Repeat("a", model.ItemUIDHexLength)}
			},
			want: "empty item with identity/expiry",
		},
		{
			name:   "empty slot with expiry",
			mutate: func(a *model.Account) { a.Chars[0].Inv[1] = model.Item{ExpiresUnix: 1} },
			want:   "invalid item expiry",
		},
		{
			name:   "invalid item UID",
			mutate: func(a *model.Account) { a.Chars[0].Inv[0].UID = "invalid" },
			want:   "/inv[0]",
		},
		{
			name: "duplicate item UID",
			mutate: func(a *model.Account) {
				a.Chars[0].Inv[0].UID = strings.Repeat("b", model.ItemUIDHexLength)
				a.Chars[0].Inv[1] = model.Item{Index: 4012, UID: a.Chars[0].Inv[0].UID}
			},
			want: "duplicate UID",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			account := postgresTestAccount("snapshot", "Character", model.Item{Index: 4011})
			account.Chars[0].UID = strings.Repeat("c", model.CharacterUIDHexLength)
			tc.mutate(account)

			if _, err := snapshotAccount(account); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("snapshotAccount() error = %v, want text %q", err, tc.want)
			}
		})
	}
}

func TestSnapshotAccountRejectsNilAccount(t *testing.T) {
	if _, err := snapshotAccount(nil); err == nil || !strings.Contains(err.Error(), "missing account") {
		t.Fatalf("snapshotAccount(nil) error = %v, want missing account", err)
	}
}

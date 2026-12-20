package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"wydgo/internal/model"
)

func TestCharStateRoundTripAndEmptyRemoval(t *testing.T) {
	dir := t.TempDir()
	s := NewJSONStore(filepath.Join(dir, "accounts"))

	st := &model.CharState{
		Version: model.CharStateVersion,
		// PostgreSQL usa o mesmo payload JSON deste teste; manter a origem aqui
		// prova que UID, indice e expiracao atravessam a serializacao do sidecar.
		Affects: []model.PersistedAffect{{
			Type: 4, Value: 25, SourceItemUID: "11111111111141118111111111110414",
			SourceItemIndex: 4140, ExpiresUnix: 1234567890,
		}},
		SpecialCoins: map[string]uint32{"wyden": 3},
	}
	if err := s.SaveCharState("Felipe", st); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadCharState("Felipe")
	if err != nil || got == nil {
		t.Fatalf("load falhou: got=%v err=%v", got, err)
	}
	if len(got.Affects) != 1 || got.Affects[0].Value != 25 ||
		got.Affects[0].SourceItemUID != "11111111111141118111111111110414" ||
		got.Affects[0].SourceItemIndex != 4140 || got.SpecialCoins["wyden"] != 3 {
		t.Fatalf("round-trip incorreto: %+v", got)
	}

	// Estado vazio remove o arquivo e o load volta nil (nao erro).
	if err := s.SaveCharState("Felipe", &model.CharState{Version: model.CharStateVersion}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.LoadCharState("Felipe"); err != nil || got != nil {
		t.Fatalf("estado vazio deveria remover o arquivo: got=%v err=%v", got, err)
	}
}

func TestJSONCharStateRejectsInvalidFractions(t *testing.T) {
	for _, tc := range []struct {
		name   string
		affect model.PersistedAffect
	}{
		{"negative_expiry", model.PersistedAffect{ExpiresUnix: 10, ExpiresNanos: -1}},
		{"overflow_expiry", model.PersistedAffect{ExpiresUnix: 10, ExpiresNanos: 1_000_000_000}},
		{"tick_without_seconds", model.PersistedAffect{ExpiresUnix: 10, NextTickNanos: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewJSONStore(filepath.Join(t.TempDir(), "accounts"))
			t.Cleanup(s.Flush)
			const uid = "character"
			valid := model.PersistedAffect{ExpiresUnix: 10, ExpiresNanos: 999_999_999, NextTickUnix: 9, NextTickNanos: 1}
			if err := s.SaveCharState(uid, &model.CharState{Affects: []model.PersistedAffect{valid}}); err != nil {
				t.Fatal(err)
			}
			invalid := &model.CharState{Version: model.CharStateVersion, Affects: []model.PersistedAffect{tc.affect}}
			if err := s.SaveCharState(uid, invalid); err == nil {
				t.Error("synchronous save accepted an invalid fraction")
			}
			if err := s.SaveCharStateAsync(uid, invalid); err == nil {
				t.Error("asynchronous save accepted an invalid fraction")
			}
			s.Flush()
			if got, err := s.LoadCharState(uid); err != nil || got == nil || len(got.Affects) != 1 || got.Affects[0] != valid {
				t.Errorf("rejected saves must preserve the valid state: got=%+v err=%v", got, err)
			}
			raw, err := json.Marshal(invalid)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(s.charStateDir, uid+".json"), raw, 0o600); err != nil {
				t.Fatal(err)
			}
			if got, err := s.LoadCharState(uid); err == nil || got != nil {
				t.Errorf("load accepted an invalid fraction: got=%+v err=%v", got, err)
			}
		})
	}
}

// TestCharStateAsyncThenSyncOrdering garante a invariante do I/O async: um save
// SINCRONO nunca e sobrescrito por um autosave ASYNC pendente com estado mais
// velho (o sync da flush na fila antes de gravar).
func TestCharStateAsyncThenSyncOrdering(t *testing.T) {
	dir := t.TempDir()
	s := NewJSONStore(filepath.Join(dir, "accounts"))
	stateOld := &model.CharState{Version: model.CharStateVersion, SpecialCoins: map[string]uint32{"c": 1}}
	stateNew := &model.CharState{Version: model.CharStateVersion, SpecialCoins: map[string]uint32{"c": 2}}
	// Enfileira o async (velho) e logo em seguida o sincrono (novo).
	if err := s.SaveCharStateAsync("Felipe", stateOld); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCharState("Felipe", stateNew); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadCharState("Felipe")
	if err != nil || got == nil || got.SpecialCoins["c"] != 2 {
		t.Fatalf("sync deveria vencer o async pendente: got=%v err=%v", got, err)
	}
}

func TestLoadCharStateMissingIsNilNotError(t *testing.T) {
	dir := t.TempDir()
	s := NewJSONStore(filepath.Join(dir, "accounts"))
	got, err := s.LoadCharState("NaoExiste")
	if err != nil || got != nil {
		t.Fatalf("personagem sem sidecar deveria dar nil/nil: got=%v err=%v", got, err)
	}
}

func TestCharStateEmptySaveForMissingFileIsNoop(t *testing.T) {
	store := &JSONStore{charStateDir: t.TempDir()}
	if err := store.SaveCharState("missing", nil); err != nil {
		t.Fatalf("removing a missing sidecar: %v", err)
	}
	if got, err := store.LoadCharState("missing"); err != nil || got != nil {
		t.Fatalf("missing sidecar after empty save: state=%v err=%v", got, err)
	}
}

func TestCharStateEmptySaveReportsRemovalFailure(t *testing.T) {
	stateDir := t.TempDir()
	blockedPath := filepath.Join(stateDir, "blocked.json")
	if err := os.Mkdir(blockedPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(blockedPath, "keep"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := &JSONStore{charStateDir: stateDir}
	if err := store.SaveCharState("blocked", &model.CharState{}); err == nil {
		t.Fatal("empty save ignored failure to remove a non-empty target directory")
	}
}

func TestCharStateAsyncWriteFailureIsContained(t *testing.T) {
	stateDir := t.TempDir()
	blockedPath := filepath.Join(stateDir, "blocked.json")
	if err := os.Mkdir(blockedPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(blockedPath, "keep"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A nil queue makes this unit test run the scheduled closure synchronously.
	store := &JSONStore{charStateDir: stateDir}
	if err := store.SaveCharStateAsync("blocked", &model.CharState{SpecialCoins: map[string]uint32{"fame": 1}}); err != nil {
		t.Fatalf("async scheduling returned the write error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(blockedPath, "keep")); err != nil {
		t.Fatalf("failed write changed the existing target directory: %v", err)
	}
}

func TestJSONStoreMigratesCharacterAndNamedCharStateToUID(t *testing.T) {
	root := t.TempDir()
	accountsDir := filepath.Join(root, "accounts")
	stateDir := filepath.Join(root, "charstate")
	if err := os.MkdirAll(accountsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	account := &model.Account{
		Name: "felipe", PasswordHash: "hash",
		Chars: []model.Char{validStoredChar("Felipe", 0)},
	}
	account.Chars[0].UID = ""
	rawAccount, err := json.Marshal(account)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(accountsDir, "felipe.json"), rawAccount, 0o600); err != nil {
		t.Fatal(err)
	}
	rawState, err := json.Marshal(&model.CharState{
		Version: model.CharStateVersion, SpecialCoins: map[string]uint32{"fame": 10},
	})
	if err != nil {
		t.Fatal(err)
	}
	legacyPath := filepath.Join(stateDir, "Felipe.json")
	if err := os.WriteFile(legacyPath, rawState, 0o600); err != nil {
		t.Fatal(err)
	}

	st := NewJSONStore(accountsDir, WithCharStatePath(stateDir))
	loaded, err := st.LoadAccount("felipe")
	if err != nil {
		t.Fatal(err)
	}
	uid := loaded.Chars[0].UID
	if uid == "" {
		t.Fatal("personagem legado permaneceu sem UID")
	}
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("sidecar por nickname nao foi removido: %v", err)
	}
	state, err := st.LoadCharState(uid)
	if err != nil || state == nil || state.SpecialCoins["fame"] != 10 {
		t.Fatalf("sidecar nao migrou para UID: state=%v err=%v", state, err)
	}
}

func TestCharStateRejectsUnconfiguredPathsInvalidUIDsAndCorruptFiles(t *testing.T) {
	unconfigured := &JSONStore{}
	if err := unconfigured.SaveCharState("uid", nil); err == nil {
		t.Fatal("synchronous save accepted an unset charstate directory")
	}
	if err := unconfigured.SaveCharStateAsync("uid", nil); err == nil {
		t.Fatal("asynchronous save accepted an unset charstate directory")
	}
	if _, err := unconfigured.LoadCharState("uid"); err == nil {
		t.Fatal("load accepted an unset charstate directory")
	}
	if err := unconfigured.migrateNamedCharStates(&model.Account{}); err != nil {
		t.Fatalf("migration without a directory: %v", err)
	}

	stateDir := t.TempDir()
	store := NewJSONStore(filepath.Join(t.TempDir(), "accounts"), WithCharStatePath(stateDir))
	for _, uid := range []string{"", "../escape", `bad/name`} {
		if err := store.SaveCharState(uid, nil); err == nil {
			t.Errorf("synchronous save accepted invalid UID %q", uid)
		}
		if err := store.SaveCharStateAsync(uid, nil); err == nil {
			t.Errorf("asynchronous save accepted invalid UID %q", uid)
		}
		if _, err := store.LoadCharState(uid); err == nil {
			t.Errorf("load accepted invalid UID %q", uid)
		}
	}

	cases := []struct {
		name string
		body string
	}{
		{name: "malformed JSON", body: `{"version":`},
		{name: "unknown field", body: `{"version":1,"secret":true}`},
		{name: "trailing JSON", body: `{"version":1}{"version":1}`},
		{name: "trailing JSON null", body: `{"version":1}null`},
		{name: "invalid trailing data", body: `{"version":1} trailing`},
		{name: "wrong version", body: `{"version":999}`},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			uid := fmt.Sprintf("bad-state-%d", i)
			if err := os.WriteFile(filepath.Join(stateDir, uid+".json"), []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := store.LoadCharState(uid); err == nil {
				t.Fatal("corrupt sidecar was accepted")
			}
		})
	}
	directoryUID := "directory-state"
	if err := os.Mkdir(filepath.Join(stateDir, directoryUID+".json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadCharState(directoryUID); err == nil {
		t.Fatal("read failure for a non-file charstate path was ignored")
	}
}

func TestCharStateMigrationKeepsExistingUIDAndSkipsUnsafeNames(t *testing.T) {
	stateDir := t.TempDir()
	store := &JSONStore{charStateDir: stateDir}
	current := &model.CharState{Version: model.CharStateVersion, SpecialCoins: map[string]uint32{"fame": 20}}
	legacy := &model.CharState{Version: model.CharStateVersion, SpecialCoins: map[string]uint32{"fame": 10}}
	currentRaw, _ := json.Marshal(current)
	legacyRaw, _ := json.Marshal(legacy)
	if err := os.WriteFile(filepath.Join(stateDir, "uid-current.json"), currentRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	legacyPath := filepath.Join(stateDir, "Knight.json")
	if err := os.WriteFile(legacyPath, legacyRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	account := &model.Account{Chars: []model.Char{
		{Name: "Knight", UID: "uid-current"},
		{Name: "../unsafe", UID: "uid-unsafe"},
		{Name: "", UID: "uid-empty-name"},
		{Name: "Knight", UID: "../unsafe-uid"},
	}}
	if err := store.migrateNamedCharStates(account); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacyPath); err != nil {
		t.Fatalf("existing UID sidecar replaced or removed the legacy file: %v", err)
	}
	got, err := store.LoadCharState("uid-current")
	if err != nil || got == nil || got.SpecialCoins["fame"] != 20 {
		t.Fatalf("existing UID sidecar=%+v err=%v", got, err)
	}
}

func TestCharStateMigrationSkipsMissingLegacySidecarsAndNilAccounts(t *testing.T) {
	store := &JSONStore{charStateDir: t.TempDir()}
	if err := store.migrateNamedCharStates(nil); err != nil {
		t.Fatalf("nil account: %v", err)
	}
	if err := store.migrateNamedCharStates(&model.Account{Chars: []model.Char{{Name: "Knight", UID: "uid-missing"}}}); err != nil {
		t.Fatalf("missing legacy sidecar: %v", err)
	}
}

func TestCharStateMigrationReturnsFilesystemStatErrors(t *testing.T) {
	root := t.TempDir()
	currentPathStore := &JSONStore{charStateDir: root + "\x00"}
	account := &model.Account{Chars: []model.Char{{Name: "Knight", UID: "uid-current-error"}}}
	if err := currentPathStore.migrateNamedCharStates(account); err == nil {
		t.Fatal("migration ignored an invalid UID sidecar path")
	}

	legacyPathStore := &JSONStore{charStateDir: root}
	account = &model.Account{Chars: []model.Char{{Name: "Knight\x00bad", UID: "uid-legacy-error"}}}
	if err := legacyPathStore.migrateNamedCharStates(account); err == nil {
		t.Fatal("migration ignored an invalid legacy sidecar path")
	}
}

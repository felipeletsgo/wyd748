package account

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

type authFailureStore struct {
	account *model.Account
	err     error
	loads   int
}

func (s *authFailureStore) LoadAccount(string) (*model.Account, error) {
	s.loads++
	return s.account, s.err
}

type registrationFailureStore struct {
	exists      bool
	existsErr   error
	createErr   error
	existsCalls int
	createCalls int
	created     *model.Account
}

func (s *registrationFailureStore) AccountNameExists(string) (bool, error) {
	s.existsCalls++
	return s.exists, s.existsErr
}

func (s *registrationFailureStore) CreateAccount(account *model.Account) error {
	s.createCalls++
	copy := *account
	s.created = &copy
	return s.createErr
}

func TestAuthenticateGatedRejectsBeforeStorageAndReleasesHashSlot(t *testing.T) {
	for _, tc := range []struct {
		name, username, password string
	}{
		{name: "punctuation username", username: "bad-name", password: "Pass123!"},
		{name: "long password", username: "player", password: "12345678901"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend := &authFailureStore{}
			gate := &countingGate{}
			if _, err := AuthenticateGated(backend, tc.username, tc.password, gate); !errors.Is(err, ErrInvalidCredentials) {
				t.Fatalf("invalid credentials error=%v", err)
			}
			if backend.loads != 0 || gate.acquired != 0 {
				t.Fatalf("invalid credentials reached store/hash gate: loads=%d acquired=%d", backend.loads, gate.acquired)
			}
		})
	}

	backendErr := errors.New("account storage unavailable")
	backend := &authFailureStore{err: backendErr}
	gate := &countingGate{}
	if _, err := AuthenticateGated(backend, "player", "Pass123!", gate); !errors.Is(err, backendErr) {
		t.Fatalf("storage failure changed: %v", err)
	}
	if backend.loads != 1 || gate.acquired != 0 {
		t.Fatalf("storage failure entered PBKDF2: loads=%d acquired=%d", backend.loads, gate.acquired)
	}

	backend = &authFailureStore{account: &model.Account{Name: "player", PasswordHash: "corrupt"}}
	gate = &countingGate{}
	if _, err := AuthenticateGated(backend, "player", "Pass123!", gate); err == nil || !strings.Contains(err.Error(), "corrupted hash") {
		t.Fatalf("corrupt stored hash error=%v", err)
	}
	if gate.acquired != 1 || gate.held != 0 {
		t.Fatalf("corrupt hash left the PBKDF2 slot held: acquired=%d held=%d", gate.acquired, gate.held)
	}

	backend = &authFailureStore{err: fmt.Errorf("%w: player", os.ErrNotExist)}
	gate = &countingGate{refuse: true}
	if _, err := AuthenticateGated(backend, "player", "Pass123!", gate); !errors.Is(err, ErrHashBusy) {
		t.Fatalf("missing-account hash gate refusal=%v", err)
	}
	if backend.loads != 1 || gate.acquired != 0 {
		t.Fatalf("refused missing-account hash did work: loads=%d acquired=%d", backend.loads, gate.acquired)
	}
}

func TestCreatePropagatesStoreFailuresAndMapsRegistrationRace(t *testing.T) {
	lookupErr := errors.New("account index unavailable")
	backend := &registrationFailureStore{existsErr: lookupErr}
	if _, err := Create(backend, "Player", "Pass123!", "Pass123!"); !errors.Is(err, lookupErr) {
		t.Fatalf("account lookup error=%v", err)
	}
	if backend.createCalls != 0 {
		t.Fatalf("created after account lookup failed: %d calls", backend.createCalls)
	}

	backend = &registrationFailureStore{exists: true}
	if _, err := Create(backend, "Player", "Pass123!", "Pass123!"); !errors.Is(err, ErrUsernameUnavailable) {
		t.Fatalf("existing account error=%v", err)
	}
	if backend.createCalls != 0 {
		t.Fatalf("created an existing account: %d calls", backend.createCalls)
	}

	backend = &registrationFailureStore{createErr: store.ErrAccountExists}
	if _, err := Create(backend, "Player", "Pass123!", "Pass123!"); !errors.Is(err, ErrUsernameUnavailable) {
		t.Fatalf("concurrent duplicate registration error=%v", err)
	}
	if backend.existsCalls != 1 || backend.createCalls != 1 || backend.created == nil ||
		backend.created.Name != "Player" || backend.created.PasswordHash == "" || len(backend.created.Chars) != 0 {
		t.Fatalf("registration race submitted an invalid account: calls=%d/%d account=%+v",
			backend.existsCalls, backend.createCalls, backend.created)
	}

	createErr := errors.New("account write unavailable")
	backend = &registrationFailureStore{createErr: createErr}
	if _, err := Create(backend, "Player", "Pass123!", "Pass123!"); !errors.Is(err, createErr) {
		t.Fatalf("account write error=%v", err)
	}
}

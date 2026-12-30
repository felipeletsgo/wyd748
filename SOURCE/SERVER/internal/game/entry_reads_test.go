package game

import (
	"errors"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
	gameNet "wydgo/internal/net"
	"wydgo/internal/wire"
)

// W2/P3: entry reads run off the actor. These stores block until released so
// the tests observe the pending state the actor keeps meanwhile.
type gatedLoginStore struct {
	craftStore
	account *model.Account
	entered chan struct{}
	gate    chan struct{}
}

func (s *gatedLoginStore) LoadAccount(string) (*model.Account, error) {
	s.entered <- struct{}{}
	<-s.gate
	return accountStateSnapshot(s.account), nil
}

type gatedSidecarStore struct {
	*charStateMemoryStore
	entered chan struct{}
	gate    chan struct{}
}

func (s *gatedSidecarStore) LoadCharState(uid string) (*model.CharState, error) {
	s.entered <- struct{}{}
	<-s.gate
	return s.charStateMemoryStore.LoadCharState(uid)
}

func awaitSignal(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s did not start", what)
	}
}

func awaitEntryCommand(t *testing.T, w *World) command {
	t.Helper()
	select {
	case cmd := <-w.commands:
		return cmd
	case <-time.After(10 * time.Second):
		t.Fatal("entry read result was not delivered to the actor")
	}
	return command{}
}

func asyncLoginWorld(t *testing.T) (*World, *gameNet.Session, *gatedLoginStore) {
	t.Helper()
	s := newLoginTestSession(1, 64)
	fresh := loginTestAccount()
	fresh.Chars[0].Gold = 99
	st := &gatedLoginStore{account: fresh, entered: make(chan struct{}, 2), gate: make(chan struct{})}
	w := loginResultWorld(&loginReloadStore{}, s)
	w.store, w.asyncEntryReads, w.commands = st, true, make(chan command, 4)
	t.Cleanup(func() {
		select {
		case <-st.gate:
		default:
			close(st.gate)
		}
	})
	return w, s, st
}

func TestAsyncLoginReloadKeepsActorFreeAndAdmitsFreshAccount(t *testing.T) {
	read := latencyObservationCount(&loginLatency.accountReload)
	actorQueue := latencyObservationCount(&loginLatency.reloadToWorld)
	w, s, st := asyncLoginWorld(t)
	stale := loginTestAccount()
	stale.Chars[0].Gold = 1
	w.onLoginResult(s, &loginResult{accountName: "Felipe", account: stale})
	awaitSignal(t, st.entered, "account reload")
	if w.players[s] != nil || w.accountSessions["felipe"] != s || w.loginReloads[s] == nil || s.QueuedPacketsForTest() != 0 {
		t.Fatal("pending reload admitted the stale snapshot or lost the account claim")
	}
	if phase := w.phaseFor(s); phase != phaseAuthenticating {
		t.Fatalf("authoritative reload has phase %d, want authentication", phase)
	}
	close(st.gate)
	w.safeHandle(awaitEntryCommand(t, w))
	if p := w.players[s]; p == nil || p.Account.Chars[0].Gold != 99 || w.loginReloads[s] != nil || w.accountSessions["felipe"] != s {
		t.Fatal("completed reload did not admit the fresh stored account")
	}
	if phase := w.phaseFor(s); phase != phaseCharacterSelect {
		t.Fatalf("admitted login has phase %d, want character selection", phase)
	}
	if latencyObservationCount(&loginLatency.accountReload) != read+1 ||
		latencyObservationCount(&loginLatency.reloadToWorld) != actorQueue+1 {
		t.Fatal("account reload and actor wait were not recorded separately")
	}
}

func TestAsyncLoginReloadCancelledByDisconnectOrSanctionChange(t *testing.T) {
	for _, mode := range []string{"disconnect", "sanction"} {
		t.Run(mode, func(t *testing.T) {
			w, s, st := asyncLoginWorld(t)
			w.onLoginResult(s, &loginResult{accountName: "Felipe", account: loginTestAccount()})
			awaitSignal(t, st.entered, "account reload")
			if mode == "disconnect" {
				s.Close()
				w.onDisconnect(s)
				if w.accountSessions["felipe"] != nil || w.loginReloads[s] != nil {
					t.Fatal("disconnect did not release the pending account claim")
				}
			} else {
				w.staffOps.sanctionVersions = map[string]uint64{"felipe": 1}
			}
			close(st.gate)
			w.handle(awaitEntryCommand(t, w))
			if w.players[s] != nil || w.accountSessions["felipe"] != nil || w.loginReloads[s] != nil {
				t.Fatal("a cancelled reload admitted the account or kept its claim")
			}
			if mode == "sanction" {
				pkt, ok := s.DequeuePacketForTest()
				want := w.msg("_WG_Login_Temporarily_Unavailable_Try_Again_Shortly")
				if !ok || !wire.Decrypt(pkt) || !strings.Contains(string(pkt[12:]), want) {
					t.Fatal("a sanction change during reload did not ask the player to retry")
				}
			}
		})
	}
}

func asyncEntryFixture(t *testing.T) (*World, *Player, *gatedSidecarStore) {
	t.Helper()
	w, p, fallback, _, _, release := criticalEntryFixture(t)
	release()
	st := &gatedSidecarStore{charStateMemoryStore: fallback, entered: make(chan struct{}, 2), gate: make(chan struct{})}
	w.store, w.asyncEntryReads, w.commands = st, true, make(chan command, 4)
	t.Cleanup(func() {
		select {
		case <-st.gate:
		default:
			close(st.gate)
		}
	})
	return w, p, st
}

func TestAsyncCharacterEntryReadsSidecarOffTheActorOnce(t *testing.T) {
	read := latencyObservationCount(&loginLatency.characterRead)
	actorQueue := latencyObservationCount(&loginLatency.entryToWorld)
	entry := latencyObservationCount(&loginLatency.entry)
	w, p, st := asyncEntryFixture(t)
	st.state = &model.CharState{Version: model.CharStateVersion, SpecialCoins: map[string]uint32{"fame": 7}}
	w.onEnterWorld(p.Session, enterWorldPacket(0))
	awaitSignal(t, st.entered, "sidecar read")
	w.onEnterWorld(p.Session, enterWorldPacket(0))
	settleWrites(w) // a repeated request starts no second read
	if p.InWorld || p.Char != nil || p.entryRead == nil || len(st.entered) != 0 {
		t.Fatal("pending sidecar read selected the character or started a duplicate read")
	}
	close(st.gate)
	w.safeHandle(awaitEntryCommand(t, w))
	if !p.InWorld || p.Char == nil || p.SpecialCoins["fame"] != 7 || p.entryRead != nil {
		t.Fatal("completed sidecar read did not finish the entry with the stored state")
	}
	if latencyObservationCount(&loginLatency.characterRead) != read+1 ||
		latencyObservationCount(&loginLatency.entryToWorld) != actorQueue+1 ||
		latencyObservationCount(&loginLatency.entry) != entry+1 {
		t.Fatal("entry read, actor wait, and publication were not recorded separately")
	}
	select {
	case cmd := <-w.commands:
		t.Fatalf("a duplicate entry read was delivered: %+v", cmd.entryRead)
	default:
	}
}

func TestAsyncCharacterEntryDropsStaleSelection(t *testing.T) {
	for _, mode := range []string{"replaced-character", "player-gone"} {
		t.Run(mode, func(t *testing.T) {
			w, p, st := asyncEntryFixture(t)
			w.onEnterWorld(p.Session, enterWorldPacket(0))
			awaitSignal(t, st.entered, "sidecar read")
			if mode == "replaced-character" {
				p.Account.Chars[0].UID = "replaced-during-read"
			} else {
				delete(w.players, p.Session)
			}
			close(st.gate)
			w.handle(awaitEntryCommand(t, w))
			if p.InWorld || p.Char != nil {
				t.Fatal("a stale sidecar result entered the world")
			}
			if mode == "replaced-character" {
				assertCharacterEntryRejection(t, w, p, "_WG_Character_Could_Not_Prepared_Try_Again")
			} else if p.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("an abandoned read published a rejection")
			}
		})
	}
}

func TestAsyncCharacterEntryRejectsOnceThenRetriesOnSameSession(t *testing.T) {
	w, p, st := asyncEntryFixture(t)
	st.loadErr = errors.New("sidecar unavailable")
	p.Account.Chars = append(p.Account.Chars, model.Char{Name: "OtherSlot", UID: "other-slot"})
	ownerSession := gameNet.NewTestSession(999, 8)
	owner := &Player{ID: 2, InWorld: true, Session: ownerSession, Char: &p.Account.Chars[1]}
	w.playersByID[owner.ID] = owner

	s := p.Session
	w.onEnterWorld(s, enterWorldPacket(0))
	awaitSignal(t, st.entered, "sidecar read")
	w.onEnterWorld(s, enterWorldPacket(1))
	if s.QueuedPacketsForTest() != 0 {
		t.Fatal("a duplicate request published a separate terminal result")
	}
	delete(w.playersByID, owner.ID)
	close(st.gate)
	w.handle(awaitEntryCommand(t, w))
	assertCharacterEntryRejection(t, w, p, "_WG_Character_Could_Not_Prepared_Try_Again")
	if p.entryRead != nil || p.Char != nil || p.InWorld {
		t.Fatal("the failed read left an entry pending")
	}

	st.loadErr = nil
	w.onEnterWorld(s, enterWorldPacket(0))
	awaitSignal(t, st.entered, "retried sidecar read")
	w.handle(awaitEntryCommand(t, w))
	if !p.InWorld || p.CharSlot != 0 || p.Session != s {
		t.Fatal("a fresh request did not enter on the original session")
	}
	assertCriticalEntryPackets(t, p)
}

// A password change during the login must refuse the old password. A channel
// transfer uses its ticket, so the change does not affect it.
func TestLoginRefusesPasswordReplacedDuringAdmission(t *testing.T) {
	for _, mode := range []string{"password", "transfer"} {
		t.Run(mode, func(t *testing.T) {
			w, s, st := asyncLoginWorld(t)
			st.account.PasswordHash = "new"
			verified := loginTestAccount()
			verified.PasswordHash = "old"
			result := &loginResult{accountName: "Felipe", account: verified}
			if mode == "transfer" {
				result.durableTicket = []byte("ticket")
			}
			w.onLoginResult(s, result)
			awaitSignal(t, st.entered, "account reload")
			close(st.gate)
			w.handle(awaitEntryCommand(t, w))
			if admitted := w.players[s] != nil; admitted != (mode == "transfer") {
				t.Fatalf("admitted=%v", admitted)
			}
			if mode == "password" && (w.accountSessions["felipe"] != nil || w.loginReloads[s] != nil) {
				t.Fatal("the refused login kept the account claim")
			}
		})
	}
}

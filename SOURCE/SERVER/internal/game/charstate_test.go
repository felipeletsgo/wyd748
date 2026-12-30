package game

import (
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestReportedBuffsSurviveLogoutAndDisconnect(t *testing.T) {
	for _, disconnect := range []bool{false, true} {
		name := "logout"
		if disconnect {
			name = "disconnect"
		}
		t.Run(name, func(t *testing.T) {
			p, _ := networkedTestPlayer(1, "BuffRelog", 2100, 2100)
			w := worldWithNetworkedPlayers(p)
			st := &atomicCharStateMemoryStore{}
			w.store = st
			w.ghostShops = make(map[uint16]*GhostShop)
			// Speed, damage, defense and the actual XP chest type.
			types := []uint8{2, 9, 11, 39}
			for i, typ := range types {
				p.Char.Affects[i] = model.Affect{Type: typ, Value: 20,
					ExpiresAt: time.Now().Add(time.Hour)}
			}
			p.Char.Affects[3].SourceItemUID = "11111111111141118111111111110414"
			p.Char.Affects[3].SourceItemIndex = 4140
			if disconnect {
				w.onDisconnect(p.Session)
				settleWrites(w)
			} else {
				w.onCharacterLogout(p.Session, make([]byte, 12))
				settleWrites(w)
			}
			if st.atomicSaves != 1 || st.state == nil || len(st.state.Affects) != len(types) {
				t.Fatalf("buff snapshot lost: saves=%d state=%+v", st.atomicSaves, st.state)
			}
			fresh, _ := networkedTestPlayer(1, "BuffRelog", 2100, 2100)
			if err := loadSidecar(w, fresh); err != nil {
				t.Fatal(err)
			}
			packet := playerAffectsPacket(fresh)
			if len(packet) != 140 {
				t.Fatalf("affect packet size=%d", len(packet))
			}
			for i, typ := range types {
				if a := activePlayerAffect(fresh.Char, typ); a == nil || a.Value != 20 {
					t.Fatalf("affect %d not restored: %+v", typ, fresh.Char.Affects)
				}
				if packet[12+i*8] != typ || binary.LittleEndian.Uint32(packet[16+i*8:]) == 0 {
					t.Fatalf("affect %d absent from client snapshot", typ)
				}
			}
			if fresh.Char.Affects[3].SourceItemIndex != 4140 || fresh.Char.Affects[3].SourceItemUID == "" {
				t.Fatal("XP chest provenance lost")
			}
		})
	}
}

type charStateMemoryStore struct {
	craftStore
	state      *model.CharState
	loadErr    error
	saveErr    error
	loads      int
	syncSaves  int
	asyncSaves int
}

type atomicCharStateMemoryStore struct {
	charStateMemoryStore
	atomicSaves     int
	atomicErr       error
	lastUID         string
	accountSnapshot *model.Account
}

func (s *atomicCharStateMemoryStore) SavePlayerState(_ *model.GuildRegistry,
	account *model.Account, uid string, state *model.CharState) error {
	s.atomicSaves++
	s.lastUID = uid
	s.state = state
	s.accountSnapshot = account
	return s.atomicErr
}

func (s *charStateMemoryStore) LoadCharState(string) (*model.CharState, error) {
	s.loads++
	return s.state, s.loadErr
}

func (s *charStateMemoryStore) SaveCharState(_ string, state *model.CharState) error {
	s.syncSaves++
	s.state = state
	return s.saveErr
}

// TestCharStateRoundTripsActiveBuffs cobre o objetivo do felipe: buffs (e moedas)
// sobrevivem ao relog. buildCharState descarta expirados; applyCharState restaura
// os que ainda valem num personagem novo.
func TestCharStateRoundTripsActiveBuffs(t *testing.T) {
	now := time.Now()
	p := &Player{Char: &model.Char{}, SpecialCoins: map[string]uint32{"wyden": 5}}
	// A origem precisa sobreviver ao relog mesmo quando a unidade consumida ja
	// nao existe no inventario.
	p.Char.Affects[0] = model.Affect{
		Type: 4, ClientType: 4, Value: 25,
		SourceItemUID: "11111111111141118111111111110414", SourceItemIndex: 4140,
		ExpiresAt: now.Add(10 * time.Minute),
	}
	p.Char.Affects[1] = model.Affect{Type: 30, ExpiresAt: now.Add(-time.Minute)} // ja expirado

	state := buildCharState(p, now)
	if len(state.Affects) != 1 || state.Affects[0].Type != 4 || state.Affects[0].Value != 25 {
		t.Fatalf("buildCharState nao filtrou o affect expirado: %+v", state.Affects)
	}
	if state.SpecialCoins["wyden"] != 5 {
		t.Fatalf("moeda especial nao persistida: %+v", state.SpecialCoins)
	}

	fresh := &Player{Char: &model.Char{}}
	(inlineWorld(&World{})).applyCharState(fresh, state, now)
	if a := activePlayerAffect(fresh.Char, 4); a == nil || a.Value != 25 ||
		a.SourceItemUID != "11111111111141118111111111110414" || a.SourceItemIndex != 4140 {
		t.Fatalf("buff nao restaurado no relog: %+v", fresh.Char.Affects)
	}
	if fresh.SpecialCoins["wyden"] != 5 {
		t.Fatalf("moeda nao restaurada: %+v", fresh.SpecialCoins)
	}
}

// TestApplyCharStateDropsExpiredOnLoad garante que um buff cujo tempo ja passou
// entre o logout e o login NAO volta ativo.
func TestApplyCharStateDropsExpiredOnLoad(t *testing.T) {
	now := time.Now()
	state := &model.CharState{Version: model.CharStateVersion, Affects: []model.PersistedAffect{
		{Type: 4, Value: 10, ExpiresUnix: now.Add(5 * time.Minute).Unix()},
		{Type: 30, ExpiresUnix: now.Add(-time.Minute).Unix()},
	}}
	p := &Player{Char: &model.Char{}}
	(inlineWorld(&World{})).applyCharState(p, state, now)
	if activePlayerAffect(p.Char, 4) == nil {
		t.Fatal("buff valido nao foi restaurado")
	}
	if activePlayerAffect(p.Char, 30) != nil {
		t.Fatal("buff expirado foi restaurado indevidamente")
	}
}

// TestApplyCharStateProjectsLegacyCriticalArmor748 garante que sidecars antigos
// nao restaurem o tipo cru 50, invisivel no client 7.48, nem percam a semantica
// autoritativa 31 usada pelo calculo de Armadura Critica.
func TestApplyCharStateProjectsLegacyCriticalArmor748(t *testing.T) {
	now := time.Now()
	state := &model.CharState{Version: model.CharStateVersion, Affects: []model.PersistedAffect{
		{Type: 50, ExpiresUnix: now.Add(5 * time.Minute).Unix()},
	}}
	p := &Player{Char: &model.Char{}}

	(inlineWorld(&World{})).applyCharState(p, state, now)

	a := activePlayerAffect(p.Char, 31)
	if a == nil || a.ClientType != 24 {
		t.Fatalf("Armadura Critica legada nao foi projetada para 31/24: %+v", p.Char.Affects)
	}
}

func TestCharStateStoreGuardsAndLoadFailures(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Stateful", 2100, 2100)
	st := &charStateMemoryStore{loadErr: errors.New("read")}
	w := worldWithNetworkedPlayers(p)
	w.store = st
	if err := loadSidecar(w, p); err == nil {
		t.Fatal("falha do loader deveria ser propagada")
	}
	if st.loads != 1 || p.SpecialCoins != nil {
		t.Fatal("falha de load alterou estado do jogador")
	}

	st.loadErr = nil
	st.state = nil
	if err := loadSidecar(w, p); err != nil {
		t.Fatal(err)
	}
	if st.loads != 2 {
		t.Fatal("sidecar ausente nao percorreu o loader")
	}

	(inlineWorld(&World{})).applyCharState(nil, nil, time.Now())
}

func TestCharacterLogoutIsNotConfirmedWhenAtomicStateSaveFails(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Stateful", 2100, 2100)
	p.Char.UID = "11111111111141118111111111111111"
	st := &atomicCharStateMemoryStore{atomicErr: errors.New("postgres unavailable")}
	w := worldWithNetworkedPlayers(p)
	w.store = st
	before := p.Session.QueuedPacketsForTest()
	w.onCharacterLogout(p.Session, make([]byte, 12))
	settleWrites(w)
	if !p.InWorld || p.Char == nil || p.CharSlot < 0 {
		t.Fatal("falha do charstate removeu o personagem do mundo")
	}
	if p.Session.QueuedPacketsForTest() != before+1 {
		t.Fatal("logout com falha deveria enviar somente aviso, nao confirmacao")
	}
}

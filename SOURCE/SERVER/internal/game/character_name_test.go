package game

import (
	"encoding/binary"
	"testing"
	"time"

	"wydgo/internal/account"
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

const deleteTestPassword = "segredo1"

func newDeleteWorld(t *testing.T, chars ...model.Char) (*World, *Player, *net.Session) {
	t.Helper()
	hash, err := account.HashPassword(deleteTestPassword)
	if err != nil {
		t.Fatal(err)
	}
	acc := &model.Account{Name: "felipe", PasswordHash: hash, Chars: chars}
	session := net.NewTestSession(1, 64)
	p := &Player{Session: session, Account: acc, CharSlot: -1}
	w := inlineWorld(&World{
		store:           &craftStore{},
		players:         map[*net.Session]*Player{session: p},
		accountSessions: map[string]*net.Session{accountSessionKey(acc.Name): session},
		commands:        make(chan command, 4),
		authSlots:       make(chan struct{}, 2),
		hashSlots:       make(chan struct{}, 1),
	})
	return w, p, session
}

// deleteCharacterPacket monta os 44 bytes do 0x211: Slot@12, MobName@16 e
// Password@32.
func deleteCharacterPacket(slot int, name, password string) []byte {
	pkt := wire.Build(wire.OpDeleteCharacter, 0, 44)
	binary.LittleEndian.PutUint16(pkt[:2], uint16(len(pkt)))
	binary.LittleEndian.PutUint32(pkt[12:16], uint32(slot))
	copy(pkt[16:32], name)
	copy(pkt[32:44], password)
	return pkt
}

func applyDeleteVerification(t *testing.T, w *World) {
	t.Helper()
	select {
	case result := <-w.commands:
		w.handle(result)
		settleWrites(w)
	case <-time.After(5 * time.Second):
		t.Fatal("character deletion did not return its verification result")
	}
}

func handleDeleteRequest(t *testing.T, w *World, s *net.Session, pkt []byte) {
	t.Helper()
	w.handle(command{s: s, pkt: pkt})
	settleWrites(w)
	if p := w.players[s]; p != nil && p.deleteRequest != nil {
		applyDeleteVerification(t, w)
		settleWrites(w)
	}
}

func TestFailedDeletionKeepsTheCharacter(t *testing.T) {
	w, p, session := newDeleteWorld(t, model.Char{Name: "Felipe"})

	handleDeleteRequest(t, w, session, deleteCharacterPacket(0, "Felipe", "senhaerrada"))

	if p.Account.Chars[0].Name != "Felipe" {
		t.Fatal("o personagem foi apagado com a senha errada")
	}
}

func TestAccountUsesName(t *testing.T) {
	acc := &model.Account{Chars: []model.Char{
		{Name: "Felipe"}, {}, {Name: "Outro"},
	}}
	if !accountUsesName(acc, "felipe") {
		t.Error("nao encontrou o nome, que difere so na caixa")
	}
	if accountUsesName(acc, "Ninguem") {
		t.Error("encontrou um nome que a conta nao usa")
	}
	if accountUsesName(acc, "") {
		t.Error("slot vazio nao pode casar com nome vazio")
	}
	if accountUsesName(nil, "Felipe") {
		t.Error("conta nil nao pode usar nome nenhum")
	}
}

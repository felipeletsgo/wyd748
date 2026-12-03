package game

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestCargoTailSlotsPostgres(t *testing.T) {
	databaseURL := os.Getenv("WYD_TEST_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("WYD_TEST_POSTGRES_URL requires an isolated database")
	}
	st, err := store.NewPostgresStore(context.Background(), store.PostgresConfig{URL: databaseURL, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)

	w, p, fallback := cargoGoldContractWorld(t)
	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	p.Account.Name = "cargopg" + suffix
	delete(w.playersByCharacterUID, p.Char.UID)
	p.Char.Name, p.Char.UID = "C"+suffix, ""
	const firstTailSlot, lastTailSlot = 120, 125
	for slot := firstTailSlot; slot <= lastTailSlot; slot++ {
		p.Char.Inv[slot-firstTailSlot] = model.Item{Index: 4011, Eff: [6]byte{3, byte(slot)}}
	}
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	w.indexPlayerCharacter(p)
	if !w.claimAccountSession(p.Session, p.Account.Name) {
		t.Fatal("Cargo account admission failed")
	}
	queue := newCriticalTestQueue(t, st, 1, 2)
	w.criticalWrites = newCriticalPersistenceOwner(queue)

	swap := func(t *testing.T, request []byte) {
		t.Helper()
		beforeInv, beforeCargo := p.Char.Inv, p.Account.Cargo
		w.onSwapItem(p.Session, request)
		result := awaitCriticalResult(t, queue)
		if result.err != nil {
			t.Fatalf("Cargo commit: %v", result.err)
		}
		if p.Char.Inv != beforeInv || p.Account.Cargo != beforeCargo || p.Session.QueuedPacketsForTest() != 0 {
			t.Fatal("Cargo swap changed live state before acknowledgement")
		}
		w.applyCriticalCompletion(result)
		assertCriticalCargoSwapPublication(t, p, request)
	}

	wantInv := p.Char.Inv
	for slot := firstTailSlot; slot <= lastTailSlot; slot++ {
		t.Run(fmt.Sprintf("deposit-%d", slot), func(t *testing.T) {
			swap(t, criticalCargoSwapRequest(p, placeStorage, byte(slot), placeInv, byte(slot-firstTailSlot)))
		})
	}
	loaded, err := st.LoadAccount(p.Account.Name)
	if err != nil {
		t.Fatal(err)
	}
	for slot := firstTailSlot; slot <= lastTailSlot; slot++ {
		invSlot := slot - firstTailSlot
		if loaded.Cargo[slot] != wantInv[invSlot] || loaded.Cargo[slot].UID == "" ||
			loaded.Chars[0].Inv[invSlot] != (model.Item{}) {
			t.Fatalf("slot %d lost its durable item, UID or effects", slot)
		}
	}

	p.Account, p.Char = loaded, &loaded.Chars[0]
	for slot := firstTailSlot; slot <= lastTailSlot; slot++ {
		t.Run(fmt.Sprintf("withdraw-%d", slot), func(t *testing.T) {
			swap(t, criticalCargoSwapRequest(p, placeInv, byte(slot-firstTailSlot), placeStorage, byte(slot)))
		})
	}
	for _, slot := range []byte{126, 127} {
		w.onSwapItem(p.Session, criticalCargoSwapRequest(p, placeStorage, slot, placeInv, 0))
	}
	loaded, err = st.LoadAccount(p.Account.Name)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Chars[0].Inv != wantInv || loaded.Cargo != ([model.MaxCargo]model.Item{}) ||
		p.Char.Inv != wantInv || p.Account.Cargo != loaded.Cargo || fallback.saves != 0 ||
		w.criticalPlayerReserved(p) || len(queue.pending) != 0 || p.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("Cargo round trip or reserved boundary changed items or left work pending")
	}
}

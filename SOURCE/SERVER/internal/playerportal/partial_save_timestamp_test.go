package playerportal

import (
	"context"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestPartialSaveTimestampsAcrossPortalAndStaff(t *testing.T) {
	writer, _, portal, _ := playerDatabaseFixture(t)
	ctx := context.Background()
	owner := &model.Account{Name: "StampOwner", PasswordHash: "fixture", Chars: []model.Char{{
		Name: "StampHero", Score: &model.Score{Version: model.ScoreVersion, Level: 50},
	}}}
	peer := &model.Account{Name: "StampPeer", PasswordHash: "fixture"}
	for _, account := range []*model.Account{owner, peer} {
		if err := writer.CreateAccount(account); err != nil {
			t.Fatal(err)
		}
	}
	uid := owner.Chars[0].UID
	state := &model.CharState{Version: model.CharStateVersion, SpecialCoins: map[string]uint32{"fame": 12}}
	save := func(value *model.CharState) {
		t.Helper()
		if err := writer.SavePlayerStateBatch(nil, uid, value, owner, peer); err != nil {
			t.Fatal(err)
		}
	}
	readStaff := func(account string) time.Time {
		t.Helper()
		page, err := writer.ReadAccountDirectory(ctx, account, "", 2)
		if err != nil || len(page.Accounts) != 1 || page.Accounts[0].Name != account {
			t.Fatalf("staff account projection for %s: %v", account, err)
		}
		return page.Accounts[0].UpdatedAt
	}
	readPortal := func(wantGold, wantFame uint32) time.Time {
		t.Helper()
		detail, err := portal.CharacterDetail(ctx, owner.Name, 0)
		if err != nil || detail.Gold != wantGold || detail.Fame != wantFame {
			t.Fatalf("portal character snapshot: gold=%d fame=%d, error=%v", detail.Gold, detail.Fame, err)
		}
		return detail.AsOf
	}
	// The first save always writes both accounts to record the starter items.
	save(nil)
	initial, peerStamp := readStaff(owner.Name), readStaff(peer.Name)
	save(state)
	fameStamp := readPortal(0, 12)
	if !fameStamp.After(initial) || !readStaff(owner.Name).Equal(initial) {
		t.Fatal("sidecar-only save changed the staff account time or failed to update the portal")
	}
	save(state)
	if !readPortal(0, 12).Equal(fameStamp) {
		t.Fatal("identical save changed the portal time")
	}
	owner.Chars[0].Gold++
	save(state)
	goldStamp := readStaff(owner.Name)
	if !goldStamp.After(fameStamp) || !readPortal(1, 12).Equal(goldStamp) {
		t.Fatal("portal and staff did not agree after the account save")
	}
	save(nil)
	deletionStamp := readStaff(owner.Name)
	if !deletionStamp.After(goldStamp) || !readPortal(1, 0).Equal(deletionStamp) {
		t.Fatal("deleting the last sidecar lost its saved time or Fame reset")
	}
	save(nil)
	if !readStaff(owner.Name).Equal(deletionStamp) || !readStaff(peer.Name).Equal(peerStamp) ||
		!readPortal(1, 0).Equal(deletionStamp) {
		t.Fatal("repeated deletion changed owner or peer saved times")
	}
}

package playerportal

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"wydgo/internal/account"
	"wydgo/internal/model"
)

func TestPortalSlotReferencesPostgres(t *testing.T) {
	writer, owner, db, _ := playerDatabaseFixture(t)
	a, err := account.Create(db, "SlotCheck", "Safe1234", "Safe1234")
	if err != nil {
		t.Fatal(err)
	}
	a.Chars = make([]model.Char, 4)
	for i := range a.Chars {
		uid, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}
		a.Chars[i] = model.Char{UID: uid, Name: fmt.Sprintf("SlotHero%d", i), Score: &model.Score{Version: model.ScoreVersion, Level: 50, MaxHP: 100, CurHP: 100}}
	}
	if err := writer.SaveAccount(a); err != nil {
		t.Fatal(err)
	}
	h, _ := testHandler(t)
	h.cfg.Backend = db
	one, _ := authenticatedSession(t, h, a.Name)
	two, _ := authenticatedSession(t, h, a.Name)
	read := func(cookie *http.Cookie, path string) string {
		t.Helper()
		w := request(h, "GET", "/api/player/v1/"+path, "", cookie, "")
		if w.Code != 200 {
			t.Fatal(path, w.Code, w.Body.String())
		}
		body := w.Body.String()
		for _, ch := range a.Chars {
			if strings.Contains(body, ch.UID) {
				t.Fatal("saved UID exposed")
			}
		}
		if strings.Contains(strings.ToLower(body), "uid") {
			t.Fatal("internal field exposed")
		}
		return body
	}
	check := func(cookie *http.Cookie) [4]string {
		t.Helper()
		var r struct{ Profile Profile }
		if err := json.Unmarshal([]byte(read(cookie, "profile")), &r); err != nil || len(r.Profile.Characters) != 4 {
			t.Fatal(err, len(r.Profile.Characters))
		}
		var refs [4]string
		for i, ch := range r.Profile.Characters {
			var detail struct{ Character CharacterDetail }
			var inv struct{ Storage StorageSnapshot }
			path := fmt.Sprintf("characters/%d", i)
			if err := json.Unmarshal([]byte(read(cookie, path)), &detail); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(read(cookie, path+"/inventory")), &inv); err != nil {
				t.Fatal(err)
			}
			if len(ch.CharacterRef) != 32 || ch.Slot != i || ch.Name != detail.Character.Name || ch.CharacterRef != detail.Character.CharacterRef || ch.CharacterRef != inv.Storage.CharacterRef {
				t.Fatalf("unbound projections for slot %d", i)
			}
			refs[i] = ch.CharacterRef
		}
		return refs
	}
	original, other := check(one), check(two)
	if strings.Contains(read(one, "cargo"), "characterRef") {
		t.Fatal("account cargo bound to a character")
	}
	ctx := context.Background()
	if _, err := owner.Exec(ctx, `UPDATE accounts SET payload=jsonb_set(payload,'{chars,0,gold}','99'),updated_at=clock_timestamp() WHERE name_key='slotcheck'`); err != nil {
		t.Fatal(err)
	}
	if check(one) != original {
		t.Fatal("ordinary save changed references")
	}
	for i := range a.Chars {
		if original[i] == other[i] {
			t.Fatal("cross-session reference", i)
		}
		uid, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}
		a.Chars[i].UID = uid
		// Replace only the persisted identity to isolate same-name slot reuse.
		if _, err := owner.Exec(ctx, `UPDATE accounts SET payload=jsonb_set(payload,ARRAY['chars',$1::text,'uid'],to_jsonb($2::text)) WHERE name_key='slotcheck'`, fmt.Sprint(i), uid); err != nil {
			t.Fatal(err)
		}
	}
	replaced := check(one)
	for i := range original {
		if original[i] == replaced[i] {
			t.Fatal("same-name replacement not detected", i)
		}
	}
}

func TestPortalMissingReferenceRejected(t *testing.T) {
	h, b := testHandler(t)
	b.characters = map[string][]Character{"missing": {{Name: "Hero"}}}
	b.accounts["missing"] = &model.Account{Chars: []model.Char{{Name: "Hero", Score: &model.Score{}}}}
	cookie, _ := authenticatedSession(t, h, "missing")
	for _, path := range []string{"profile", "characters/0", "characters/0/inventory"} {
		w := request(h, "GET", "/api/player/v1/"+path, "", cookie, "")
		if w.Code != 503 || strings.Contains(w.Body.String(), "Hero") {
			t.Fatal(path, w.Code)
		}
	}
}

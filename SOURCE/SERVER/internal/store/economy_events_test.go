package store

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"wydgo/internal/model"
)

func economyTestUID(n int) string { return fmt.Sprintf("%012x4%03x8%015x", n, 0, n) }

func economyTestStack(n int, index uint16, amount byte) model.Item {
	return model.Item{Index: index, UID: economyTestUID(n), Eff: [6]byte{economyAmountEffect, amount}}
}

func economyTestItem(n int, index uint16) model.Item {
	return model.Item{Index: index, UID: economyTestUID(n), Eff: [6]byte{43, 5}}
}

func economyTestAccount(name string) *model.Account {
	return &model.Account{Name: name, Chars: make([]model.Char, 4)}
}

func economyTestHoldings(t testing.TB, accounts ...*model.Account) []economyHoldings {
	t.Helper()
	result := make([]economyHoldings, len(accounts))
	for i, account := range accounts {
		holdings, err := economyHoldingsOf(account)
		if err != nil {
			t.Fatal(err)
		}
		result[i] = holdings
	}
	return result
}

func economyTestGround(account string, item model.Item) []economyGroundItem {
	return []economyGroundItem{{Account: account, Item: economyItemOf(item, "")}}
}

// economyTestLines gives a compact form: kind account uid/index delta=balance.
func economyTestLines(events []economyEvent) []string {
	uid := func(value string) string { return strings.TrimLeft(value[:12], "0") }
	lines := []string{}
	for _, event := range events {
		line := string(event.Kind) + " " + event.Account
		if event.ItemUID != "" {
			line += fmt.Sprintf(" #%s/%d", uid(event.ItemUID), event.ItemIndex)
		}
		line += fmt.Sprintf(" %+d=%d", event.Delta, event.BalanceAfter)
		if event.Counterpart != "" {
			line += " with " + event.Counterpart
		}
		if event.RelatedUID != "" {
			line += " from #" + uid(event.RelatedUID)
		}
		lines = append(lines, line)
	}
	return lines
}

func TestEconomyEvents(t *testing.T) {
	type sides struct {
		before, after   []*model.Account
		picked, dropped []economyGroundItem
	}
	// one changes a copy of the same account.
	one := func(prepare, change func(*model.Account)) sides {
		before, after := economyTestAccount("Ana"), economyTestAccount("Ana")
		prepare(before)
		prepare(after)
		change(after)
		return sides{before: []*model.Account{before}, after: []*model.Account{after}}
	}
	two := func(prepare, change func(a, b *model.Account)) sides {
		a, b, c, d := economyTestAccount("Ana"), economyTestAccount("Bia"), economyTestAccount("Ana"), economyTestAccount("Bia")
		prepare(a, b)
		prepare(c, d)
		change(c, d)
		return sides{before: []*model.Account{a, b}, after: []*model.Account{c, d}}
	}
	nothing := func(*model.Account) {}
	face := func(n int) *model.CelestialForm { return &model.CelestialForm{Face: economyTestItem(n, 22)} }
	seal := model.CelestialCapsule{ID: 7, ItemUID: economyTestUID(90)}

	for _, test := range []struct {
		name string
		side sides
		want []string
	}{
		{"unchanged account", one(func(a *model.Account) {
			a.Cargo[0], a.Chars[1].Gold = economyTestStack(1, 400, 9), 50
		}, nothing), []string{}},
		{"moves between every place", one(func(a *model.Account) {
			a.Cargo[0], a.Chars[0].Inv[3], a.Chars[0].Gold = economyTestItem(1, 700), economyTestItem(2, 701), 100
		}, func(a *model.Account) {
			a.Cargo[0], a.Chars[0].Inv[3] = model.Item{}, model.Item{}
			a.Chars[2].Equip[4], a.Cargo[9] = economyTestItem(1, 700), economyTestItem(2, 701)
			a.Chars[0].Gold, a.Chars[2].Gold, a.CargoGold = 10, 30, 60
		}), []string{}},
		{"creation in every place", one(nothing, func(a *model.Account) {
			a.Chars[0].Equip[0], a.Chars[1].Inv[62], a.Cargo[1] = economyTestItem(1, 1), economyTestStack(2, 400, 3), economyTestItem(3, 702)
			a.Chars[3].AlternateCelestial = face(4)
			capsule := seal
			capsule.Character.Equip[1], capsule.Character.Inv[0] = economyTestItem(5, 703), economyTestStack(6, 400, 2)
			capsule.Character.AlternateCelestial = face(7)
			a.CelestialCapsules = []model.CelestialCapsule{capsule}
		}), []string{"create ana #1/1 +1=1", "create ana #2/400 +3=3", "create ana #3/702 +1=1", "create ana #4/22 +1=1",
			"create ana #5/703 +1=1", "create ana #6/400 +2=2", "create ana #7/22 +1=1"}},
		{"destruction of a sealed character", one(func(a *model.Account) {
			capsule := seal
			capsule.Character.Inv[0], capsule.Character.Gold = economyTestStack(6, 400, 2), 40
			a.CelestialCapsules = []model.CelestialCapsule{capsule}
		}, func(a *model.Account) { a.CelestialCapsules = nil }),
			[]string{"destroy ana #6/400 -2=0", "gold ana -40=0"}},
		{"sealing keeps the items and the gold", one(func(a *model.Account) {
			a.Chars[0].Inv[0], a.Chars[0].Gold = economyTestStack(6, 400, 2), 40
		}, func(a *model.Account) {
			capsule := seal
			capsule.Character = a.Chars[0]
			a.Chars[0], a.CelestialCapsules = model.Char{}, []model.CelestialCapsule{capsule}
		}), []string{}},
		{"consumption", one(func(a *model.Account) { a.Chars[0].Inv[0] = economyTestStack(1, 400, 9) },
			func(a *model.Account) { a.Chars[0].Inv[0] = economyTestStack(1, 400, 8) }),
			[]string{"quantity ana #1/400 -1=8"}},
		{"unexplained growth", one(func(a *model.Account) { a.Chars[0].Inv[0] = economyTestStack(1, 400, 9) },
			func(a *model.Account) { a.Chars[0].Inv[0] = economyTestStack(1, 400, 200) }),
			[]string{"quantity ana #1/400 +191=200"}},
		{"split", one(func(a *model.Account) { a.Chars[0].Inv[0] = economyTestStack(1, 400, 9) },
			func(a *model.Account) {
				a.Chars[0].Inv[0], a.Chars[0].Inv[1] = economyTestStack(1, 400, 5), economyTestStack(2, 400, 4)
			}), []string{"split_out ana #1/400 -4=5 from #2", "split_in ana #2/400 +4=4 from #1"}},
		{"split that creates units", one(func(a *model.Account) { a.Chars[0].Inv[0] = economyTestStack(1, 400, 9) },
			func(a *model.Account) {
				a.Chars[0].Inv[0], a.Chars[0].Inv[1] = economyTestStack(1, 400, 5), economyTestStack(2, 400, 6)
			}), []string{"split_out ana #1/400 -4=5 from #2", "split_in ana #2/400 +4=4 from #1", "create ana #2/400 +2=6"}},
		{"duplicate with a new identity", one(func(a *model.Account) { a.Chars[0].Inv[0] = economyTestStack(1, 400, 9) },
			func(a *model.Account) { a.Chars[0].Inv[1] = economyTestStack(2, 400, 9) }),
			[]string{"create ana #2/400 +9=9"}},
		{"full and partial merge", one(func(a *model.Account) {
			a.Chars[0].Inv[0], a.Chars[0].Inv[1] = economyTestStack(1, 400, 200), economyTestStack(2, 400, 60)
			a.Cargo[0], a.Cargo[1] = economyTestStack(3, 401, 1), model.Item{Index: 401, UID: economyTestUID(4)}
		}, func(a *model.Account) {
			a.Chars[0].Inv[0], a.Chars[0].Inv[1] = economyTestStack(1, 400, 255), economyTestStack(2, 400, 5)
			a.Cargo[0], a.Cargo[1] = economyTestStack(3, 401, 2), model.Item{}
		}), []string{"merge_out ana #4/401 -1=0 from #3", "merge_in ana #3/401 +1=2 from #4",
			"merge_out ana #2/400 -55=5 from #1", "merge_in ana #1/400 +55=255 from #2"}},
		{"different attributes never merge", one(func(a *model.Account) {
			a.Cargo[0], a.Cargo[1] = economyTestStack(1, 400, 1), economyTestStack(2, 400, 1)
			a.Cargo[1].Eff[2], a.Cargo[1].Eff[3] = 111, 1
		}, func(a *model.Account) { a.Cargo[0], a.Cargo[1] = economyTestStack(1, 400, 2), model.Item{} }),
			[]string{"destroy ana #2/400 -1=0", "quantity ana #1/400 +1=2"}},
		{"replaced identity is not a split", one(func(a *model.Account) { a.Cargo[0] = economyTestItem(1, 700) },
			func(a *model.Account) { a.Cargo[0] = economyTestItem(2, 700) }),
			[]string{"destroy ana #1/700 -1=0", "create ana #2/700 +1=1"}},
		{"transformation keeps the identity", one(func(a *model.Account) { a.Cargo[0] = economyTestItem(1, 700) },
			func(a *model.Account) { a.Cargo[0] = economyTestItem(1, 705) }),
			[]string{"transform_out ana #1/700 -1=0", "transform_in ana #1/705 +1=1"}},
		{"refinement and deadline", one(func(a *model.Account) {
			a.Cargo[0], a.Cargo[1] = economyTestItem(1, 700), economyTestItem(2, 3900)
		}, func(a *model.Account) {
			a.Cargo[0].Eff[1] = 9
			a.Cargo[1].ActivatedUnix, a.Cargo[1].ExpiresUnix = 10, 20
		}), []string{"attributes ana #1/700 +0=1", "attributes ana #2/3900 +0=1"}},
		{"mount wear is ignored and its level is not", one(func(a *model.Account) {
			a.Chars[0].Equip[14] = model.Item{Index: 2360, UID: economyTestUID(1), Eff: [6]byte{61, 7, 30, 20, 100, 0}}
			a.Chars[1].Equip[14] = model.Item{Index: 2361, UID: economyTestUID(2), Eff: [6]byte{61, 7, 30, 20, 100, 0}}
		}, func(a *model.Account) {
			a.Chars[0].Equip[14].Eff = [6]byte{9, 1, 30, 20, 61, 200}
			a.Chars[1].Equip[14].Eff[2] = 31
		}), []string{"attributes ana #2/2361 +0=1"}},
		{"trade", two(func(a, b *model.Account) {
			a.Chars[0].Inv[0], a.Chars[0].Gold, b.Chars[0].Inv[5], b.Chars[0].Gold = economyTestItem(1, 700), 5, economyTestStack(2, 400, 7), 100
		}, func(a, b *model.Account) {
			a.Chars[0].Inv[0], a.Chars[0].Gold, b.Chars[0].Inv[5], b.Chars[0].Gold = economyTestStack(2, 400, 7), 35, economyTestItem(1, 700), 70
		}), []string{"transfer_out ana #1/700 -1=0 with bia", "transfer_in bia #1/700 +1=1 with ana",
			"transfer_out bia #2/400 -7=0 with ana", "transfer_in ana #2/400 +7=7 with bia",
			"gold ana +30=35 with bia", "gold bia -30=70 with ana"}},
		{"trade of a sealed character", two(func(a, _ *model.Account) {
			capsule := seal
			capsule.Character.Inv[0], capsule.Character.Gold = economyTestStack(6, 400, 2), 40
			a.CelestialCapsules, a.Cargo[0] = []model.CelestialCapsule{capsule}, economyTestItem(90, model.CelestialSealItem)
		}, func(a, b *model.Account) {
			b.CelestialCapsules, b.Cargo[0] = a.CelestialCapsules, a.Cargo[0]
			a.CelestialCapsules, a.Cargo[0] = nil, model.Item{}
		}), []string{"transfer_out ana #6/400 -2=0 with bia", "transfer_in bia #6/400 +2=2 with ana",
			"transfer_out ana #5a/3443 -1=0 with bia", "transfer_in bia #5a/3443 +1=1 with ana",
			"gold ana -40=0 with bia", "gold bia +40=40 with ana"}},
		{"merge into the stack of another account", two(func(a, b *model.Account) {
			a.Cargo[0], b.Cargo[0] = economyTestStack(1, 400, 3), economyTestStack(2, 400, 5)
		}, func(a, b *model.Account) { a.Cargo[0], b.Cargo[0] = model.Item{}, economyTestStack(2, 400, 8) }),
			[]string{"merge_out ana #1/400 -3=0 with bia from #2", "merge_in bia #2/400 +3=8 with ana from #1"}},
		{"new account", sides{after: []*model.Account{func() *model.Account {
			a := economyTestAccount("Ana")
			a.Cargo[0], a.CargoGold = economyTestStack(1, 3314, 5), 9
			return a
		}()}}, []string{"create ana #1/3314 +5=5", "gold ana +9=9"}},
		{"pickup", func() sides {
			s := one(nothing, func(a *model.Account) { a.Chars[0].Inv[0] = economyTestStack(1, 400, 4) })
			s.picked = economyTestGround("ana", economyTestStack(1, 400, 4))
			return s
		}(), []string{"ground_pickup ana #1/400 +4=4 with ground"}},
		{"pickup that fills one stack and keeps the rest", func() sides {
			s := one(func(a *model.Account) { a.Chars[0].Inv[0] = economyTestStack(2, 400, 250) }, func(a *model.Account) {
				a.Chars[0].Inv[0], a.Chars[0].Inv[1] = economyTestStack(2, 400, 255), economyTestStack(1, 400, 4)
			})
			s.picked = economyTestGround("ana", economyTestStack(1, 400, 9))
			return s
		}(), []string{"ground_pickup ana #1/400 +9=9 with ground",
			"merge_out ana #1/400 -5=4 from #2", "merge_in ana #2/400 +5=255 from #1"}},
		{"pickup of currency", func() sides {
			s := one(nothing, func(a *model.Account) { a.Chars[0].Gold = 500 })
			s.picked = economyTestGround("ana", economyTestItem(1, 4011))
			return s
		}(), []string{"ground_pickup ana #1/4011 +1=1 with ground", "destroy ana #1/4011 -1=0", "gold ana +500=500"}},
		{"drop", func() sides {
			s := one(func(a *model.Account) { a.Cargo[0] = economyTestStack(1, 400, 4) }, func(a *model.Account) { a.Cargo[0] = model.Item{} })
			s.dropped = economyTestGround("ana", economyTestStack(1, 400, 4))
			return s
		}(), []string{"ground_drop ana #1/400 -4=0 with ground"}},
		{"reward that falls on the ground", func() sides {
			s := one(nothing, nothing)
			s.dropped = economyTestGround("ana", economyTestItem(1, 700))
			return s
		}(), []string{"create ana #1/700 +1=1", "ground_drop ana #1/700 -1=0 with ground"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			before, after := economyTestHoldings(t, test.side.before...), economyTestHoldings(t, test.side.after...)
			events, err := deriveEconomyEvents(before, after, test.side.picked, test.side.dropped)
			if err != nil {
				t.Fatal(err)
			}
			if got := economyTestLines(events); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("events:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(test.want, "\n  "))
			}
			if err := economyTestReconcile(test.side.before, test.side.after, test.side.picked, test.side.dropped, events); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestEconomyEventsRejectInvalidStates(t *testing.T) {
	item := economyItemOf(economyTestItem(1, 700), "cargo[0]")
	unnamed, empty := item, item
	unnamed.UID, empty.Index = "", 0
	ana := func(items ...economyItem) []economyHoldings { return []economyHoldings{{Account: "ana", Items: items}} }
	ground := func(account string) []economyGroundItem { return []economyGroundItem{{Account: account, Item: item}} }
	for _, test := range []struct {
		name            string
		before, after   []economyHoldings
		picked, dropped []economyGroundItem
	}{
		{"same identity twice in one account", ana(), ana(item, item), nil, nil},
		{"same identity in two accounts", ana(), append(ana(item), economyHoldings{Account: "bia", Items: []economyItem{item}}), nil, nil},
		{"item without an identity", ana(), ana(unnamed), nil, nil},
		{"identity without an item", ana(empty), ana(), nil, nil},
		{"repeated account", ana(), append(ana(), ana()...), nil, nil},
		{"account without a final state", ana(), nil, nil, nil},
		{"dropped object that stays in the account", ana(item), ana(item), nil, ground("ana")},
		{"picked object that was in the account", ana(item), ana(item), ground("ana"), nil},
		{"pickup by an account outside the write", ana(), ana(), ground("bia"), nil},
		{"drop by an account outside the write", ana(), ana(), nil, ground("bia")},
	} {
		t.Run(test.name, func(t *testing.T) {
			if events, err := deriveEconomyEvents(test.before, test.after, test.picked, test.dropped); err == nil {
				t.Fatalf("accepted: %v", economyTestLines(events))
			}
		})
	}
	for name, account := range map[string]*model.Account{
		"missing account": nil, "unnamed account": {},
		"empty slot with an identity": func() *model.Account {
			a := economyTestAccount("Ana")
			a.Cargo[0].UID = economyTestUID(1)
			return a
		}(),
	} {
		if _, err := economyHoldingsOf(account); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestEconomyReasonIsNeverLost(t *testing.T) {
	for reason, want := range map[model.EconomyReason]model.EconomyReason{
		model.EconomyReasonTrade: model.EconomyReasonTrade, "": model.EconomyReasonUnknown, "typo": model.EconomyReasonUnknown,
	} {
		if got := reason.Known(); got != want {
			t.Errorf("%q: got %q, want %q", reason, got, want)
		}
	}
}

// economyTestTotals counts an account without the code under test.
func economyTestTotals(account *model.Account) (gold int64, units map[uint16]int64) {
	units = map[uint16]int64{}
	each := func(items []model.Item) {
		for _, item := range items {
			if item.Index == 0 {
				continue
			}
			amount := int64(1)
			if item.Index < 2300 || item.Index > 2389 {
				for pair := 2; pair >= 0; pair-- {
					if item.Eff[pair*2] == 61 {
						amount = max(1, int64(item.Eff[pair*2+1]))
					}
				}
			}
			units[item.Index] += amount
		}
	}
	character := func(char *model.Char) {
		gold += int64(char.Gold)
		each(char.Inv[:])
		each(char.Equip[:])
		if char.AlternateCelestial != nil {
			each([]model.Item{char.AlternateCelestial.Face})
		}
	}
	gold += int64(account.CargoGold)
	each(account.Cargo[:])
	for i := range account.Chars {
		character(&account.Chars[i])
	}
	for i := range account.CelestialCapsules {
		character(&account.CelestialCapsules[i].Character)
	}
	return gold, units
}

// economyTestReconcile proves that the events explain the complete change, and
// that each BalanceAfter follows from the previous event.
func economyTestReconcile(before, after []*model.Account, picked, dropped []economyGroundItem, events []economyEvent) error {
	type itemKey struct {
		account string
		index   uint16
	}
	type instanceKey struct {
		itemKey
		uid string
	}
	gold, units, balance := map[string]int64{}, map[itemKey]int64{}, map[instanceKey]int64{}
	for _, side := range []struct {
		accounts []*model.Account
		sign     int64
	}{{before, -1}, {after, 1}} {
		for _, account := range side.accounts {
			key := strings.ToLower(account.Name)
			total, items := economyTestTotals(account)
			gold[key] += side.sign * total
			for index, amount := range items {
				units[itemKey{key, index}] += side.sign * amount
			}
		}
	}
	for _, account := range before {
		key := strings.ToLower(account.Name)
		for ref := range accountItemRefs(account) {
			balance[instanceKey{itemKey{key, ref.item.Index}, ref.item.UID}] = economyItemOf(*ref.item, "").units()
		}
	}
	var internal, ground int64
	for _, event := range events {
		if event.Delta == 0 && event.Kind != economyAttributes || event.BalanceAfter < 0 {
			return fmt.Errorf("invalid event %+v", event)
		}
		switch event.Kind {
		case economyGold:
			gold[event.Account] -= event.Delta
			if left := gold[event.Account]; left != 0 {
				return fmt.Errorf("gold of %s differs by %d", event.Account, left)
			}
			continue
		case economySplitIn, economySplitOut, economyMergeIn, economyMergeOut, economyTransferIn, economyTransferOut:
			internal += event.Delta
		case economyGroundPickup, economyGroundDrop:
			ground += event.Delta
		}
		key := itemKey{event.Account, event.ItemIndex}
		units[key] -= event.Delta
		instance := instanceKey{key, event.ItemUID}
		if balance[instance] += event.Delta; balance[instance] != event.BalanceAfter {
			return fmt.Errorf("balance of %+v is %d, event says %d", instance, balance[instance], event.BalanceAfter)
		}
	}
	for account, left := range gold {
		if left != 0 {
			return fmt.Errorf("gold of %s changed by %d without an event", account, left)
		}
	}
	for key, left := range units {
		if left != 0 {
			return fmt.Errorf("item %d of %s differs by %d", key.index, key.account, left)
		}
	}
	for _, account := range after {
		key := strings.ToLower(account.Name)
		for ref := range accountItemRefs(account) {
			instance := instanceKey{itemKey{key, ref.item.Index}, ref.item.UID}
			if want := economyItemOf(*ref.item, "").units(); balance[instance] != want {
				return fmt.Errorf("final balance of %+v is %d, want %d", instance, balance[instance], want)
			}
			delete(balance, instance)
		}
	}
	for instance, left := range balance {
		if left != 0 {
			return fmt.Errorf("%+v left the accounts with balance %d", instance, left)
		}
	}
	for _, item := range picked {
		ground -= item.Item.units()
	}
	for _, item := range dropped {
		ground += item.Item.units()
	}
	if internal != 0 || ground != 0 {
		return fmt.Errorf("internal events sum to %d, ground events differ by %d", internal, ground)
	}
	return nil
}

type economyTestWrite struct {
	rng             *rand.Rand
	nextUID         int
	accounts        []*model.Account
	picked, dropped []economyGroundItem
}

func economyTestClone(account *model.Account) *model.Account {
	clone := *account
	character := func(char *model.Char) {
		if char.AlternateCelestial != nil {
			form := *char.AlternateCelestial
			char.AlternateCelestial = &form
		}
	}
	clone.Chars = append([]model.Char(nil), account.Chars...)
	clone.CelestialCapsules = append([]model.CelestialCapsule(nil), account.CelestialCapsules...)
	for i := range clone.Chars {
		character(&clone.Chars[i])
	}
	for i := range clone.CelestialCapsules {
		character(&clone.CelestialCapsules[i].Character)
	}
	return &clone
}

func (w *economyTestWrite) newItem() model.Item {
	w.nextUID++
	switch w.rng.Intn(5) {
	case 0:
		item := model.Item{Index: 2360, UID: economyTestUID(w.nextUID)}
		w.rng.Read(item.Eff[:])
		return item
	case 1:
		return model.Item{Index: 400, UID: economyTestUID(w.nextUID)}
	case 2:
		item := economyTestItem(w.nextUID, uint16(700+w.rng.Intn(3)))
		item.Eff[1] = byte(w.rng.Intn(3))
		return item
	default:
		return economyTestStack(w.nextUID, uint16(400+w.rng.Intn(2)), byte(w.rng.Intn(256)))
	}
}

func (w *economyTestWrite) character() *model.Char {
	account := w.accounts[w.rng.Intn(len(w.accounts))]
	if n := len(account.CelestialCapsules); n > 0 && w.rng.Intn(3) == 0 {
		return &account.CelestialCapsules[w.rng.Intn(n)].Character
	}
	return &account.Chars[w.rng.Intn(len(account.Chars))]
}

func (w *economyTestWrite) slot() *model.Item {
	switch char := w.character(); w.rng.Intn(4) {
	case 0:
		return &w.accounts[w.rng.Intn(len(w.accounts))].Cargo[w.rng.Intn(6)]
	case 1:
		return &char.Equip[w.rng.Intn(4)]
	case 2:
		if char.AlternateCelestial != nil {
			return &char.AlternateCelestial.Face
		}
		fallthrough
	default:
		return &char.Inv[w.rng.Intn(6)]
	}
}

func (w *economyTestWrite) gold() *uint32 {
	if w.rng.Intn(3) == 0 {
		return &w.accounts[w.rng.Intn(len(w.accounts))].CargoGold
	}
	return &w.character().Gold
}

func (w *economyTestWrite) owner() string {
	return strings.ToLower(w.accounts[w.rng.Intn(len(w.accounts))].Name)
}

// step makes one random change. It includes changes that no correct handler
// makes, because the history must explain those too.
func (w *economyTestWrite) step() {
	a, b := w.slot(), w.slot()
	switch w.rng.Intn(13) {
	case 0, 1: // move, equip, store, trade
		*a, *b = *b, *a
	case 2:
		*a = w.newItem()
	case 3:
		*a = model.Item{}
	case 4: // split
		if a.Eff[0] == economyAmountEffect && a.Eff[1] > 1 && b.Index == 0 && a.Index != 2360 {
			w.nextUID++
			*b = *a
			b.UID, b.Eff[1] = economyTestUID(w.nextUID), byte(1+w.rng.Intn(int(a.Eff[1])-1))
			a.Eff[1] -= b.Eff[1]
		}
	case 5: // merge
		if a != b && a.Index == b.Index && a.Eff[0] == economyAmountEffect && b.Eff[0] == economyAmountEffect && a.Index != 2360 {
			moved := min(255-a.Eff[1], b.Eff[1])
			a.Eff[1] += moved
			if b.Eff[1] -= moved; b.Eff[1] == 0 {
				*b = model.Item{}
			}
		}
	case 6: // attributes, quantity, or both
		if a.Index != 0 {
			a.Eff[w.rng.Intn(6)] = byte(w.rng.Intn(256))
		}
	case 7:
		if a.Index != 0 {
			a.Index = uint16(700 + w.rng.Intn(3))
		}
	case 8:
		x, y := w.gold(), w.gold()
		*x, *y = *y, *x
	case 9:
		*w.gold() = uint32(w.rng.Int63n(int64(model.MaxGoldBalance) + 1))
	case 10: // seal, open, or trade a character
		account, other := w.accounts[w.rng.Intn(len(w.accounts))], w.accounts[w.rng.Intn(len(w.accounts))]
		if n := len(account.CelestialCapsules); n > 0 {
			capsule := account.CelestialCapsules[n-1]
			account.CelestialCapsules = account.CelestialCapsules[:n-1]
			other.CelestialCapsules = append(other.CelestialCapsules, capsule)
			break
		}
		slot := &account.Chars[w.rng.Intn(4)]
		account.CelestialCapsules = append(account.CelestialCapsules, model.CelestialCapsule{ID: uint16(w.rng.Intn(100)), Character: *slot})
		*slot = model.Char{}
	case 11:
		if a.Index != 0 {
			w.dropped = append(w.dropped, economyGroundItem{w.owner(), economyItemOf(*a, "")})
			*a = model.Item{}
		}
	case 12:
		if a.Index == 0 {
			*a = w.newItem()
			w.picked = append(w.picked, economyGroundItem{w.owner(), economyItemOf(*a, "")})
		}
	}
}

func TestEconomyEventsExplainEveryRandomWrite(t *testing.T) {
	kinds := map[economyEventKind]int{}
	for seed := int64(1); seed <= 3000; seed++ {
		w := &economyTestWrite{rng: rand.New(rand.NewSource(seed))}
		for i := 0; i < 1+w.rng.Intn(3); i++ {
			account := economyTestAccount(fmt.Sprintf("Player%d", i))
			account.Chars[0].AlternateCelestial = &model.CelestialForm{}
			w.accounts = append(w.accounts, account)
		}
		for range 40 {
			w.step()
		}
		before := make([]*model.Account, len(w.accounts))
		for i, account := range w.accounts {
			before[i] = economyTestClone(account)
		}
		w.picked, w.dropped = nil, nil
		for range w.rng.Intn(12) {
			w.step()
		}
		old, now := economyTestHoldings(t, before...), economyTestHoldings(t, w.accounts...)
		events, err := deriveEconomyEvents(old, now, w.picked, w.dropped)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if err := economyTestReconcile(before, w.accounts, w.picked, w.dropped, events); err != nil {
			t.Fatalf("seed %d: %v\n%s", seed, err, strings.Join(economyTestLines(events), "\n"))
		}
		for _, event := range events {
			kinds[event.Kind]++
		}
		// The adapter reads only the changed rows. The events must be the same.
		economyTestRemoveUnchanged(old, now)
		partial, err := deriveEconomyEvents(old, now, w.picked, w.dropped)
		if err != nil || !reflect.DeepEqual(partial, events) {
			t.Fatalf("seed %d: changed rows give different events (%v)", seed, err)
		}
	}
	for _, kind := range []economyEventKind{economyCreate, economyDestroy, economyQuantity, economySplitOut, economySplitIn,
		economyMergeOut, economyMergeIn, economyTransferOut, economyTransferIn, economyTransformOut, economyTransformIn,
		economyGroundPickup, economyGroundDrop, economyAttributes, economyGold} {
		if kinds[kind] == 0 {
			t.Errorf("the random writes never produced %s", kind)
		}
	}
}

func economyTestRemoveUnchanged(old, now []economyHoldings) {
	type place struct {
		account string
		item    economyItem
	}
	stored := map[place]bool{}
	for _, account := range old {
		for _, item := range account.Items {
			stored[place{account.Account, item}] = true
		}
	}
	same := map[place]bool{}
	for i, account := range now {
		var changed []economyItem
		for _, item := range account.Items {
			if key := (place{account.Account, item}); stored[key] {
				same[key] = true
			} else {
				changed = append(changed, item)
			}
		}
		now[i].Items = changed
	}
	for i, account := range old {
		var changed []economyItem
		for _, item := range account.Items {
			if !same[place{account.Account, item}] {
				changed = append(changed, item)
			}
		}
		old[i].Items = changed
	}
}

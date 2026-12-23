package store

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"wydgo/internal/model"
)

// Economy history (DOCS/server/staff-operations.md, WP8). The functions in this
// file are pure. They compare the holdings of the accounts before and after one
// write and return every item and gold event. postgres_game_events.go stores
// the events in the transaction of that write.

type economyEventKind string

const (
	economyCreate       economyEventKind = "create"
	economyDestroy      economyEventKind = "destroy"
	economyQuantity     economyEventKind = "quantity"
	economySplitOut     economyEventKind = "split_out"
	economySplitIn      economyEventKind = "split_in"
	economyMergeOut     economyEventKind = "merge_out"
	economyMergeIn      economyEventKind = "merge_in"
	economyTransferOut  economyEventKind = "transfer_out"
	economyTransferIn   economyEventKind = "transfer_in"
	economyTransformOut economyEventKind = "transform_out"
	economyTransformIn  economyEventKind = "transform_in"
	economyGroundPickup economyEventKind = "ground_pickup"
	economyGroundDrop   economyEventKind = "ground_drop"
	economyGroundExpiry economyEventKind = "ground_expiry"
	economyGroundLost   economyEventKind = "ground_lost"
	economyAttributes   economyEventKind = "attributes"
	economyGold         economyEventKind = "gold"
)

// economyGround names the ground as the other side of a pickup or a drop.
const economyGround = "ground"

const economyAmountEffect = 61 // EF_AMOUNT

// economyItem is one item instance at one place. It has the same fields as a
// row of item_instances, so the adapter can build it from stored rows.
type economyItem struct {
	UID           string
	Index         uint16
	Effects       [6]byte
	ActivatedUnix int64
	ExpiresUnix   int64
	Location      string
}

// economyHoldings is what one account owns. Gold is the total of all
// characters, sealed characters and Cargo, so an internal move is no change.
type economyHoldings struct {
	Account string
	Gold    uint64
	Items   []economyItem
}

// economyGroundItem links a ground object to the account that moves it.
type economyGroundItem struct {
	Account string
	Item    economyItem
}

// economyEvent is one row of the history. The sum of Delta for an account and
// an item index equals the change of its units. The sum of the gold events
// equals the change of its gold. BalanceAfter is the units of ItemUID, or the
// total gold of the account, after this event.
type economyEvent struct {
	Kind         economyEventKind
	Account      string
	Counterpart  string
	Location     string
	ItemUID      string
	RelatedUID   string
	ItemIndex    uint16
	Effects      [6]byte
	ExpiresUnix  int64
	Delta        int64
	BalanceAfter int64
}

func isEconomyMount(index uint16) bool {
	return model.IsMountEgg(index) || model.IsMount(index)
}

// units returns the quantity of the instance. A mount stores its state in the
// effect bytes, so these bytes never hold an amount.
func (item economyItem) units() int64 {
	if isEconomyMount(item.Index) {
		return 1
	}
	for pair := 0; pair < len(item.Effects); pair += 2 {
		if item.Effects[pair] == economyAmountEffect {
			return max(1, int64(item.Effects[pair+1]))
		}
	}
	return 1
}

// economyAttributesKey is the value of an instance without its identity, place
// and quantity. Two stacks can exchange units only if their keys are equal.
type economyAttributesKey struct {
	index              uint16
	effects            [6]byte
	activated, expires int64
}

func (item economyItem) attributes() economyAttributesKey {
	key := economyAttributesKey{index: item.Index, activated: item.ActivatedUnix, expires: item.ExpiresUnix}
	if model.IsMount(item.Index) {
		// HP, food and hunting progress change during normal play. Only the
		// level and the remaining lives change the value of the mount.
		key.effects[2], key.effects[3] = item.Effects[2], item.Effects[3]
		return key
	}
	pairs := make([][2]byte, 0, 3)
	for pair := 0; pair < len(item.Effects); pair += 2 {
		value := [2]byte{item.Effects[pair], item.Effects[pair+1]}
		if value != [2]byte{} && (value[0] != economyAmountEffect || isEconomyMount(item.Index)) {
			pairs = append(pairs, value)
		}
	}
	// The pair order has no meaning. stackSignature in the game ignores it too.
	slices.SortFunc(pairs, func(a, b [2]byte) int { return slices.Compare(a[:], b[:]) })
	for i, pair := range pairs {
		key.effects[i*2], key.effects[i*2+1] = pair[0], pair[1]
	}
	return key
}

// economyHoldingsOf reads a complete account: every character, its equipment,
// inventory and other celestial form, every sealed character, and Cargo.
func economyHoldingsOf(acc *model.Account) (economyHoldings, error) {
	if acc == nil || acc.Name == "" {
		return economyHoldings{}, errors.New("store: economy history requires an account")
	}
	holdings := economyHoldings{Account: strings.ToLower(acc.Name), Gold: accountGold(acc)}
	for ref := range accountItemRefs(acc) {
		if ref.item.Index == 0 {
			return economyHoldings{}, fmt.Errorf("store: account %q empty %s has identity/expiry", acc.Name, ref.location)
		}
		holdings.Items = append(holdings.Items, economyItemOf(*ref.item, ref.location))
	}
	return holdings, nil
}

// accountGold is the gold of all characters, sealed characters and Cargo.
func accountGold(acc *model.Account) uint64 {
	gold := uint64(acc.CargoGold)
	for i := range acc.Chars {
		gold += uint64(acc.Chars[i].Gold)
	}
	for i := range acc.CelestialCapsules {
		gold += uint64(acc.CelestialCapsules[i].Character.Gold)
	}
	return gold
}

func economyItemOf(item model.Item, location string) economyItem {
	return economyItem{UID: item.UID, Index: item.Index, Effects: item.Eff,
		ActivatedUnix: item.ActivatedUnix, ExpiresUnix: item.ExpiresUnix, Location: location}
}

type economyPlace struct {
	account string
	item    economyItem
}

type economyPlaces map[string]economyPlace

func (places economyPlaces) add(account string, item economyItem) error {
	uid, err := model.NormalizeItemUID(item.UID)
	if err != nil || uid == "" || uid != item.UID || item.Index == 0 {
		return fmt.Errorf("store: economy history: account %q %s has no canonical item identity", account, item.Location)
	}
	if other, exists := places[uid]; exists {
		return fmt.Errorf("store: economy history: duplicate UID %s at %s/%s and %s/%s",
			uid, other.account, other.item.Location, account, item.Location)
	}
	places[uid] = economyPlace{account, item}
	return nil
}

func indexEconomyHoldings(holdings []economyHoldings) (economyPlaces, map[string]uint64, error) {
	places, gold := make(economyPlaces), make(map[string]uint64, len(holdings))
	for _, account := range holdings {
		if _, repeated := gold[account.Account]; repeated || account.Account == "" {
			return nil, nil, fmt.Errorf("store: economy history: missing or repeated account %q", account.Account)
		}
		gold[account.Account] = account.Gold
		for _, item := range account.Items {
			if err := places.add(account.Account, item); err != nil {
				return nil, nil, err
			}
		}
	}
	return places, gold, nil
}

// economyFlow is the quantity that one instance gained or lost in the write.
type economyFlow struct {
	place   economyPlace
	key     economyAttributesKey
	amount  int64 // not explained yet
	balance int64
	partial bool // the instance exists before and after the write
}

type economyDerivation struct {
	events []economyEvent
}

func (d *economyDerivation) item(kind economyEventKind, place economyPlace, delta, balance int64, counterpart, related string) {
	d.events = append(d.events, economyEvent{Kind: kind, Account: place.account, Counterpart: counterpart,
		Location: place.item.Location, ItemUID: place.item.UID, RelatedUID: related, ItemIndex: place.item.Index,
		Effects: place.item.Effects, ExpiresUnix: place.item.ExpiresUnix, Delta: delta, BalanceAfter: balance})
}

// deriveEconomyEvents compares the holdings of every account of one write.
//
// before and after must cover the same accounts. An account that is only in
// after is new. Items that did not change can be absent from both sides.
// picked lists the ground objects that the write consumes. dropped lists the
// objects that it puts on the ground. The accounts cannot show these two.
//
// The result has a fixed order and never hides a change: a gain that no other
// instance explains is a create or a quantity event.
func deriveEconomyEvents(before, after []economyHoldings, picked, dropped []economyGroundItem) ([]economyEvent, error) {
	old, oldGold, err := indexEconomyHoldings(before)
	if err != nil {
		return nil, err
	}
	now, nowGold, err := indexEconomyHoldings(after)
	if err != nil {
		return nil, err
	}
	for account := range oldGold {
		if _, exists := nowGold[account]; !exists {
			return nil, fmt.Errorf("store: economy history: account %q has no final state", account)
		}
	}

	var d economyDerivation
	// A picked object first enters the account whole. A dropped object leaves
	// the account last. The steps between them then see one closed system.
	for _, ground := range picked {
		if _, exists := nowGold[ground.Account]; !exists {
			return nil, fmt.Errorf("store: economy history: pickup by unknown account %q", ground.Account)
		}
		ground.Item.Location = economyGround
		if err := old.add(ground.Account, ground.Item); err != nil {
			return nil, err
		}
		units := ground.Item.units()
		d.item(economyGroundPickup, old[ground.Item.UID], units, units, economyGround, "")
	}
	for _, ground := range dropped {
		if _, exists := nowGold[ground.Account]; !exists {
			return nil, fmt.Errorf("store: economy history: drop by unknown account %q", ground.Account)
		}
		ground.Item.Location = economyGround
		if err := now.add(ground.Account, ground.Item); err != nil {
			return nil, err
		}
	}

	d.compareItems(old, now)
	for _, ground := range dropped {
		d.item(economyGroundDrop, now[ground.Item.UID], -ground.Item.units(), 0, economyGround, "")
	}
	d.compareGold(oldGold, nowGold)
	return d.events, nil
}

func (d *economyDerivation) compareItems(old, now economyPlaces) {
	uids := make([]string, 0, len(old)+len(now))
	for uid := range old {
		uids = append(uids, uid)
	}
	for uid := range now {
		if _, exists := old[uid]; !exists {
			uids = append(uids, uid)
		}
	}
	slices.Sort(uids)

	var sources, targets []*economyFlow
	for _, uid := range uids {
		was, existed := old[uid]
		is, exists := now[uid]
		switch {
		case !exists:
			units := was.item.units()
			sources = append(sources, &economyFlow{place: was, key: was.item.attributes(), amount: units, balance: units})
			continue
		case !existed:
			targets = append(targets, &economyFlow{place: is, key: is.item.attributes(), amount: is.item.units()})
			continue
		}
		wasUnits, isUnits := was.item.units(), is.item.units()
		if was.account != is.account {
			d.item(economyTransferOut, was, -wasUnits, 0, is.account, "")
			received := economyPlace{is.account, was.item}
			received.item.Location = is.item.Location
			d.item(economyTransferIn, received, wasUnits, wasUnits, was.account, "")
			was = received
		}
		if was.item.Index != is.item.Index {
			d.item(economyTransformOut, was, -wasUnits, 0, "", "")
			d.item(economyTransformIn, is, isUnits, isUnits, "", "")
			continue
		}
		wasKey, isKey := was.item.attributes(), is.item.attributes()
		if wasKey != isKey {
			d.item(economyAttributes, is, 0, wasUnits, "", "")
		}
		if change := isUnits - wasUnits; change < 0 {
			sources = append(sources, &economyFlow{place: is, key: wasKey, amount: -change, balance: wasUnits, partial: true})
		} else if change > 0 {
			targets = append(targets, &economyFlow{place: is, key: isKey, amount: change, balance: wasUnits, partial: true})
		}
	}

	// A new stack is a split only if its source still exists. A full
	// replacement of one identity by another stays a destroy and a create.
	d.match(sources, targets, true, false, economySplitOut, economySplitIn)
	d.match(sources, targets, false, true, economyMergeOut, economyMergeIn)
	d.match(sources, targets, true, true, economyMergeOut, economyMergeIn)
	for _, flow := range sources {
		if flow.amount > 0 {
			kind := economyDestroy
			if flow.partial {
				kind = economyQuantity
			}
			d.item(kind, flow.place, -flow.amount, flow.balance-flow.amount, "", "")
		}
	}
	for _, flow := range targets {
		if flow.amount > 0 {
			kind := economyCreate
			if flow.partial {
				kind = economyQuantity
			}
			d.item(kind, flow.place, flow.amount, flow.balance+flow.amount, "", "")
		}
	}
}

// match moves units from sources to targets with equal attributes. It uses the
// same account first, then another account of the write.
func (d *economyDerivation) match(sources, targets []*economyFlow, partialSource, partialTarget bool, out, in economyEventKind) {
	byKey := make(map[economyAttributesKey][]*economyFlow)
	for _, source := range sources {
		if source.partial == partialSource && source.amount > 0 {
			byKey[source.key] = append(byKey[source.key], source)
		}
	}
	for _, sameAccount := range []bool{true, false} {
		for _, target := range targets {
			if target.partial != partialTarget {
				continue
			}
			for _, source := range byKey[target.key] {
				amount := min(source.amount, target.amount)
				if amount == 0 || (source.place.account == target.place.account) != sameAccount {
					continue
				}
				source.amount, source.balance = source.amount-amount, source.balance-amount
				target.amount, target.balance = target.amount-amount, target.balance+amount
				sender, receiver := "", ""
				if !sameAccount {
					sender, receiver = source.place.account, target.place.account
				}
				d.item(out, source.place, -amount, source.balance, receiver, target.place.item.UID)
				d.item(in, target.place, amount, target.balance, sender, source.place.item.UID)
			}
		}
	}
}

func (d *economyDerivation) compareGold(old, now map[string]uint64) {
	var changed []string
	for account, gold := range now {
		if gold != old[account] {
			changed = append(changed, account)
		}
	}
	slices.Sort(changed)
	delta := func(account string) int64 { return int64(now[account]) - int64(old[account]) }
	for i, account := range changed {
		event := economyEvent{Kind: economyGold, Account: account, Delta: delta(account), BalanceAfter: int64(now[account])}
		// Name the other account only when the direction leaves no doubt.
		if len(changed) == 2 && (delta(changed[0]) < 0) != (delta(changed[1]) < 0) {
			event.Counterpart = changed[1-i]
		}
		d.events = append(d.events, event)
	}
}

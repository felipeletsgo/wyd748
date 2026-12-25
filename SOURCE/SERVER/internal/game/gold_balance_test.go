package game

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestGoldBalanceNeverWraps(t *testing.T) {
	if maxCharacterGold != 4_000_000_000 {
		t.Fatalf("limit %d", maxCharacterGold)
	}
	values := []uint32{0, 1, 99, 100, 200, math.MaxInt32, math.MaxInt32 + 1, maxCharacterGold - 1, maxCharacterGold, maxCharacterGold + 1, math.MaxUint32}
	for _, balance := range values {
		for _, amount := range values {
			want := max(0, int64(balance)-int64(amount))
			if got := goldAfterCost(balance, amount); int64(got) != want {
				t.Errorf("%d - %d = %d, want %d", balance, amount, got, want)
			}
			// An invalid stored balance above the limit does not grow or shrink.
			want = max(int64(balance), min(int64(balance)+int64(amount), int64(maxCharacterGold)))
			if got := goldAfterCredit(balance, amount); int64(got) != want {
				t.Errorf("%d + %d = %d, want %d", balance, amount, got, want)
			}
			if got := goldAfterCredit(balance, goldReward(balance, amount)); int64(got) != want || goldReward(balance, amount) != got-balance {
				t.Errorf("reward %d + %d = %d, want %d", balance, amount, got, want)
			}
		}
	}
}

// Only the checked functions change a stored balance. A direct operation could
// wrap uint32 when a new feature forgets its balance check.
func TestGoldChangesUseTheCheckedFunctions(t *testing.T) {
	direct := regexp.MustCompile(`\b\w*(Gold|gold)\s*[-+]=|\.(Cargo)?Gold\s*[-+]\s*[\w(]|\.(Cargo)?Gold\)\s*[-+]\s*uint64|(?i:char)\S*\.Gold = uint32\(`)
	limit := regexp.MustCompile(`maxCharacterGold\s*-\s*[\w.\[\]]+`)
	checked := 0
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") || file == "gold_balance.go" {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for number, line := range strings.Split(string(raw), "\n") {
			checked += strings.Count(line, "goldAfterCost(") + strings.Count(line, "goldAfterCredit(")
			if direct.MatchString(limit.ReplaceAllString(line, "")) {
				t.Errorf("%s:%d changes gold without a check: %s", file, number+1, strings.TrimSpace(line))
			}
		}
	}
	if checked < 53 {
		t.Fatalf("found %d checked changes", checked)
	}
}

// Trade gold above the signed 32-bit limit is a valid offer.
func TestTradeAcceptsGoldAboveTheSignedLimit(t *testing.T) {
	ch := &model.Char{Gold: maxCharacterGold}
	for _, tc := range []struct {
		amount uint32
		valid  bool
	}{{math.MaxInt32, true}, {math.MaxInt32 + 1, true}, {maxCharacterGold, true}, {maxCharacterGold + 1, false}, {math.MaxUint32, false}} {
		pkt := tradePacket(2, ch)
		binary.LittleEndian.PutUint32(pkt[148:152], tc.amount)
		req, err := parseTradeRequest(pkt, ch)
		if (err == nil) != tc.valid || tc.valid && req.Gold != tc.amount {
			t.Errorf("offer %d: gold %d error %v", tc.amount, req.Gold, err)
		}
	}
	if got, ok := tradeGold(maxCharacterGold, maxCharacterGold, 0); !ok || got != 0 {
		t.Fatalf("complete payment leaves %d, %t", got, ok)
	}
	if got, ok := tradeGold(0, 0, maxCharacterGold); !ok || got != maxCharacterGold {
		t.Fatalf("complete receipt gives %d, %t", got, ok)
	}
	if got, ok := tradeGold(100, 200, 0); ok || got != 100 {
		t.Fatalf("payment above the balance gives %d, %t", got, ok)
	}
}

func huntressWithMaximumTrade(t *testing.T) *model.Char {
	t.Helper()
	ch := &model.Char{Class: 3, LearnedSkill: 1<<9 | 1<<11}
	ch.Score = testScore(model.Score{})
	ch.Score.Mastery[2] = 255
	if got := passiveMerchantPurchasePrice(ch, 100000); got != 74000 {
		t.Fatalf("maximum discount gives %d", got)
	}
	return ch
}

// No item can cost less than the gold it gives on use or on sale, for any
// character, item and amount. The loop does not depend on the current shops.
func TestPurchaseNeverCostsLessThanItsGold(t *testing.T) {
	w := shopPriceWorld(t)
	huntress := huntressWithMaximumTrade(t)
	bars := map[uint16]uint64{4026: 1e6, 4027: 5e6, 4028: 1e7, 4029: 5e7, 4010: 1e8, 4011: 1e9}
	goldItems := 0
	for id := range w.items {
		if id == 0 {
			continue
		}
		for _, amount := range []byte{0, 1, 3, 255} {
			item, units := model.Item{Index: id}, uint64(1)
			if amount > 0 {
				if !w.isStackableItem(id) && w.itemGoldValue(item) == 0 {
					break
				}
				// One use spends one unit of any amount.
				item.Eff, units = [6]byte{effectAmount, amount}, uint64(amount)
			}
			buy := w.merchantPurchasePrice(huntress, item)
			_, sale, _, valid := w.inventorySaleQuote(huntress, item, 0, false)
			if !valid || sale > buy {
				t.Errorf("%d x%d costs %d and sells for %d", id, amount, buy, sale)
			}
			if gold := uint64(w.itemGoldValue(item)) * units; gold > 0 {
				goldItems++
				if buy < gold {
					t.Errorf("%d x%d costs %d and gives %d gold", id, amount, buy, gold)
				}
			}
			if want, bar := bars[id]; bar && buy != want*units {
				t.Errorf("bar %d x%d costs %d, want %d", id, amount, buy, want*units)
			}
		}
	}
	if goldItems < len(bars)*4 {
		t.Fatalf("checked %d gold items", goldItems)
	}
	// Eye Wax has no catalog price and gives 50 million gold.
	if got := w.merchantPurchasePrice(huntress, model.Item{Index: 481}); got != 50_000_000 {
		t.Fatalf("Eye Wax costs %d", got)
	}
	if got := w.merchantPurchasePrice(huntress, model.Item{Index: 419}); got != 355200 {
		t.Fatalf("scrap costs %d, the discount must remain", got)
	}
}

// The displayed and the charged price of a bar are equal and have no discount.
func TestHuntressPaysTheFullPriceOfASilverBar(t *testing.T) {
	const price = 1_000_000_000
	w, st, p, shop := cityEconomyFixture(t, model.ItemDef{Index: 4011, Price: price})
	_, w.volatiles = fairyDustCatalog(t)
	huntress := huntressWithMaximumTrade(t)
	p.Char.Class, p.Char.LearnedSkill, p.Char.Score = huntress.Class, huntress.LearnedSkill, huntress.Score
	p.Char.Gold, p.shopGeneration = price-1, 1
	w.guilds.Wars.Cities.Territories[0].Owner = 0 // No city tax.
	q, list := w.buildShopQuote(p, shop, shop.Def.Vende, wire.ShopNormal, wire.ShopList(shop.Def.Vende, 0, wire.ShopNormal))
	p.shopQuote = q
	shown := binary.LittleEndian.Uint32(list[244:])
	if shown != price {
		t.Fatalf("the shop shows %d", shown)
	}
	w.onQuotedBuy(p.Session, fixtureBuy(shop.ID, shop.Def.Vende[0], shown))
	packet, ok := p.Session.DequeuePacketForTest()
	want := wire.MessagePanel(w.msg("_NN_Not_Enough_Money"))
	if !ok || !wire.Decrypt(packet) || !bytes.Equal(packet[12:], want[12:]) || p.Char.Gold != price-1 || p.Char.Inv[0].Index != 0 || st.gameSaves != 0 {
		t.Fatalf("gold %d item %d saves %d", p.Char.Gold, p.Char.Inv[0].Index, st.gameSaves)
	}
	p.Char.Gold = maxCharacterGold
	q, list = w.buildShopQuote(p, shop, shop.Def.Vende, wire.ShopNormal, wire.ShopList(shop.Def.Vende, 0, wire.ShopNormal))
	p.shopQuote = q
	w.onQuotedBuy(p.Session, fixtureBuy(shop.ID, shop.Def.Vende[0], binary.LittleEndian.Uint32(list[244:])))
	if p.Char.Gold != maxCharacterGold-price || p.Char.Inv[0].Index != 4011 {
		t.Fatalf("the purchase leaves %d gold and item %d", p.Char.Gold, p.Char.Inv[0].Index)
	}
	if gold := w.itemGoldValue(p.Char.Inv[0]); p.Char.Gold+gold != maxCharacterGold {
		t.Fatalf("the bar gives %d gold", gold)
	}
}

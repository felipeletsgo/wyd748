package game

import (
	"encoding/binary"
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/lang"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func remA2GambleCapacityOracle(gold, bet, jackpot uint32) int {
	if gold < bet {
		return 0
	}
	baseGold := uint64(gold - bet)
	maxItems := 0
	for a := 0; a < gambleReelLength; a++ {
		for b := 0; b < gambleReelLength; b++ {
			for c := 0; c < gambleReelLength; c++ {
				result := gambleResults([3]byte{byte(a), byte(b), byte(c)})
				prize := gamblePrize(bet, result)
				if result[1] == 14 {
					prize += uint64(jackpot)
				}
				if prize > math.MaxInt32 {
					prize = math.MaxInt32
				}
				_, items := gamblePayoutItems(baseGold + prize)
				if len(items) > maxItems {
					maxItems = len(items)
				}
			}
		}
	}
	return maxItems
}

func remA2GambleRequest(p *Player, kind, bet uint32) []byte {
	pkt := gambleBetPacket(kind, bet)
	binary.LittleEndian.PutUint16(pkt[6:8], p.ID)
	return pkt
}

func remA2UseNPCPacket(p *Player, npcID uint16) []byte {
	pkt := useNPCPacket(npcID)
	binary.LittleEndian.PutUint16(pkt[6:8], p.ID)
	return pkt
}

func remA2FillCarryLeavingFree(ch *model.Char, freeSlots int) {
	for slot := 0; slot < model.PlayerCarrySlots; slot++ {
		if slot < model.PlayerCarrySlots-freeSlots {
			ch.Inv[slot] = model.Item{Index: 4011}
		} else {
			ch.Inv[slot] = model.Item{}
		}
	}
}

func remA2RegisterKing(w *World, p *Player, id uint16, name string, merchant byte) *Mob {
	if w.mobsByID == nil {
		w.mobsByID = make(map[uint16]*Mob)
	}
	if w.mobCells == nil {
		w.mobCells = make(map[uint32]map[uint16]*Mob)
	}
	if w.mobCell == nil {
		w.mobCell = make(map[uint16]uint32)
	}
	king := &Mob{
		ID: id, X: p.X, Y: p.Y,
		Def: &model.NPCDef{
			Name:  name,
			Tipo:  model.TipoNPC,
			Score: &model.Score{Merchant: uint32(merchant)},
		},
	}
	w.registerMobSpatial(king)
	settleWrites(w)
	p.show(king.ID)
	return king
}

// TestRemA2GambleCapacityOracleMatchesDenominationCliffs verifies ECON-13
// precomputed multiplier groups against an independent brute-force reel oracle
// across 100M and 1B denomination cliffs, including zero per-play allocations.
func TestRemA2GambleCapacityOracleMatchesDenominationCliffs(t *testing.T) {
	cases := []struct {
		name      string
		gold      uint32
		bet       uint32
		jackpot   uint32
		wantExact int // -1 means verify exact equality with oracle only
	}{
		{"limit-17k-tie-cliff", maxCharacterGold, 17_000, 0, -1},
		{"intermediate-1000x-beats-jackpot-and-1500x", maxCharacterGold, 1_000_000, 1_800_000_000, 13},
		{"below-six-billion-peak", maxCharacterGold, 500_000, 1_800_000_000, 14},
		{"six-billion-cliff-drop", maxCharacterGold, 500_000, 1_851_000_000, 11},
		{"max-jackpot-ceiling-stake", maxCharacterGold, 491_000, gambleJackpotMax, 11},
		{"below-limit-exact-minus-one", 3_263_990_999, 491_000, 0, 0},
		{"at-limit-exact-1500x-boundary", 3_263_991_000, 491_000, 0, 4},
		{"uncommon-nonround-stake-near-limit", 3_999_123_456, 333_000, 1_000_000_000, -1},
		{"high-gold-small-stake-high-jackpot", 3_999_999_000, 1_000, gambleJackpotMax, -1},
		{"mid-gold-mid-stake-low-jackpot", 1_512_345_678, 777_000, 444_444_444, -1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			oracle := remA2GambleCapacityOracle(tc.gold, tc.bet, tc.jackpot)
			got := gambleMaxRequiredSlots(tc.gold, tc.bet, tc.jackpot)
			if got != oracle {
				t.Fatalf("gambleMaxRequiredSlots(%d, %d, %d)=%d, independent oracle=%d",
					tc.gold, tc.bet, tc.jackpot, got, oracle)
			}
			if tc.wantExact >= 0 && got != tc.wantExact {
				t.Fatalf("gambleMaxRequiredSlots(%d, %d, %d)=%d, want %d",
					tc.gold, tc.bet, tc.jackpot, got, tc.wantExact)
			}
		})
	}

	ch := &model.Char{Gold: maxCharacterGold}
	var sinkSlots int
	var sinkOK bool
	allocsSlots := testing.AllocsPerRun(50, func() {
		sinkSlots = gambleMaxRequiredSlots(maxCharacterGold, 1_000_000, 1_800_000_000)
	})
	allocsValidate := testing.AllocsPerRun(50, func() {
		_, sinkOK = validateGambleAdmission(ch, 1, 491_000, gambleJackpotMax)
	})
	if allocsSlots != 0 || allocsValidate != 0 || sinkSlots != 13 || !sinkOK {
		t.Fatalf("expected zero allocations on Gamble capacity checks: slotsAllocs=%v validateAllocs=%v slots=%d ok=%t",
			allocsSlots, allocsValidate, sinkSlots, sinkOK)
	}
}

// TestRemA2GamblePreDrawCapacityAndAtomicSettlementBothPaths verifies ECON-13
// across both direct and queued paths, both bet kinds, active trades, and a
// denomination cliff where an intermediate 1000x win requires 13 bars while
// the larger jackpot win requires only 6 bars.
func TestRemA2GamblePreDrawCapacityAndAtomicSettlementBothPaths(t *testing.T) {
	lossStops := findGambleStops(t, func(r [5]byte) bool { return gamblePrize(gambleMinBet, r) == 0 })
	jackpotStops := findGambleStops(t, func(r [5]byte) bool { return r[1] == 14 })
	thousandXStops := findGambleStops(t, func(r [5]byte) bool {
		return r[1] != 14 && gamblePrize(gambleMinBet, r) == 1_000_000
	})

	const (
		cliffGold    = maxCharacterGold
		cliffBet     = uint32(1_000_000)
		cliffJackpot = uint32(1_800_000_000)
		cliffPool    = uint64(500_000)
		needSlots    = 13
	)

	for _, queued := range []bool{false, true} {
		for _, kind := range []uint32{1, 2} {
			for _, rigged := range []struct {
				name  string
				stops [3]byte
			}{
				{"loss-outcome-rigged", lossStops},
				{"smaller-bar-jackpot-rigged", jackpotStops},
			} {
				name := fmt.Sprintf("reject/queued-%t/kind-%d/%s", queued, kind, rigged.name)
				t.Run(name, func(t *testing.T) {
					var (
						w        *World
						p        *Player
						peer     *Player
						directSt *gambleStore
						base     *criticalTestStore
						q        *criticalPersistence
						rng      *gambleSequenceRNG
					)
					if queued {
						w, p, _, base, q, rng, _ = criticalGambleFixture(t, rigged.stops)
						peer = criticalTinyTradePeer(t, w, p)
					} else {
						w, p, directSt = gambleHandlerWorld(t, rigged.stops)
						rng = w.rng.(*gambleSequenceRNG)
						peer, _ = networkedTestPlayer(2, "TradePeer", p.X, p.Y)
						w.players[peer.Session] = peer
						claimPlayers(w)
						w.playersByID[peer.ID] = peer
						p.Trade = &TradeState{OpponentID: peer.ID, Gold: 10, ExpiresAt: time.Now().Add(time.Minute)}
						peer.Trade = &TradeState{OpponentID: p.ID, Gold: 20, ExpiresAt: time.Now().Add(time.Minute)}
					}
					p.Char.Gold = cliffGold
					w.gambleJackpot = cliffJackpot
					w.gamblePool = cliffPool
					remA2FillCarryLeavingFree(p.Char, needSlots-1)

					before := accountStateSnapshot(p.Account)
					trade, peerTrade := p.Trade, peer.Trade
					w.onDoJackpotBet(p.Session, remA2GambleRequest(p, kind, cliffBet))

					if rng.next != 0 {
						t.Fatalf("insufficient capacity consumed %d RNG draws, want 0", rng.next)
					}
					if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) ||
						w.gambleJackpot != cliffJackpot || w.gamblePool != cliffPool ||
						p.Trade != trade || peer.Trade != peerTrade {
						t.Fatal("pre-draw capacity rejection mutated account, pools or trade")
					}
					if queued {
						if len(base.entered) != 0 || len(q.pending) != 0 || w.criticalInstanceReserved() {
							t.Fatal("pre-draw capacity rejection admitted a critical write or held reservation")
						}
					} else if directSt.saves != 0 {
						t.Fatalf("direct pre-draw rejection persisted %d times", directSt.saves)
					}
					assertCriticalPickupPacket(t, p, wire.FieldActionRejection(
						"Free more inventory slots before playing Gamble.", wire.RejectedGamble))
					if p.Session.QueuedPacketsForTest() != 0 || peer.Session.QueuedPacketsForTest() != 0 {
						t.Fatal("unexpected extra packets after pre-draw capacity rejection")
					}
				})
			}

			if queued {
				t.Run(fmt.Sprintf("direct-queueGamble-fails-closed/kind-%d", kind), func(t *testing.T) {
					w, p, _, base, q, rng, _ := criticalGambleFixture(t, lossStops)
					peer := criticalTinyTradePeer(t, w, p)
					p.Char.Gold, w.gambleJackpot, w.gamblePool = cliffGold, cliffJackpot, cliffPool
					remA2FillCarryLeavingFree(p.Char, needSlots-1)
					before := accountStateSnapshot(p.Account)
					if err := w.queueGamble(p, kind, cliffBet); err == nil {
						t.Fatal("direct queueGamble admitted insufficient capacity")
					}
					if rng.next != 0 || len(base.entered) != 0 || len(q.pending) != 0 ||
						w.criticalInstanceReserved() || !reflect.DeepEqual(accountStateSnapshot(p.Account), before) ||
						p.Trade == nil || peer.Trade == nil || p.Session.QueuedPacketsForTest() != 0 {
						t.Fatal("direct queueGamble rejection mutated state, consumed RNG or published")
					}
				})
			}

			t.Run(fmt.Sprintf("admit-exact-boundary/queued-%t/kind-%d", queued, kind), func(t *testing.T) {
				var (
					w        *World
					p        *Player
					directSt *gambleStore
					base     *criticalTestStore
					q        *criticalPersistence
					release  func()
				)
				if queued {
					w, p, _, base, q, _, release = criticalGambleFixture(t, thousandXStops)
				} else {
					w, p, directSt = gambleHandlerWorld(t, thousandXStops)
				}
				p.Char.Gold, w.gambleJackpot, w.gamblePool = cliffGold, cliffJackpot, cliffPool
				remA2FillCarryLeavingFree(p.Char, needSlots)

				w.onDoJackpotBet(p.Session, remA2GambleRequest(p, kind, cliffBet))
				settleWrites(w)
				if queued {
					awaitCriticalWrite(t, base.entered)
					release()
					w.applyCriticalCompletion(awaitCriticalResult(t, q))
				} else if directSt.saves != 1 {
					t.Fatalf("direct settlement saves=%d, want 1", directSt.saves)
				}

				const wantPrize = uint32(1_000_000_000)
				wantGold, wantItems := gamblePayoutItems(uint64(cliffGold-cliffBet) + uint64(wantPrize))
				if len(wantItems) != needSlots {
					t.Fatalf("1000x cliff payout produced %d items, want %d", len(wantItems), needSlots)
				}
				if p.Char.Gold != wantGold || w.gambleJackpot != cliffJackpot {
					t.Fatalf("settled state gold=%d jackpot=%d, want gold=%d jackpot=%d",
						p.Char.Gold, w.gambleJackpot, wantGold, cliffJackpot)
				}
				var count1B, count100M int
				for slot := model.PlayerCarrySlots - needSlots; slot < model.PlayerCarrySlots; slot++ {
					switch p.Char.Inv[slot].Index {
					case gambleSilver1B:
						count1B++
					case gambleSilver100M:
						count100M++
					}
				}
				if count1B != 4 || count100M != 9 {
					t.Fatalf("settled 13-bar payout got %d x 1B and %d x 100M, want 4 x 1B and 9 x 100M",
						count1B, count100M)
				}
				assertCriticalPickupPacket(t, p, wire.ResultGamble(
					p.ID, gambleResults(thousandXStops), thousandXStops, int32(wantPrize), cliffJackpot))
				assertCriticalPickupPacket(t, p, wire.UpdateCarry(p.ID, p.Char.Inv[:], p.Char.Gold))
				assertCriticalPickupPacket(t, p, wire.UpdateEtc(p.ID, *p.Char))
			})
		}
	}
}

// TestRemA2GambleJackpotCeilingAdmissionAndLocalizedLimit verifies ECON-14:
// exact 64-bit admission ceiling, EN/PT limit reporting before drawing, and
// unclamped jackpot award resetting only after durable commit.
func TestRemA2GambleJackpotCeilingAdmissionAndLocalizedLimit(t *testing.T) {
	ceilingCases := []struct {
		jackpot uint32
		wantMax uint32
	}{
		{0, gambleMaxBet},
		{1_847_483_647, gambleMaxBet},
		{1_847_483_648, 999_000},
		{gambleJackpotMax, 491_000},
	}
	for _, tc := range ceilingCases {
		if got := gambleMaxBetForJackpot(tc.jackpot); got != tc.wantMax {
			t.Fatalf("gambleMaxBetForJackpot(%d)=%d, want %d", tc.jackpot, got, tc.wantMax)
		}
	}

	jackpotStops := findGambleStops(t, func(r [5]byte) bool { return r[1] == 14 })

	for _, queued := range []bool{false, true} {
		for _, tc := range []struct {
			name string
			lang lang.Language
			want string
		}{
			{"en", lang.English, "Maximum Gamble bet for the current jackpot is 491000 gold."},
			{"pt", lang.Portuguese, lang.Encode("Aposta máxima do Gamble para o jackpot atual é 491000 de gold.")},
		} {
			t.Run(fmt.Sprintf("reject-492k/queued-%t/%s", queued, tc.name), func(t *testing.T) {
				var (
					w        *World
					p        *Player
					directSt *gambleStore
					base     *criticalTestStore
					q        *criticalPersistence
					rng      *gambleSequenceRNG
				)
				if queued {
					w, p, _, base, q, rng, _ = criticalGambleFixture(t, jackpotStops)
				} else {
					w, p, directSt = gambleHandlerWorld(t, jackpotStops)
					rng = w.rng.(*gambleSequenceRNG)
				}
				w.language = tc.lang
				p.Char.Gold = maxCharacterGold
				w.gambleJackpot = gambleJackpotMax
				w.gamblePool = 500_000
				before := accountStateSnapshot(p.Account)

				w.onDoJackpotBet(p.Session, remA2GambleRequest(p, 1, 492_000))

				if rng.next != 0 {
					t.Fatalf("ceiling rejection consumed %d RNG values, want 0", rng.next)
				}
				if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) ||
					w.gambleJackpot != gambleJackpotMax || w.gamblePool != 500_000 {
					t.Fatal("ceiling rejection mutated account or pools")
				}
				if queued {
					if len(base.entered) != 0 || len(q.pending) != 0 || w.criticalInstanceReserved() {
						t.Fatal("ceiling rejection admitted a critical write")
					}
					if err := w.queueGamble(p, 2, 492_000); err == nil || rng.next != 0 {
						t.Fatalf("direct queueGamble failed to reject 492000: err=%v rng=%d", err, rng.next)
					}
				} else if directSt.saves != 0 {
					t.Fatalf("direct ceiling rejection saved %d times", directSt.saves)
				}
				assertCriticalPickupPacket(t, p, wire.FieldActionRejection(tc.want, wire.RejectedGamble))
				if p.Session.QueuedPacketsForTest() != 0 {
					t.Fatal("unexpected extra packets after ceiling rejection")
				}
			})
		}
	}

	const eligibleBet = uint32(491_000)
	const wantFullPrize = uint32(gambleJackpotMax + 300*eligibleBet) // 2,147,300,000 <= MaxInt32

	for _, kind := range []uint32{1, 2} {
		t.Run(fmt.Sprintf("admit-491k-commit-and-reject/kind-%d", kind), func(t *testing.T) {
			w, p, _, base, q, _, release := criticalGambleFixture(t, jackpotStops)
			p.Char.Gold = maxCharacterGold
			w.gambleJackpot = gambleJackpotMax
			w.gamblePool = gamblePoolMax
			before := accountStateSnapshot(p.Account)

			w.onDoJackpotBet(p.Session, remA2GambleRequest(p, kind, eligibleBet))
			proposal := awaitCriticalWrite(t, base.entered)
			if proposal.instances == nil || proposal.instances.GambleJackpot != 0 {
				t.Fatal("queued jackpot proposal did not prepare post-win jackpot reset")
			}
			// Before commit completes, live jackpot and account must remain unchanged.
			if w.gambleJackpot != gambleJackpotMax || !reflect.DeepEqual(accountStateSnapshot(p.Account), before) {
				t.Fatal("jackpot or account mutated before durable commit")
			}
			release()
			w.applyCriticalCompletion(awaitCriticalResult(t, q))

			wantGold, _ := gamblePayoutItems(uint64(maxCharacterGold-eligibleBet) + uint64(wantFullPrize))
			if w.gambleJackpot != 0 || p.Char.Gold != wantGold {
				t.Fatalf("committed 491k jackpot got gold=%d jackpot=%d, want gold=%d jackpot=0",
					p.Char.Gold, w.gambleJackpot, wantGold)
			}
			assertCriticalPickupPacket(t, p, wire.ResultGamble(
				p.ID, gambleResults(jackpotStops), jackpotStops, int32(wantFullPrize), 0))
			assertCriticalPickupPacket(t, p, wire.UpdateCarry(p.ID, p.Char.Inv[:], p.Char.Gold))
			assertCriticalPickupPacket(t, p, wire.UpdateEtc(p.ID, *p.Char))
		})
	}

	t.Run("certified-rejection-preserves-jackpot-at-491k", func(t *testing.T) {
		w, p, _, base, q, _, release := criticalGambleFixture(t, jackpotStops)
		p.Char.Gold = maxCharacterGold
		w.gambleJackpot = gambleJackpotMax
		w.gamblePool = gamblePoolMax
		before := accountStateSnapshot(p.Account)
		base.failure = criticalCertifiedRejection(t)

		w.onDoJackpotBet(p.Session, remA2GambleRequest(p, 1, eligibleBet))
		awaitCriticalWrite(t, base.entered)
		release()
		w.applyCriticalCompletion(awaitCriticalResult(t, q))

		if w.gambleJackpot != gambleJackpotMax || !reflect.DeepEqual(accountStateSnapshot(p.Account), before) {
			t.Fatal("certified rejection reset jackpot or mutated account")
		}
	})
}

// TestRemA2KingDispatchMixedRecipeAndKingStates verifies GAME-82 through the
// real 0x28B NPC dispatch path across complete recipes, critical persistence
// rejection, incomplete recipes, Mortal ascension, decorative kings, and
// ordinary kingdom selection.
func TestRemA2KingDispatchMixedRecipeAndKingStates(t *testing.T) {
	t.Run("complete-recipes-critical-dispatch-matrix", func(t *testing.T) {
		cases := []struct {
			kingName  string
			evolution string
			sefirot   uint16
		}{
			{"King_Harabard", archEvolution, 1760},
			{"King_Glantuar", "celestial", 1761},
			{"King_Harabard", "subcelestial", 1762},
			{"King_Glantuar", archEvolution, 1763},
		}
		for _, tc := range cases {
			t.Run(fmt.Sprintf("%s/%s/%d", tc.kingName, tc.evolution, tc.sefirot), func(t *testing.T) {
				w, p, backend, queue, release := criticalCelestialQueueFixture(t, 399)
				prepareKingIdealRecipe(p)
				p.Char.Evolution = tc.evolution
				p.Char.Equip[sefirotSlot] = model.Item{Index: tc.sefirot}
				// Add a spare duplicate of Secret Stone 5334 to verify each ingredient is consumed once.
				p.Char.Inv[10] = model.Item{Index: 5334}
				king := remA2RegisterKing(w, p, 1100, tc.kingName, 15)
				before := accountStateSnapshot(p.Account)
				beforeKingdom := characterKingdom(p.Char)

				w.handle(command{s: p.Session, pkt: remA2UseNPCPacket(p, king.ID)})

				proposal := awaitCriticalWrite(t, backend.entered)
				proposed := proposal.accounts[0].Chars[p.CharSlot]
				if countInventoryItem(&proposed, idealStoneItem) != 1 ||
					countInventoryItem(&proposed, 5334) != 1 ||
					countInventoryItem(&proposed, 5335) != 0 ||
					countInventoryItem(&proposed, 5336) != 0 ||
					countInventoryItem(&proposed, 5337) != 0 ||
					proposed.Equip[10].Index != 0 || proposed.Equip[sefirotSlot].Index != 0 {
					t.Fatalf("proposal did not consume each ingredient once for one Ideal Stone: 5338=%d 5334=%d equip10=%d sefirot=%d",
						countInventoryItem(&proposed, idealStoneItem), countInventoryItem(&proposed, 5334),
						proposed.Equip[10].Index, proposed.Equip[sefirotSlot].Index)
				}
				if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) {
					t.Fatal("live account mutated before critical Ideal Stone commit")
				}

				settleCriticalCelestialWrite(t, w, queue, release)

				if countInventoryItem(p.Char, idealStoneItem) != 1 ||
					countInventoryItem(p.Char, 5334) != 1 ||
					countInventoryItem(p.Char, 5335) != 0 ||
					countInventoryItem(p.Char, 5336) != 0 ||
					countInventoryItem(p.Char, 5337) != 0 ||
					p.Char.Equip[10].Index != 0 || p.Char.Equip[sefirotSlot].Index != 0 ||
					characterKingdom(p.Char) != beforeKingdom ||
					!reflect.DeepEqual(p.Char.Equip[model.CapeSlot], before.Chars[p.CharSlot].Equip[model.CapeSlot]) ||
					len(backend.entered) != 0 {
					t.Fatal("committed Ideal Stone dispatch left unexpected inventory, kingdom, or extra writes")
				}
			})
		}
	})

	t.Run("critical-rejection-preserves-complete-recipe", func(t *testing.T) {
		w, p, backend, queue, release := criticalCelestialQueueFixture(t, 399)
		prepareKingIdealRecipe(p)
		king := remA2RegisterKing(w, p, 1101, "King_Glantuar", 15)
		before := accountStateSnapshot(p.Account)
		backend.failure = criticalCertifiedRejection(t)

		w.handle(command{s: p.Session, pkt: remA2UseNPCPacket(p, king.ID)})
		awaitCriticalWrite(t, backend.entered)
		release()
		w.applyCriticalCompletion(awaitCriticalResult(t, queue))

		if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) ||
			countInventoryItem(p.Char, idealStoneItem) != 0 {
			t.Fatal("rejected Ideal Stone write did not preserve inventory and equipment")
		}
	})

	t.Run("incomplete-recipe-routes-to-arch-mortal-refusal", func(t *testing.T) {
		for _, hiddenSlot := range []bool{false, true} {
			name := "missing-stone"
			if hiddenSlot {
				name = "hidden-slot-stone"
			}
			t.Run(name, func(t *testing.T) {
				w, p, st := handlerTestWorld(t)
				p.Char.Evolution = archEvolution
				p.Char.Equip[eternalStoneSlot] = model.Item{Index: eternalStoneItem}
				p.Char.Equip[sefirotSlot] = model.Item{Index: 1761}
				p.Char.Inv[0] = model.Item{Index: 5334}
				p.Char.Inv[1] = model.Item{Index: 5335}
				p.Char.Inv[2] = model.Item{Index: 5336}
				if hiddenSlot {
					p.Char.Inv[model.PlayerCarrySlots] = model.Item{Index: 5337}
				}
				king := remA2RegisterKing(w, p, 1102, "King_Harabard", 15)
				before := accountStateSnapshot(p.Account)

				w.handle(command{s: p.Session, pkt: remA2UseNPCPacket(p, king.ID)})

				if st.saves != 0 || !reflect.DeepEqual(accountStateSnapshot(p.Account), before) ||
					characterKingdom(p.Char) != model.KingdomNeutral {
					t.Fatalf("incomplete recipe mutated state or joined kingdom: saves=%d", st.saves)
				}
				assertCriticalPickupPacket(t, p, wire.MessagePanel("Only a Mortal can ascend."))
			})
		}
	})

	t.Run("mortal-with-four-secret-stones-still-routes-to-arch", func(t *testing.T) {
		cases := []struct {
			name       string
			level      uint32
			fillSlots  bool
			wantNotice string
		}{
			{"below-level", 369, false, "You must be level 371 to ascend."},
			{"no-free-slot", 370, true, "There is no room for a new character on this account."},
			{"eligible-reaches-template-check", 370, false, "The Arch could not be created."},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				w, p, st := handlerTestWorld(t)
				p.Char.Evolution = ""
				p.Char.Score.Level = tc.level
				p.Char.Equip[eternalStoneSlot] = model.Item{Index: eternalStoneItem}
				p.Char.Equip[sefirotSlot] = model.Item{Index: 1760}
				for i, stone := 0, uint16(5334); stone <= 5337; i, stone = i+1, stone+1 {
					p.Char.Inv[i] = model.Item{Index: stone}
				}
				if tc.fillSlots {
					for len(p.Account.Chars) < model.ArchCharacterSlots {
						p.Account.Chars = append(p.Account.Chars, model.Char{})
					}
					for slot := 0; slot < model.ArchCharacterSlots; slot++ {
						if slot != p.CharSlot && p.Account.Chars[slot].Name == "" {
							p.Account.Chars[slot].Name = fmt.Sprintf("Slot%d", slot+1)
						}
					}
					p.Char = &p.Account.Chars[p.CharSlot]
				}
				king := remA2RegisterKing(w, p, 1103, "King_Harabard", 15)
				before := accountStateSnapshot(p.Account)

				w.handle(command{s: p.Session, pkt: remA2UseNPCPacket(p, king.ID)})

				if st.saves != 0 || !reflect.DeepEqual(accountStateSnapshot(p.Account), before) ||
					countInventoryItem(p.Char, idealStoneItem) != 0 ||
					characterKingdom(p.Char) != model.KingdomNeutral {
					t.Fatal("Mortal king click was hijacked by Ideal Stone or kingdom selection")
				}
				assertCriticalPickupPacket(t, p, wire.MessagePanel(tc.wantNotice))
			})
		}
	})

	t.Run("decorative-king-does-not-craft-ascend-or-join", func(t *testing.T) {
		w, p, st := handlerTestWorld(t)
		p.Char.Evolution = archEvolution
		p.Char.Equip[eternalStoneSlot] = model.Item{Index: eternalStoneItem}
		p.Char.Equip[sefirotSlot] = model.Item{Index: 1761}
		for i, stone := 0, uint16(5334); stone <= 5337; i, stone = i+1, stone+1 {
			p.Char.Inv[i] = model.Item{Index: stone}
		}
		decorative := remA2RegisterKing(w, p, 1104, "King_Harabard", 0)
		before := accountStateSnapshot(p.Account)

		w.handle(command{s: p.Session, pkt: remA2UseNPCPacket(p, decorative.ID)})

		if st.saves != 0 || !reflect.DeepEqual(accountStateSnapshot(p.Account), before) ||
			countInventoryItem(p.Char, idealStoneItem) != 0 ||
			characterKingdom(p.Char) != model.KingdomNeutral {
			t.Fatal("decorative king modified account, crafted Ideal Stone, or joined kingdom")
		}
		assertCriticalPickupPacket(t, p, wire.MessagePanel("This character has nothing for you right now."))
	})

	t.Run("kingdom-selection-preserved-without-eternal-stone", func(t *testing.T) {
		w, p, st := handlerTestWorld(t)
		p.Char.Evolution = archEvolution
		p.Char.Score.Level = 255
		for i, stone := 0, uint16(5334); stone <= 5337; i, stone = i+1, stone+1 {
			p.Char.Inv[i] = model.Item{Index: stone}
		}
		p.Char.Inv[4] = model.Item{Index: model.SapphireItem, Eff: [6]byte{effectAmount, 16}}
		king := remA2RegisterKing(w, p, 1105, "King_Glantuar", 15)

		w.handle(command{s: p.Session, pkt: remA2UseNPCPacket(p, king.ID)})
		settleWrites(w)

		if st.saves != 1 || characterKingdom(p.Char) != model.KingdomAkelonia ||
			countInventoryItem(p.Char, idealStoneItem) != 0 {
			t.Fatalf("kingdom selection failed: saves=%d kingdom=%d ideal=%d",
				st.saves, characterKingdom(p.Char), countInventoryItem(p.Char, idealStoneItem))
		}
		for stone := uint16(5334); stone <= 5337; stone++ {
			if countInventoryItem(p.Char, stone) != 1 {
				t.Fatalf("kingdom selection unexpectedly consumed Secret Stone %d", stone)
			}
		}
	})
}

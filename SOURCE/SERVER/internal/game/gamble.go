package game

import (
	"encoding/binary"
	"fmt"
	"log"
	"math"
	"sort"

	"wydgo/internal/model"
	gameNet "wydgo/internal/net"
	"wydgo/internal/wire"
)

const (
	gambleMinBet     = uint32(1_000)
	gambleMaxBet     = uint32(1_000_000)
	gambleJackpotMax = uint32(2_000_000_000)
	gamblePoolMax    = uint64(4_000_000_000)
	gambleReelLength = 22
	// The reels alone return 256% of a bet. With the jackpot contribution, this
	// forced-loss share returns 94%. A return above 100% creates unlimited gold.
	gambleNoPrizeChance = 67
	gambleSilver100M    = uint16(4010)
	gambleSilver1B      = uint16(4011)
)

var gambleMultipliers = [...]uint32{
	0, 2, 2, 2, 2, 5, 14, 50, 10, 20, 30, 50, 100, 150, 300, 500, 1000, 1500, 80,
}

var gambleReels = [3][gambleReelLength]byte{
	{1, 6, 2, 3, 1, 4, 1, 8, 2, 5, 1, 9, 1, 6, 1, 4, 3, 0, 2, 5, 1, 7},
	{0, 1, 3, 5, 0, 3, 2, 4, 0, 1, 3, 6, 0, 3, 9, 2, 0, 3, 7, 3, 0, 8},
	{3, 2, 0, 4, 2, 6, 1, 0, 2, 0, 1, 8, 2, 3, 0, 5, 2, 0, 7, 0, 2, 9},
}

type gambleOutcome struct {
	stops  [3]byte
	result [5]byte
	prize  uint32
}

func classifyGambleLine(line [3]byte) byte {
	if line == [3]byte{4, 5, 6} {
		return 7
	}
	if line[0] >= 7 && line[1] >= 7 && line[2] >= 7 &&
		(line[0] != line[1] || line[1] != line[2]) {
		return 6
	}
	if line[0] == line[1] {
		if line[1] == line[2] {
			return line[0] + 8
		}
		if line[0] == 0 {
			return 5
		}
		if line[0] == 5 || line[0] == 6 {
			return line[0] - 2
		}
	} else if line[0] == 0 {
		return 1
	}
	return 0
}

func gambleResults(stops [3]byte) [5]byte {
	line := func(a, b, c int) byte {
		return classifyGambleLine([3]byte{
			gambleReels[0][(int(stops[0])+a)%gambleReelLength],
			gambleReels[1][(int(stops[1])+b)%gambleReelLength],
			gambleReels[2][(int(stops[2])+c)%gambleReelLength],
		})
	}
	return [5]byte{
		line(0, 0, 0), line(1, 1, 1), line(2, 2, 2),
		line(0, 1, 2), line(2, 1, 0),
	}
}

func gamblePrize(bet uint32, result [5]byte) uint64 {
	value := func(symbol byte) uint64 {
		if int(symbol) >= len(gambleMultipliers) {
			return 0
		}
		return uint64(bet) * uint64(gambleMultipliers[symbol])
	}
	return value(result[1]) + value(result[0])/2 + value(result[2])/2 +
		value(result[3])/2 + value(result[4])/2
}

type gambleMultiplierGroups struct {
	regular    []uint64 // distinct half-multipliers (2000-stake prize / 1000) when result[1] != 14
	jackpot    []uint64 // distinct half-multipliers when result[1] == 14
	maxRegular uint64
	maxJackpot uint64
}

var gambleReachableMultipliers = buildGambleReachableMultipliers()

func buildGambleReachableMultipliers() gambleMultiplierGroups {
	regularSeen := make(map[uint64]struct{})
	jackpotSeen := make(map[uint64]struct{})
	for a := 0; a < gambleReelLength; a++ {
		for b := 0; b < gambleReelLength; b++ {
			for c := 0; c < gambleReelLength; c++ {
				result := gambleResults([3]byte{byte(a), byte(b), byte(c)})
				// Legal stakes are multiples of gambleMinBet (1000), so bet/2 is exact.
				// Evaluating at a 2000 stake yields 1000 * halfMultiplier exactly.
				halfMult := gamblePrize(2*gambleMinBet, result) / uint64(gambleMinBet)
				if result[1] == 14 {
					jackpotSeen[halfMult] = struct{}{}
				} else {
					regularSeen[halfMult] = struct{}{}
				}
			}
		}
	}
	collect := func(seen map[uint64]struct{}) ([]uint64, uint64) {
		out := make([]uint64, 0, len(seen))
		for halfMult := range seen {
			out = append(out, halfMult)
		}
		sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
		if len(out) == 0 {
			return out, 0
		}
		return out, out[len(out)-1]
	}
	regular, maxRegular := collect(regularSeen)
	jackpot, maxJackpot := collect(jackpotSeen)
	return gambleMultiplierGroups{
		regular:    regular,
		jackpot:    jackpot,
		maxRegular: maxRegular,
		maxJackpot: maxJackpot,
	}
}

// gambleMaxBetForJackpot returns the largest legal stake whose jackpot win
// fits the signed int32 prize field without clamping.
func gambleMaxBetForJackpot(jackpot uint32) uint32 {
	if uint64(jackpot) >= math.MaxInt32 {
		return 0
	}
	maxJackpotHalf := gambleReachableMultipliers.maxJackpot
	if maxJackpotHalf == 0 {
		return gambleMaxBet
	}
	remaining := uint64(math.MaxInt32) - uint64(jackpot)
	stepPrize := maxJackpotHalf * uint64(gambleMinBet/2)
	limit := (remaining / stepPrize) * uint64(gambleMinBet)
	if limit > uint64(gambleMaxBet) {
		return gambleMaxBet
	}
	return uint32(limit)
}

func gamblePayoutItemCount(total uint64) int {
	if total < uint64(maxCharacterGold) {
		return 0
	}
	billions := total / 1_000_000_000
	hundredMillions := (total % 1_000_000_000) / 100_000_000
	return int(billions + hundredMillions)
}

func gambleFreeCarrySlots(ch *model.Char) int {
	if ch == nil {
		return 0
	}
	free := 0
	for slot := 0; slot < model.PlayerCarrySlots; slot++ {
		if ch.Inv[slot].Index == 0 {
			free++
		}
	}
	return free
}

// gambleMaxRequiredSlots returns the largest silver-bar slot count required
// across all reachable outcomes for a legal bet, handling 100M and 1B
// denomination cliffs without per-play allocations or all-reel scans.
func gambleMaxRequiredSlots(gold, bet, jackpot uint32) int {
	if gold < bet {
		return 0
	}
	baseGold := uint64(gold - bet)
	halfBet := uint64(bet / 2)
	maxPrize := gambleReachableMultipliers.maxRegular * halfBet
	if maxPrize > math.MaxInt32 {
		maxPrize = math.MaxInt32
	}
	if len(gambleReachableMultipliers.jackpot) > 0 {
		maxJackpotPrize := gambleReachableMultipliers.maxJackpot*halfBet + uint64(jackpot)
		if maxJackpotPrize > math.MaxInt32 {
			maxJackpotPrize = math.MaxInt32
		}
		if maxJackpotPrize > maxPrize {
			maxPrize = maxJackpotPrize
		}
	}
	if baseGold+maxPrize < uint64(maxCharacterGold) {
		return 0
	}
	needed := 0
	for _, halfMult := range gambleReachableMultipliers.regular {
		prize := halfMult * halfBet
		if prize > math.MaxInt32 {
			prize = math.MaxInt32
		}
		if slots := gamblePayoutItemCount(baseGold + prize); slots > needed {
			needed = slots
		}
	}
	for _, halfMult := range gambleReachableMultipliers.jackpot {
		prize := halfMult*halfBet + uint64(jackpot)
		if prize > math.MaxInt32 {
			prize = math.MaxInt32
		}
		if slots := gamblePayoutItemCount(baseGold + prize); slots > needed {
			needed = slots
		}
	}
	return needed
}

func gambleHasPayoutCapacity(ch *model.Char, bet, jackpot uint32) bool {
	if ch == nil || ch.Gold < bet {
		return false
	}
	return gambleFreeCarrySlots(ch) >= gambleMaxRequiredSlots(ch.Gold, bet, jackpot)
}

type gambleAdmissionRejection struct {
	key    string
	maxBet uint32
	hasArg bool
}

func validateGambleAdmission(ch *model.Char, kind, bet, jackpot uint32) (gambleAdmissionRejection, bool) {
	if (kind != 1 && kind != 2) || bet < gambleMinBet || bet > gambleMaxBet || bet%gambleMinBet != 0 {
		return gambleAdmissionRejection{key: "_WG_Invalid_Gamble_Bet"}, false
	}
	if maxBet := gambleMaxBetForJackpot(jackpot); bet > maxBet {
		return gambleAdmissionRejection{key: "_WG_Gamble_Max_Bet_For_Jackpot_D", maxBet: maxBet, hasArg: true}, false
	}
	if ch == nil || ch.Gold < bet {
		return gambleAdmissionRejection{key: "_NN_Not_Enough_Money"}, false
	}
	if !gambleHasPayoutCapacity(ch, bet, jackpot) {
		return gambleAdmissionRejection{key: "_WG_Free_More_Inventory_Slots_Before_Playing"}, false
	}
	return gambleAdmissionRejection{}, true
}

func (w *World) randomGambleStops() [3]byte {
	return [3]byte{byte(w.intn(gambleReelLength)), byte(w.intn(gambleReelLength)), byte(w.intn(gambleReelLength))}
}

func (w *World) noPrizeGambleStops() [3]byte {
	for attempt := 0; attempt < 15; attempt++ {
		stops := w.randomGambleStops()
		if gamblePrize(gambleMinBet, gambleResults(stops)) == 0 {
			return stops
		}
	}
	// The reference generator also limits attempts. The deterministic search
	// completes the fallback without an unpredictable 16th RNG call.
	for a := 0; a < gambleReelLength; a++ {
		for b := 0; b < gambleReelLength; b++ {
			for c := 0; c < gambleReelLength; c++ {
				stops := [3]byte{byte(a), byte(b), byte(c)}
				if gamblePrize(gambleMinBet, gambleResults(stops)) == 0 {
					return stops
				}
			}
		}
	}
	return [3]byte{}
}

func (w *World) rollGamble(kind uint32, bet uint32) gambleOutcome {
	return w.rollGambleWithJackpot(kind, bet, w.gambleJackpot)
}

func (w *World) rollGambleWithJackpot(kind uint32, bet, jackpot uint32) gambleOutcome {
	var stops [3]byte
	if w.intn(100) < gambleNoPrizeChance {
		stops = w.noPrizeGambleStops()
	} else {
		stops = w.randomGambleStops()
	}
	result := gambleResults(stops)
	prize := gamblePrize(bet, result)
	if result[1] == 14 {
		prize += uint64(jackpot)
	}
	// Prize is int32 in the 7.48 contract. Saturate before persistence to avoid
	// paying an amount that the client would display as negative.
	if prize > math.MaxInt32 {
		prize = math.MaxInt32
	}
	return gambleOutcome{stops: stops, result: result, prize: uint32(prize)}
}

func gambleJackpotAfterSpin(jackpot, bet uint32, outcome gambleOutcome) uint32 {
	if outcome.result[1] == 14 {
		return 0
	}
	if outcome.prize != 0 {
		return jackpot
	}
	return uint32(min(uint64(jackpot)+uint64(bet/10), uint64(gambleJackpotMax)))
}

func gamblePayoutItems(total uint64) (uint32, []uint16) {
	if total < uint64(maxCharacterGold) {
		return uint32(total), nil
	}
	items := make([]uint16, 0, 6)
	for total >= 1_000_000_000 {
		items = append(items, gambleSilver1B)
		total -= 1_000_000_000
	}
	for total >= 100_000_000 {
		items = append(items, gambleSilver100M)
		total -= 100_000_000
	}
	return uint32(total), items
}

func materializeGamblePayout(ch *model.Char, indexes []uint16) ([]int, error) {
	if ch == nil {
		return nil, fmt.Errorf("nil character")
	}
	free := make([]int, 0, len(indexes))
	for slot := 0; slot < model.PlayerCarrySlots && len(free) < len(indexes); slot++ {
		if ch.Inv[slot].Index == 0 {
			free = append(free, slot)
		}
	}
	if len(free) != len(indexes) {
		return nil, fmt.Errorf("need %d free inventory slots", len(indexes))
	}
	for i, index := range indexes {
		item, err := materializeItem(model.Item{Index: index})
		if err != nil {
			for _, slot := range free[:i] {
				ch.Inv[slot] = model.Item{}
			}
			return nil, err
		}
		ch.Inv[free[i]] = item
	}
	return free, nil
}

// onDoJackpotBet implements the 0x2BE/0x1BF boundary while preserving the native UI.
// The World commits the bet, prize, and pools in one authoritative transaction.
func (w *World) onDoJackpotBet(s *gameNet.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || p.Char == nil || !p.InWorld || len(pkt) != 20 || p.pendingGamble {
		return
	}
	if playerCurHP(p.Char) == 0 || w.criticalTradeReserved(p) || w.gambleInstanceReserved() {
		w.sendGambleRejection(p, "_WG_Gamble_Temporarily_Unavailable")
		return
	}
	kind := binary.LittleEndian.Uint32(pkt[12:16])
	bet := binary.LittleEndian.Uint32(pkt[16:20])
	if rej, ok := validateGambleAdmission(p.Char, kind, bet, w.gambleJackpot); !ok {
		w.sendGambleAdmissionRejection(p, rej)
		return
	}
	if w.criticalWrites != nil {
		if err := w.queueValidatedGamble(p, kind, bet); err != nil {
			log.Printf("[#%d] Gamble admission rejected: %v", s.ID, err)
			w.sendGambleRejection(p, "_WG_Gamble_Temporarily_Unavailable")
		}
		return
	}
	if _, ok := w.store.(instanceRuntimeTransactionStore); !ok {
		log.Printf("[#%d] Gamble unavailable: store lacks account+state transactions", s.ID)
		w.sendGambleRejection(p, "_WG_Gamble_Temporarily_Unavailable")
		return
	}

	oldGold, oldInv := p.Char.Gold, p.Char.Inv
	oldJackpot, oldPool := w.gambleJackpot, w.gamblePool
	if p.Trade != nil {
		w.cancelTrade(p, "Gamble bet")
	}
	poolAdd := uint64((bet / 100) * 3)
	if w.gamblePool >= gamblePoolMax || poolAdd >= gamblePoolMax-w.gamblePool {
		w.gamblePool = gamblePoolMax
	} else {
		w.gamblePool += poolAdd
	}
	outcome := w.rollGamble(kind, bet)
	w.gambleJackpot = gambleJackpotAfterSpin(w.gambleJackpot, bet, outcome)
	poolDebit := uint64(outcome.prize / 1000)
	if poolDebit > w.gamblePool {
		w.gamblePool = 0
	} else {
		w.gamblePool -= poolDebit
	}

	total := uint64(goldAfterCost(p.Char.Gold, bet)) + uint64(outcome.prize)
	newGold, payoutIndexes := gamblePayoutItems(total)
	p.Char.Gold = newGold
	if _, err := materializeGamblePayout(p.Char, payoutIndexes); err != nil {
		p.Char.Gold, p.Char.Inv = oldGold, oldInv
		w.gambleJackpot, w.gamblePool = oldJackpot, oldPool
		w.sendGambleRejection(p, "_WG_Free_More_Inventory_Slots_Before_Playing")
		return
	}

	if err := w.saveAccountsAndInstanceState(p.Account); err != nil {
		p.Char.Gold, p.Char.Inv = oldGold, oldInv
		w.gambleJackpot, w.gamblePool = oldJackpot, oldPool
		log.Printf("[#%d] Failed to persist Gamble: %v", s.ID, err)
		s.Send(wire.MessagePanel(w.msg("_WG_Gamble_Bet_Could_Not_Completed")))
		return
	}

	s.Send(wire.ResultGamble(p.ID, outcome.result, outcome.stops, int32(outcome.prize), w.gambleJackpot))
	s.Send(wire.UpdateCarry(p.ID, p.Char.Inv[:], p.Char.Gold))
	s.Send(wire.UpdateEtc(p.ID, *p.Char))
	log.Printf("[#%d] Gamble type=%d bet=%d prize=%d jackpot=%d", s.ID, kind, bet, outcome.prize, w.gambleJackpot)
}

func (w *World) sendGambleAdmissionRejection(p *Player, rej gambleAdmissionRejection) {
	if rej.hasArg {
		w.sendGambleRejection(p, rej.key, rej.maxBet)
		return
	}
	w.sendGambleRejection(p, rej.key)
}

func (w *World) sendGambleRejection(p *Player, key string, args ...any) {
	p.Session.Send(wire.FieldActionRejection(w.msgFor(p, key, args...), wire.RejectedGamble))
}

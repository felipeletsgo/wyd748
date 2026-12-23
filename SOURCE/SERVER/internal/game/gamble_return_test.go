package game

import "testing"

// TestGambleReturnsLessThanTheBet counts every reel position. The average
// prize and the jackpot contribution must stay below the bet. If they do not,
// repeated spins create gold without a limit.
func TestGambleReturnsLessThanTheBet(t *testing.T) {
	const positions = gambleReelLength * gambleReelLength * gambleReelLength
	for _, bet := range []uint32{gambleMinBet, 100_000, gambleMaxBet} {
		var prizes uint64
		losses := 0
		for position := range positions {
			prize := gamblePrize(bet, gambleResults([3]byte{byte(position % gambleReelLength),
				byte(position / gambleReelLength % gambleReelLength), byte(position / gambleReelLength / gambleReelLength)}))
			prizes += prize
			if prize == 0 {
				losses++
			}
		}
		random := float64(100-gambleNoPrizeChance) / 100
		prize := random * float64(prizes) / positions / float64(bet)
		added := gambleJackpotAfterSpin(0, bet, gambleOutcome{})
		jackpot := (1 - random + random*float64(losses)/positions) * float64(added) / float64(bet)
		t.Logf("bet=%d prizes=%.4f jackpot=%.4f total=%.4f", bet, prize, jackpot, prize+jackpot)
		if total := prize + jackpot; total >= 0.97 || total < 0.85 {
			t.Errorf("bet %d returns %.2f%% of its value", bet, total*100)
		}
	}
}

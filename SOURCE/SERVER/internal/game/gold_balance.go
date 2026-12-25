package game

import "log"

// Gold uses uint32. A direct subtraction below zero would wrap to about four
// billion gold. Each caller checks the balance and the limit first. These two
// functions keep a missing check from creating gold.

// goldAfterCost returns the balance after a cost. It never goes below zero.
func goldAfterCost(balance, cost uint32) uint32 {
	if cost > balance {
		log.Printf("ERROR gold cost %d exceeds the balance %d", cost, balance)
		return 0
	}
	return balance - cost
}

// goldAfterCredit returns the balance after a credit. It never exceeds the limit.
func goldAfterCredit(balance, amount uint32) uint32 {
	if amount > maxCharacterGold-min(balance, maxCharacterGold) {
		log.Printf("ERROR gold credit %d exceeds the limit for the balance %d", amount, balance)
		return max(balance, maxCharacterGold)
	}
	return balance + amount
}

// goldReward returns the part of a reward that fits below the limit. A reward
// can be partial; a price, a sale and a transfer cannot.
func goldReward(balance, reward uint32) uint32 {
	return min(reward, maxCharacterGold-min(balance, maxCharacterGold))
}

package control

import (
	"context"
	"time"
)

// EconomyReadCapability reads the item and gold history of any account.
const EconomyReadCapability = "staff.economy.read"

// MaxEconomySearchRange limits a search without an item or an account.
const MaxEconomySearchRange = 24 * time.Hour

// EconomyEvent is one row of game_events (DOCS/server/staff-operations.md, WP8).
type EconomyEvent struct {
	ID           int64     `json:"id"`
	At           time.Time `json:"at"`
	OperationID  string    `json:"operationId"`
	Channel      int       `json:"channel"`
	Reason       string    `json:"reason"`
	Detail       string    `json:"detail"`
	Kind         string    `json:"kind"`
	Account      string    `json:"account"`
	CharacterUID string    `json:"characterUid"`
	Counterpart  string    `json:"counterpart"`
	Location     string    `json:"location"`
	ItemUID      string    `json:"itemUid"`
	RelatedUID   string    `json:"relatedUid"`
	ItemID       uint16    `json:"itemId"`
	ItemName     string    `json:"itemName"`
	Effects      []int     `json:"effects"`
	ExpiresUnix  int64     `json:"expiresUnix"`
	Delta        int64     `json:"delta"`
	BalanceAfter int64     `json:"balanceAfter"`
}

// EconomyQuery needs an item, an account or a range of at most one day.
type EconomyQuery struct {
	ItemUID  string // 32 hexadecimal characters
	Account  string
	From, To time.Time // To is exclusive
	Before   int64
	Limit    int
}

func (q EconomyQuery) Valid() bool {
	if q.Limit < 1 || q.Limit > 100 || q.Before < 0 || q.Account != "" && !ValidAccountKey(q.Account) ||
		!q.From.IsZero() && !q.To.IsZero() && !q.From.Before(q.To) {
		return false
	}
	if q.ItemUID != "" {
		return validItemUID(q.ItemUID)
	}
	return q.Account != "" || !q.From.IsZero() && !q.To.IsZero() && q.To.Sub(q.From) <= MaxEconomySearchRange
}

func validItemUID(uid string) bool {
	for _, r := range uid {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return len(uid) == 32
}

type EconomyPage struct {
	Version    int            `json:"version"`
	AsOf       time.Time      `json:"asOf"`
	Entries    []EconomyEvent `json:"entries"`
	NextBefore int64          `json:"nextBefore"`
}

type EconomyHistoryStore interface {
	ListEconomyEvents(context.Context, EconomyQuery) (EconomyPage, error)
}

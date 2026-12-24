package control

import (
	"context"
	"time"
)

// ActivityReadCapability reads the automation evidence of online players and
// the relations of one account. No tracked staff file grants it.
const ActivityReadCapability = "moderation.activity.read"

// MaxActivityPlayers limits one view. The highest scores come first.
const MaxActivityPlayers = 100

// ActivityReason is one named part of a score. Value is the measurement; the
// points start at From and reach Maximum at Full.
type ActivityReason struct {
	Code    string  `json:"code"`
	Points  int     `json:"points"`
	Maximum int     `json:"maximum"`
	Value   float64 `json:"value"`
	Unit    string  `json:"unit"` // share or hours
	From    float64 `json:"from"`
	Full    float64 `json:"full"`
	// Supporting reasons also occur with the automatic combat of the 7.48
	// client. Their sum stays below the review threshold.
	Supporting bool `json:"supporting"`
}

// ActivityRhythm describes the intervals between actions of one kind.
type ActivityRhythm struct {
	Kind        string  `json:"kind"` // attack, skill or move
	Intervals   int     `json:"intervals"`
	MeanMillis  int     `json:"meanMillis"`
	Variation   float64 `json:"variation"` // standard deviation divided by the mean
	SteadyShare float64 `json:"steadyShare"`
}

// ActivityPlayer is the evidence of one online session. It never restricts
// the player.
type ActivityPlayer struct {
	UID           string           `json:"uid"`
	Name          string           `json:"name"`
	Account       string           `json:"account"`
	Channel       int              `json:"channel"`
	SessionID     int64            `json:"sessionId"`
	State         string           `json:"state"` // collecting or scored
	Score         int              `json:"score"`
	Review        bool             `json:"review"`
	Actions       int              `json:"actions"`
	ActiveSeconds int              `json:"activeSeconds"`
	Rhythms       []ActivityRhythm `json:"rhythms"`
	Reasons       []ActivityReason `json:"reasons"`
}

type ActivityView struct {
	Version              int              `json:"version"`
	AsOf                 time.Time        `json:"asOf"`
	ReviewThreshold      int              `json:"reviewThreshold"`
	MinimumActions       int              `json:"minimumActions"`
	MinimumActiveSeconds int              `json:"minimumActiveSeconds"`
	Online               int              `json:"online"`
	Partial              bool             `json:"partial"`   // a channel process did not answer
	Truncated            bool             `json:"truncated"` // lower scores are not listed
	Players              []ActivityPlayer `json:"players"`
}

// ActivitySource reads a copied snapshot. An empty account lists all players.
type ActivitySource interface {
	Activity(ctx context.Context, account string) (ActivityView, error)
}

// ActivityPartner sums the exchanges of one account with another account.
type ActivityPartner struct {
	Account     string    `json:"account"`
	Exchanges   int       `json:"exchanges"`
	ItemsIn     int64     `json:"itemsIn"`
	ItemsOut    int64     `json:"itemsOut"`
	GoldIn      int64     `json:"goldIn"`
	GoldOut     int64     `json:"goldOut"`
	LastAt      time.Time `json:"lastAt"`
	SameNetwork bool      `json:"sameNetwork"`
}

// ActivityNeighbor is an account with a login from the same address.
type ActivityNeighbor struct {
	Account string    `json:"account"`
	LastAt  time.Time `json:"lastAt"`
}

// ActivityRelations is context for staff. It is never part of a score:
// families, schools and internet cafes share one network.
type ActivityRelations struct {
	Version     int       `json:"version"`
	AsOf        time.Time `json:"asOf"`
	Account     string    `json:"account"`
	SameNetwork []string  `json:"sameNetwork"` // accounts online now, without an address
	// RecentNetwork has the accounts that logged in from an address that this
	// account used in the last 30 days, newest first. It shows no address.
	RecentNetwork []ActivityNeighbor `json:"recentNetwork"`
	// Truncated reports that the account has more events than one read covers.
	Truncated bool              `json:"truncated"`
	Partners  []ActivityPartner `json:"partners"`
}

type ActivityRelationsStore interface {
	ReadActivityRelations(ctx context.Context, account string) (ActivityRelations, error)
}

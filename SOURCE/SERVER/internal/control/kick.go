package control

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const KickCapability = "moderation.player.kick"

// KickCommand targets a connection observed in a specific World process.
// It changes no game packet and does not ban the account.
type KickCommand struct {
	Version           int    `json:"version"`
	OperationID       string `json:"operationId"`
	Epoch             string `json:"epoch"`
	UID               string `json:"uid"`
	Account           string `json:"account"`
	ExpectedSessionID int64  `json:"expectedSessionId"`
	Reason            string `json:"reason"`
}

func (c KickCommand) Validate() error {
	if c.Version != 1 || !validEpoch(c.Epoch) ||
		!validOperationID(c.OperationID) ||
		c.UID == "" || len(c.UID) > 128 || strings.TrimSpace(c.UID) != c.UID || !utf8.ValidString(c.UID) ||
		!ValidAccountKey(c.Account) ||
		c.ExpectedSessionID < 1 || c.ExpectedSessionID > 9007199254740991 ||
		!validReason(c.Reason) || strings.IndexFunc(c.UID, unicode.IsControl) >= 0 {
		return errors.New("invalid_command")
	}
	return nil
}

type KickResult struct {
	OperationID string `json:"operationId"`
	Code        string `json:"code"`
	Replayed    bool   `json:"replayed"`
}

type KickSource interface {
	KickCommand(context.Context, string, KickCommand, func() bool) (KickResult, error)
}

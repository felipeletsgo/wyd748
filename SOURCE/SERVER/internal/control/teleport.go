package control

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const TeleportCapability = "moderation.player.teleport"

// TeleportCommand targets a connection observed in a specific World process.
// It reuses the existing teleport wire and accepts only public city destinations.
type TeleportCommand struct {
	Version           int    `json:"version"`
	OperationID       string `json:"operationId"`
	Epoch             string `json:"epoch"`
	UID               string `json:"uid"`
	Account           string `json:"account"`
	ExpectedSessionID int64  `json:"expectedSessionId"`
	Reason            string `json:"reason"`
	Destination       string `json:"destination"`
}

func (c TeleportCommand) Validate() error {
	if (c.Destination != "armia" && c.Destination != "azran" && c.Destination != "erion" && c.Destination != "nippleheim") || c.Version != 1 || !validEpoch(c.Epoch) ||
		!validOperationID(c.OperationID) ||
		c.UID == "" || len(c.UID) > 128 || strings.TrimSpace(c.UID) != c.UID || !utf8.ValidString(c.UID) ||
		!ValidAccountKey(c.Account) ||
		c.ExpectedSessionID < 1 || c.ExpectedSessionID > 9007199254740991 ||
		!validReason(c.Reason) || strings.IndexFunc(c.UID, unicode.IsControl) >= 0 {
		return errors.New("invalid_command")
	}
	return nil
}

type TeleportResult struct {
	OperationID string `json:"operationId"`
	Code        string `json:"code"`
	Replayed    bool   `json:"replayed"`
	X           uint16 `json:"x"`
	Y           uint16 `json:"y"`
}

type TeleportSource interface {
	TeleportCommand(context.Context, string, TeleportCommand, func() bool) (TeleportResult, error)
}

// GotoCapability authorizes the in-game /goto X Y staff command. It is read
// from the same staff file as the panel capabilities, by game account name.
const GotoCapability = "game.command.goto"

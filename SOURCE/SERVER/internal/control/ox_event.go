package control

import (
	"context"
	"errors"
	"time"
)

// OXEventCapability lets staff start/stop automatic OX and override a round.
// Accepted result operation IDs are retained for the event to prevent replay.
const OXEventCapability = "game.event.ox"

var oxEventActions = map[string]bool{
	"start":   true,
	"mode_on": true, "mode_off": true, "doors_lock": true, "doors_open": true,
	"result_x": true, "result_o": true,
}

type OXEventCommand struct {
	Version     int    `json:"version"`
	OperationID string `json:"operationId"`
	Action      string `json:"action"`
	Reason      string `json:"reason"`
}

func (c OXEventCommand) Validate() error {
	if c.Version != 1 || !validOperationID(c.OperationID) || !oxEventActions[c.Action] ||
		!validReason(c.Reason) {
		return errors.New("invalid_command")
	}
	return nil
}

type OXEventStatus struct {
	Version      int        `json:"version"`
	AsOf         time.Time  `json:"asOf"`
	QuizMode     bool       `json:"quizMode"`
	Doors        int        `json:"doors"`
	DoorsLocked  bool       `json:"doorsLocked"`
	PlayersX     int        `json:"playersX"`
	PlayersO     int        `json:"playersO"`
	Phase        string     `json:"phase"`
	Round        int        `json:"round"`
	Questions    int        `json:"questions"`
	Participants int        `json:"participants"`
	EndsAt       *time.Time `json:"endsAt"`
}

type OXEventResult struct {
	OperationID string        `json:"operationId"`
	Code        string        `json:"code"`
	Moved       int           `json:"moved"`
	Status      OXEventStatus `json:"status"`
}

type OXEventSource interface {
	OXEventStatus(context.Context) (OXEventStatus, error)
	OXEventCommand(context.Context, string, OXEventCommand, func() bool) (OXEventResult, error)
}

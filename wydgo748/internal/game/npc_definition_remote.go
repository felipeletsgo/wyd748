package game

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/npccontent"
	"wydgo/internal/store"
)

const (
	outboxNPCCatalog  = "npc.catalog"
	outboxNPCValidate = "npc.validate"
	outboxNPCWake     = "npc.wake"
)

type remoteNPCValidation struct {
	Code       string          `json:"code,omitempty"`
	Definition json.RawMessage `json:"definition,omitempty"`
	SourceHash string          `json:"sourceHash,omitempty"`
}

func (w *World) requestNPCDefinition(ctx context.Context, channel uint8, kind string, body json.RawMessage, result any) bool {
	replies := w.outbox.requestTo(ctx, channel, kind, outboxPayload{Body: body}, 1)
	return len(replies) == 1 && json.Unmarshal(replies[0].Body, result) == nil
}

func (w *World) prepareRemoteNPCDefinition(ctx context.Context, cmd control.NPCDefinitionCommand, target control.NPCDefinitionTarget) (store.NPCDefinitionUpdate, string, error) {
	cmd.Channel, cmd.ExpectedVersion, cmd.Targets = target.Channel, target.ExpectedVersion, nil
	body, err := json.Marshal(cmd)
	if err != nil {
		return store.NPCDefinitionUpdate{}, "", err
	}
	var result remoteNPCValidation
	if !w.requestNPCDefinition(ctx, target.Channel, outboxNPCValidate, body, &result) {
		return store.NPCDefinitionUpdate{}, "unavailable", ctx.Err()
	}
	if result.Code != "" {
		return store.NPCDefinitionUpdate{}, result.Code, nil
	}
	definition, err := npccontent.Decode(result.Definition)
	if err != nil || len(result.SourceHash) != 64 {
		return store.NPCDefinitionUpdate{}, "unavailable", nil
	}
	// JSONB changes member order. Compare the canonical encoding for both targets.
	raw, err := json.Marshal(definition)
	if err != nil {
		return store.NPCDefinitionUpdate{}, "", err
	}
	return store.NPCDefinitionUpdate{
		Channel: target.Channel, Name: cmd.Name, ExpectedVersion: target.ExpectedVersion,
		RestoreSource: cmd.RestoreSource, Definition: raw, ExpectedSourceHash: result.SourceHash,
	}, "", nil
}

// Peers can inspect or validate live state. Only the authorized coordinator commits.
func (w *World) onRemoteNPCDefinition(kind string, payload outboxPayload) {
	if w.outbox == nil || !w.remoteChannels[payload.ReplyTo] || w.shuttingDown {
		return
	}
	switch kind {
	case outboxNPCCatalog:
		body, _ := json.Marshal(w.npcDefinitionVersions())
		w.outbox.reply(payload, outboxPayload{Body: body})
	case outboxNPCValidate:
		var cmd control.NPCDefinitionCommand
		if payload.Request == "" || json.Unmarshal(payload.Body, &cmd) != nil || cmd.Channel != w.channel || cmd.Targets != nil {
			return
		}
		if len(cmd.Definition) != 0 {
			var compact bytes.Buffer
			if json.Compact(&compact, cmd.Definition) != nil {
				return
			}
			cmd.Definition = compact.Bytes()
		}
		if cmd.Validate() != nil {
			return
		}
		change, code, err := w.validateNPCDefinition(cmd, cmd.ExpectedVersion, w.npcDefinitionSource(cmd.Name))
		if err != nil {
			log.Printf("NPC definition validation failed in channel %d: %v", w.channel, err)
			code = "unavailable"
		}
		body, _ := json.Marshal(remoteNPCValidation{Code: code, Definition: change.Definition, SourceHash: change.ExpectedSourceHash})
		w.outbox.reply(payload, outboxPayload{Body: body})
	case outboxNPCWake:
		if w.npcDefinitionState != nil {
			w.npcDefinitionState.nextPoll = time.Time{}
		}
	}
}

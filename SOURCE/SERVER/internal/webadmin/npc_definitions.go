package webadmin

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"wydgo/internal/control"
)

func (h *Handler) npcDefinitionStaff(w http.ResponseWriter, r *http.Request) (session, func() bool, bool) {
	return h.commandGate(w, r, commandRoute{event: "npc.definition", capability: control.NPCDefinitionCapability,
		quota: "npc-definition", available: h.cfg.NPCDefinitions != nil, unavailable: "npc_unavailable"})
}

func staffNPCChannel(r *http.Request) (uint8, bool) {
	value := strings.TrimSpace(r.URL.Query().Get("channel"))
	if value == "" {
		return 1, true
	}
	n, err := strconv.ParseUint(value, 10, 8)
	return uint8(n), err == nil && n > 0
}

func (h *Handler) npcDefinitions(w http.ResponseWriter, r *http.Request) {
	s, authorize, ok := h.npcDefinitionStaff(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if isReadMethod(r.Method) {
		channel, valid := staffNPCChannel(r)
		if !valid {
			writeError(w, 400, "invalid_channel")
			return
		}
		view, err := h.cfg.NPCDefinitions.NPCDefinitions(ctx, channel)
		if err != nil {
			staffTransportError(w, err)
			return
		}
		writeJSON(w, 200, view)
		return
	}
	var cmd control.NPCDefinitionCommand
	if !decodeStrict(w, r, 70*1024, &cmd) {
		return
	}
	if cmd.Validate() != nil || cmd.Name != r.PathValue("name") {
		writeError(w, 400, "invalid_command")
		return
	}
	h.audit(r, "npc.definition", s.Actor, "requested", "npc", cmd.Name, "channel", cmd.Channel,
		"expected_version", cmd.ExpectedVersion, "targets", cmd.Targets, "restore_source", cmd.RestoreSource, "reason", cmd.Reason)
	result, err := h.cfg.NPCDefinitions.SaveNPCDefinition(ctx, s.Actor, cmd, authorize)
	if err != nil {
		h.audit(r, "npc.definition", s.Actor, "outcome_unknown", "npc", cmd.Name, "channel", cmd.Channel)
		staffTransportError(w, err)
		return
	}
	h.audit(r, "npc.definition", s.Actor, result.Code, "npc", cmd.Name, "channel", cmd.Channel, "version", result.NPC.Version)
	writeJSON(w, 200, result)
}

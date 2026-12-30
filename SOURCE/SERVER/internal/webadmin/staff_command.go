package webadmin

import (
	"context"
	"mime"
	"net/http"
	"time"

	"wydgo/internal/control"
)

const (
	staffCommandTimeout = 3 * time.Second
	staffCommandLimit   = 30
	staffCommandBytes   = 2048
)

// staffSession authenticates a request and checks the current permissions of
// its staff member.
func (h *Handler) staffSession(w http.ResponseWriter, r *http.Request, event string, permitted func(Staff) bool, details ...any) (session, bool) {
	s, ok := h.authorized(w, r)
	if !ok {
		return session{}, false
	}
	entries, err := h.cfg.Staff()
	if err != nil {
		writeError(w, 503, "staff_unavailable")
		return session{}, false
	}
	staff := entries[s.Actor]
	if staff.fingerprint() != s.StaffFingerprint || !permitted(staff) {
		h.audit(r, event, s.Actor, "forbidden", details...)
		writeError(w, 403, "capability_required")
		return session{}, false
	}
	return s, true
}

// staffMutation checks CSRF and the content type of a change. The returned key
// binds the check that runs again before execution.
func (h *Handler) staffMutation(w http.ResponseWriter, r *http.Request, s session) ([32]byte, bool) {
	key, csrfSession, ok := h.csrf(w, r)
	if !ok {
		return [32]byte{}, false
	}
	if csrfSession.Actor != s.Actor || csrfSession.StaffFingerprint != s.StaffFingerprint {
		writeError(w, 403, "staff_revoked")
		return [32]byte{}, false
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, 415, "invalid_content_type")
		return [32]byte{}, false
	}
	return key, true
}

// commandRoute names one panel command and its own quota.
type commandRoute struct {
	event, capability, quota, unavailable string
	available                             bool
}

// commandGate admits a request of one panel command. The World calls the
// returned check immediately before it changes state, so a queued command cannot
// outlive logout, expiry, peer binding or a change to staff.json. It is nil for reads.
func (h *Handler) commandGate(w http.ResponseWriter, r *http.Request, route commandRoute) (session, func() bool, bool) {
	s, ok := h.staffSession(w, r, route.event, func(staff Staff) bool { return staff.permits(route.capability) })
	if !ok {
		return session{}, nil, false
	}
	if !route.available {
		writeError(w, 503, route.unavailable)
		return session{}, nil, false
	}
	if !h.allow(route.quota+":"+s.Actor, staffCommandLimit) {
		writeError(w, 429, "rate_limited")
		return session{}, nil, false
	}
	if isReadMethod(r.Method) {
		return s, nil, true
	}
	key, ok := h.staffMutation(w, r, s)
	if !ok {
		return session{}, nil, false
	}
	return s, h.recheck(key, s, h.peer(r), route.capability), true
}

func decodeCommand(w http.ResponseWriter, r *http.Request, cmd interface{ Validate() error }) bool {
	if !decodeStrict(w, r, staffCommandBytes, cmd) {
		return false
	}
	if cmd.Validate() != nil {
		writeError(w, 400, "invalid_command")
		return false
	}
	return true
}

func writeStatus[T any](w http.ResponseWriter, r *http.Request, read func(context.Context) (T, error)) {
	ctx, cancel := context.WithTimeout(r.Context(), staffCommandTimeout)
	defer cancel()
	status, err := read(ctx)
	if err != nil {
		staffTransportError(w, err)
		return
	}
	writeJSON(w, 200, status)
}

// commandAudit describes a command for the audit history.
type commandAudit struct {
	event, operationID, reason string
	details                    []any
}

// runCommand executes one admitted command and records the request and its
// outcome. Domain outcomes are explicit receipts. A retry must keep the exact body.
func runCommand[C, T any](h *Handler, w http.ResponseWriter, r *http.Request, s session, cmd C, authorize func() bool, audit commandAudit,
	execute func(context.Context, string, C, func() bool) (T, error), outcome func(T) (string, []any)) {
	ctx, cancel := context.WithTimeout(r.Context(), staffCommandTimeout)
	defer cancel()
	operation := []any{"operation_id", audit.operationID}
	h.audit(r, audit.event, s.Actor, "requested", append([]any{"operation_id", audit.operationID, "reason", audit.reason}, audit.details...)...)
	result, err := execute(ctx, s.Actor, cmd, authorize)
	if err != nil {
		h.audit(r, audit.event, s.Actor, "outcome_unknown", operation...)
		staffTransportError(w, err)
		return
	}
	code, details := outcome(result)
	h.audit(r, audit.event, s.Actor, code, append(operation, details...)...)
	writeJSON(w, 200, result)
}

func (h *Handler) bosses(w http.ResponseWriter, r *http.Request) {
	s, authorize, ok := h.commandGate(w, r, commandRoute{event: "bosses", capability: control.BossesCapability,
		quota: "bosses", available: h.cfg.Bosses != nil, unavailable: "bosses_unavailable"})
	if !ok {
		return
	}
	source, ok := eventSource(h, w, r, h.cfg.Bosses, func(s control.EventSources) control.BossesSource { return s })
	if !ok {
		return
	}
	if isReadMethod(r.Method) {
		writeStatus(w, r, source.BossesStatus)
		return
	}
	var cmd control.BossesCommand
	if !decodeCommand(w, r, &cmd) {
		return
	}
	runCommand(h, w, r, s, cmd, authorize, commandAudit{event: "bosses." + cmd.Action, operationID: cmd.OperationID, reason: cmd.Reason,
		details: []any{"boss_id", cmd.BossID, "expected_revision", cmd.ExpectedRevision, "channel", r.URL.Query().Get("channel")}},
		source.BossesCommand, func(result control.BossesResult) (string, []any) {
			return result.Code, []any{"replayed", result.Replayed}
		})
}

func (h *Handler) colosseum(w http.ResponseWriter, r *http.Request) {
	s, authorize, ok := h.commandGate(w, r, commandRoute{event: "colosseum", capability: control.ColosseumCapability,
		quota: "colosseum", available: h.cfg.Colosseum != nil, unavailable: "colosseum_unavailable"})
	if !ok {
		return
	}
	source, ok := eventSource(h, w, r, h.cfg.Colosseum, func(s control.EventSources) control.ColosseumSource { return s })
	if !ok {
		return
	}
	if isReadMethod(r.Method) {
		writeStatus(w, r, source.ColosseumStatus)
		return
	}
	var cmd control.ColosseumCommand
	if !decodeCommand(w, r, &cmd) {
		return
	}
	runCommand(h, w, r, s, cmd, authorize, commandAudit{event: "colosseum.start", operationID: cmd.OperationID, reason: cmd.Reason,
		details: []any{"tier", cmd.Tier, "channel", r.URL.Query().Get("channel")}},
		source.ColosseumCommand, func(result control.ColosseumResult) (string, []any) { return result.Code, nil })
}

func (h *Handler) globalDrop(w http.ResponseWriter, r *http.Request) {
	s, authorize, ok := h.commandGate(w, r, commandRoute{event: "global_drop", capability: control.GlobalDropCapability,
		quota: "global-drop", available: h.cfg.GlobalDrop != nil, unavailable: "events_unavailable"})
	if !ok {
		return
	}
	if isReadMethod(r.Method) {
		writeStatus(w, r, h.cfg.GlobalDrop.GlobalDropStatus)
		return
	}
	var cmd control.GlobalDropCommand
	if !decodeCommand(w, r, &cmd) {
		return
	}
	runCommand(h, w, r, s, cmd, authorize, commandAudit{event: "global_drop." + cmd.Action, operationID: cmd.OperationID, reason: cmd.Reason,
		details: []any{"item_id", cmd.ItemID, "rate_percent", cmd.RatePercent, "max_drops", cmd.MaxDrops, "duration_seconds", cmd.DurationSeconds}},
		h.cfg.GlobalDrop.GlobalDropCommand, func(result control.GlobalDropResult) (string, []any) {
			return result.Code, []any{"replayed", result.Replayed}
		})
}

func (h *Handler) quiz(w http.ResponseWriter, r *http.Request) {
	s, authorize, ok := h.commandGate(w, r, commandRoute{event: "quiz", capability: control.QuizCapability,
		quota: "quiz", available: h.cfg.Quiz != nil, unavailable: "events_unavailable"})
	if !ok {
		return
	}
	if isReadMethod(r.Method) {
		writeStatus(w, r, h.cfg.Quiz.QuizStatus)
		return
	}
	var cmd control.QuizCommand
	if !decodeCommand(w, r, &cmd) {
		return
	}
	runCommand(h, w, r, s, cmd, authorize, commandAudit{event: "quiz." + cmd.Action, operationID: cmd.OperationID, reason: cmd.Reason,
		details: []any{"item_id", cmd.ItemID, "quantity", cmd.RewardQuantity, "duration_seconds", cmd.DurationSeconds}},
		h.cfg.Quiz.QuizCommand, func(result control.QuizResult) (string, []any) {
			return result.Code, []any{"replayed", result.Replayed}
		})
}

func (h *Handler) oxEvent(w http.ResponseWriter, r *http.Request) {
	s, authorize, ok := h.commandGate(w, r, commandRoute{event: "ox_event", capability: control.OXEventCapability,
		quota: "ox-event", available: h.cfg.OXEvent != nil, unavailable: "ox_event_unavailable"})
	if !ok {
		return
	}
	source, ok := eventSource(h, w, r, h.cfg.OXEvent, func(s control.EventSources) control.OXEventSource { return s })
	if !ok {
		return
	}
	if isReadMethod(r.Method) {
		writeStatus(w, r, source.OXEventStatus)
		return
	}
	var cmd control.OXEventCommand
	if !decodeCommand(w, r, &cmd) {
		return
	}
	// Mode and door actions are idempotent; a repeated result moves only players
	// still standing on the losing side.
	runCommand(h, w, r, s, cmd, authorize, commandAudit{event: "ox_event." + cmd.Action, operationID: cmd.OperationID, reason: cmd.Reason,
		details: []any{"channel", r.URL.Query().Get("channel")}},
		source.OXEventCommand, func(result control.OXEventResult) (string, []any) { return result.Code, nil })
}

func (h *Handler) pvpDoor(w http.ResponseWriter, r *http.Request) {
	s, authorize, ok := h.commandGate(w, r, commandRoute{event: "pvp_door", capability: control.PvPDoorCapability,
		quota: "pvp-door", available: h.cfg.PvPDoor != nil, unavailable: "pvp_door_unavailable"})
	if !ok {
		return
	}
	if isReadMethod(r.Method) {
		writeStatus(w, r, h.cfg.PvPDoor.PvPDoorStatus)
		return
	}
	var cmd control.PvPDoorCommand
	if !decodeCommand(w, r, &cmd) {
		return
	}
	// Lock and open are idempotent; a retry reports "unchanged" instead of acting twice.
	runCommand(h, w, r, s, cmd, authorize, commandAudit{event: "pvp_door." + cmd.Action, operationID: cmd.OperationID, reason: cmd.Reason},
		h.cfg.PvPDoor.PvPDoorCommand, func(result control.PvPDoorResult) (string, []any) { return result.Code, nil })
}

func (h *Handler) persistenceRecovery(w http.ResponseWriter, r *http.Request) {
	s, authorize, ok := h.commandGate(w, r, commandRoute{event: "persistence_recovery", capability: control.PersistenceRecoveryCapability,
		quota: "persistence-recovery", available: h.cfg.PersistenceRecovery != nil, unavailable: "persistence_recovery_unavailable"})
	if !ok {
		return
	}
	if isReadMethod(r.Method) {
		writeStatus(w, r, h.cfg.PersistenceRecovery.PersistenceRecoveryStatus)
		return
	}
	var cmd control.PersistenceRecheckCommand
	if !decodeCommand(w, r, &cmd) {
		return
	}
	// A check only reads PostgreSQL's final status; repeating it is harmless.
	runCommand(h, w, r, s, cmd, authorize, commandAudit{event: "persistence_recovery.recheck", operationID: cmd.OperationID, reason: cmd.Reason},
		h.cfg.PersistenceRecovery.PersistenceRecheck, func(result control.PersistenceRecheckResult) (string, []any) { return result.Code, nil })
}

func (h *Handler) kick(w http.ResponseWriter, r *http.Request) {
	s, authorize, ok := h.commandGate(w, r, commandRoute{event: "player.kick", capability: control.KickCapability,
		quota: "kick", available: h.cfg.Kick != nil, unavailable: "moderation_unavailable"})
	if !ok {
		return
	}
	var cmd control.KickCommand
	if !decodeCommand(w, r, &cmd) || !matchesPathUID(w, r, cmd.UID) {
		return
	}
	runCommand(h, w, r, s, cmd, authorize, commandAudit{event: "player.kick", operationID: cmd.OperationID, reason: cmd.Reason,
		details: []any{"uid", cmd.UID, "account", cmd.Account, "session_id", cmd.ExpectedSessionID}},
		h.cfg.Kick.KickCommand, func(result control.KickResult) (string, []any) {
			return result.Code, []any{"replayed", result.Replayed}
		})
}

func (h *Handler) teleport(w http.ResponseWriter, r *http.Request) {
	s, authorize, ok := h.commandGate(w, r, commandRoute{event: "player.teleport", capability: control.TeleportCapability,
		quota: "teleport", available: h.cfg.Teleport != nil, unavailable: "moderation_unavailable"})
	if !ok {
		return
	}
	var cmd control.TeleportCommand
	if !decodeCommand(w, r, &cmd) || !matchesPathUID(w, r, cmd.UID) {
		return
	}
	runCommand(h, w, r, s, cmd, authorize, commandAudit{event: "player.teleport", operationID: cmd.OperationID, reason: cmd.Reason,
		details: []any{"uid", cmd.UID, "account", cmd.Account, "session_id", cmd.ExpectedSessionID, "destination", cmd.Destination}},
		h.cfg.Teleport.TeleportCommand, func(result control.TeleportResult) (string, []any) {
			return result.Code, []any{"replayed", result.Replayed, "x", result.X, "y", result.Y}
		})
}

func matchesPathUID(w http.ResponseWriter, r *http.Request, uid string) bool {
	if uid != r.PathValue("uid") {
		writeError(w, 400, "invalid_command")
		return false
	}
	return true
}

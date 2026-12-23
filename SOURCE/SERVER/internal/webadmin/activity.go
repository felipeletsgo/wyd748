package webadmin

import (
	"context"
	"net/http"
	"strings"
	"time"

	"wydgo/internal/control"
)

// activity lists the automation evidence of online players. It changes nothing
// for a player.
func (h *Handler) activity(w http.ResponseWriter, r *http.Request) {
	s, _, ok := h.staffGate(w, r, "activity.players", h.cfg.Activity != nil, "world_unavailable", control.ActivityReadCapability)
	if !ok {
		return
	}
	account := strings.ToLower(r.URL.Query().Get("account"))
	if account != "" && !control.ValidAccountKey(account) {
		writeError(w, 400, "invalid_query")
		return
	}
	if !h.optionalReadAllowed(w) {
		return
	}
	quota := "activity:" + s.Actor
	if !h.allow(quota, 12) {
		w.Header().Set("Retry-After", "5")
		writeError(w, 429, "rate_limited")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	view, err := h.cfg.Activity.Activity(ctx, account)
	if err != nil {
		h.refund(quota)
		staffOpsTransportError(w, err)
		return
	}
	writeJSON(w, 200, view)
}

// activityRelations shows the network and the exchanges of one account.
func (h *Handler) activityRelations(w http.ResponseWriter, r *http.Request) {
	s, _, ok := h.staffGate(w, r, "activity.relations", h.cfg.ActivityRelations != nil, "relations_unavailable", control.ActivityReadCapability)
	if !ok {
		return
	}
	account, ok := pathAccount(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	relations, err := h.cfg.ActivityRelations.ReadActivityRelations(ctx, account)
	if err != nil {
		h.audit(r, "activity.relations", s.Actor, "unavailable", "target_account", account)
		writeError(w, 503, "relations_unavailable")
		return
	}
	h.audit(r, "activity.relations", s.Actor, "succeeded", "target_account", account)
	writeJSON(w, 200, relations)
}

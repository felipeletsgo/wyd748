package webadmin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"wydgo/internal/control"
)

// Premium shop staff endpoints (DOCS/protocol/premium-shop.md).

// premiumStaff authorizes a premium request for one capability and returns the
// session plus a re-check used immediately before the World mutates state.
func (h *Handler) premiumStaff(w http.ResponseWriter, r *http.Request, capability, event string) (session, func() bool, bool) {
	return h.commandGate(w, r, commandRoute{event: event, capability: capability, quota: "premium",
		available: h.cfg.Premium != nil, unavailable: "premium_unavailable"})
}

func decodeStrict(w http.ResponseWriter, r *http.Request, limit int64, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var extra any
	if decoder.Decode(target) != nil || decoder.Decode(&extra) != io.EOF {
		writeError(w, 400, "invalid_command")
		return false
	}
	return true
}

func (h *Handler) premiumShop(w http.ResponseWriter, r *http.Request) {
	s, authorize, ok := h.premiumStaff(w, r, control.PremiumCatalogCapability, "premium.catalog")
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if isReadMethod(r.Method) {
		view, err := h.cfg.Premium.PremiumCatalog(ctx)
		if err != nil {
			staffTransportError(w, err)
			return
		}
		writeJSON(w, 200, view)
		return
	}
	var cmd control.PremiumCatalogCommand
	if !decodeStrict(w, r, 8192, &cmd) {
		return
	}
	if cmd.Validate() != nil {
		writeError(w, 400, "invalid_command")
		return
	}
	h.audit(r, "premium.catalog", s.Actor, "requested", "expected_version", cmd.ExpectedCatalogVersion,
		"items", len(cmd.Items), "reason", cmd.Reason)
	result, err := h.cfg.Premium.SavePremiumCatalog(ctx, s.Actor, cmd, authorize)
	if err != nil {
		h.audit(r, "premium.catalog", s.Actor, "outcome_unknown")
		staffTransportError(w, err)
		return
	}
	h.audit(r, "premium.catalog", s.Actor, result.Code, "catalog_version", result.Catalog.CatalogVersion)
	writeJSON(w, 200, result)
}

func (h *Handler) donateAccount(w http.ResponseWriter, r *http.Request) {
	s, authorize, ok := h.premiumStaff(w, r, control.DonateCreditCapability, "donate.credit")
	if !ok {
		return
	}
	account, ok := pathAccount(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if isReadMethod(r.Method) {
		var after int64
		if values, ok := r.URL.Query()["pendingCursor"]; ok {
			owner, id, _ := strings.Cut(values[0], ".")
			n, err := strconv.ParseInt(id, 10, 64)
			if len(values) != 1 || owner != account || err != nil || n <= 0 || strconv.FormatInt(n, 10) != id {
				writeError(w, 400, "invalid_cursor")
				return
			}
			after = n
		}
		view, err := h.cfg.Premium.DonateAccount(ctx, account, after)
		if err != nil {
			staffTransportError(w, err)
			return
		}
		writeJSON(w, 200, view)
		return
	}
	var cmd control.DonateCreditCommand
	if !decodeStrict(w, r, 2048, &cmd) {
		return
	}
	if cmd.Validate() != nil || cmd.Account != account {
		writeError(w, 400, "invalid_command")
		return
	}
	h.audit(r, "donate.credit", s.Actor, "requested", "request_id", cmd.RequestID, "account", cmd.Account,
		"amount", cmd.Amount, "reason", cmd.Reason)
	result, err := h.cfg.Premium.CreditDonate(ctx, s.Actor, cmd, authorize)
	if err != nil {
		h.audit(r, "donate.credit", s.Actor, "outcome_unknown", "request_id", cmd.RequestID)
		staffTransportError(w, err)
		return
	}
	h.audit(r, "donate.credit", s.Actor, result.Code, "request_id", cmd.RequestID, "credit_id", result.CreditID,
		"replayed", result.Replayed)
	writeJSON(w, 200, result)
}

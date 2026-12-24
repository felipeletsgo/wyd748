package webadmin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/store"
)

// createPasswordLink helps a player who cannot use the recovery by email. The
// staff member never sees or selects a password (DOCS/server/staff-operations.md).
func (h *Handler) createPasswordLink(w http.ResponseWriter, r *http.Request) {
	const event = "account.password_link"
	s, key, ok := h.staffGate(w, r, event, h.cfg.PasswordLinks != nil, "recovery_unavailable", control.PasswordLinkCapability)
	if !ok {
		return
	}
	account, ok := pathAccount(w, r)
	if !ok {
		return
	}
	var body struct {
		Version  int    `json:"version"`
		AdminPIN string `json:"adminPin"`
		Language string `json:"language"`
	}
	if !decodeStrict(w, r, 256, &body) {
		return
	}
	page, supported := map[string]string{"en": "/new-password/", "pt": "/pt/new-password/"}[body.Language]
	if body.Version != 1 || !supported {
		writeError(w, 400, "invalid_command")
		return
	}
	if !h.allowAll(rateLimit{key: "password-link:" + s.Actor, limit: 5}, rateLimit{key: "password-link:global", limit: 20}) {
		w.Header().Set("Retry-After", "60")
		writeError(w, 429, "rate_limited")
		return
	}
	// The PIN protects the accounts if another person uses an open staff session.
	if !validAdminPIN(body.AdminPIN) || subtle.ConstantTimeCompare([]byte(h.cfg.AdminAccessPIN), []byte(body.AdminPIN)) != 1 {
		h.audit(r, event, s.Actor, "rejected", "target_account", account, "reason", "pin")
		writeError(w, 401, "invalid_admin_pin")
		return
	}
	// Otherwise this capability would give access to the capabilities of the others.
	entries, err := h.cfg.Staff()
	if err != nil {
		writeError(w, 503, "staff_unavailable")
		return
	}
	if _, staff := entries[account]; staff {
		h.audit(r, event, s.Actor, "rejected", "target_account", account, "reason", "staff account")
		writeError(w, 403, "staff_target")
		return
	}
	if !h.recheck(key, s, h.peer(r), control.PasswordLinkCapability)() {
		h.audit(r, event, s.Actor, "forbidden", "target_account", account)
		writeError(w, 403, "capability_required")
		return
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		writeError(w, 503, "recovery_unavailable")
		return
	}
	hash := sha256.Sum256(secret[:])
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	entry := h.auditEntry(r, event, s.Actor, "succeeded", "target_account", account)
	expires, err := h.cfg.PasswordLinks.CreatePasswordLink(ctx, account, hash[:], entry)
	if store.IsAccountMissing(err) {
		writeError(w, 404, "unknown_account")
		return
	}
	if err != nil {
		h.audit(r, event, s.Actor, "unavailable", "target_account", account)
		writeError(w, 503, "recovery_unavailable")
		return
	}
	h.logAudit(entry, "target_account", account)
	writeJSON(w, 201, control.PasswordLink{Version: 1, Account: account,
		URL: h.cfg.Origin + page + "#token=" + hex.EncodeToString(secret[:]), ExpiresAt: expires.UTC()})
}

package playerportal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"wydgo/internal/account"
)

var (
	// ErrPasswordConflict means that the stored hash is no longer the verified one.
	ErrPasswordConflict = errors.New("portal: the stored password changed")
	// ErrPasswordUnconfirmed means that the outcome of the write is unknown.
	ErrPasswordUnconfirmed = errors.New("portal: password change not confirmed")
)

// PasswordChanger replaces a stored password hash and no other account field.
// The write occurs only while currentHash is still stored. Any other error than
// ErrPasswordUnconfirmed means that the stored hash did not change.
type PasswordChanger interface {
	ChangePassword(ctx context.Context, username, currentHash, newHash string) error
}

var _ PasswordChanger = (*Database)(nil)

// ChangePassword uses the one account write that wyd_player can execute. The
// function belongs to the game schema: postgres_account_password.sql.
func (d *Database) ChangePassword(ctx context.Context, username, currentHash, newHash string) error {
	// A closed browser must not cancel a write in progress.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	var changed bool
	err := d.pool.QueryRow(ctx, `SELECT public.wyd_change_account_password($1,$2,$3)`,
		strings.ToLower(username), currentHash, newHash).Scan(&changed)
	if err == nil {
		if !changed {
			return ErrPasswordConflict
		}
		return nil
	}
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) && !strings.HasPrefix(pgerr.Code, "57P") {
		// The server answered, so the statement rolled back. Keep only the
		// code: a database message can contain a hash.
		return fmt.Errorf("portal: password change refused, SQLSTATE %s", pgerr.Code)
	}
	if stored, err := d.LoadAccount(username); err == nil && stored.PasswordHash == newHash {
		return nil
	}
	return ErrPasswordUnconfirmed
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	s, key, ok := h.current(r)
	if !ok || s.Account == "" {
		failure(w, 401, "Sign in to change your password")
		return
	}
	var body struct {
		Current      string `json:"currentPassword"`
		New          string `json:"newPassword"`
		Confirmation string `json:"newPasswordConfirmation"`
	}
	if !decode(w, r, &body) {
		return
	}
	switch {
	case len(body.New) < 8 || !account.ValidPassword(body.New):
		failure(w, 422, "New passwords must contain 8 to 10 ASCII characters without spaces")
		return
	case body.New != body.Confirmation:
		failure(w, 422, "passwords do not match")
		return
	case body.New == body.Current:
		failure(w, 422, "Choose a password different from the current one")
		return
	}
	const unavailable = "Password change unavailable; your password did not change"
	changer, ok := h.cfg.Backend.(PasswordChanger)
	if !ok {
		failure(w, 503, unavailable)
		return
	}
	outcome := func(result string) {
		slog.Info("player password change", "account", s.Account, "outcome", result, "network", logNetwork(h.peer(r)))
	}
	if !h.durableLimit(w, r, "password_change", s.Account) || !h.work(w, r, s.Account, "password") {
		outcome("not admitted")
		return
	}
	currentHash, newHash, err := h.replacementHash(s.Account, body.Current, body.New)
	if errors.Is(err, account.ErrInvalidCredentials) {
		outcome("wrong current password")
		failure(w, 403, "Current password is incorrect")
		return
	}
	if err == nil {
		err = changer.ChangePassword(r.Context(), s.Account, currentHash, newHash)
	}
	switch {
	case errors.Is(err, ErrPasswordConflict):
		outcome("conflict")
		failure(w, 409, "Your password changed in another request; sign in again")
	case errors.Is(err, ErrPasswordUnconfirmed):
		// The write can still be durable. Do not leave another session open.
		h.revokeOtherSessions(s.Account, key)
		outcome("unconfirmed")
		failure(w, 503, "Password change not confirmed; sign in with the new password, or with the previous one if it fails")
	case err != nil:
		slog.Error("player password change failed", "account", s.Account, "reason", err.Error())
		failure(w, 503, unavailable)
	default:
		revoked := h.revokeOtherSessions(s.Account, key)
		outcome("changed")
		reply(w, 200, map[string]any{"version": 1, "status": "changed", "revokedSessions": revoked})
	}
}

// replacementHash verifies the current password and hashes the new one. It
// releases the password-work slot that work reserved before any database write.
func (h *Handler) replacementHash(username, current, replacement string) (string, string, error) {
	defer func() { <-h.slots }()
	a, err := account.Authenticate(h.cfg.Backend, username, current)
	if err != nil {
		return "", "", err
	}
	hash, err := account.HashPassword(replacement)
	return a.PasswordHash, hash, err
}

func (h *Handler) revokeOtherSessions(username string, keep [32]byte) int {
	// Increment first. A sign-in that verified the previous password then sees
	// the change, even when it issues its session after this removal.
	h.passwordChanges.Add(1)
	h.mu.Lock()
	defer h.mu.Unlock()
	revoked := 0
	for key, other := range h.sessions {
		if key != keep && other.Account == username {
			delete(h.sessions, key)
			revoked++
		}
	}
	return revoked
}

// signInSuperseded reports that a password change finished during this sign-in
// and replaced the verified hash. It then removes the new session.
func (h *Handler) signInSuperseded(changesBefore uint64, username, verifiedHash, sessionID string) bool {
	if h.passwordChanges.Load() == changesBefore {
		return false
	}
	if stored, err := h.cfg.Backend.LoadAccount(username); err == nil && stored.PasswordHash == verifiedHash {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for key, other := range h.sessions {
		if other.ID == sessionID {
			delete(h.sessions, key)
		}
	}
	return true
}

// logNetwork hides the host part of an address in security records.
func logNetwork(peer string) string {
	ip, err := netip.ParseAddr(peer)
	if err != nil {
		return "unknown"
	}
	ip = ip.WithZone("").Unmap()
	bits := 48
	if ip.Is4() {
		bits = 24
	}
	return netip.PrefixFrom(ip, bits).Masked().String()
}

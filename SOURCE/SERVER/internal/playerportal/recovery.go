package playerportal

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"wydgo/internal/account"
	"wydgo/internal/authlimit"
	"wydgo/internal/model"
)

// One address can have several accounts. A message has one link for each of the
// oldest ones.
const maxResetAccounts = 10

// The database has the same rule in wyd_set_registration_email.
var emailPattern = regexp.MustCompile(`^[a-z0-9._%+-]{1,64}@([a-z0-9-]{1,63}[.])+[a-z0-9-]{2,63}$`)

func validEmail(address string) bool {
	return len(address) <= 254 && emailPattern.MatchString(address)
}

func normalEmail(address string) string { return strings.ToLower(strings.TrimSpace(address)) }

func sha256Sum(value []byte) []byte {
	sum := sha256.Sum256(value)
	return sum[:]
}

// EmailRegistrar creates an account together with its recovery address.
type EmailRegistrar interface {
	CreateAccountWithEmail(a *model.Account, email string) error
}

// PasswordRecovery stores and uses recovery links. It receives only the
// SHA-256 value of a link.
type PasswordRecovery interface {
	// StartPasswordReset stores one hash for each account of the address and
	// returns the account names in the same order.
	StartPasswordReset(ctx context.Context, email string, hashes [][]byte) ([]string, error)
	// PasswordResetAccount returns an empty name for a link that is not usable.
	PasswordResetAccount(ctx context.Context, hash []byte) (string, error)
	// CompletePasswordReset uses the link once. An empty name means that the
	// link was not usable and that no password changed.
	CompletePasswordReset(ctx context.Context, hash []byte, newHash string) (string, error)
}

var (
	_ EmailRegistrar   = (*Database)(nil)
	_ PasswordRecovery = (*Database)(nil)
)

type emailRegistration struct {
	Backend
	registrar EmailRegistrar
	email     string
}

func (r emailRegistration) CreateAccount(a *model.Account) error {
	return r.registrar.CreateAccountWithEmail(a, r.email)
}

func (d *Database) StartPasswordReset(ctx context.Context, email string, hashes [][]byte) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := d.pool.Query(ctx, `SELECT account_name FROM public.wyd_request_password_reset($1,$2) ORDER BY token_number`, email, hashes)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (d *Database) PasswordResetAccount(ctx context.Context, hash []byte) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var name *string
	if err := d.pool.QueryRow(ctx, `SELECT public.wyd_password_reset_account($1)`, hash).Scan(&name); err != nil || name == nil {
		return "", err
	}
	return *name, nil
}

func (d *Database) CompletePasswordReset(ctx context.Context, hash []byte, newHash string) (string, error) {
	// A closed browser must not cancel a write in progress.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	var name *string
	err := d.pool.QueryRow(ctx, `SELECT public.wyd_complete_password_reset($1,$2)`, hash, newHash).Scan(&name)
	var pgerr *pgconn.PgError
	switch {
	case err == nil && name == nil:
		return "", nil
	case err == nil:
		return *name, nil
	case errors.As(err, &pgerr) && !strings.HasPrefix(pgerr.Code, "57P"):
		return "", fmt.Errorf("portal: password reset refused, SQLSTATE %s", pgerr.Code)
	}
	return "", ErrPasswordUnconfirmed
}

// requestPasswordReset answers before it searches for the address. The answer
// and its time are equal for a known and an unknown address.
func (h *Handler) requestPasswordReset(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email          string `json:"email"`
		Locale         string `json:"locale"`
		TurnstileToken string `json:"turnstileToken"`
	}
	if !decodeLimited(w, r, &body, 4096) {
		return
	}
	email := normalEmail(body.Email)
	if !validEmail(email) {
		failure(w, 422, "Enter a valid email address")
		return
	}
	recovery, ok := h.cfg.Backend.(PasswordRecovery)
	if !ok || h.cfg.Mailer == nil {
		failure(w, 503, "Password recovery is not available")
		return
	}
	if !h.allow("recovery:"+authlimit.Network(h.peer(r)), 8) {
		failure(w, 429, "Please wait before trying again")
		return
	}
	// The durable quota has the global limit. Only verified requests use it, so
	// failed verifications cannot block the other players.
	if !h.verifyRecovery(w, r, body.TurnstileToken) || !h.durableLimit(w, r, "password_reset", email) {
		return
	}
	select {
	case h.recoverySlots <- struct{}{}:
	default:
		failure(w, 503, "Service busy; please try again")
		return
	}
	network := logNetwork(h.peer(r))
	h.recoveries.Go(func() {
		defer func() { <-h.recoverySlots }()
		h.sendPasswordReset(context.WithoutCancel(r.Context()), recovery, email, body.Locale == "pt", network)
	})
	reply(w, 202, map[string]any{"version": 1, "status": "accepted"})
}

// verifyRecovery limits the simultaneous requests to the verification service.
func (h *Handler) verifyRecovery(w http.ResponseWriter, r *http.Request, token string) bool {
	select {
	case h.recoveryVerifySlots <- struct{}{}:
		defer func() { <-h.recoveryVerifySlots }()
		return h.verifyHuman(w, r, h.cfg.RecoveryVerifier, token)
	default:
		failure(w, 503, "Service busy; please try again")
		return false
	}
}

// WaitRecoveries waits for the messages in progress. Call it after the server
// stops accepting requests. The player can ask again for a message that is lost.
func (h *Handler) WaitRecoveries(ctx context.Context) {
	done := make(chan struct{})
	go func() { h.recoveries.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (h *Handler) sendPasswordReset(ctx context.Context, recovery PasswordRecovery, email string, portuguese bool, network string) {
	secrets, hashes := make([]string, maxResetAccounts), make([][]byte, maxResetAccounts)
	for i := range secrets {
		secrets[i], hashes[i] = resetToken()
	}
	accounts, err := recovery.StartPasswordReset(ctx, email, hashes)
	if err != nil {
		slog.Error("password recovery failed", "reason", "database", "network", network)
		return
	}
	if len(accounts) == 0 {
		slog.Info("password recovery", "outcome", "unknown address", "network", network)
		return
	}
	// Only a message to a registered address uses this quota. Requests for
	// unknown addresses cannot exhaust it.
	if wait, err := h.cfg.AuthenticationLimiter.Admit(ctx, authlimit.MessagePolicy()); err != nil || wait > 0 {
		slog.Error("password recovery failed", "reason", "daily message quota", "unavailable", err != nil, "network", network)
		return
	}
	links := make([]string, len(accounts))
	for i := range accounts {
		// The browser does not send a fragment to a server, a log or another site.
		page := "/new-password/"
		if portuguese {
			page = "/pt" + page
		}
		links[i] = h.cfg.Origin + page + "#token=" + secrets[i]
	}
	subject, text := recoveryMessage(accounts, links, portuguese)
	for attempt := 0; ; attempt++ {
		if err = h.cfg.Mailer.Send(ctx, email, subject, text); err == nil {
			slog.Info("password recovery", "outcome", "sent", "accounts", len(accounts), "network", network)
			return
		}
		// A 5xx answer is final. Another attempt gives the same answer.
		if errors.Is(err, errEmailRefused) || attempt == len(h.recoveryRetries) {
			break
		}
		time.Sleep(h.recoveryRetries[attempt])
	}
	slog.Error("password recovery failed", "reason", err.Error(), "network", network)
}

func recoveryMessage(accounts, links []string, portuguese bool) (subject, body string) {
	subject = "WYD: create a new password"
	intro := "Hello!\n\nWe received a request to create a new password.\n"
	label, end := "Account", "\nEach link works once and expires in 30 minutes.\n"+
		"The new password opens the game and the website.\n\n"+
		"If you did not make this request, ignore this message. Your password stays the same.\n"
	if portuguese {
		subject = "WYD: criar uma nova senha"
		intro = "Olá!\n\nRecebemos um pedido para criar uma nova senha.\n"
		label, end = "Conta", "\nCada link funciona uma vez e vence em 30 minutos.\n"+
			"A nova senha vale para o jogo e para o site.\n\n"+
			"Se você não fez este pedido, ignore esta mensagem. Sua senha continua a mesma.\n"
	}
	var text strings.Builder
	text.WriteString(intro)
	for i := range accounts {
		text.WriteString("\n" + label + " " + accounts[i] + ":\n" + links[i] + "\n")
	}
	text.WriteString(end)
	return subject, text.String()
}

// completePasswordReset needs no login: the link proves access to the address.
func (h *Handler) completePasswordReset(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token        string `json:"token"`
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
	}
	const (
		unusable    = "This link expired or was already used; request a new one"
		unavailable = "Password change unavailable; your password did not change"
	)
	recovery, ok := h.cfg.Backend.(PasswordRecovery)
	if !ok {
		failure(w, 503, unavailable)
		return
	}
	hash := resetTokenHash(body.Token)
	if hash == nil {
		failure(w, 410, unusable)
		return
	}
	outcome := func(name, result string) {
		slog.Info("player password reset", "account", name, "outcome", result, "network", logNetwork(h.peer(r)))
	}
	// This limit is only for each network. A shared limit would let invalid links
	// block the other players, and nobody can guess a link of 256 bits.
	if !h.allow("reset-link:"+authlimit.Network(h.peer(r)), 8) {
		failure(w, 429, "Please wait before trying again")
		return
	}
	// Check the link before the expensive password work.
	name, err := recovery.PasswordResetAccount(r.Context(), hash)
	if err != nil {
		slog.Error("player password reset failed", "reason", "database")
		failure(w, 503, unavailable)
		return
	}
	if name == "" {
		outcome("", "unusable link")
		failure(w, 410, unusable)
		return
	}
	if !h.work(w, r, name, "reset") {
		return
	}
	newHash, err := account.HashPassword(body.New)
	<-h.slots
	changed := ""
	if err == nil {
		changed, err = recovery.CompletePasswordReset(r.Context(), hash, newHash)
	}
	switch {
	case errors.Is(err, ErrPasswordUnconfirmed):
		// The write can still be durable. Do not leave a session open.
		h.revokeOtherSessions(name, [32]byte{})
		outcome(name, "unconfirmed")
		failure(w, 503, "Password change not confirmed; sign in with the new password, or with the previous one if it fails")
	case err != nil:
		slog.Error("player password reset failed", "reason", err.Error())
		failure(w, 503, unavailable)
	case changed == "":
		outcome(name, "unusable link")
		failure(w, 410, unusable)
	default:
		h.revokeOtherSessions(name, [32]byte{})
		outcome(name, "changed")
		reply(w, 200, map[string]any{"version": 1, "status": "changed", "username": name})
	}
}

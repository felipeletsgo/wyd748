package webadmin

import (
	"net/http"
	"testing"

	"wydgo/internal/control"
)

// A refused read of player data stays in the durable history.
func TestRefusedPlayerReadsArePersisted(t *testing.T) {
	for _, action := range []string{"player.storage", "account.logins", "account.actions", "account.notes", "staff.audit"} {
		entry := control.AuditEntry{Method: http.MethodGet, Action: action, Result: "denied"}
		if !persistedAudit(entry) {
			t.Errorf("refused %s is not persisted", action)
		}
		entry.Result = "succeeded"
		if persistedAudit(entry) {
			t.Errorf("successful %s became a write", action)
		}
	}
}

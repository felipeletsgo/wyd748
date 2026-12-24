package control

import (
	"context"
	"time"
)

// PasswordLinkCapability creates a link that replaces the password of a player
// account. It gives access to that account, so grant it only to trusted staff.
const PasswordLinkCapability = "moderation.account.password"

// PasswordLinkStore stores the SHA-256 value of a link and its audit row in one
// transaction. A link without an audit row cannot exist.
type PasswordLinkStore interface {
	CreatePasswordLink(ctx context.Context, account string, hash []byte, entry AuditEntry) (expires time.Time, err error)
}

type PasswordLink struct {
	Version   int       `json:"version"`
	Account   string    `json:"account"`
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expiresAt"`
}

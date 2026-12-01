// Package tenant carries the caller's identity and Elsevier credentials
// through a request context. A tenant is one (API key, institutional token)
// pair; its ID is an HMAC so cache and quota keys never reveal the key.
package tenant

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"

	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
)

// Tenant is the per-request caller.
type Tenant struct {
	ID          string // stable, non-reversible identifier
	Credentials domain.Credentials
}

// Identifier derives tenant IDs with a server-held secret, so an attacker who
// reads Redis keys cannot confirm a guessed API key offline.
type Identifier struct{ secret []byte }

// NewIdentifier returns an Identifier keyed with secret (32+ bytes recommended).
func NewIdentifier(secret []byte) *Identifier {
	return &Identifier{secret: append([]byte(nil), secret...)}
}

// New builds the tenant for creds.
func (i *Identifier) New(creds domain.Credentials) Tenant {
	m := hmac.New(sha256.New, i.secret)
	m.Write([]byte(creds.APIKey))
	m.Write([]byte{0})
	m.Write([]byte(creds.InstToken))
	return Tenant{ID: hex.EncodeToString(m.Sum(nil))[:32], Credentials: creds}
}

type ctxKey struct{}

// With returns a context carrying t.
func With(ctx context.Context, t Tenant) context.Context { return context.WithValue(ctx, ctxKey{}, t) }

// From returns the tenant in ctx.
func From(ctx context.Context) (Tenant, bool) {
	t, ok := ctx.Value(ctxKey{}).(Tenant)
	return t, ok && t.Credentials.APIKey != ""
}

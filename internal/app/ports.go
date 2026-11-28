// Package app contains the use cases. It depends only on domain types and on
// the ports declared here; adapters (Elsevier HTTP, caches, transports)
// implement or call them.
package app

import (
	"context"

	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
)

// Meta is per-call provenance reported by the gateway.
type Meta struct {
	RetrievedAt *string // original upstream retrieval time, nil when unknown
}

// SearchRequest is a validated search page request.
type SearchRequest struct {
	Query string
	Count int
	Start int
	View  string // papers only: STANDARD or COMPLETE
}

// Gateway is the port to Elsevier. Implementations read the caller's
// credentials from the context (see package tenant).
type Gateway interface {
	SearchPapers(ctx context.Context, r SearchRequest) (domain.PaperPage, Meta, error)
	SearchAuthors(ctx context.Context, r SearchRequest) (domain.AuthorPage, Meta, error)
	SearchAffiliations(ctx context.Context, r SearchRequest) (domain.AffiliationPage, Meta, error)
	Abstract(ctx context.Context, idType, id, view string) (domain.Abstract, Meta, error)
	// ReferenceList returns nil when the response carries no bibliography.
	ReferenceList(ctx context.Context, idType, id, view string, count, start int) (*domain.ReferenceList, Meta, error)
	Author(ctx context.Context, authorID string) (domain.AuthorProfile, Meta, error)
	CitationCount(ctx context.Context, scopusID, doi string) (domain.CitationCount, Meta, error)
	CitationsOverview(ctx context.Context, scopusID string, startYear, endYear int) (domain.CitationsOverview, Meta, error)
	RateLimits(ctx context.Context) map[string]domain.RateLimit
}

type bypassKey struct{}

// BypassCache marks ctx so the gateway neither reads nor writes its cache.
func BypassCache(ctx context.Context) context.Context {
	return context.WithValue(ctx, bypassKey{}, true)
}

// CacheBypassed reports whether ctx was marked with BypassCache.
func CacheBypassed(ctx context.Context) bool {
	v, _ := ctx.Value(bypassKey{}).(bool)
	return v
}

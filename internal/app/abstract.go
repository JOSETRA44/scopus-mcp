package app

import (
	"context"

	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
	"golang.org/x/sync/errgroup"
)

// AbstractAccessNote explains a META-only fallback.
const AbstractAccessNote = "Returned metadata only (view=META). Abstract text, full author list, " +
	"and keywords depend on your Elsevier access entitlement. " +
	"Use scopus_check_access to inspect endpoint access; an institutional token may be required."

var identifierTypes = map[string]bool{"scopus_id": true, "doi": true, "eid": true, "pubmed_id": true}

func validIDType(t string) error {
	if !identifierTypes[t] {
		return domain.Validation("identifier_type must be scopus_id, doi, eid or pubmed_id.")
	}
	return nil
}

// GetAbstract fetches a paper, falling back FULL -> META on a 403.
func (s *Service) GetAbstract(ctx context.Context, idType, identifier string) (domain.Abstract, error) {
	if err := validIDType(idType); err != nil {
		return domain.Abstract{}, err
	}
	id, err := Identifier(identifier, idType)
	if err != nil {
		return domain.Abstract{}, err
	}
	a, m, err := s.gw.Abstract(ctx, idType, id, "FULL")
	if err != nil {
		if !domain.IsKind(err, domain.KindAuth) || domain.StatusOf(err) == 401 {
			return domain.Abstract{}, err
		}
		// Metadata may be available even when FULL access is denied.
		a, m, err = s.gw.Abstract(ctx, idType, id, "META")
		if err != nil {
			return domain.Abstract{}, err
		}
		a.AccessNote = AbstractAccessNote
	}
	a.Provenance = s.prov(m)
	return a, nil
}

// GetAbstracts fetches 1–25 records with bounded concurrency, preserving
// input order and per-record failures.
func (s *Service) GetAbstracts(ctx context.Context, idType string, identifiers []string, concurrency int) (domain.BatchAbstracts, error) {
	if len(identifiers) < 1 || len(identifiers) > 25 {
		return domain.BatchAbstracts{}, domain.Validation("Provide between 1 and 25 identifiers.")
	}
	if concurrency < 1 || concurrency > 5 {
		return domain.BatchAbstracts{}, domain.Validation("concurrency must be between 1 and 5.")
	}
	if err := validIDType(idType); err != nil {
		return domain.BatchAbstracts{}, err
	}
	results := make([]domain.BatchItem, len(identifiers))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(concurrency)
	for i, v := range identifiers {
		g.Go(func() error {
			a, err := s.GetAbstract(gctx, idType, v)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				results[i] = domain.BatchItem{Identifier: v, OK: false, Error: err.Error()}
				return nil
			}
			results[i] = domain.BatchItem{Identifier: v, OK: true, Data: &a}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return domain.BatchAbstracts{}, err
	}
	out := domain.BatchAbstracts{Results: results}
	for _, r := range results {
		if r.OK {
			out.Succeeded++
		}
	}
	out.Failed = len(results) - out.Succeeded
	return out, nil
}

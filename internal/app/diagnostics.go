package app

import (
	"context"
	"fmt"
	"sync"

	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
)

// Diagnostic sample records (same as the Python server).
const (
	sampleScopusID = "85180904906"
	sampleAuthorID = "7401234567"
)

// CheckAccess probes each endpoint independently with live, uncached calls.
// Results never infer other entitlements.
func (s *Service) CheckAccess(ctx context.Context) domain.AccessReport {
	ctx = BypassCache(ctx)
	year := s.now().UTC().Year()
	probes := map[string]func() error{
		"search": func() error {
			_, _, err := s.gw.SearchPapers(ctx, SearchRequest{Query: "TITLE(test)", Count: 1, View: "STANDARD"})
			return err
		},
		"abstract": func() error { _, _, err := s.gw.Abstract(ctx, "scopus_id", sampleScopusID, "FULL"); return err },
		"author":   func() error { _, _, err := s.gw.Author(ctx, sampleAuthorID); return err },
		"search-authors": func() error {
			_, _, err := s.gw.SearchAuthors(ctx, SearchRequest{Query: "AUTHLASTNAME(Smith)", Count: 1})
			return err
		},
		"search-affiliations": func() error {
			_, _, err := s.gw.SearchAffiliations(ctx, SearchRequest{Query: "AFFIL(MIT)", Count: 1})
			return err
		},
		"citation-count": func() error { _, _, err := s.gw.CitationCount(ctx, sampleScopusID, ""); return err },
		"citations": func() error {
			_, _, err := s.gw.CitationsOverview(ctx, sampleScopusID, year-1, year)
			return err
		},
	}
	caps := map[string]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for name, probe := range probes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status := classify(probe())
			mu.Lock()
			caps[name] = status
			mu.Unlock()
		}()
	}
	wg.Wait()
	return domain.AccessReport{
		Capabilities: caps,
		RateLimits:   s.gw.RateLimits(ctx),
		CheckedAt:    s.now().UTC().Format("2006-01-02T15:04:05Z07:00"),
		Note:         "Checks use sample records and API quota. Abstract checks FULL view only; META may still be available. A missing sample does not establish lack of entitlement.",
	}
}

func classify(err error) string {
	if err == nil {
		return "ok"
	}
	switch domain.KindOf(err) {
	case domain.KindAuth:
		if domain.StatusOf(err) == 401 {
			return "unauthorized: verify API key and network"
		}
		return "forbidden: verify endpoint entitlement and institutional access"
	case domain.KindRateLimit, domain.KindOverloaded:
		return "rate limited; access not verified"
	case domain.KindNetwork:
		return "network error; access not verified"
	case domain.KindNotFound:
		return "unexpected response; access not verified"
	}
	if st := domain.StatusOf(err); st != 0 && st != 200 {
		return fmt.Sprintf("API error (%d); access not verified", st)
	}
	return "unexpected response; access not verified"
}

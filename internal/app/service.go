package app

import (
	"context"
	"time"

	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
)

// Service implements every Scopus use case on top of a Gateway. It is
// stateless and safe for concurrent use; per-caller state lives in the
// context (tenant) and in the gateway's tenant-scoped stores.
type Service struct {
	gw  Gateway
	now func() time.Time
}

// NewService builds a Service.
func NewService(gw Gateway) *Service { return &Service{gw: gw, now: time.Now} }

func (s *Service) servedAt() string { return s.now().UTC().Format("2006-01-02T15:04:05Z") }

func (s *Service) prov(m Meta) domain.Provenance {
	return domain.Provenance{RetrievedAt: m.RetrievedAt, ServedAt: s.servedAt(), Source: "scopus"}
}

// pageMetadata fills pagination/completeness fields (port of _page_metadata).
func pageMetadata(p *domain.PageInfo, start int) {
	p.StartIndex = start
	next := start + p.Showing
	more := next < p.TotalResults
	p.NextStart = nil
	if more && next < OffsetMax && p.Showing > 0 {
		n := next
		p.NextStart = &n
	}
	p.Truncated = more
	p.CompleteCorpus = start == 0 && p.Showing == p.TotalResults
	switch {
	case !more:
		p.StopReason = "complete"
	case p.Showing == 0:
		p.StopReason = "empty_page"
	case next >= OffsetMax:
		p.StopReason = "offset_limit"
	default:
		p.StopReason = "page_limit"
	}
}

// SearchPapers runs one page of a document search.
func (s *Service) SearchPapers(ctx context.Context, query string, count, start int, view string) (domain.PaperPage, error) {
	q, err := SearchInput(query, count, start, view)
	if err != nil {
		return domain.PaperPage{}, err
	}
	page, m, err := s.gw.SearchPapers(ctx, SearchRequest{Query: q, Count: count, Start: start, View: view})
	if err != nil {
		return domain.PaperPage{}, err
	}
	pageMetadata(&page.PageInfo, start)
	page.Provenance = s.prov(m)
	for i := range page.Papers {
		page.Papers[i].RetrievedAt, page.Papers[i].Source = m.RetrievedAt, "scopus"
	}
	return page, nil
}

// SearchAuthors runs one page of an author search.
func (s *Service) SearchAuthors(ctx context.Context, query string, count, start int) (domain.AuthorPage, error) {
	q, err := SearchInput(query, count, start, "STANDARD")
	if err != nil {
		return domain.AuthorPage{}, err
	}
	page, m, err := s.gw.SearchAuthors(ctx, SearchRequest{Query: q, Count: count, Start: start})
	if err != nil {
		return domain.AuthorPage{}, err
	}
	pageMetadata(&page.PageInfo, start)
	page.Provenance = s.prov(m)
	for i := range page.Authors {
		page.Authors[i].RetrievedAt, page.Authors[i].Source = m.RetrievedAt, "scopus"
	}
	return page, nil
}

// SearchAffiliations runs one page of an institution search.
func (s *Service) SearchAffiliations(ctx context.Context, query string, count, start int) (domain.AffiliationPage, error) {
	q, err := SearchInput(query, count, start, "STANDARD")
	if err != nil {
		return domain.AffiliationPage{}, err
	}
	page, m, err := s.gw.SearchAffiliations(ctx, SearchRequest{Query: q, Count: count, Start: start})
	if err != nil {
		return domain.AffiliationPage{}, err
	}
	pageMetadata(&page.PageInfo, start)
	page.Provenance = s.prov(m)
	for i := range page.Affiliations {
		page.Affiliations[i].RetrievedAt, page.Affiliations[i].Source = m.RetrievedAt, "scopus"
	}
	return page, nil
}

// GetAuthor retrieves an author profile.
func (s *Service) GetAuthor(ctx context.Context, authorID string) (domain.AuthorProfile, error) {
	id, err := Identifier(authorID, "author_id")
	if err != nil {
		return domain.AuthorProfile{}, err
	}
	p, m, err := s.gw.Author(ctx, id)
	if err != nil {
		return domain.AuthorProfile{}, err
	}
	p.Provenance = s.prov(m)
	return p, nil
}

// GetCitationCount returns a paper's citation total. Exactly one of
// scopusID or doi must be set.
func (s *Service) GetCitationCount(ctx context.Context, scopusID, doi string) (domain.CitationCount, error) {
	if (scopusID == "") == (doi == "") {
		return domain.CitationCount{}, domain.Validation("Provide exactly one of: scopus_id or doi.")
	}
	var err error
	if scopusID != "" {
		scopusID, err = Identifier(scopusID, "scopus_id")
	} else {
		doi, err = Identifier(doi, "doi")
	}
	if err != nil {
		return domain.CitationCount{}, err
	}
	cc, m, err := s.gw.CitationCount(ctx, scopusID, doi)
	if err != nil {
		return domain.CitationCount{}, err
	}
	cc.Provenance = s.prov(m)
	return cc, nil
}

// GetCitationsOverview returns a yearly citation timeline. endYear 0 means
// the current year.
func (s *Service) GetCitationsOverview(ctx context.Context, scopusID string, startYear, endYear int) (domain.CitationsOverview, error) {
	current := s.now().UTC().Year()
	if endYear == 0 {
		endYear = current
	}
	if startYear < 1960 || endYear > current {
		return domain.CitationsOverview{}, domain.Validation("Citation years must be between 1960 and the current year.")
	}
	if startYear > endYear {
		return domain.CitationsOverview{}, domain.Validation("start_year must be less than or equal to end_year.")
	}
	id, err := Identifier(scopusID, "scopus_id")
	if err != nil {
		return domain.CitationsOverview{}, err
	}
	o, m, err := s.gw.CitationsOverview(ctx, id, startYear, endYear)
	if err != nil {
		return domain.CitationsOverview{}, err
	}
	o.Provenance = s.prov(m)
	return o, nil
}

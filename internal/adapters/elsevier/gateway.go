package elsevier

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	"github.com/JOSETRA44/scopus-mcp-server/internal/app"
	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
)

var _ app.Gateway = (*Client)(nil)

// AbstractPath builds the abstract retrieval path for a validated identifier.
func AbstractPath(idType, id string) (string, error) {
	switch idType {
	case "scopus_id", "eid", "pubmed_id":
		return "/content/abstract/" + idType + "/" + id, nil
	case "doi":
		return "/content/abstract/doi/" + url.PathEscape(id), nil
	}
	return "", domain.Validation("Unsupported identifier type.")
}

func searchParams(r app.SearchRequest, withView bool) url.Values {
	p := url.Values{"query": {r.Query}, "count": {strconv.Itoa(r.Count)}, "start": {strconv.Itoa(r.Start)}}
	if withView && r.View != "" {
		p.Set("view", r.View)
	}
	return p
}

func meta(r response) app.Meta { return app.Meta{RetrievedAt: r.retrievedAt} }

func (c *Client) SearchPapers(ctx context.Context, r app.SearchRequest) (domain.PaperPage, app.Meta, error) {
	res, err := c.get(ctx, "/content/search/scopus", searchParams(r, true))
	if err != nil {
		return domain.PaperPage{}, app.Meta{}, err
	}
	page, err := MapSearchResults(res.body, r.Query)
	return page, meta(res), err
}

func (c *Client) SearchAuthors(ctx context.Context, r app.SearchRequest) (domain.AuthorPage, app.Meta, error) {
	res, err := c.get(ctx, "/content/search/author", searchParams(r, false))
	if err != nil {
		return domain.AuthorPage{}, app.Meta{}, err
	}
	page, err := MapAuthorSearch(res.body, r.Query)
	return page, meta(res), err
}

func (c *Client) SearchAffiliations(ctx context.Context, r app.SearchRequest) (domain.AffiliationPage, app.Meta, error) {
	res, err := c.get(ctx, "/content/search/affiliation", searchParams(r, false))
	if err != nil {
		return domain.AffiliationPage{}, app.Meta{}, err
	}
	page, err := MapAffiliationSearch(res.body, r.Query)
	return page, meta(res), err
}

func (c *Client) Abstract(ctx context.Context, idType, id, view string) (domain.Abstract, app.Meta, error) {
	path, err := AbstractPath(idType, id)
	if err != nil {
		return domain.Abstract{}, app.Meta{}, err
	}
	res, err := c.get(ctx, path, url.Values{"view": {view}})
	if err != nil {
		return domain.Abstract{}, app.Meta{}, err
	}
	a, err := MapAbstract(res.body)
	return a, meta(res), err
}

func (c *Client) ReferenceList(ctx context.Context, idType, id, view string, count, start int) (*domain.ReferenceList, app.Meta, error) {
	path, err := AbstractPath(idType, id)
	if err != nil {
		return nil, app.Meta{}, err
	}
	params := url.Values{"view": {view}}
	if view == "REF" {
		params.Set("refcount", strconv.Itoa(count))
		params.Set("startref", strconv.Itoa(start))
	}
	res, err := c.get(ctx, path, params)
	if err != nil {
		return nil, app.Meta{}, err
	}
	l, err := MapReferenceList(res.body)
	return l, meta(res), err
}

func (c *Client) Author(ctx context.Context, authorID string) (domain.AuthorProfile, app.Meta, error) {
	res, err := c.get(ctx, "/content/author/author_id/"+authorID, url.Values{"view": {"ENHANCED"}})
	if err != nil {
		return domain.AuthorProfile{}, app.Meta{}, err
	}
	p, err := MapAuthorProfile(res.body)
	return p, meta(res), err
}

func (c *Client) CitationCount(ctx context.Context, scopusID, doi string) (domain.CitationCount, app.Meta, error) {
	p := url.Values{}
	if scopusID != "" {
		p.Set("scopus_id", scopusID)
	} else {
		p.Set("doi", doi)
	}
	res, err := c.get(ctx, "/content/abstract/citation-count", p)
	if err != nil {
		return domain.CitationCount{}, app.Meta{}, err
	}
	cc, err := MapCitationCount(res.body)
	return cc, meta(res), err
}

func (c *Client) CitationsOverview(ctx context.Context, scopusID string, startYear, endYear int) (domain.CitationsOverview, app.Meta, error) {
	res, err := c.get(ctx, "/content/abstract/citations", url.Values{
		"scopus_id":  {scopusID},
		"date":       {fmt.Sprintf("%d-%d", startYear, endYear)},
		"httpAccept": {"application/json"},
	})
	if err != nil {
		return domain.CitationsOverview{}, app.Meta{}, err
	}
	o, err := MapCitationsOverview(res.body)
	return o, meta(res), err
}

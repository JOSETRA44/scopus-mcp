package app

import (
	"context"
	"regexp"
	"sort"
	"strings"

	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
	"golang.org/x/sync/errgroup"
)

// GetReferences returns one page of a paper's bibliography. Unavailable
// metadata is reported as an error, never as an empty bibliography.
func (s *Service) GetReferences(ctx context.Context, identifier, idType string, count, start int) (domain.References, error) {
	if count < 1 || count > 100 || start < 0 {
		return domain.References{}, domain.Validation("Reference count must be 1–100 and start must be nonnegative.")
	}
	if err := validIDType(idType); err != nil {
		return domain.References{}, err
	}
	id, err := Identifier(identifier, idType)
	if err != nil {
		return domain.References{}, err
	}
	list, m, err := s.gw.ReferenceList(ctx, idType, id, "REF", count, start)
	if err != nil {
		return domain.References{}, err
	}
	if list == nil {
		// FULL can hold the original bibliography when resolved REF data is absent.
		list, m, err = s.gw.ReferenceList(ctx, idType, id, "FULL", count, start)
		if err != nil {
			return domain.References{}, err
		}
	}
	if list == nil {
		return domain.References{}, domain.MalformedUpstream("Reference metadata is unavailable for this record or entitlement; this does not mean the paper has no references.")
	}
	entries := list.Entries
	if len(entries) == 0 && (list.Total == nil || (*list.Total != 0 && start < *list.Total)) {
		return domain.References{}, domain.MalformedUpstream("Scopus reported no reference entries, but did not confirm an empty bibliography. Access or resolution may be incomplete.")
	}
	if list.View == "FULL" {
		lo, hi := min(start, len(entries)), min(start+count, len(entries))
		entries = entries[lo:hi]
	} else if len(entries) > count {
		entries = entries[:count]
	}
	if entries == nil {
		entries = []domain.Reference{}
	}
	next := start + len(entries)
	var truncated *bool
	if list.Total != nil {
		t := next < *list.Total
		truncated = &t
	}
	var nextStart *int
	if len(entries) > 0 && (truncated == nil || *truncated) {
		nextStart = &next
	}
	return domain.References{
		Identifier: id, IdentifierType: idType, References: entries, Showing: len(entries),
		TotalReferences: list.Total, StartIndex: start, NextStart: nextStart, Truncated: truncated,
		View: list.View, Source: "scopus", RetrievedAt: m.RetrievedAt,
		Limitations: []string{
			"Only references exposed by Elsevier for this record and access entitlement are returned. Unresolved references may lack identifiers or titles.",
			"A null total or truncated value means completeness is unknown.",
		},
	}, nil
}

// GetCitingDocuments searches documents citing scopusID via REFEID.
func (s *Service) GetCitingDocuments(ctx context.Context, scopusID string, count, start int) (domain.CitingDocuments, error) {
	id, err := Identifier(scopusID, "scopus_id")
	if err != nil {
		return domain.CitingDocuments{}, err
	}
	page, err := s.SearchPapers(ctx, "REFEID(2-s2.0-"+id+")", count, start, "STANDARD")
	if err != nil {
		return domain.CitingDocuments{}, err
	}
	return domain.CitingDocuments{
		PaperPage: page, CitedScopusID: id,
		Limitations: []string{
			"REFEID requires an Elsevier entitlement; an API key alone may not permit this search.",
			"Results describe citations indexed by Scopus, not every citation worldwide.",
		},
	}, nil
}

// Harvest is the completeness summary of a multi-page walk.
type Harvest struct {
	TotalResults   int
	Truncated      bool
	StopReason     string
	NextStart      *int
	DuplicateCount int
	CompleteCorpus bool
	RetrievalTimes []string
}

// harvestWaveSize is how many pages are requested concurrently per wave; the
// gateway's per-tenant limiter still bounds the real upstream rate.
const harvestWaveSize = 4

// HarvestPapers walks search pages (deduplicating on scopus_id, since Scopus
// can shift results between pages) and calls emit for each paper.
func (s *Service) HarvestPapers(ctx context.Context, query string, maxRows, start int, view string, emit func(domain.Paper)) (Harvest, error) {
	q, err := SearchInput(query, 1, start, view)
	if err != nil {
		return Harvest{}, err
	}
	if maxRows < 1 {
		return Harvest{}, domain.Validation("max_rows must be positive.")
	}
	var (
		total, emitted, duplicates int
		seen                       = map[string]bool{}
		times                      = map[string]bool{}
		offset                     = start
		stopped                    bool
	)
	for !stopped && emitted < maxRows && offset < OffsetMax {
		// Plan a wave of pages from the current offset.
		type plan struct{ start, count int }
		var plans []plan
		o, remaining := offset, maxRows-emitted
		for len(plans) < harvestWaveSize && remaining > 0 && o < OffsetMax {
			if total > 0 && o >= total {
				break
			}
			c := min(PageMax, remaining, OffsetMax-o)
			plans = append(plans, plan{o, c})
			o += c
			remaining -= c
			if total == 0 && len(plans) == 1 && offset == start {
				break // first call: learn the total before fanning out
			}
		}
		if len(plans) == 0 {
			break
		}
		pages := make([]domain.PaperPage, len(plans))
		metas := make([]Meta, len(plans))
		g, gctx := errgroup.WithContext(ctx)
		for i, p := range plans {
			g.Go(func() error {
				pg, m, err := s.gw.SearchPapers(gctx, SearchRequest{Query: q, Count: p.count, Start: p.start, View: view})
				pages[i], metas[i] = pg, m
				return err
			})
		}
		if err := g.Wait(); err != nil {
			return Harvest{}, err
		}
		for i, pg := range pages {
			if metas[i].RetrievedAt != nil {
				times[*metas[i].RetrievedAt] = true
			}
			total = pg.TotalResults
			if len(pg.Papers) == 0 {
				stopped = true
				break
			}
			for _, p := range pg.Papers {
				if p.ScopusID != "" && seen[p.ScopusID] {
					duplicates++
					continue
				}
				if p.ScopusID != "" {
					seen[p.ScopusID] = true
				}
				p.RetrievedAt, p.Source = metas[i].RetrievedAt, "scopus"
				emit(p)
				emitted++
				if emitted >= maxRows {
					break
				}
			}
			offset = plans[i].start + len(pg.Papers)
			if emitted >= maxRows || (total > 0 && offset >= total) {
				stopped = true
				break
			}
		}
	}
	h := Harvest{TotalResults: total, Truncated: offset < total, DuplicateCount: duplicates, StopReason: "complete"}
	if h.Truncated {
		switch {
		case offset >= OffsetMax:
			h.StopReason = "offset_limit"
		case emitted >= maxRows:
			h.StopReason = "max_rows"
		default:
			h.StopReason = "empty_page"
		}
		if offset < OffsetMax {
			n := offset
			h.NextStart = &n
		}
	}
	h.CompleteCorpus = start == 0 && emitted == total && !h.Truncated
	for t := range times {
		h.RetrievalTimes = append(h.RetrievalTimes, t)
	}
	sort.Strings(h.RetrievalTimes)
	if h.RetrievalTimes == nil {
		h.RetrievalTimes = []string{}
	}
	return h, nil
}

var reYear = regexp.MustCompile(`^\d{4}(?:-|$)`)

// AnalyzeResults aggregates a bounded search corpus.
func (s *Service) AnalyzeResults(ctx context.Context, query string, maxRows, start int, view string) (domain.CorpusAnalysis, error) {
	if maxRows < 1 || maxRows > 5000 {
		return domain.CorpusAnalysis{}, domain.Validation("max_rows must be between 1 and 5000.")
	}
	byYear, byPub, byAff := map[string]int{}, map[string]int{}, map[string]int{}
	names := map[string]*string{}
	unknown := map[string]int{"year": 0, "publication": 0, "affiliation": 0}
	count := 0
	startedAt := s.now().UTC().Format("2006-01-02T15:04:05.000000Z07:00")
	h, err := s.HarvestPapers(ctx, query, maxRows, start, view, func(p domain.Paper) {
		count++
		if reYear.MatchString(p.CoverDate) {
			byYear[p.CoverDate[:4]]++
		} else {
			unknown["year"]++
		}
		if pub := strings.TrimSpace(p.Publication); pub != "" {
			byPub[pub]++
		} else {
			unknown["publication"]++
		}
		keys := map[string]bool{}
		for _, a := range p.Affiliations {
			var key string
			name := trimPtr(a.Name)
			if id := trimPtr(a.AffiliationID); id != nil {
				key = "id:" + *id
			} else if name != nil {
				key = "name:" + *name
			}
			if key != "" {
				keys[key] = true
				names[key] = name
			}
		}
		if len(keys) == 0 {
			unknown["affiliation"]++
		}
		for k := range keys {
			byAff[k]++
		}
	})
	if err != nil {
		return domain.CorpusAnalysis{}, err
	}
	affs := make([]domain.AffiliationCount, 0, len(byAff))
	for k, n := range byAff {
		affs = append(affs, domain.AffiliationCount{Key: k, Name: names[k], Documents: n})
	}
	sort.Slice(affs, func(i, j int) bool {
		if affs[i].Documents != affs[j].Documents {
			return affs[i].Documents > affs[j].Documents
		}
		return affs[i].Key < affs[j].Key
	})
	var retrievedAt *string
	if len(h.RetrievalTimes) > 0 {
		retrievedAt = &h.RetrievalTimes[0]
	}
	return domain.CorpusAnalysis{
		Query: strings.TrimSpace(query), Source: "scopus", View: view,
		CorpusSize: count, RequestedMaxRows: maxRows,
		TotalResults: h.TotalResults, Truncated: h.Truncated, CompleteCorpus: h.CompleteCorpus,
		DuplicateCount: h.DuplicateCount, RetrievalTimes: h.RetrievalTimes, StopReason: h.StopReason,
		NextStart: h.NextStart, StartIndex: start,
		ByYear: byYear, ByPublication: byPub, ByAffiliation: affs, Unknown: unknown,
		StartedAt: startedAt, CompletedAt: s.now().UTC().Format("2006-01-02T15:04:05.000000Z07:00"),
		RetrievedAt: retrievedAt,
		Limitations: []string{
			"Descriptive counts apply only to the retrieved corpus, in API result order; a truncated corpus is not a random sample or a global estimate.",
			"Year uses cover_date and publication groups exact source-title strings, including non-journal sources.",
			"Affiliations count each distinct institution once per document. One paper may count toward multiple institutions; unknown counts mark papers without usable affiliation metadata.",
			"STANDARD and COMPLETE views expose different metadata according to entitlement. Missing metadata is unknown, not zero activity.",
		},
	}, nil
}

func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	s := strings.TrimSpace(*p)
	if s == "" {
		return nil
	}
	return &s
}

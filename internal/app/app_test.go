package app

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
)

// fakeGateway is an in-memory Gateway for use-case tests.
type fakeGateway struct {
	mu        sync.Mutex
	searches  []SearchRequest
	total     int
	pageFn    func(r SearchRequest) []domain.Paper
	abstract  func(idType, id, view string) (domain.Abstract, error)
	overview  []int
	inflight  atomic.Int32
	maxInflow atomic.Int32
	refs      func(view string) *domain.ReferenceList
}

func ts(s string) *string { return &s }

func (f *fakeGateway) SearchPapers(_ context.Context, r SearchRequest) (domain.PaperPage, Meta, error) {
	f.mu.Lock()
	f.searches = append(f.searches, r)
	f.mu.Unlock()
	var papers []domain.Paper
	if f.pageFn != nil {
		papers = f.pageFn(r)
	} else {
		for i := r.Start; i < min(r.Start+r.Count, f.total); i++ {
			papers = append(papers, domain.Paper{ScopusID: fmt.Sprint(i), CoverDate: "2024-01-01", Publication: "Nature"})
		}
	}
	return domain.PaperPage{PageInfo: domain.PageInfo{TotalResults: f.total, Showing: len(papers)}, Papers: papers},
		Meta{RetrievedAt: ts(fmt.Sprintf("2026-01-01T00:00:%02dZ", r.Start%60))}, nil
}
func (f *fakeGateway) SearchAuthors(_ context.Context, r SearchRequest) (domain.AuthorPage, Meta, error) {
	f.mu.Lock()
	f.searches = append(f.searches, r)
	f.mu.Unlock()
	return domain.AuthorPage{PageInfo: domain.PageInfo{TotalResults: 30, Showing: 1}, Authors: []domain.Author{{AuthorID: "123"}}}, Meta{}, nil
}
func (f *fakeGateway) SearchAffiliations(context.Context, SearchRequest) (domain.AffiliationPage, Meta, error) {
	return domain.AffiliationPage{}, Meta{}, nil
}
func (f *fakeGateway) Abstract(_ context.Context, idType, id, view string) (domain.Abstract, Meta, error) {
	n := f.inflight.Add(1)
	defer f.inflight.Add(-1)
	for {
		m := f.maxInflow.Load()
		if n <= m || f.maxInflow.CompareAndSwap(m, n) {
			break
		}
	}
	time.Sleep(5 * time.Millisecond)
	a, err := f.abstract(idType, id, view)
	return a, Meta{RetrievedAt: ts("2025-01-01T00:00:00Z")}, err
}
func (f *fakeGateway) ReferenceList(_ context.Context, _, _, view string, _, _ int) (*domain.ReferenceList, Meta, error) {
	return f.refs(view), Meta{}, nil
}
func (f *fakeGateway) Author(context.Context, string) (domain.AuthorProfile, Meta, error) {
	return domain.AuthorProfile{}, Meta{}, nil
}
func (f *fakeGateway) CitationCount(context.Context, string, string) (domain.CitationCount, Meta, error) {
	return domain.CitationCount{}, Meta{}, nil
}
func (f *fakeGateway) CitationsOverview(_ context.Context, _ string, s, e int) (domain.CitationsOverview, Meta, error) {
	f.overview = []int{s, e}
	return domain.CitationsOverview{}, Meta{}, nil
}
func (f *fakeGateway) RateLimits(context.Context) map[string]domain.RateLimit { return nil }

func TestIdentifiersCannotModifyRequestPaths(t *testing.T) {
	for _, c := range [][2]string{{"../123", "scopus_id"}, {"12?view=FULL", "author_id"}, {" ", "doi"}, {"10.1/a b", "doi"}} {
		if _, err := Identifier(c[0], c[1]); !domain.IsKind(err, domain.KindValidation) {
			t.Errorf("%q (%s) must be rejected", c[0], c[1])
		}
	}
	for in, want := range map[[2]string]string{
		{"SCOPUS_ID:85", "scopus_id"}:           "85",
		{"https://doi.org/10.1000/xyz", "doi"}:  "10.1000/xyz",
		{"2-s2.0-123", "eid"}:                   "2-s2.0-123",
		{"AUTHOR_ID:7", "author_id"}:            "7",
	} {
		if got, err := Identifier(in[0], in[1]); err != nil || got != want {
			t.Errorf("Identifier(%v)=%q,%v want %q", in, got, err, want)
		}
	}
}

func TestSearchValidation(t *testing.T) {
	s := NewService(&fakeGateway{})
	for _, c := range []struct {
		q           string
		count, start int
		view        string
	}{{"", 10, 0, "STANDARD"}, {"x", 0, 0, "STANDARD"}, {"x", 26, 0, "STANDARD"}, {"x", 25, 4990, "STANDARD"}, {"x", 1, 0, "FULL"}} {
		if _, err := s.SearchPapers(context.Background(), c.q, c.count, c.start, c.view); !domain.IsKind(err, domain.KindValidation) {
			t.Errorf("%+v must be rejected", c)
		}
	}
}

func TestPageMetadata(t *testing.T) {
	gw := &fakeGateway{total: 30}
	s := NewService(gw)
	p, err := s.SearchPapers(context.Background(), "x", 25, 0, "STANDARD")
	if err != nil {
		t.Fatal(err)
	}
	if !p.Truncated || p.NextStart == nil || *p.NextStart != 25 || p.StopReason != "page_limit" || p.CompleteCorpus {
		t.Fatalf("first page: %+v", p.PageInfo)
	}
	if p.Papers[0].RetrievedAt == nil || p.Papers[0].Source != "scopus" || p.ServedAt == "" {
		t.Fatal("provenance missing")
	}
	p, _ = s.SearchPapers(context.Background(), "x", 25, 25, "STANDARD")
	if p.Truncated || p.NextStart != nil || p.StopReason != "complete" {
		t.Fatalf("last page: %+v", p.PageInfo)
	}
}

func TestAuthorPageCanContinue(t *testing.T) {
	gw := &fakeGateway{}
	p, err := NewService(gw).SearchAuthors(context.Background(), "AUTHLASTNAME(Smith)", 1, 25)
	if err != nil {
		t.Fatal(err)
	}
	if gw.searches[0].Start != 25 || p.NextStart == nil || *p.NextStart != 26 {
		t.Fatalf("start=%d next=%v", gw.searches[0].Start, p.NextStart)
	}
}

func TestDefaultCitationsEndAtCurrentYear(t *testing.T) {
	gw := &fakeGateway{}
	if _, err := NewService(gw).GetCitationsOverview(context.Background(), "123", 2000, 0); err != nil {
		t.Fatal(err)
	}
	if gw.overview[1] != time.Now().UTC().Year() {
		t.Fatalf("end year %v", gw.overview)
	}
	if _, err := NewService(gw).GetCitationsOverview(context.Background(), "123", 2020, 2010); err == nil {
		t.Fatal("start > end must fail")
	}
}

func TestCitationCountNeedsExactlyOneIdentifier(t *testing.T) {
	s := NewService(&fakeGateway{})
	for _, c := range [][2]string{{"", ""}, {"1", "10.1/x"}} {
		if _, err := s.GetCitationCount(context.Background(), c[0], c[1]); !domain.IsKind(err, domain.KindValidation) {
			t.Errorf("%v must fail", c)
		}
	}
}

func TestAbstractFallsBackToMetaOn403Only(t *testing.T) {
	var views []string
	var mu sync.Mutex
	gw := &fakeGateway{abstract: func(_, _, view string) (domain.Abstract, error) {
		mu.Lock()
		views = append(views, view)
		mu.Unlock()
		if view == "FULL" {
			return domain.Abstract{}, domain.NewError(domain.KindAuth, 403, "forbidden")
		}
		return domain.Abstract{Title: "t"}, nil
	}}
	a, err := NewService(gw).GetAbstract(context.Background(), "scopus_id", "1")
	if err != nil || a.AccessNote == "" || strings.Join(views, ",") != "FULL,META" {
		t.Fatalf("fallback: %+v %v %v", a, err, views)
	}
	gw.abstract = func(_, _, _ string) (domain.Abstract, error) {
		return domain.Abstract{}, domain.NewError(domain.KindAuth, 401, "bad key")
	}
	if _, err := NewService(gw).GetAbstract(context.Background(), "scopus_id", "1"); domain.StatusOf(err) != 401 {
		t.Fatalf("401 must not fall back: %v", err)
	}
}

func TestBatchPreservesOrderAndBoundsConcurrency(t *testing.T) {
	gw := &fakeGateway{abstract: func(_, id, _ string) (domain.Abstract, error) {
		return domain.Abstract{ScopusID: id}, nil
	}}
	res, err := NewService(gw).GetAbstracts(context.Background(), "scopus_id", []string{"1", "bad", "2", "3"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range res.Results {
		got = append(got, r.Identifier)
	}
	if strings.Join(got, ",") != "1,bad,2,3" || res.Failed != 1 || res.Succeeded != 3 {
		t.Fatalf("batch: %+v", res)
	}
	if gw.maxInflow.Load() > 2 {
		t.Fatalf("concurrency exceeded: %d", gw.maxInflow.Load())
	}
}

func TestHarvestReportsOffsetTruncation(t *testing.T) {
	gw := &fakeGateway{total: 10000}
	var n int
	h, err := NewService(gw).HarvestPapers(context.Background(), "x", 5000, 4990, "STANDARD", func(domain.Paper) { n++ })
	if err != nil {
		t.Fatal(err)
	}
	if n != 10 || !h.Truncated || h.StopReason != "offset_limit" || h.NextStart != nil {
		t.Fatalf("harvest: n=%d %+v", n, h)
	}
}

func TestHarvestDeduplicatesAndRespectsMaxRows(t *testing.T) {
	gw := &fakeGateway{total: 60, pageFn: func(r SearchRequest) []domain.Paper {
		var ps []domain.Paper
		for i := r.Start; i < min(r.Start+r.Count, 60); i++ {
			id := i
			if i == 30 {
				id = 29 // shifted duplicate across pages
			}
			ps = append(ps, domain.Paper{ScopusID: fmt.Sprint(id)})
		}
		return ps
	}}
	seen := map[string]bool{}
	h, err := NewService(gw).HarvestPapers(context.Background(), "x", 100, 0, "STANDARD", func(p domain.Paper) {
		if seen[p.ScopusID] {
			t.Errorf("duplicate emitted: %s", p.ScopusID)
		}
		seen[p.ScopusID] = true
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 59 || h.DuplicateCount != 1 || h.Truncated || h.StopReason != "complete" {
		t.Fatalf("seen=%d %+v", len(seen), h)
	}
	var n int
	h, _ = NewService(&fakeGateway{total: 60}).HarvestPapers(context.Background(), "x", 30, 0, "STANDARD", func(domain.Paper) { n++ })
	if n != 30 || h.StopReason != "max_rows" || *h.NextStart != 30 {
		t.Fatalf("max rows: n=%d %+v", n, h)
	}
}

func TestAnalyzeResults(t *testing.T) {
	gw := &fakeGateway{total: 3, pageFn: func(r SearchRequest) []domain.Paper {
		return []domain.Paper{
			{ScopusID: "1", CoverDate: "2024-02-01", Publication: "Nature", Affiliations: []domain.AffiliationRef{{AffiliationID: ts("60"), Name: ts("MIT")}, {AffiliationID: ts("60"), Name: ts("MIT")}}},
			{ScopusID: "2", CoverDate: "", Publication: "Nature"},
			{ScopusID: "3", CoverDate: "2023", Publication: " ", Affiliations: []domain.AffiliationRef{{Name: ts("Harvard")}}},
		}
	}}
	a, err := NewService(gw).AnalyzeResults(context.Background(), " x ", 100, 0, "STANDARD")
	if err != nil {
		t.Fatal(err)
	}
	if a.CorpusSize != 3 || a.ByYear["2024"] != 1 || a.ByYear["2023"] != 1 || a.Unknown["year"] != 1 ||
		a.ByPublication["Nature"] != 2 || a.Unknown["publication"] != 1 || a.Unknown["affiliation"] != 1 || !a.CompleteCorpus {
		t.Fatalf("analysis: %+v", a)
	}
	if a.ByAffiliation[0].Key != "id:60" || a.ByAffiliation[0].Documents != 1 || a.ByAffiliation[1].Key != "name:Harvard" {
		t.Fatalf("affiliations: %+v", a.ByAffiliation)
	}
	if _, err := NewService(gw).AnalyzeResults(context.Background(), "x", 5001, 0, "STANDARD"); err == nil {
		t.Fatal("max_rows bound")
	}
}

func TestReferencesFallBackToFullAndSlice(t *testing.T) {
	total := 3
	gw := &fakeGateway{refs: func(view string) *domain.ReferenceList {
		if view == "REF" {
			return nil
		}
		return &domain.ReferenceList{View: "FULL", Total: &total, Entries: []domain.Reference{{Title: ts("a")}, {Title: ts("b")}, {Title: ts("c")}}}
	}}
	r, err := NewService(gw).GetReferences(context.Background(), "1", "scopus_id", 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if r.View != "FULL" || r.Showing != 2 || *r.References[0].Title != "b" || *r.Truncated || r.NextStart != nil {
		t.Fatalf("refs: %+v", r)
	}
	gw.refs = func(string) *domain.ReferenceList { return nil }
	if _, err := NewService(gw).GetReferences(context.Background(), "1", "scopus_id", 2, 0); err == nil {
		t.Fatal("unavailable bibliography must be an error, not empty")
	}
}

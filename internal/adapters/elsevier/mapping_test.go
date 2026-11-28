package elsevier

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
)

func obj(t *testing.T, s string) map[string]any {
	t.Helper()
	m, err := decodeObject([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

const searchSample = `{"search-results":{"opensearch:totalResults":"2","opensearch:itemsPerPage":"2","opensearch:startIndex":"0","entry":[
 {"dc:identifier":"SCOPUS_ID:85001","eid":"2-s2.0-85001","dc:title":"Machine Learning in Medicine","dc:creator":"Smith, J.",
  "prism:publicationName":"Nature Medicine","prism:coverDate":"2024-01-01","prism:doi":"10.1038/s41591-024-00001-0",
  "citedby-count":"42","openaccess":"1","link":[{"@ref":"scopus","@href":"https://www.scopus.com/record/85001"}]},
 {"dc:identifier":"SCOPUS_ID:85002","eid":"2-s2.0-85002","dc:title":"Deep Learning Survey","dc:creator":"Jones, A.",
  "prism:publicationName":"IEEE TPAMI","prism:coverDate":"2023-06-01","citedby-count":"120","openaccess":"0","link":[]}]}}`

func TestMapSearchResults(t *testing.T) {
	p, err := MapSearchResults(obj(t, searchSample), "TITLE(test)")
	if err != nil {
		t.Fatal(err)
	}
	if p.TotalResults != 2 || p.Showing != 2 || p.StartIndex != 0 || p.Query != "TITLE(test)" {
		t.Fatalf("page info: %+v", p.PageInfo)
	}
	a := p.Papers[0]
	if a.ScopusID != "85001" || a.Title != "Machine Learning in Medicine" || a.DOI != "10.1038/s41591-024-00001-0" ||
		*a.CitedByCount != 42 || !*a.OpenAccess || a.ScopusURL != "https://www.scopus.com/record/85001" {
		t.Fatalf("paper: %+v", a)
	}
	if *p.Papers[1].OpenAccess {
		t.Fatal("second paper should not be open access")
	}
}

func TestEmptyResultsAndErrorSentinel(t *testing.T) {
	p, err := MapSearchResults(obj(t, `{"search-results":{"opensearch:totalResults":"0","entry":[]}}`), "")
	if err != nil || p.TotalResults != 0 || len(p.Papers) != 0 {
		t.Fatalf("empty: %+v %v", p, err)
	}
	sentinel := `{"search-results":{"opensearch:totalResults":"0","entry":[{"error":"Result set was empty"}]}}`
	if p, err := MapSearchResults(obj(t, sentinel), ""); err != nil || p.Showing != 0 {
		t.Fatalf("papers sentinel: %+v %v", p, err)
	}
	if p, err := MapAuthorSearch(obj(t, sentinel), ""); err != nil || p.Showing != 0 {
		t.Fatalf("authors sentinel: %+v %v", p, err)
	}
	if p, err := MapAffiliationSearch(obj(t, sentinel), ""); err != nil || p.Showing != 0 {
		t.Fatalf("affiliations sentinel: %+v %v", p, err)
	}
	// JSON encodes an empty slice, not null, so clients never see "papers": null.
	b, _ := json.Marshal(p)
	if !strings.Contains(string(b), `"papers":[]`) {
		t.Fatalf("papers must encode as []: %s", b)
	}
}

func TestMissingOrFailedSearchIsNotEmptySuccess(t *testing.T) {
	for _, raw := range []string{`{}`, `{"search-results":{}}`,
		`{"search-results":{"opensearch:totalResults":"0","entry":[{"error":"unauthorized"}]}}`} {
		if _, err := MapSearchResults(obj(t, raw), ""); err == nil {
			t.Fatalf("expected error for %s", raw)
		}
	}
}

func TestMissingMetricsRemainUnknownZeroRemainsZero(t *testing.T) {
	p, err := MapSearchResults(obj(t, `{"search-results":{"opensearch:totalResults":"1","entry":[{"dc:identifier":"SCOPUS_ID:1"}]}}`), "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Papers[0].CitedByCount != nil || p.Papers[0].OpenAccess != nil {
		t.Fatal("missing metrics must be nil")
	}
	cc, err := MapCitationCount(obj(t, `{"abstract-citations-response":{"result":{"scopus_id":"1","citationcount":"0"}}}`))
	if err != nil || cc.CitedByCount == nil || *cc.CitedByCount != 0 {
		t.Fatalf("zero must stay zero: %+v %v", cc, err)
	}
	if _, err := MapSearchResults(obj(t, `{"search-results":{"opensearch:totalResults":"1","entry":[{"citedby-count":"-3"}]}}`), ""); err == nil {
		t.Fatal("negative metric must be an upstream error")
	}
}

func TestMissingCitationPayloadCannotClaimZero(t *testing.T) {
	if _, err := MapCitationCount(obj(t, `{}`)); !domain.IsKind(err, domain.KindNotFound) {
		t.Fatalf("citation count: %v", err)
	}
	if _, err := MapCitationsOverview(obj(t, `{}`)); !domain.IsKind(err, domain.KindNotFound) {
		t.Fatalf("overview: %v", err)
	}
}

func TestMapAbstract(t *testing.T) {
	raw := `{"abstracts-retrieval-response":{"coredata":{"dc:identifier":"SCOPUS_ID:85001","eid":"2-s2.0-85001",
	 "dc:title":"Test Paper Title","dc:description":"This paper studies important things.","prism:publicationName":"Test Journal",
	 "prism:coverDate":"2024-01-15","prism:doi":"10.1234/test.2024","citedby-count":"10","openaccess":"0"},
	 "authors":{"author":[{"@auid":"7401234567","ce:surname":"Smith","ce:given-name":"John","affiliation":{"ce:text":"MIT, USA"}}]},
	 "authkeywords":{"author-keyword":[{"$":"machine learning"},{"$":"cancer"}]},
	 "subject-areas":{"subject-area":[{"$":"Computer Science"},{"$":"Medicine"}]}}}`
	a, err := MapAbstract(obj(t, raw))
	if err != nil {
		t.Fatal(err)
	}
	if a.ScopusID != "85001" || a.Title != "Test Paper Title" || a.DOI != "10.1234/test.2024" || *a.CitedByCount != 10 {
		t.Fatalf("basic: %+v", a)
	}
	if len(a.Authors) != 1 || a.Authors[0].Name != "Smith, John" || *a.Authors[0].ScopusAuthorID != "7401234567" || a.Authors[0].Affiliation != "MIT, USA" {
		t.Fatalf("authors: %+v", a.Authors)
	}
	if strings.Join(a.Keywords, "|") != "machine learning|cancer" || a.SubjectAreas[0] != "Computer Science" {
		t.Fatalf("keywords/subjects: %v %v", a.Keywords, a.SubjectAreas)
	}
	if _, err := MapAbstract(obj(t, `{}`)); !domain.IsKind(err, domain.KindNotFound) {
		t.Fatal("empty abstract must be not found")
	}
}

func TestMapAbstractMetaFallbackCreator(t *testing.T) {
	raw := `{"abstracts-retrieval-response":{"coredata":{"dc:identifier":"SCOPUS_ID:1","dc:creator":{"author":[{"ce:surname":"Doe","ce:initials":"J.","@auid":"9"}]}},
	 "affiliation":{"affilname":"MIT","affiliation-country":"United States"}}}`
	a, err := MapAbstract(obj(t, raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Authors) != 1 || a.Authors[0].Name != "Doe, J." || len(a.Affiliations) != 1 || *a.Affiliations[0].Name != "MIT" {
		t.Fatalf("meta: %+v", a)
	}
}

func TestMapAuthorProfile(t *testing.T) {
	raw := `{"author-retrieval-response":[{"coredata":{"dc:identifier":"AUTHOR_ID:7401234567","document-count":"85","cited-by-count":"1200","citation-count":"1500"},
	 "h-index":"22","author-profile":{"preferred-name":{"ce:surname":"Smith","ce:given-name":"John","ce:initials":"J."},
	 "publication-range":{"@start":"2005","@end":"2024"}},"subject-areas":{"subject-area":[{"$":"Computer Science"}]}}]}`
	p, err := MapAuthorProfile(obj(t, raw))
	if err != nil {
		t.Fatal(err)
	}
	if p.AuthorID != "7401234567" || p.Name != "Smith, John" || *p.HIndex != 22 || *p.DocumentCount != 85 || *p.CitedByCount != 1200 {
		t.Fatalf("profile: %+v", p)
	}
	if p.PublicationRange.Start != "2005" || p.PublicationRange.End != "2024" {
		t.Fatalf("range: %+v", p.PublicationRange)
	}
}

func TestMapCitationsOverview(t *testing.T) {
	raw := `{"abstract-citations-response":{"citeInfoMatrix":{"citeInfoMatrixXML":{"citationMatrix":{"citeCount":"7",
	 "columnHeading":[{"@type":"YEAR","$":"2022"},{"@type":"YEAR","$":"2023"},{"@type":"YEAR","$":"2024"}],
	 "citeCountHeader":{"columnValue":["3","4"]}}}}}}`
	o, err := MapCitationsOverview(obj(t, raw))
	if err != nil {
		t.Fatal(err)
	}
	if *o.TotalCitations != 7 || *o.CitationsByYear["2022"] != 3 || *o.CitationsByYear["2023"] != 4 || o.CitationsByYear["2024"] != nil {
		t.Fatalf("overview: %+v", o)
	}
}

func TestMapReferenceList(t *testing.T) {
	raw := `{"abstracts-retrieval-response":{"references":{"@total-references":"2","reference":[
	 {"@id":"1","ref-info":{"ref-title":{"ref-titletext":"A"},"refd-itemidlist":{"itemid":[{"@idtype":"SGR","$":"111"},{"@idtype":"DOI","$":"10.1/x"}]},
	  "ref-authors":{"author":[{"ce:indexed-name":"Doe J."},{"ce:indexed-name":"Doe J."}]}}}]}}}`
	l, err := MapReferenceList(obj(t, raw))
	if err != nil {
		t.Fatal(err)
	}
	r := l.Entries[0]
	if l.View != "REF" || *l.Total != 2 || *r.ScopusID != "111" || *r.DOI != "10.1/x" || *r.Title != "A" || len(r.Authors) != 1 {
		t.Fatalf("refs: %+v %+v", l, r)
	}
	none, err := MapReferenceList(obj(t, `{"abstracts-retrieval-response":{"coredata":{}}}`))
	if err != nil || none != nil {
		t.Fatalf("absent bibliography must be nil: %v %v", none, err)
	}
	if _, err := MapReferenceList(obj(t, `{"abstracts-retrieval-response":{"references":{"reference":[{"@id":"1"}]}}}`)); err == nil {
		t.Fatal("reference without metadata must fail")
	}
}

func TestFamily(t *testing.T) {
	cases := map[string]string{
		"/content/search/scopus":             "content/search/scopus",
		"/content/search/author":             "content/search/author",
		"/content/abstract/citation-count":   "content/abstract/citation-count",
		"/content/abstract/citations":        "content/abstract/citations",
		"/content/abstract/scopus_id/123":    "content/abstract",
		"/content/author/author_id/123":      "content/author",
	}
	for in, want := range cases {
		if got := Family(in); got != want {
			t.Errorf("Family(%s)=%s want %s", in, got, want)
		}
	}
}

package domain

// Public result contracts. Unknown metrics are null (nil pointers), never
// inferred zeros. JSON field names match the original Python server so that
// existing MCP clients and prompts keep working.

// Provenance is attached to every result.
type Provenance struct {
	RetrievedAt *string `json:"retrieved_at"`
	ServedAt    string  `json:"served_at,omitempty"`
	Source      string  `json:"source"`
}

// AuthorRef is an author as listed on a paper.
type AuthorRef struct {
	Name           string  `json:"name"`
	ScopusAuthorID *string `json:"scopus_author_id,omitempty"`
	Affiliation    string  `json:"affiliation,omitempty"`
}

// AffiliationRef is an affiliation as listed on a paper.
type AffiliationRef struct {
	AffiliationID *string `json:"affiliation_id,omitempty"`
	Name          *string `json:"name"`
	City          *string `json:"city"`
	Country       *string `json:"country"`
}

// Paper is one search hit.
type Paper struct {
	ScopusID        string           `json:"scopus_id"`
	EID             string           `json:"eid,omitempty"`
	Title           string           `json:"title"`
	FirstAuthor     string           `json:"first_author,omitempty"`
	Publication     string           `json:"publication"`
	CoverDate       string           `json:"cover_date"`
	CitedByCount    *int             `json:"cited_by_count"`
	OpenAccess      *bool            `json:"open_access"`
	ScopusURL       string           `json:"scopus_url,omitempty"`
	DOI             string           `json:"doi,omitempty"`
	Volume          string           `json:"volume,omitempty"`
	Issue           string           `json:"issue,omitempty"`
	PageRange       string           `json:"page_range,omitempty"`
	AggregationType string           `json:"aggregation_type,omitempty"`
	DocumentType    string           `json:"document_type,omitempty"`
	Authors         []AuthorRef      `json:"authors,omitempty"`
	Affiliations    []AffiliationRef `json:"affiliations,omitempty"`
	RetrievedAt     *string          `json:"retrieved_at"`
	Source          string           `json:"source"`
}

// PageInfo describes offset pagination and corpus completeness.
type PageInfo struct {
	TotalResults   int    `json:"total_results"`
	Showing        int    `json:"showing"`
	StartIndex     int    `json:"start_index"`
	ItemsPerPage   int    `json:"items_per_page"`
	Query          string `json:"query,omitempty"`
	NextStart      *int   `json:"next_start"`
	Truncated      bool   `json:"truncated"`
	CompleteCorpus bool   `json:"complete_corpus"`
	StopReason     string `json:"stop_reason"`
}

// PaperPage is one page of paper search results.
type PaperPage struct {
	PageInfo
	Papers []Paper `json:"papers"`
	Provenance
}

// Author is one author search hit.
type Author struct {
	AuthorID      string  `json:"author_id"`
	Name          string  `json:"name"`
	DocumentCount *int    `json:"document_count"`
	Affiliation   string  `json:"affiliation,omitempty"`
	Country       string  `json:"country,omitempty"`
	ORCID         string  `json:"orcid,omitempty"`
	RetrievedAt   *string `json:"retrieved_at"`
	Source        string  `json:"source"`
}

// AuthorPage is one page of author search results.
type AuthorPage struct {
	PageInfo
	Authors []Author `json:"authors"`
	Provenance
}

// Affiliation is one institution search hit.
type Affiliation struct {
	AffiliationID string  `json:"affiliation_id"`
	Name          string  `json:"name,omitempty"`
	City          string  `json:"city,omitempty"`
	Country       string  `json:"country,omitempty"`
	DocumentCount *int    `json:"document_count"`
	ScopusURL     string  `json:"scopus_url,omitempty"`
	RetrievedAt   *string `json:"retrieved_at"`
	Source        string  `json:"source"`
}

// AffiliationPage is one page of affiliation search results.
type AffiliationPage struct {
	PageInfo
	Affiliations []Affiliation `json:"affiliations"`
	Provenance
}

// Abstract is a full paper record.
type Abstract struct {
	ScopusID        string           `json:"scopus_id"`
	EID             string           `json:"eid,omitempty"`
	Title           string           `json:"title"`
	Abstract        string           `json:"abstract"`
	Publication     string           `json:"publication"`
	CoverDate       string           `json:"cover_date"`
	CitedByCount    *int             `json:"cited_by_count"`
	OpenAccess      *bool            `json:"open_access"`
	Authors         []AuthorRef      `json:"authors"`
	Keywords        []string         `json:"keywords"`
	SubjectAreas    []string         `json:"subject_areas"`
	DOI             string           `json:"doi,omitempty"`
	PII             string           `json:"pii,omitempty"`
	PubmedID        string           `json:"pubmed_id,omitempty"`
	Volume          string           `json:"volume,omitempty"`
	Issue           string           `json:"issue,omitempty"`
	PageRange       string           `json:"page_range,omitempty"`
	Language        string           `json:"language,omitempty"`
	AggregationType string           `json:"aggregation_type,omitempty"`
	DocumentType    string           `json:"document_type,omitempty"`
	Affiliations    []AffiliationRef `json:"affiliations,omitempty"`
	AccessNote      string           `json:"access_note,omitempty"`
	Provenance
}

// CurrentAffiliation of an author profile.
type CurrentAffiliation struct {
	Institution string `json:"institution,omitempty"`
	Country     string `json:"country,omitempty"`
	City        string `json:"city,omitempty"`
}

// PublicationRange of an author profile.
type PublicationRange struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// AuthorProfile is a researcher's metrics.
type AuthorProfile struct {
	AuthorID         string              `json:"author_id"`
	Name             string              `json:"name"`
	Surname          string              `json:"surname"`
	GivenName        string              `json:"given_name"`
	Initials         string              `json:"initials"`
	HIndex           *int                `json:"h_index"`
	DocumentCount    *int                `json:"document_count"`
	CitedByCount     *int                `json:"cited_by_count"`
	CitationCount    *int                `json:"citation_count"`
	SubjectAreas     []string            `json:"subject_areas"`
	Affiliation      *CurrentAffiliation `json:"affiliation,omitempty"`
	PublicationRange *PublicationRange   `json:"publication_range,omitempty"`
	ORCID            string              `json:"orcid,omitempty"`
	Provenance
}

// CitationCount is a single-paper citation total.
type CitationCount struct {
	ScopusID          string  `json:"scopus_id"`
	DOI               *string `json:"doi"`
	CitedByCount      *int    `json:"cited_by_count"`
	SelfCitationCount *int    `json:"self_citation_count"`
	Provenance
}

// CitationsOverview is a year-by-year citation timeline.
type CitationsOverview struct {
	TotalCitations  *int            `json:"total_citations"`
	CitationsByYear map[string]*int `json:"citations_by_year"`
	Provenance
}

// BatchItem is one identifier's outcome in a batch.
type BatchItem struct {
	Identifier string    `json:"identifier"`
	OK         bool      `json:"ok"`
	Data       *Abstract `json:"data,omitempty"`
	Error      string    `json:"error,omitempty"`
}

// BatchAbstracts is a bounded batch retrieval.
type BatchAbstracts struct {
	Results   []BatchItem `json:"results"`
	Succeeded int         `json:"succeeded"`
	Failed    int         `json:"failed"`
}

// Reference is one bibliography entry.
type Reference struct {
	Position         *string  `json:"position"`
	ScopusID         *string  `json:"scopus_id"`
	DOI              *string  `json:"doi"`
	Title            *string  `json:"title"`
	Authors          []string `json:"authors"`
	Publication      *string  `json:"publication"`
	PublicationYear  *string  `json:"publication_year"`
	CoverDate        *string  `json:"cover_date"`
	Text             *string  `json:"text"`
	ResolutionStatus *string  `json:"resolution_status"`
}

// ReferenceList is what the gateway extracts from an abstract response.
type ReferenceList struct {
	View    string // REF or FULL
	Total   *int
	Entries []Reference
}

// References is one page of a paper's bibliography.
type References struct {
	Identifier      string      `json:"identifier"`
	IdentifierType  string      `json:"identifier_type"`
	References      []Reference `json:"references"`
	Showing         int         `json:"showing"`
	TotalReferences *int        `json:"total_references"`
	StartIndex      int         `json:"start_index"`
	NextStart       *int        `json:"next_start"`
	Truncated       *bool       `json:"truncated"`
	View            string      `json:"view"`
	Source          string      `json:"source"`
	RetrievedAt     *string     `json:"retrieved_at"`
	Limitations     []string    `json:"limitations"`
}

// CitingDocuments is a page of papers citing a document.
type CitingDocuments struct {
	PaperPage
	CitedScopusID string   `json:"cited_scopus_id"`
	Limitations   []string `json:"limitations"`
}

// AffiliationCount is one institution bucket in a corpus analysis.
type AffiliationCount struct {
	Key       string  `json:"key"`
	Name      *string `json:"name"`
	Documents int     `json:"documents"`
}

// CountEntry keeps ordered counts (JSON objects lose order in many clients).
type CountEntry struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

// CorpusAnalysis aggregates a bounded search corpus.
type CorpusAnalysis struct {
	Query             string             `json:"query"`
	Source            string             `json:"source"`
	View              string             `json:"view"`
	CorpusSize        int                `json:"corpus_size"`
	RequestedMaxRows  int                `json:"requested_max_rows"`
	TotalResults      int                `json:"total_results"`
	Truncated         bool               `json:"truncated"`
	CompleteCorpus    bool               `json:"complete_corpus"`
	DuplicateCount    int                `json:"duplicate_count"`
	RetrievalTimes    []string           `json:"retrieval_times"`
	StopReason        string             `json:"stop_reason"`
	NextStart         *int               `json:"next_start"`
	StartIndex        int                `json:"start_index"`
	ByYear            map[string]int     `json:"by_year"`
	ByPublication     map[string]int     `json:"by_publication"`
	ByAffiliation     []AffiliationCount `json:"by_affiliation"`
	Unknown           map[string]int     `json:"unknown"`
	StartedAt         string             `json:"started_at"`
	CompletedAt       string             `json:"completed_at"`
	RetrievedAt       *string            `json:"retrieved_at"`
	Limitations       []string           `json:"limitations"`
}

// RateLimit is an observed Elsevier quota window.
type RateLimit struct {
	Limit     *int    `json:"limit"`
	Remaining *int    `json:"remaining"`
	ResetAt   *string `json:"reset_at"`
}

// AccessReport is the result of live endpoint diagnostics.
type AccessReport struct {
	Capabilities map[string]string    `json:"capabilities"`
	RateLimits   map[string]RateLimit `json:"rate_limits"`
	CheckedAt    string               `json:"checked_at"`
	Note         string               `json:"note"`
}

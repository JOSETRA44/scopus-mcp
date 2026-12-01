package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/JOSETRA44/scopus-mcp-server/internal/app"
	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
	"github.com/JOSETRA44/scopus-mcp-server/internal/tenant"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Guidance shown instead of a bare 401/403 for entitlement-gated endpoints.
const (
	authorSearchNote = "Elsevier denied author search access. Check your API key and endpoint entitlement " +
		"with scopus_check_access; an institutional token or approved network may be required."
	affiliationSearchNote = "Elsevier denied affiliation search access. Check your API key and endpoint entitlement " +
		"with scopus_check_access; an institutional token or approved network may be required."
	authorNote = "Elsevier denied author profile access. Check the API key and endpoint entitlement " +
		"with scopus_check_access; an institutional token or approved network may be required."
	citationsNote = "Elsevier denied citation endpoint access. Check your API key and endpoint entitlement " +
		"with scopus_check_access; an institutional token or approved network may be required. " +
		"Tip: the cited_by_count field in scopus_search and scopus_get_abstract " +
		"may provide citation totals if your search or abstract entitlement allows it."
)

func readOnly(idempotent bool) *mcp.ToolAnnotations {
	f, t := false, true
	return &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: &f, IdempotentHint: idempotent, OpenWorldHint: &t}
}

// prop describes constraints applied on top of the inferred input schema.
type prop struct {
	desc     string
	min, max *float64
	def      any
	enum     []any
	minItems *int
	maxItems *int
}

func f(v float64) *float64 { return &v }
func n(v int) *int         { return &v }

func schemaFor[In any](props map[string]prop) *jsonschema.Schema {
	s, err := jsonschema.For[In](nil)
	if err != nil {
		panic(fmt.Sprintf("schema inference: %v", err)) // programming error, caught by tests
	}
	for name, p := range props {
		ps, ok := s.Properties[name]
		if !ok {
			panic("unknown schema property " + name)
		}
		if p.desc != "" {
			ps.Description = p.desc
		}
		ps.Minimum, ps.Maximum = p.min, p.max
		if p.def != nil {
			b, _ := json.Marshal(p.def)
			ps.Default = b
		}
		if p.enum != nil {
			ps.Enum = p.enum
		}
		ps.MinItems, ps.MaxItems = p.minItems, p.maxItems
	}
	return s
}

// addTool registers a typed tool whose handler runs with the caller's tenant.
func addTool[In, Out any](s *mcp.Server, o Options, t *mcp.Tool, props map[string]prop, authNote string,
	fn func(ctx context.Context, in In) (Out, error)) {
	t.InputSchema = schemaFor[In](props)
	mcp.AddTool(s, t, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		var zero Out
		tn, err := o.Resolver(ctx, req)
		if err != nil {
			if o.Observer != nil {
				o.Observer.ToolCall(t.Name, err)
			}
			return nil, zero, toolError(err, "")
		}
		out, err := fn(tenant.With(ctx, tn), in)
		if o.Observer != nil {
			o.Observer.ToolCall(t.Name, err)
		}
		if err != nil {
			if o.Logger != nil && domain.KindOf(err) == domain.KindAPI {
				o.Logger.Warn("tool failed", "tool", t.Name, "err", err, "tenant", tn.ID[:8])
			}
			return nil, zero, toolError(err, authNote)
		}
		return nil, out, nil
	})
}

var viewEnum = []any{"STANDARD", "COMPLETE"}
var idTypeEnum = []any{"scopus_id", "doi", "eid", "pubmed_id"}

type searchIn struct {
	Query string `json:"query"`
	Count int    `json:"count,omitempty"`
	Start int    `json:"start,omitempty"`
	View  string `json:"view,omitempty"`
}

type pagedQueryIn struct {
	Query string `json:"query"`
	Count int    `json:"count,omitempty"`
	Start int    `json:"start,omitempty"`
}

type abstractIn struct {
	IdentifierType string `json:"identifier_type"`
	Identifier     string `json:"identifier"`
}

type abstractsIn struct {
	IdentifierType string   `json:"identifier_type"`
	Identifiers    []string `json:"identifiers"`
	Concurrency    int      `json:"concurrency,omitempty"`
}

type authorIn struct {
	AuthorID string `json:"author_id"`
}

type citationCountIn struct {
	ScopusID string `json:"scopus_id,omitempty"`
	DOI      string `json:"doi,omitempty"`
}

type overviewIn struct {
	ScopusID  string `json:"scopus_id"`
	StartYear int    `json:"start_year,omitempty"`
	EndYear   int    `json:"end_year,omitempty"`
}

type referencesIn struct {
	Identifier     string `json:"identifier"`
	IdentifierType string `json:"identifier_type,omitempty"`
	Count          int    `json:"count,omitempty"`
	Start          int    `json:"start,omitempty"`
}

type citingIn struct {
	ScopusID string `json:"scopus_id"`
	Count    int    `json:"count,omitempty"`
	Start    int    `json:"start,omitempty"`
}

type analyzeIn struct {
	Query   string `json:"query"`
	MaxRows int    `json:"max_rows,omitempty"`
	Start   int    `json:"start,omitempty"`
	View    string `json:"view,omitempty"`
}

type noIn struct{}

func or[T comparable](v, def T) T {
	var zero T
	if v == zero {
		return def
	}
	return v
}

func registerTools(s *mcp.Server, svc *app.Service, o Options) {
	countProp := prop{desc: "Number of results to return (1–25)", min: f(1), max: f(25), def: 10}
	startProp := prop{desc: "Pagination offset (0-based)", min: f(0), max: f(4999), def: 0}

	addTool(s, o, &mcp.Tool{
		Name: "scopus_search", Annotations: readOnly(true),
		Description: "Search the Scopus academic database for papers using Boolean query syntax.\n\n" +
			"Common field codes:\n" +
			"- TITLE-ABS-KEY(term) — search title, abstract, and keywords (most useful)\n" +
			"- TITLE(term) — title only\n" +
			"- AUTH(name) — author name, e.g. AUTH(\"Smith J\")\n" +
			"- AFFIL(institution) — author affiliation\n" +
			"- PUBYEAR > 2020 — filter by publication year\n" +
			"- DOCTYPE(ar) — document type: ar=article, re=review, cp=conference paper\n\n" +
			"Boolean operators: AND, OR, AND NOT\n" +
			"Example: TITLE-ABS-KEY(\"machine learning\" AND cancer) AND PUBYEAR > 2020\n\n" +
			"Read the scopus://search-syntax resource for the full syntax reference.",
	}, map[string]prop{
		"query": {desc: "Scopus Boolean search query"}, "count": countProp, "start": startProp,
		"view": {desc: "Response detail: STANDARD or COMPLETE", enum: viewEnum, def: "STANDARD"},
	}, "", func(ctx context.Context, in searchIn) (domain.PaperPage, error) {
		return svc.SearchPapers(ctx, in.Query, or(in.Count, 10), in.Start, or(in.View, "STANDARD"))
	})

	addTool(s, o, &mcp.Tool{
		Name: "scopus_search_authors", Annotations: readOnly(true),
		Description: "Search for author profiles in the Scopus author index.\n\n" +
			"Query field codes:\n" +
			"- AUTHLASTNAME(Smith) — last name\n" +
			"- AUTHFIRST(John) — first name or initials\n" +
			"- ORCID(0000-0002-1234-5678) — ORCID identifier\n" +
			"- AF-ID(60027950) — affiliation ID\n\n" +
			"Example: AUTHLASTNAME(Smith) AND AUTHFIRST(J) AND AFFIL(MIT)\n\n" +
			"Use scopus_get_author with the returned author_id to fetch full metrics.",
	}, map[string]prop{"query": {desc: "Author search query"}, "count": countProp, "start": startProp},
		authorSearchNote, func(ctx context.Context, in pagedQueryIn) (domain.AuthorPage, error) {
			return svc.SearchAuthors(ctx, in.Query, or(in.Count, 10), in.Start)
		})

	addTool(s, o, &mcp.Tool{
		Name: "scopus_search_affiliations", Annotations: readOnly(true),
		Description: "Search for institution and affiliation records in Scopus.\n\n" +
			"Query examples:\n" +
			"- AFFIL(MIT) — by name keyword\n" +
			"- AFFIL(Harvard) AND COUNTRY(United States)\n" +
			"- AFFIL-ID(60027950) — by Scopus affiliation ID\n\n" +
			"Returns affiliation_id needed for author searches and filtering.",
	}, map[string]prop{"query": {desc: "Affiliation/institution search query"}, "count": countProp, "start": startProp},
		affiliationSearchNote, func(ctx context.Context, in pagedQueryIn) (domain.AffiliationPage, error) {
			return svc.SearchAffiliations(ctx, in.Query, or(in.Count, 10), in.Start)
		})

	addTool(s, o, &mcp.Tool{
		Name: "scopus_get_abstract", Annotations: readOnly(true),
		Description: "Retrieve full paper details from Scopus using any supported identifier.\n\n" +
			"Identifier types:\n" +
			"- scopus_id — Scopus internal numeric ID (e.g. \"85123456789\")\n" +
			"- doi — Digital Object Identifier (e.g. \"10.1016/j.labeco.2024.102505\")\n" +
			"- eid — Electronic ID (e.g. \"2-s2.0-85123456789\")\n" +
			"- pubmed_id — PubMed/MEDLINE numeric ID\n\n" +
			"Returns: title, full abstract, authors with affiliations, keywords, " +
			"subject areas, citation count, DOI, and open access status.",
	}, map[string]prop{
		"identifier_type": {desc: "Type of identifier being provided", enum: idTypeEnum},
		"identifier":      {desc: "The identifier value (strip any 'SCOPUS_ID:' prefix from scopus_id)"},
	}, "", func(ctx context.Context, in abstractIn) (domain.Abstract, error) {
		return svc.GetAbstract(ctx, in.IdentifierType, in.Identifier)
	})

	addTool(s, o, &mcp.Tool{
		Name: "scopus_get_abstracts", Annotations: readOnly(true),
		Description: "Fetch metadata/abstracts for 1–25 identifiers of the same type. Returns each record or its error in input order; access depends on Elsevier entitlements.",
	}, map[string]prop{
		"identifier_type": {desc: "Type of all identifiers", enum: idTypeEnum},
		"identifiers":     {desc: "1–25 identifiers", minItems: n(1), maxItems: n(25)},
		"concurrency":     {desc: "Parallel requests (1–5)", min: f(1), max: f(5), def: 3},
	}, "", func(ctx context.Context, in abstractsIn) (domain.BatchAbstracts, error) {
		return svc.GetAbstracts(ctx, in.IdentifierType, in.Identifiers, or(in.Concurrency, 3))
	})

	addTool(s, o, &mcp.Tool{
		Name: "scopus_get_author", Annotations: readOnly(true),
		Description: "Retrieve a researcher's full Scopus profile by their Scopus Author ID.\n\n" +
			"Returns: h-index, total citation count, document count, current institutional " +
			"affiliation, subject areas, ORCID (if available), and publication year range.\n\n" +
			"To find an author's ID, first use scopus_search_authors.\n" +
			"Example author IDs: '7401234567' or '57209123456'.",
	}, map[string]prop{"author_id": {desc: "Scopus Author ID (numeric string, without 'AUTHOR_ID:' prefix)"}},
		authorNote, func(ctx context.Context, in authorIn) (domain.AuthorProfile, error) {
			return svc.GetAuthor(ctx, in.AuthorID)
		})

	addTool(s, o, &mcp.Tool{
		Name: "scopus_get_citation_count", Annotations: readOnly(true),
		Description: "Get the current total citation count for a paper.\n\n" +
			"Provide either a Scopus ID or a DOI — exactly one is required.\n" +
			"This endpoint is lightweight and cached; use it for quick citation lookups " +
			"without fetching the full abstract.",
	}, map[string]prop{"scopus_id": {desc: "Scopus numeric ID of the paper"}, "doi": {desc: "DOI of the paper"}},
		citationsNote, func(ctx context.Context, in citationCountIn) (domain.CitationCount, error) {
			return svc.GetCitationCount(ctx, in.ScopusID, in.DOI)
		})

	addTool(s, o, &mcp.Tool{
		Name: "scopus_get_citations_overview", Annotations: readOnly(true),
		Description: "Get a year-by-year citation timeline for a paper.\n\n" +
			"Returns how many times the paper was cited in each calendar year " +
			"within the specified date range. Useful for tracking research impact " +
			"and citation trends over time.\n\n" +
			"Requires a Scopus ID. Use scopus_search or scopus_get_abstract first " +
			"to obtain the scopus_id.\n\n" +
			"Prefer scopus_get_citation_count when you only need one total - it is a " +
			"single cheap lookup. Use this when the *shape* of the citation curve over " +
			"time matters.\n\n" +
			"Access depends on your Elsevier endpoint entitlement. An institutional " +
			"token or approved network may be required; use scopus_check_access to " +
			"diagnose access before retrying authorization failures.",
	}, map[string]prop{
		"scopus_id":  {desc: "Scopus numeric ID of the paper"},
		"start_year": {desc: "First year of citation range", min: f(1960), def: 2000},
		"end_year":   {desc: "Last year of citation range; defaults to current year", min: f(1960)},
	}, citationsNote, func(ctx context.Context, in overviewIn) (domain.CitationsOverview, error) {
		return svc.GetCitationsOverview(ctx, in.ScopusID, or(in.StartYear, 2000), in.EndYear)
	})

	addTool(s, o, &mcp.Tool{
		Name: "scopus_get_references", Annotations: readOnly(true),
		Description: "Retrieve one page of a paper's bibliography using Elsevier REF view, with FULL bibliography fallback when REF metadata is absent. Requires appropriate entitlement. Missing references are reported as unavailable, never assumed to mean no references. Follow next_start when present.",
	}, map[string]prop{
		"identifier":      {desc: "Paper identifier"},
		"identifier_type": {desc: "Type of identifier", enum: idTypeEnum, def: "scopus_id"},
		"count":           {desc: "References per page (1–100)", min: f(1), max: f(100), def: 25},
		"start":           {desc: "Reference offset", min: f(0), def: 0},
	}, "", func(ctx context.Context, in referencesIn) (domain.References, error) {
		return svc.GetReferences(ctx, in.Identifier, or(in.IdentifierType, "scopus_id"), or(in.Count, 25), in.Start)
	})

	addTool(s, o, &mcp.Tool{
		Name: "scopus_get_citing_documents", Annotations: readOnly(true),
		Description: "Find Scopus documents citing a paper using REFEID. This search field requires specific Elsevier access permission. Returns a paginated corpus of indexed citing documents, not a universal citation census.",
	}, map[string]prop{"scopus_id": {desc: "Scopus numeric ID of the cited paper"}, "count": countProp, "start": startProp},
		"", func(ctx context.Context, in citingIn) (domain.CitingDocuments, error) {
			return svc.GetCitingDocuments(ctx, in.ScopusID, or(in.Count, 10), in.Start)
		})

	addTool(s, o, &mcp.Tool{
		Name: "scopus_analyze_results", Annotations: readOnly(true),
		Description: "Aggregate a bounded Scopus search corpus by cover year, publication source and affiliation. Defaults to 100 documents; at most 5000. Reports truncation, continuation and unknown metadata explicitly. Counts describe retrieved documents only; do not extrapolate to all literature. Each institution counts once per document.",
	}, map[string]prop{
		"query":    {desc: "Scopus Boolean search query"},
		"max_rows": {desc: "Documents to retrieve (1–5000)", min: f(1), max: f(5000), def: 100},
		"start":    startProp,
		"view":     {desc: "STANDARD or COMPLETE", enum: viewEnum, def: "STANDARD"},
	}, "", func(ctx context.Context, in analyzeIn) (domain.CorpusAnalysis, error) {
		return svc.AnalyzeResults(ctx, in.Query, or(in.MaxRows, 100), in.Start, or(in.View, "STANDARD"))
	})

	addTool(s, o, &mcp.Tool{
		Name: "scopus_check_access", Annotations: readOnly(false),
		Description: "Test each Scopus endpoint independently using seven live requests with your API key. Uses API quota; bypasses cache. Never returns credentials. Run when access is uncertain, not before every search.",
	}, nil, "", func(ctx context.Context, _ noIn) (domain.AccessReport, error) {
		return svc.CheckAccess(ctx), nil
	})
}

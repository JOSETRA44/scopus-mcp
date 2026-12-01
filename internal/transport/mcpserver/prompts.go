package mcpserver

import (
	"context"
	"embed"
	"fmt"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

//go:embed content/*.md
var content embed.FS

func registerResources(s *mcp.Server) {
	for _, r := range []struct{ uri, name, file, desc string }{
		{"scopus://search-syntax", "Scopus Search Syntax Guide", "search-syntax.md",
			"Complete reference for Scopus Boolean query syntax: field codes, operators, wildcards, document types, subject areas, and examples."},
		{"scopus://subject-areas", "Scopus Subject Area Codes", "subject-areas.md",
			"Complete list of Scopus SUBJAREA() codes organized by discipline. Use these codes to filter searches to a specific academic field."},
		{"scopus://api-reference", "Scopus MCP API Reference", "api-reference.md",
			"Quick reference for the Scopus MCP tools: quota costs, identifier formats, and recommended workflow patterns."},
	} {
		body, err := content.ReadFile("content/" + r.file)
		if err != nil {
			panic(err) // embedded at build time
		}
		text := string(body)
		uri := r.uri
		s.AddResource(&mcp.Resource{URI: uri, Name: r.name, Description: r.desc, MIMEType: "text/markdown"},
			func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: "text/markdown", Text: text}}}, nil
			})
	}
}

func promptResult(desc, text string) *mcp.GetPromptResult {
	return &mcp.GetPromptResult{Description: desc, Messages: []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: text}}}}
}

func registerPrompts(s *mcp.Server) {
	const slrDesc = "Generate a structured Scopus search strategy for a systematic literature review (SLR). " +
		"Produces PICO-framed Boolean queries, inclusion/exclusion criteria, and a step-by-step " +
		"workflow using scopus_search and scopus_get_abstract tools."
	s.AddPrompt(&mcp.Prompt{Name: "systematic_literature_review", Description: slrDesc, Arguments: []*mcp.PromptArgument{
		{Name: "topic", Required: true, Description: "Research topic"},
		{Name: "population", Description: "PICO population"},
		{Name: "intervention", Description: "PICO intervention/exposure"},
		{Name: "outcome", Description: "PICO outcome"},
		{Name: "start_year", Description: "First publication year (default 2015)"},
	}}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		a := req.Params.Arguments
		startYear := 2015
		if v := strings.TrimSpace(a["start_year"]); v != "" {
			y, err := strconv.Atoi(v)
			if err != nil || y < 1900 || y > 2100 {
				return nil, fmt.Errorf("start_year must be a year")
			}
			startYear = y
		}
		return promptResult(slrDesc, SystematicReview(a["topic"], a["population"], a["intervention"], a["outcome"], startYear)), nil
	})

	const aiaDesc = "Generate a step-by-step analysis plan for evaluating a researcher's academic impact " +
		"using Scopus. Returns a structured workflow covering h-index, citation trends, " +
		"co-authorship, and institutional affiliation, with ready-to-run tool calls."
	s.AddPrompt(&mcp.Prompt{Name: "author_impact_analysis", Description: aiaDesc, Arguments: []*mcp.PromptArgument{
		{Name: "author_name", Required: true, Description: "Author full name, e.g. 'Jane Smith'"},
		{Name: "institution", Description: "Optional institution filter"},
	}}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		a := req.Params.Arguments
		return promptResult(aiaDesc, AuthorImpact(a["author_name"], a["institution"])), nil
	})

	const rtqDesc = "Build a Scopus query set to map research trends over time for a given topic. " +
		"Returns ready-to-run scopus_search queries grouped by decade and document type, " +
		"plus a year-over-year publication count strategy."
	s.AddPrompt(&mcp.Prompt{Name: "research_trend_query", Description: rtqDesc, Arguments: []*mcp.PromptArgument{
		{Name: "topic", Required: true, Description: "Research topic"},
		{Name: "field_code", Description: "SUBJAREA code (default COMP)"},
		{Name: "compare_topic", Description: "Optional second topic to compare"},
	}}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		a := req.Params.Arguments
		field := a["field_code"]
		if field == "" {
			field = "COMP"
		}
		return promptResult(rtqDesc, ResearchTrend(a["topic"], field, a["compare_topic"])), nil
	})
}

// SystematicReview renders the SLR prompt.
func SystematicReview(topic, population, intervention, outcome string, startYear int) string {
	var b strings.Builder
	or := func(v string) string {
		if v == "" {
			return "_(not specified)_"
		}
		return v
	}
	and := func(v string) string {
		if v == "" {
			return ""
		}
		return "AND (" + v + ")"
	}
	pico := ""
	if population != "" || intervention != "" || outcome != "" {
		pico = fmt.Sprintf("\n## PICO Framework\n| Element | Value |\n|---------|-------|\n| Population | %s |\n| Intervention/Exposure | %s |\n| Outcome | %s |\n",
			or(population), or(intervention), or(outcome))
	}
	y := startYear - 1
	fmt.Fprintf(&b, `# Systematic Literature Review — Scopus Search Strategy

## Topic
%[1]s
%[2]s
## Step 1 — Broad discovery query

Run `+"`scopus_search`"+` with this query to get a baseline result count:

`+"```"+`
TITLE-ABS-KEY("%[1]s") AND PUBYEAR > %[3]d
`+"```"+`

## Step 2 — Focused query (articles and reviews only)

`+"```"+`
TITLE-ABS-KEY("%[1]s") AND PUBYEAR > %[3]d AND (DOCTYPE(ar) OR DOCTYPE(re))
`+"```"+`

## Step 3 — Refine with PICO terms (if applicable)

Combine population, intervention, and outcome using nested AND/OR groups:

`+"```"+`
TITLE-ABS-KEY(
  ("%[1]s")
  %[4]s
  %[5]s
  %[6]s
) AND PUBYEAR > %[3]d AND (DOCTYPE(ar) OR DOCTYPE(re))
`+"```"+`

## Step 4 — Retrieve full details

For each paper in the results, call `+"`scopus_get_abstract`"+` with:
- `+"`identifier_type`"+`: `+"`\"scopus_id\"`"+`
- `+"`identifier`"+`: the `+"`scopus_id`"+` from search results

## Step 5 — Optional bibliometric description

Use `+"`scopus_get_citation_count`"+` to describe citation impact after applying predefined eligibility criteria. Citation counts alone do not establish relevance or methodological quality. Record the search date, full query and any truncation before claiming a complete corpus.

## Inclusion criteria checklist
- [ ] Published %[7]d–present
- [ ] Article or review document type
- [ ] Verify peer-review status and document eligibility; indexing alone is not sufficient
- [ ] Language: English (add `+"`AND LANGUAGE(English)`"+` if needed)
- [ ] Directly addresses: %[1]s

## Exclusion criteria checklist
- [ ] Conference papers, only if excluded by your protocol (`+"`AND NOT DOCTYPE(cp)`"+`)
- [ ] Grey literature / editorials
- [ ] Duplicate records (check DOI)

## PRISMA flow (template)
`+"```"+`
Records identified via Scopus (n = ?)
  → After duplicate removal (n = ?)
  → After title/abstract screening (n = ?)
  → After full-text assessment (n = ?)
  → Included in synthesis (n = ?)
`+"```"+`

Read `+"`scopus://search-syntax`"+` for the full Boolean field code reference.
`, topic, pico, y, and(population), and(intervention), and(outcome), startYear)
	return b.String()
}

// AuthorImpact renders the author impact prompt.
func AuthorImpact(authorName, institution string) string {
	affil := ""
	if institution != "" {
		affil = " AND AFFIL(" + institution + ")"
	}
	last, firstInitial := authorName, ""
	if strings.Contains(authorName, " ") {
		parts := strings.Fields(authorName)
		last = parts[len(parts)-1]
		r := []rune(parts[0])
		firstInitial = string(r[0])
	}
	return fmt.Sprintf(`# Author Impact Analysis — %[1]s

## Step 1 — Find the author profile

Call `+"`scopus_search_authors`"+` with:
`+"```"+`
AUTHLASTNAME(%[2]s) AND AUTHFIRST(%[3]s)%[4]s
`+"```"+`

This returns `+"`author_id`"+` values. Pick the correct match by inspecting affiliation and document count.

## Step 2 — Retrieve full metrics

Call `+"`scopus_get_author`"+` with the `+"`author_id`"+` from Step 1.

**Metrics returned:**
| Metric | What it means |
|--------|---------------|
| `+"`h_index`"+` | Papers with ≥ h citations — core productivity indicator |
| `+"`cited_by_count`"+` | Total citations received across all works |
| `+"`document_count`"+` | Number of Scopus-indexed publications |
| `+"`affiliation`"+` | Current institutional home |
| `+"`subject_areas`"+` | Research domain distribution |
| `+"`orcid`"+` | Cross-platform researcher ID |

## Step 3 — Publication output by year

Call `+"`scopus_search`"+` with:
`+"```"+`
AU-ID(<author_id>) AND PUBYEAR > 2010
`+"```"+`
Set `+"`count=25`"+` and paginate with `+"`start`"+` to collect the full list, or use `+"`scopus_analyze_results`"+` for per-year counts.

## Step 4 — Citation trend analysis

For the top 5 papers by citation count, call `+"`scopus_get_citations_overview`"+` with:
- `+"`start_year`"+`: 2010
- `+"`end_year`"+`: omit to use the current year

## Step 5 — Collaboration network

Search for co-authored papers:
`+"```"+`
AU-ID(<author_id>) AND NOT AUTH("%[1]s")
`+"```"+`
(Retrieves papers where the author appears alongside others — useful for network mapping.)

## Step 6 — Benchmark interpretation
| h-index range | Career stage indicator |
|---------------|----------------------|
| 0–5 | Early career / emerging |
| 6–15 | Established researcher |
| 16–30 | Senior / recognized expert |
| 31+ | Highly influential / field leader |

> These are discipline-dependent. Compare against peers in the same `+"`subject_area`"+` and career stage.
`, authorName, last, firstInitial, affil)
}

// ResearchTrend renders the research trend prompt.
func ResearchTrend(topic, field, compare string) string {
	comparison := ""
	if compare != "" {
		comparison = fmt.Sprintf(`
## Comparative trend query

Run both queries and compare total result counts across years:

**Topic A — %[1]s:**
`+"```"+`
TITLE-ABS-KEY("%[1]s") AND SUBJAREA(%[3]s) AND PUBYEAR > 2000
`+"```"+`

**Topic B — %[2]s:**
`+"```"+`
TITLE-ABS-KEY("%[2]s") AND SUBJAREA(%[3]s) AND PUBYEAR > 2000
`+"```"+`
`, topic, compare, field)
	}
	q := func(suffix string) string { return fmt.Sprintf("```\nTITLE-ABS-KEY(\"%s\") %s\n```", topic, suffix) }
	return fmt.Sprintf(`# Research Trend Analysis — %[1]s

## Step 1 — Overall volume query

Call `+"`scopus_search`"+` with each decade range to measure publication growth:

**2000–2009 (baseline):**
%[2]s

**2010–2019 (growth decade):**
%[3]s

**2020–present (recent surge):**
%[4]s

## Step 2 — Document type breakdown

**Journal articles (core literature):**
%[5]s

**Conference papers (applied/emerging work):**
%[6]s

**Review papers (consensus/synthesis):**
%[7]s

## Step 3 — Subject area filter

Narrow to %[8]s subject area:
%[9]s

See `+"`scopus://subject-areas`"+` for all subject area codes.

## Step 4 — Open access trajectory

%[10]s

Compare against total volume to calculate OA percentage per year.

## Step 5 — Top journals in this space

Use `+"`scopus_analyze_results`"+` on the query and inspect `+"`by_publication`"+` to identify the most frequent source titles.
%[11]s
## Trend interpretation guide

| Pattern | Interpretation |
|---------|----------------|
| Exponential growth | Hot/emerging field — high competition |
| Plateau | Mature field — incremental advances |
| Decline followed by surge | Paradigm shift (e.g., deep learning in 2012) |
| Conference > journal ratio | Applied/industry-driven domain |
| High OA %% | Well-funded / policy-mandated area |
`, topic,
		q("AND PUBYEAR > 1999 AND PUBYEAR < 2010"), q("AND PUBYEAR > 2009 AND PUBYEAR < 2020"), q("AND PUBYEAR > 2019"),
		q("AND DOCTYPE(ar) AND PUBYEAR > 2015"), q("AND DOCTYPE(cp) AND PUBYEAR > 2015"), q("AND DOCTYPE(re) AND PUBYEAR > 2015"),
		field, q("AND SUBJAREA("+field+") AND PUBYEAR > 2015"), q("AND OPENACCESS(1) AND PUBYEAR > 2015"), comparison)
}

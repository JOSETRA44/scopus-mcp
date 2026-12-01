package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/JOSETRA44/scopus-mcp-server/internal/adapters/elsevier"
	"github.com/JOSETRA44/scopus-mcp-server/internal/app"
	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
	"github.com/JOSETRA44/scopus-mcp-server/internal/ratelimit"
	"github.com/JOSETRA44/scopus-mcp-server/internal/tenant"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var wantTools = []string{
	"scopus_analyze_results", "scopus_check_access", "scopus_get_abstract", "scopus_get_abstracts",
	"scopus_get_author", "scopus_get_citation_count", "scopus_get_citations_overview",
	"scopus_get_citing_documents", "scopus_get_references", "scopus_search",
	"scopus_search_affiliations", "scopus_search_authors",
}

func connect(t *testing.T, upstream http.HandlerFunc, resolver TenantResolver) *mcp.ClientSession {
	t.Helper()
	srv := httptest.NewServer(upstream)
	t.Cleanup(srv.Close)
	gw := elsevier.New(elsevier.Config{BaseURL: srv.URL, DefaultRate: ratelimit.Rate{PerSecond: 1000, Burst: 1000}},
		elsevier.Deps{HTTP: srv.Client()})
	server := New(app.NewService(gw), Options{Version: "test", Resolver: resolver})
	ct, st := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := server.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func staticTenant(key string) TenantResolver {
	ids := tenant.NewIdentifier([]byte("0123456789abcdef0123456789abcdef"))
	return func(context.Context, *mcp.CallToolRequest) (tenant.Tenant, error) {
		return ids.New(domain.Credentials{APIKey: key}), nil
	}
}

func TestContractToolsPromptsResources(t *testing.T) {
	cs := connect(t, func(w http.ResponseWriter, r *http.Request) {}, staticTenant("k"))
	ctx := context.Background()
	tools, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s must be read-only", tool.Name)
		}
		if tool.OutputSchema == nil {
			t.Errorf("%s must declare an output schema", tool.Name)
		}
	}
	sort.Strings(names)
	if strings.Join(names, ",") != strings.Join(wantTools, ",") {
		t.Fatalf("tools: %v", names)
	}
	prompts, err := cs.ListPrompts(ctx, nil)
	if err != nil || len(prompts.Prompts) != 3 {
		t.Fatalf("prompts: %v %v", prompts, err)
	}
	res, err := cs.ListResources(ctx, nil)
	if err != nil || len(res.Resources) != 3 {
		t.Fatalf("resources: %v %v", res, err)
	}
	rr, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: "scopus://search-syntax"})
	if err != nil || !strings.Contains(rr.Contents[0].Text, "TITLE-ABS-KEY") {
		t.Fatalf("resource read: %v", err)
	}
	p, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "systematic_literature_review",
		Arguments: map[string]string{"topic": "soil carbon", "start_year": "2018"}})
	if err != nil {
		t.Fatal(err)
	}
	text := p.Messages[0].Content.(*mcp.TextContent).Text
	if !strings.Contains(text, "PUBYEAR > 2017") || !strings.Contains(text, "Citation counts alone do not establish relevance") {
		t.Fatalf("prompt: %s", text)
	}
}

func TestSearchToolEndToEnd(t *testing.T) {
	var gotKey, gotCount string
	cs := connect(t, func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotCount = r.Header.Get("X-ELS-APIKey"), r.URL.Query().Get("count")
		fmt.Fprint(w, `{"search-results":{"opensearch:totalResults":"40","entry":[{"dc:identifier":"SCOPUS_ID:9","dc:title":"T","citedby-count":"3"}]}}`)
	}, staticTenant("user-key"))
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "scopus_search", Arguments: map[string]any{"query": "TITLE(x)"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("tool error: %v", res.Content[0].(*mcp.TextContent).Text)
	}
	if gotKey != "user-key" || gotCount != "10" {
		t.Fatalf("upstream got key=%q count=%q", gotKey, gotCount)
	}
	b, _ := json.Marshal(res.StructuredContent)
	var page domain.PaperPage
	if err := json.Unmarshal(b, &page); err != nil {
		t.Fatal(err)
	}
	if page.TotalResults != 40 || page.Papers[0].ScopusID != "9" || *page.Papers[0].CitedByCount != 3 || *page.NextStart != 1 || page.Source != "scopus" {
		t.Fatalf("page: %s", b)
	}
}

func TestInputSchemaRejectsOutOfRange(t *testing.T) {
	cs := connect(t, func(w http.ResponseWriter, r *http.Request) { t.Error("must not reach upstream") }, staticTenant("k"))
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "scopus_search", Arguments: map[string]any{"query": "x", "count": 100}})
	if err == nil && !res.IsError {
		t.Fatal("count=100 must be rejected")
	}
}

func TestToolErrorsAreFriendlyAndNeverLeakKeys(t *testing.T) {
	cs := connect(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
		fmt.Fprintf(w, "key %s denied", r.Header.Get("X-ELS-APIKey"))
	}, staticTenant("secret-user-key"))
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "scopus_search_authors", Arguments: map[string]any{"query": "AUTHLASTNAME(x)"}})
	if err != nil {
		t.Fatal(err)
	}
	msg := res.Content[0].(*mcp.TextContent).Text
	if !res.IsError || !strings.Contains(msg, "denied author search access") || strings.Contains(msg, "secret-user-key") {
		t.Fatalf("error: %v %q", res.IsError, msg)
	}
}

func TestMissingCredentialsIsToolError(t *testing.T) {
	cs := connect(t, func(w http.ResponseWriter, r *http.Request) { t.Error("must not reach upstream") },
		func(context.Context, *mcp.CallToolRequest) (tenant.Tenant, error) {
			return tenant.Tenant{}, domain.NewError(domain.KindUnauthenticated, 0, "No Elsevier API key was provided.")
		})
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "scopus_get_author", Arguments: map[string]any{"author_id": "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "No Elsevier API key") {
		t.Fatal("expected unauthenticated tool error")
	}
}

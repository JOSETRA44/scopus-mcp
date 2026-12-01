# Scopus MCP Server

A remote, multi-tenant [Model Context Protocol](https://modelcontextprotocol.io) server for the
Elsevier Scopus API. Use it from **Claude.ai, ChatGPT, Claude Code, Cursor** or any MCP client:
search papers, retrieve abstracts, analyze authors and citations, and aggregate research corpora.

**Every user connects with their own Elsevier API key and uses their own quota.** The server
operator never holds a key, and keys are not stored: each one is encrypted inside that
user's own access token.

- One static Go binary (~20 MB) / distroless image (~40 MB); remote (HTTP) or local (stdio).
- Stateless: any replica serves any request; add Redis to share cache and quota state.
- OAuth 2.1 with dynamic client registration and PKCE, built in. No external identity provider needed.
- Per-key isolation of cache, request pacing, quota and concurrency.
- Same 12 tools, 3 prompts and 3 resources as the original Python server.

> Resumen en español: servidor MCP remoto para Scopus, escrito en Go. Cada usuario se conecta
> con **su propia API key de Elsevier** y consume **su propia cuota**. Funciona en Claude.ai y
> ChatGPT desde el navegador, en IDEs y también en local. Se despliega en cualquier nube con un
> binario o una imagen Docker. Ver [docs/CONNECT.md](docs/CONNECT.md) y
> [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md).

## Quick start

### Run your own server

```bash
docker run -p 8080:8080 \
  -e SCOPUS_MCP_SECRET="$(openssl rand -base64 32)" \
  -e SCOPUS_MCP_PUBLIC_URL=http://localhost:8080 \
  ghcr.io/josetra44/scopus-mcp-server
```

Production needs HTTPS and a stable secret; see [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)
(Docker Compose with automatic TLS, Kubernetes, Cloud Run, Fly.io, ECS…).

### Connect a client

Add `https://<your-server>/mcp` as a custom connector in Claude.ai or ChatGPT; a consent page
asks for your Elsevier key. For other clients see [docs/CONNECT.md](docs/CONNECT.md).

### Local only (stdio)

```bash
go install github.com/JOSETRA44/scopus-mcp-server/cmd/scopus-mcp@latest
SCOPUS_API_KEY=your-key scopus-mcp
```

## Tools

| Tool | Purpose |
|---|---|
| `scopus_search` | Boolean search of documents (paginated, completeness metadata) |
| `scopus_search_authors` | Find author profiles |
| `scopus_search_affiliations` | Find institutions |
| `scopus_get_abstract` | Full record by Scopus ID, DOI, EID or PubMed ID (META fallback) |
| `scopus_get_abstracts` | Batch of 1–25 records with per-item errors |
| `scopus_get_author` | h-index, citations, documents, affiliation |
| `scopus_get_citation_count` | Citation total for one paper |
| `scopus_get_citations_overview` | Citations per year |
| `scopus_get_references` | A paper's bibliography (REF, FULL fallback) |
| `scopus_get_citing_documents` | Papers citing a document (entitlement-dependent) |
| `scopus_analyze_results` | Aggregate up to 5,000 results by year, source, affiliation |
| `scopus_check_access` | Live diagnostics of which endpoints your key can use |

Prompts: `systematic_literature_review`, `author_impact_analysis`, `research_trend_query`.
Resources: `scopus://search-syntax`, `scopus://subject-areas`, `scopus://api-reference`.

Null metrics mean *unknown*, not zero; results report truncation explicitly.

## Documentation

- [Connecting clients](docs/CONNECT.md)
- [Deployment](docs/DEPLOYMENT.md) · [Configuration](docs/CONFIGURATION.md)
- [Architecture](docs/ARCHITECTURE.md) · [Security model](docs/SECURITY.md) · [Decisions](docs/adr/)

## Development

```bash
make test        # go test -race ./...
make run-http    # local remote-mode server on :8080
make fake load   # load test against a fake Elsevier (never the real API)
```

Requires Go 1.26+. Architecture: `domain` ← `app` (use cases, ports) ← `adapters`
(Elsevier, cache, rate limiting) / `transport` (MCP, HTTP, OAuth); `cmd` wires them.

## Notes

Access to each Scopus endpoint depends on the user's Elsevier entitlements and institutional
agreement. Use of the Scopus API is subject to [Elsevier's API terms](https://dev.elsevier.com/api_service_agreement.html).
This project is not affiliated with Elsevier.

## License

MIT

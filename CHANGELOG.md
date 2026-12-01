# Changelog

## [Unreleased]

### Added
- Go rewrite of the Scopus MCP server as a remote, multi-tenant service.
- Each user connects with their own Elsevier API key: OAuth 2.1 (dynamic client registration,
  PKCE, consent page, rotating refresh tokens) with keys sealed inside tokens, or the
  `X-Scopus-Api-Key` header.
- Stateless Streamable HTTP endpoint (`/mcp`) and stdio mode in the same binary.
- The 12 tools, 3 prompts and 3 resources of the Python server, with the same names and fields.
- Per-key isolation of cache, request pacing, quota tracking and concurrency; request
  coalescing; optional Redis for multi-replica deployments.
- Prometheus metrics, health/readiness probes, structured logs with credential redaction.
- Docker image, Compose (Caddy + Redis), Kubernetes, Cloud Run and Fly.io manifests;
  CI (tests, lint, govulncheck, image build) and tag-based releases with GoReleaser.

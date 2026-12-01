# ADR 0003 — Stateless Streamable HTTP

**Status:** accepted

## Context

Session-based MCP transports pin a client to one replica (sticky sessions), which complicates
autoscaling, deploys and failover.

## Decision

Serve `/mcp` with `StreamableHTTPOptions{Stateless: true, JSONResponse: true}`. Each request
carries its own credentials (bearer token or header). All per-user state (cache, pacing, quota)
is keyed by tenant and optionally shared through Redis.

## Consequences

- Any replica serves any request, so a plain round-robin load balancer works.
- Server-to-client requests (sampling, elicitation) are unavailable; no tool needs them.
- Losing Redis degrades to per-replica state; requests keep working.

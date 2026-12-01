# Architecture

## Goals

1. **Every user brings their own Elsevier key** and spends their own quota. The operator holds no key.
2. **Remote first:** usable from Claude.ai, ChatGPT and IDEs over Streamable HTTP, and still runnable locally over stdio.
3. **Many concurrent users** on small machines, with horizontal scaling and no sticky sessions.
4. **Clean boundaries** so transports, storage and the Elsevier wire format can change independently.

## Layers

```
            ┌──────────────────────── cmd/scopus-mcp ─────────────────────────┐
            │      wires config, logging, metrics, Redis, keyring, servers     │
            └──────────────────────────────────────────────────────────────────┘
 transport  │ httpserver: /mcp (stateless Streamable HTTP), auth middleware,  │
            │   Origin guard, /healthz /readyz /metrics                        │
            │ mcpserver: 12 tools, 3 prompts, 3 resources (JSON Schemas)       │
            │ auth: OAuth 2.1 AS (DCR, PKCE, consent page, sealed tokens)      │
            ├──────────────────────────────────────────────────────────────────┤
 app        │ Service: validation, pagination, provenance, FULL→META fallback, │
            │   references, harvesting (bounded fan-out), analysis, diagnostics│
            │ Gateway port (interface)                                         │
            ├──────────────────────────────────────────────────────────────────┤
 adapters   │ elsevier: HTTP client + mappers (Elsevier JSON → domain)         │
            │ cache: LRU (bytes-bounded) / Redis / tiered                      │
            │ ratelimit: Gate (in-flight), Bucket (GCRA/token), QuotaStore     │
            ├──────────────────────────────────────────────────────────────────┤
 domain     │ entities, typed errors, Credentials (self-redacting)             │
            └──────────────────────────────────────────────────────────────────┘
```

Dependencies point downward only: `domain` imports nothing internal; `app` imports
`domain`; adapters and transports import `app`/`domain`; only `cmd` knows everything.

## Request path (remote)

```
Claude.ai / ChatGPT ──HTTPS──▶ load balancer ──▶ any replica
  POST /mcp  Authorization: Bearer v1.<kid>.<AES-GCM sealed {key, aud, exp}>
    │
    ├─ originGuard → limitBody → authenticate
    │     bearer: open token with keyring, check audience/expiry → TokenInfo{tenant}
    │     header: X-Scopus-Api-Key (if enabled)
    ├─ StreamableHTTPHandler (stateless: no Mcp-Session-Id, any replica)
    ├─ tool handler: resolve tenant → ctx
    ├─ app.Service use case (validates input, shapes output)
    └─ elsevier.Client.get(ctx)
          tenant cache (L1 LRU → L2 Redis)       hit → return with original retrieved_at
          singleflight per (tenant, request)     identical concurrent calls share one fetch
          Gate.Acquire(tenant)                   global + per-key in-flight limits, bounded queue
          quota check (X-RateLimit-* per tenant) exhausted → fail fast with reset time
          Bucket.Wait(tenant:family)             pace below Elsevier throttling (shared via Redis)
          GET api.elsevier.com with the user's key → retries/Retry-After within a wait budget
```

## Tenancy

A tenant is one `(api_key, inst_token)` pair. `tenant.ID = HMAC-SHA256(derived_secret, key‖0‖token)`.
All per-user state is keyed by this ID: cache entries, pacing buckets, quota state,
in-flight slots. Cached responses are **never** shared between keys, because Elsevier
entitlements differ by key and institution.

## Statelessness

| State | Where | Why it is safe |
|---|---|---|
| User credentials | Inside the user's own sealed tokens | No database of keys; any replica decrypts |
| OAuth clients (DCR) | `client_id` is a sealed blob | Registration needs no storage |
| Auth codes / refresh reuse | Redis `SETNX` (or memory) | Single-use enforcement only |
| Cache / quota / pacing | Memory, optionally Redis | Rebuildable; losing it only costs extra upstream calls |

## Scaling characteristics

Measured on one machine against `scripts/fakeelsevier` (150 ms mean upstream latency),
1000 concurrent users and 200 distinct keys:

| Setup | Throughput | Errors | p50 / p99 | Memory |
|---|---|---|---|---|
| 1 replica, in-memory | ~4,470 req/s | 0 | 203 ms / 832 ms | ~135 MB RSS |
| 2 replicas + Redis (Docker) | ~2,930 req/s combined | 0 | ~330 ms / ~840 ms | <90 MB each |

The second run paced each key at the default 5 req/s per endpoint family (`SCOPUS_MCP_RATE_PER_KEY`),
which is what protects users' Elsevier quotas. Real throughput is bounded by Elsevier's
per-key limits, not by this server.

## Decisions

See [adr/](adr/).

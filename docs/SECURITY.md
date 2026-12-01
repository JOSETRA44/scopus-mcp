# Security model

## What is protected

The asset is each user's **Elsevier API key** (and institutional token): it grants access
to their institution's entitlements and quota.

## Design

- **No key storage.** On the consent page the user enters their key; the server seals it
  with AES-256-GCM into the authorization code, access token (1 h) and refresh token (30 d).
  Nothing is written to disk or Redis. Each token is bound to its purpose (AEAD additional
  data), so a refresh token cannot be used as an access token, and access tokens are bound
  to the `/mcp` audience.
- **PKCE (S256) is mandatory**, codes live 2 minutes and are single-use, refresh tokens rotate
  and reuse is rejected (cluster-wide with Redis).
- **Redirect URIs** must be `https`, loopback `http`, or a private-use scheme for native apps,
  must match the registered list exactly, and invalid requests are never redirected.
- **Consent page**: no external resources, `frame-ancestors 'none'`, `X-Frame-Options: DENY`,
  `no-store`, `form-action 'self'`; the authorization request is sealed so its parameters
  cannot be tampered with.
- **Tenant isolation**: cache, quota, pacing and concurrency are keyed by an HMAC of the key.
  Responses are never shared across keys.
- **Redaction**: `domain.Credentials` prints as `***` in any format; Elsevier error bodies are
  scrubbed of the caller's key before they reach logs or tool results; metric labels never
  contain tenants.
- **Abuse resistance**: per-key and global in-flight limits with bounded queues, request body
  limits, header/read timeouts, Origin validation for browser callers (DNS-rebinding protection).
- **Operator key forbidden**: `serve` refuses to start if `SCOPUS_API_KEY` is set.

## Threats and limits (read these)

| Threat | Mitigation | Residual risk |
|---|---|---|
| Stolen access token | 1 h lifetime; TLS required | Usable until expiry |
| Stolen refresh token | Rotation + reuse detection (Redis) | Without Redis, reuse is detected per replica only |
| Leaked `SCOPUS_MCP_SECRET` / sealing keys | Rotate keys (below) | An attacker holding both a token **and** the key can decrypt that token's Elsevier key. Keep secrets in a secret manager. |
| Malicious operator | — | Whoever runs the server sees keys in memory while serving. Users should use instances they trust, or self-host. |
| Header mode (`X-Scopus-Api-Key`) | HTTPS only in production | The key travels with every request; prefer OAuth. Disable with `SCOPUS_MCP_HEADER_AUTH=false`. |

There is no per-token revocation list. To revoke **all** tokens, rotate the keyring and
remove the old key. Users can always revoke a key on the Elsevier side.

## Key rotation

1. Generate a key: `scopus-mcp keygen`.
2. Set `SCOPUS_MCP_SEALING_KEYS="new:<b64>,old:<b64>"` (newest first) on all replicas.
   New tokens use `new`; existing tokens still open with `old`.
3. After the refresh-token lifetime (default 30 days), remove `old`.
   Removing it earlier logs every user out (they reconnect once).

By default the sealing key is derived from `SCOPUS_MCP_SECRET` (id `d1`). When you first set
`SCOPUS_MCP_SEALING_KEYS`, `d1` stays accepted for opening older tokens. After the
refresh-token lifetime, set `SCOPUS_MCP_RETIRE_DERIVED_KEY=true` to retire it.

To revoke **every** token at once: retire all current keys, or change `SCOPUS_MCP_SECRET`
(which also changes tenant IDs and therefore resets caches). Users simply reconnect.

## Reporting

Please report vulnerabilities privately through GitHub Security Advisories on this repository.

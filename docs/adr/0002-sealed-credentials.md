# ADR 0002 — Users' keys live only inside their sealed tokens

**Status:** accepted

## Context

Each user must use their own Elsevier key and quota; the operator must not hold a shared key.
Claude.ai and ChatGPT connectors authenticate with OAuth, so the server has to map an OAuth
token to that user's Elsevier key.

## Decision

The server acts as its own OAuth 2.1 authorization server. The consent page collects the key;
the server seals it (AES-256-GCM, versioned keyring, purpose-bound AAD) into the authorization
code, access token and refresh token. DCR `client_id`s are sealed too. Redis is used only for
single-use checks, never for keys.

## Consequences

- There is no key database to breach or back up, and any replica can serve any user.
- Revocation is coarse (key rotation) rather than per token; access tokens are short (1 h).
- Whoever holds the sealing keys and a token can decrypt that token's key, so the sealing keys
  must be stored in a secret manager.
- Clients without OAuth can send `X-Scopus-Api-Key` instead (configurable).

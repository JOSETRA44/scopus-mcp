# Connecting clients

Replace `https://scopus-mcp.example.org` with your deployment's `SCOPUS_MCP_PUBLIC_URL`.
The MCP endpoint is always `<public url>/mcp`.

You need **your own Elsevier API key** from <https://dev.elsevier.com/> (and, if your
institution provides one, an institutional token). Requests use your key and your quota.

## Claude.ai (web, desktop, mobile)

1. **Settings → Connectors → Add custom connector.**
2. Name: `Scopus`. URL: `https://scopus-mcp.example.org/mcp`. Leave OAuth client fields empty
   (the server supports dynamic client registration).
3. Click **Connect**. A page from this server opens: paste your Elsevier API key (and optional
   institutional token) and click **Connect**.
4. Enable the connector in a chat and ask, for example, *"Find 2024 reviews on soil carbon
   sequestration in Scopus"*.

On Team/Enterprise plans an owner may need to add the connector for the organization first.

## ChatGPT

1. **Settings → Apps & Connectors → Advanced → enable Developer mode** (if required by your plan).
2. **Create** a connector: URL `https://scopus-mcp.example.org/mcp`, authentication **OAuth**.
3. Complete the same consent page with your own key.

## Claude Code

OAuth (recommended):

```bash
claude mcp add --transport http scopus https://scopus-mcp.example.org/mcp
# then inside Claude Code run /mcp and choose "Authenticate"
```

Or with a header (keeps the key in your local config):

```bash
claude mcp add --transport http scopus https://scopus-mcp.example.org/mcp \
  --header "X-Scopus-Api-Key: $SCOPUS_API_KEY"
```

## Cursor / VS Code / other MCP clients

```json
{
  "mcpServers": {
    "scopus": {
      "url": "https://scopus-mcp.example.org/mcp",
      "headers": { "X-Scopus-Api-Key": "${env:SCOPUS_API_KEY}" }
    }
  }
}
```

Clients that support MCP OAuth can omit `headers` and authenticate in the browser.

## Fully local (no server)

Run the same binary over stdio with your key:

```json
{
  "mcpServers": {
    "scopus": {
      "command": "scopus-mcp",
      "env": { "SCOPUS_API_KEY": "your-key" }
    }
  }
}
```

or with Docker: `"command": "docker", "args": ["run", "-i", "--rm", "-e", "SCOPUS_API_KEY", "ghcr.io/josetra44/scopus-mcp-server", "stdio"]`.

## Troubleshooting

- **401 from `/mcp`**: the client has not completed OAuth or did not send the key header.
- **"Elsevier rejected this API key (401)"** on the consent page: the key is wrong or revoked.
- **Tool errors mentioning entitlement / institutional token**: your key works but your
  Elsevier agreement does not cover that endpoint. Run the `scopus_check_access` tool.
- **"retry shortly" / rate limited**: your key's pacing or quota was reached; the error
  includes when to retry.

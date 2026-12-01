# Deployment

The server is one static binary (or a ~40 MB distroless image) with no required
dependencies. It runs on any platform that can run a container behind HTTPS.

**Checklist (all platforms)**

1. Generate a secret: `scopus-mcp keygen` → store as `SCOPUS_MCP_SECRET` in a secret manager.
   Use the **same** value on every replica.
2. Set `SCOPUS_MCP_PUBLIC_URL` to the exact public `https://` URL.
3. Terminate TLS in front of the server (load balancer, Caddy, platform edge).
4. With more than one replica, set `REDIS_URL` (managed Redis recommended). Without Redis
   each replica keeps its own cache/quota state and single-use checks are per replica.
5. Do **not** set `SCOPUS_API_KEY`: users bring their own keys.
6. Health: liveness `GET /healthz`, readiness `GET /readyz` (checks Redis). Metrics:
   `GET /metrics` (Prometheus). Keep `/metrics` private.
7. Allow streaming: disable proxy response buffering for `/mcp` and allow requests of
   several minutes (large `scopus_analyze_results` runs).

## Docker Compose (single VM, automatic TLS)

```bash
cd deploy
cp ../.env.example .env        # fill SCOPUS_MCP_SECRET, SCOPUS_MCP_PUBLIC_URL, DOMAIN
docker compose up -d --build --scale scopus-mcp=2
```

Caddy obtains certificates for `DOMAIN` and balances across replicas; Redis is internal.

## Kubernetes (EKS, GKE, AKS, k3s…)

```bash
kubectl create secret generic scopus-mcp \
  --from-literal=SCOPUS_MCP_SECRET="$(scopus-mcp keygen)" \
  --from-literal=REDIS_URL="redis://redis:6379/0"
kubectl apply -f deploy/k8s/scopus-mcp.yaml   # edit SCOPUS_MCP_PUBLIC_URL first
```

Add an Ingress/Gateway with TLS for your host. The manifest includes probes, an HPA
(2–20 replicas on CPU), a PodDisruptionBudget, a hardened security context and a
minimal Redis (swap for a managed one in production).

## Google Cloud Run

```bash
echo -n "$(scopus-mcp keygen)" | gcloud secrets create scopus-mcp-secret --data-file=-
gcloud run services replace deploy/cloudrun.yaml --region=us-central1
```

Set `SCOPUS_MCP_PUBLIC_URL` to the service URL (or your custom domain). For several
instances, add Memorystore and `REDIS_URL` through a VPC connector.

## Fly.io

```bash
fly launch --no-deploy --copy-config --config deploy/fly.toml
fly secrets set SCOPUS_MCP_SECRET="$(scopus-mcp keygen)"
fly deploy --config deploy/fly.toml
```

## AWS ECS/Fargate, Azure Container Apps, Render, Railway…

Run image `ghcr.io/josetra44/scopus-mcp-server:<version>` with command `serve`, port 8080,
the environment above, and health check `/healthz`. Behind an AWS ALB, raise the idle
timeout to ≥ 600 s.

## Bare VM / systemd

```ini
[Service]
ExecStart=/usr/local/bin/scopus-mcp serve
EnvironmentFile=/etc/scopus-mcp.env
DynamicUser=yes
Restart=on-failure
```

## Sizing

One replica with 1 vCPU / 512 MB handled ~4,400 req/s from 1,000 concurrent users in
local tests against a simulated upstream (see [ARCHITECTURE.md](ARCHITECTURE.md#scaling-characteristics)).
In production the limit is each user's Elsevier quota and throttling, not this server.

## Releases

Tag `vX.Y.Z` → GitHub Actions builds binaries (Linux/macOS/Windows, amd64/arm64) and a
multi-arch image at `ghcr.io/josetra44/scopus-mcp-server`, using only the built-in
`GITHUB_TOKEN`. No personal tokens are needed.

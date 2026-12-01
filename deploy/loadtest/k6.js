// Load test: many concurrent users, each with their own key, calling tools.
// Run against a server whose upstream is a fake Elsevier (never the real API):
//   go run ./scripts/fakeelsevier &   # listens on :9090
//   SCOPUS_MCP_UPSTREAM_URL=http://127.0.0.1:9090 ... scopus-mcp serve
//   k6 run -e BASE=http://127.0.0.1:8080 deploy/loadtest/k6.js
import http from 'k6/http';
import { check } from 'k6';

export const options = {
  scenarios: {
    users: { executor: 'constant-vus', vus: 1000, duration: '60s' },
  },
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(99)<1000'],
  },
};

const BASE = __ENV.BASE || 'http://127.0.0.1:8080';

export default function () {
  const key = `load-user-${__VU % 200}`; // 200 distinct tenants
  const body = JSON.stringify({
    jsonrpc: '2.0', id: __ITER, method: 'tools/call',
    params: { name: 'scopus_search', arguments: { query: `TITLE(topic${__ITER % 50})`, count: 5 } },
  });
  const res = http.post(`${BASE}/mcp`, body, {
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/json, text/event-stream',
      'Mcp-Protocol-Version': '2025-06-18',
      'X-Scopus-Api-Key': key,
    },
  });
  check(res, { 'status 200': (r) => r.status === 200 });
}

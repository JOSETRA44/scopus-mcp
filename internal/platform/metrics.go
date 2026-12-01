package platform

import (
	"net/http"
	"strconv"
	"time"

	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics exposes Prometheus metrics. Labels never include tenants or keys,
// which keeps cardinality bounded and avoids leaking identities.
type Metrics struct {
	reg        *prometheus.Registry
	upstream   *prometheus.HistogramVec
	cache      *prometheus.CounterVec
	tools      *prometheus.CounterVec
	httpReqs   *prometheus.HistogramVec
	inflight   prometheus.GaugeFunc
	authEvents *prometheus.CounterVec
}

// NewMetrics registers all collectors. inflight reports upstream calls in flight.
func NewMetrics(inflight func() float64) *Metrics {
	reg := prometheus.NewRegistry()
	m := &Metrics{
		reg: reg,
		upstream: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "scopus_upstream_request_seconds", Help: "Latency of requests to api.elsevier.com.",
			Buckets: []float64{.05, .1, .25, .5, 1, 2, 5, 10, 30},
		}, []string{"family", "status"}),
		cache: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "scopus_cache_lookups_total", Help: "Response cache lookups.",
		}, []string{"result"}),
		tools: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "scopus_tool_calls_total", Help: "MCP tool calls by outcome.",
		}, []string{"tool", "outcome"}),
		httpReqs: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "scopus_http_request_seconds", Help: "Inbound HTTP request latency.",
			Buckets: prometheus.DefBuckets,
		}, []string{"route", "code"}),
		authEvents: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "scopus_auth_events_total", Help: "OAuth and credential events.",
		}, []string{"event"}),
	}
	m.inflight = prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "scopus_upstream_inflight", Help: "Upstream calls currently in flight on this replica.",
	}, inflight)
	reg.MustRegister(m.upstream, m.cache, m.tools, m.httpReqs, m.inflight, m.authEvents,
		collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return m
}

// Handler serves /metrics.
func (m *Metrics) Handler() http.Handler { return promhttp.HandlerFor(m.reg, promhttp.HandlerOpts{}) }

// UpstreamRequest implements elsevier.Observer.
func (m *Metrics) UpstreamRequest(family string, status int, d time.Duration) {
	m.upstream.WithLabelValues(family, strconv.Itoa(status)).Observe(d.Seconds())
}

// CacheResult implements elsevier.Observer.
func (m *Metrics) CacheResult(hit bool) {
	if hit {
		m.cache.WithLabelValues("hit").Inc()
	} else {
		m.cache.WithLabelValues("miss").Inc()
	}
}

// ToolCall implements mcpserver.ToolObserver.
func (m *Metrics) ToolCall(name string, err error) {
	outcome := "ok"
	if err != nil {
		switch domain.KindOf(err) {
		case domain.KindValidation:
			outcome = "invalid"
		case domain.KindAuth, domain.KindUnauthenticated:
			outcome = "denied"
		case domain.KindRateLimit, domain.KindOverloaded:
			outcome = "throttled"
		case domain.KindNotFound:
			outcome = "not_found"
		default:
			outcome = "error"
		}
	}
	m.tools.WithLabelValues(name, outcome).Inc()
}

// AuthEvent counts OAuth events (e.g. "token_issued", "consent_rejected").
func (m *Metrics) AuthEvent(event string) { m.authEvents.WithLabelValues(event).Inc() }

// HTTP wraps h to record latency per fixed route label.
func (m *Metrics) HTTP(route string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: 200}
		h.ServeHTTP(sw, r)
		m.httpReqs.WithLabelValues(route, strconv.Itoa(sw.code)).Observe(time.Since(start).Seconds())
	})
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (s *statusWriter) WriteHeader(code int) { s.code = code; s.ResponseWriter.WriteHeader(code) }
func (s *statusWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

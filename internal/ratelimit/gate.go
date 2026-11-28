// Package ratelimit protects both this server and each user's Elsevier quota:
//
//   - Gate bounds in-flight upstream calls globally and per tenant, so one
//     heavy user cannot starve the others (local to each replica).
//   - Bucket paces requests per (tenant, endpoint family) below Elsevier's
//     throttle, shared across replicas when backed by Redis.
//   - QuotaStore remembers Elsevier's X-RateLimit-* headers per tenant so an
//     exhausted weekly quota fails fast instead of hammering the API.
package ratelimit

import (
	"context"
	"sync"
	"time"

	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
)

// Gate is a two-level concurrency limiter.
type Gate struct {
	global    chan struct{}
	perTenant int
	queueWait time.Duration

	mu      sync.Mutex
	tenants map[string]*tenantSlot
}

type tenantSlot struct {
	sem  chan struct{}
	refs int
}

// NewGate allows maxGlobal in-flight calls in total and maxPerTenant per
// tenant; callers wait at most queueWait for a slot before getting an
// "overloaded" error (backpressure instead of unbounded queues).
func NewGate(maxGlobal, maxPerTenant int, queueWait time.Duration) *Gate {
	return &Gate{
		global:    make(chan struct{}, maxGlobal),
		perTenant: maxPerTenant,
		queueWait: queueWait,
		tenants:   map[string]*tenantSlot{},
	}
}

// Acquire reserves a slot for tenantID. The returned release must be called.
func (g *Gate) Acquire(ctx context.Context, tenantID string) (release func(), err error) {
	slot := g.slot(tenantID)
	timer := time.NewTimer(g.queueWait)
	defer timer.Stop()

	select {
	case slot.sem <- struct{}{}:
	case <-timer.C:
		g.unref(tenantID)
		return nil, overloaded("Too many concurrent requests for this API key; retry shortly.")
	case <-ctx.Done():
		g.unref(tenantID)
		return nil, ctx.Err()
	}
	select {
	case g.global <- struct{}{}:
	case <-timer.C:
		<-slot.sem
		g.unref(tenantID)
		return nil, overloaded("Server is at capacity; retry shortly.")
	case <-ctx.Done():
		<-slot.sem
		g.unref(tenantID)
		return nil, ctx.Err()
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			<-g.global
			<-slot.sem
			g.unref(tenantID)
		})
	}, nil
}

// InFlight reports the number of global slots in use.
func (g *Gate) InFlight() int { return len(g.global) }

func (g *Gate) slot(id string) *tenantSlot {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.tenants[id]
	if !ok {
		s = &tenantSlot{sem: make(chan struct{}, g.perTenant)}
		g.tenants[id] = s
	}
	s.refs++
	return s
}

// unref drops idle tenants so the map does not grow with every key ever seen.
func (g *Gate) unref(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if s, ok := g.tenants[id]; ok {
		s.refs--
		if s.refs <= 0 {
			delete(g.tenants, id)
		}
	}
}

func overloaded(msg string) error {
	e := domain.NewError(domain.KindOverloaded, 0, "%s", msg)
	e.RetryAfter = 1
	return e
}

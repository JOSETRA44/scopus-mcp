package ratelimit

import (
	"context"
	"sync"
	"time"

	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
	"golang.org/x/time/rate"
)

// Rate is a token-bucket configuration.
type Rate struct {
	PerSecond float64
	Burst     int
}

// Bucket paces calls for a key. Wait returns an overloaded error rather than
// sleeping longer than maxWait.
type Bucket interface {
	Wait(ctx context.Context, key string, r Rate, maxWait time.Duration) error
}

// MemoryBucket is a per-replica bucket with idle eviction.
type MemoryBucket struct {
	mu       sync.Mutex
	limiters map[string]*entry
	idle     time.Duration
	lastGC   time.Time
}

type entry struct {
	l    *rate.Limiter
	seen time.Time
}

// NewMemoryBucket evicts limiters unused for idle.
func NewMemoryBucket(idle time.Duration) *MemoryBucket {
	return &MemoryBucket{limiters: map[string]*entry{}, idle: idle, lastGC: time.Now()}
}

func (b *MemoryBucket) Wait(ctx context.Context, key string, r Rate, maxWait time.Duration) error {
	l := b.get(key, r)
	res := l.Reserve()
	if !res.OK() {
		return overloaded("Request rate exceeds the configured burst.")
	}
	d := res.Delay()
	if d > maxWait {
		res.Cancel()
		e := domain.NewError(domain.KindRateLimit, 429, "Request pacing for this API key exceeds the wait budget; retry shortly.")
		e.RetryAfter = d.Seconds()
		return e
	}
	if d == 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		res.Cancel()
		return ctx.Err()
	}
}

func (b *MemoryBucket) get(key string, r Rate) *rate.Limiter {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	if now.Sub(b.lastGC) > b.idle {
		for k, e := range b.limiters {
			if now.Sub(e.seen) > b.idle {
				delete(b.limiters, k)
			}
		}
		b.lastGC = now
	}
	e, ok := b.limiters[key]
	if !ok {
		e = &entry{l: rate.NewLimiter(rate.Limit(r.PerSecond), r.Burst)}
		b.limiters[key] = e
	}
	e.seen = now
	return e.l
}

// Size reports tracked keys (tests/metrics).
func (b *MemoryBucket) Size() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.limiters)
}

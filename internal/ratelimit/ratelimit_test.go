package ratelimit

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
)

func TestGateBoundsPerTenantAndReleasesIdleTenants(t *testing.T) {
	g := NewGate(100, 2, 50*time.Millisecond)
	var active, peak atomic.Int32
	var wg sync.WaitGroup
	var overloaded atomic.Int32
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rel, err := g.Acquire(context.Background(), "alice")
			if err != nil {
				if domain.IsKind(err, domain.KindOverloaded) {
					overloaded.Add(1)
				}
				return
			}
			n := active.Add(1)
			for {
				p := peak.Load()
				if n <= p || peak.CompareAndSwap(p, n) {
					break
				}
			}
			time.Sleep(20 * time.Millisecond)
			active.Add(-1)
			rel()
		}()
	}
	wg.Wait()
	if peak.Load() > 2 {
		t.Fatalf("per-tenant bound exceeded: %d", peak.Load())
	}
	if overloaded.Load() == 0 {
		t.Fatal("expected backpressure for a saturated tenant")
	}
	g.mu.Lock()
	n := len(g.tenants)
	g.mu.Unlock()
	if n != 0 || g.InFlight() != 0 {
		t.Fatalf("leaked slots: tenants=%d inflight=%d", n, g.InFlight())
	}
}

func TestGateOtherTenantsUnaffected(t *testing.T) {
	g := NewGate(100, 1, 20*time.Millisecond)
	rel, err := g.Acquire(context.Background(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	defer rel()
	if _, err := g.Acquire(context.Background(), "alice"); err == nil {
		t.Fatal("alice should be saturated")
	}
	rb, err := g.Acquire(context.Background(), "bob")
	if err != nil {
		t.Fatalf("bob must not be blocked by alice: %v", err)
	}
	rb()
}

func TestMemoryBucketPacesAndRejectsBeyondBudget(t *testing.T) {
	b := NewMemoryBucket(time.Minute)
	r := Rate{PerSecond: 10, Burst: 1}
	ctx := context.Background()
	if err := b.Wait(ctx, "k", r, time.Second); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := b.Wait(ctx, "k", r, time.Second); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) < 80*time.Millisecond {
		t.Fatal("second call should be paced")
	}
	slow := Rate{PerSecond: 0.1, Burst: 1}
	if err := b.Wait(ctx, "slow", slow, 10*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err := b.Wait(ctx, "slow", slow, 10*time.Millisecond); !domain.IsKind(err, domain.KindRateLimit) {
		t.Fatalf("expected rate limit error beyond the wait budget, got %v", err)
	}
}

func TestMemoryQuota(t *testing.T) {
	q := NewMemoryQuota(time.Hour)
	ctx := context.Background()
	q.Put(ctx, "a", "search", QuotaState{Remaining: 0, Known: true})
	if s, ok := q.Get(ctx, "a", "search"); !ok || !s.Known {
		t.Fatal("missing state")
	}
	if _, ok := q.Get(ctx, "b", "search"); ok {
		t.Fatal("tenants must be isolated")
	}
	if len(q.All(ctx, "a")) != 1 {
		t.Fatal("All")
	}
}

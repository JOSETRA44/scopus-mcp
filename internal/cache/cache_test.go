package cache

import (
	"context"
	"testing"
	"time"
)

func TestMemoryIsBoundedAndKeepsRecentlyUsed(t *testing.T) {
	m := NewMemory(30)
	ctx := context.Background()
	m.Set(ctx, "a", Entry{Body: make([]byte, 10)}, time.Minute)
	m.Set(ctx, "b", Entry{Body: make([]byte, 10)}, time.Minute)
	m.Set(ctx, "c", Entry{Body: make([]byte, 10)}, time.Minute)
	m.Get(ctx, "a") // a becomes most recent
	m.Set(ctx, "d", Entry{Body: make([]byte, 10)}, time.Minute)
	if _, ok := m.Get(ctx, "b"); ok {
		t.Fatal("least recently used entry should be evicted")
	}
	if _, ok := m.Get(ctx, "a"); !ok {
		t.Fatal("recently used entry should be kept")
	}
	m.Set(ctx, "huge", Entry{Body: make([]byte, 100)}, time.Minute)
	if _, ok := m.Get(ctx, "huge"); ok {
		t.Fatal("entries larger than the budget must not be stored")
	}
}

func TestMemoryExpiry(t *testing.T) {
	m := NewMemory(100)
	now := time.Now()
	m.now = func() time.Time { return now }
	m.Set(context.Background(), "k", Entry{Body: []byte("x")}, time.Second)
	now = now.Add(2 * time.Second)
	if _, ok := m.Get(context.Background(), "k"); ok || m.Len() != 0 {
		t.Fatal("expired entry must be dropped")
	}
	m.Set(context.Background(), "z", Entry{Body: []byte("x")}, 0)
	if m.Len() != 0 {
		t.Fatal("zero TTL must not store")
	}
}

func TestTieredPromotesFromL2(t *testing.T) {
	l1, l2 := NewMemory(100), NewMemory(100)
	tc := Tiered{L1: l1, L2: l2, L1TTL: time.Minute}
	l2.Set(context.Background(), "k", Entry{Body: []byte("v")}, time.Minute)
	if e, ok := tc.Get(context.Background(), "k"); !ok || string(e.Body) != "v" {
		t.Fatal("L2 hit expected")
	}
	if _, ok := l1.Get(context.Background(), "k"); !ok {
		t.Fatal("L2 hit should be promoted to L1")
	}
}

// Package cache provides response caches. Entries are always namespaced by
// tenant by the caller: Elsevier entitlements differ between keys, so a
// response fetched with one key must never be served to another.
package cache

import (
	"container/list"
	"context"
	"sync"
	"time"
)

// Entry is a cached upstream body with its original retrieval time.
type Entry struct {
	Body      []byte    `json:"b"`
	FetchedAt time.Time `json:"t"`
}

// Cache is the port used by the Elsevier adapter.
type Cache interface {
	Get(ctx context.Context, key string) (Entry, bool)
	Set(ctx context.Context, key string, e Entry, ttl time.Duration)
}

// Null never stores anything (used for diagnostics and when TTL is 0).
type Null struct{}

func (Null) Get(context.Context, string) (Entry, bool)              { return Entry{}, false }
func (Null) Set(context.Context, string, Entry, time.Duration)      {}

// Memory is a bounded LRU with per-entry expiry, safe for concurrent use.
// It bounds total bytes, not just entries, so large abstracts cannot exhaust
// memory under load.
type Memory struct {
	mu       sync.Mutex
	maxBytes int
	bytes    int
	ll       *list.List
	items    map[string]*list.Element
	now      func() time.Time
}

type memItem struct {
	key     string
	entry   Entry
	expires time.Time
}

// NewMemory returns an LRU holding at most maxBytes of bodies.
func NewMemory(maxBytes int) *Memory {
	return &Memory{maxBytes: maxBytes, ll: list.New(), items: map[string]*list.Element{}, now: time.Now}
}

func (m *Memory) Get(_ context.Context, key string) (Entry, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	el, ok := m.items[key]
	if !ok {
		return Entry{}, false
	}
	it := el.Value.(*memItem)
	if m.now().After(it.expires) {
		m.remove(el)
		return Entry{}, false
	}
	m.ll.MoveToFront(el)
	return it.entry, true
}

func (m *Memory) Set(_ context.Context, key string, e Entry, ttl time.Duration) {
	if ttl <= 0 || len(e.Body) > m.maxBytes {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if el, ok := m.items[key]; ok {
		m.remove(el)
	}
	m.items[key] = m.ll.PushFront(&memItem{key: key, entry: e, expires: m.now().Add(ttl)})
	m.bytes += len(e.Body)
	for m.bytes > m.maxBytes {
		m.remove(m.ll.Back())
	}
}

func (m *Memory) remove(el *list.Element) {
	it := el.Value.(*memItem)
	m.ll.Remove(el)
	delete(m.items, it.key)
	m.bytes -= len(it.entry.Body)
}

// Len reports the number of entries (for tests and metrics).
func (m *Memory) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ll.Len()
}

// Tiered checks a fast local cache before a shared one (e.g. Redis).
type Tiered struct {
	L1, L2 Cache
	L1TTL  time.Duration
}

func (t Tiered) Get(ctx context.Context, key string) (Entry, bool) {
	if e, ok := t.L1.Get(ctx, key); ok {
		return e, true
	}
	e, ok := t.L2.Get(ctx, key)
	if ok {
		t.L1.Set(ctx, key, e, t.L1TTL)
	}
	return e, ok
}

func (t Tiered) Set(ctx context.Context, key string, e Entry, ttl time.Duration) {
	l1 := ttl
	if t.L1TTL > 0 && t.L1TTL < l1 {
		l1 = t.L1TTL
	}
	t.L1.Set(ctx, key, e, l1)
	t.L2.Set(ctx, key, e, ttl)
}

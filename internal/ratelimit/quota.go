package ratelimit

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// QuotaState mirrors Elsevier's X-RateLimit-* headers for one tenant and
// endpoint family.
type QuotaState struct {
	Limit     int       `json:"l,omitempty"`
	Remaining int       `json:"r"`
	Known     bool      `json:"k"` // Remaining was reported by Elsevier
	ResetAt   time.Time `json:"t,omitempty"`
}

// QuotaStore persists QuotaState.
type QuotaStore interface {
	Get(ctx context.Context, tenantID, family string) (QuotaState, bool)
	Put(ctx context.Context, tenantID, family string, s QuotaState)
	All(ctx context.Context, tenantID string) map[string]QuotaState
}

// MemoryQuota is a per-replica QuotaStore with expiry.
type MemoryQuota struct {
	mu   sync.Mutex
	data map[string]map[string]quotaItem
	ttl  time.Duration
}

type quotaItem struct {
	s       QuotaState
	expires time.Time
}

// NewMemoryQuota forgets states not refreshed within ttl.
func NewMemoryQuota(ttl time.Duration) *MemoryQuota {
	return &MemoryQuota{data: map[string]map[string]quotaItem{}, ttl: ttl}
}

func (m *MemoryQuota) Get(_ context.Context, t, f string) (QuotaState, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	it, ok := m.data[t][f]
	if !ok || time.Now().After(it.expires) {
		return QuotaState{}, false
	}
	return it.s, true
}

func (m *MemoryQuota) Put(_ context.Context, t, f string, s QuotaState) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	// Opportunistic cleanup keeps memory bounded by active tenants.
	if len(m.data) > 10000 {
		for tk, fam := range m.data {
			for fk, it := range fam {
				if now.After(it.expires) {
					delete(fam, fk)
				}
			}
			if len(fam) == 0 {
				delete(m.data, tk)
			}
		}
	}
	if m.data[t] == nil {
		m.data[t] = map[string]quotaItem{}
	}
	m.data[t][f] = quotaItem{s: s, expires: now.Add(m.ttl)}
}

func (m *MemoryQuota) All(_ context.Context, t string) map[string]QuotaState {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]QuotaState{}
	now := time.Now()
	for f, it := range m.data[t] {
		if now.Before(it.expires) {
			out[f] = it.s
		}
	}
	return out
}

// RedisQuota shares quota state across replicas (one hash per tenant).
type RedisQuota struct {
	Client redis.UniversalClient
	Prefix string
	TTL    time.Duration
}

func (r RedisQuota) Get(ctx context.Context, t, f string) (QuotaState, bool) {
	b, err := r.Client.HGet(ctx, r.Prefix+t, f).Bytes()
	if err != nil {
		return QuotaState{}, false
	}
	var s QuotaState
	return s, json.Unmarshal(b, &s) == nil
}

func (r RedisQuota) Put(ctx context.Context, t, f string, s QuotaState) {
	b, _ := json.Marshal(s)
	pipe := r.Client.Pipeline()
	pipe.HSet(ctx, r.Prefix+t, f, b)
	pipe.Expire(ctx, r.Prefix+t, r.TTL)
	_, _ = pipe.Exec(ctx)
}

func (r RedisQuota) All(ctx context.Context, t string) map[string]QuotaState {
	out := map[string]QuotaState{}
	m, err := r.Client.HGetAll(ctx, r.Prefix+t).Result()
	if err != nil {
		return out
	}
	for f, v := range m {
		var s QuotaState
		if json.Unmarshal([]byte(v), &s) == nil {
			out[f] = s
		}
	}
	return out
}

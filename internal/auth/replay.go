package auth

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// ReplayGuard makes authorization codes and refresh tokens single-use.
// Use returns true the first time a jti is seen.
type ReplayGuard interface {
	Use(ctx context.Context, jti string, ttl time.Duration) (bool, error)
}

// MemoryReplay is a per-replica guard. With several replicas and no Redis a
// code could be redeemed once per replica within its short lifetime; deploy
// Redis for strict single use.
type MemoryReplay struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

// NewMemoryReplay returns an empty guard.
func NewMemoryReplay() *MemoryReplay { return &MemoryReplay{seen: map[string]time.Time{}} }

func (m *MemoryReplay) Use(_ context.Context, jti string, ttl time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	if len(m.seen) > 100000 {
		for k, exp := range m.seen {
			if now.After(exp) {
				delete(m.seen, k)
			}
		}
	}
	if exp, ok := m.seen[jti]; ok && now.Before(exp) {
		return false, nil
	}
	m.seen[jti] = now.Add(ttl)
	return true, nil
}

// RedisReplay is a cluster-wide guard.
type RedisReplay struct {
	Client redis.UniversalClient
	Prefix string
}

func (r RedisReplay) Use(ctx context.Context, jti string, ttl time.Duration) (bool, error) {
	return r.Client.SetNX(ctx, r.Prefix+jti, 1, ttl).Result()
}

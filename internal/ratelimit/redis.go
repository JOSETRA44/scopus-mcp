package ratelimit

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
	"github.com/redis/go-redis/v9"
)

// gcra implements the Generic Cell Rate Algorithm atomically in Redis.
// KEYS[1]=key ARGV: emission interval ms, burst tolerance ms, now ms.
// Returns the delay in ms the caller must wait (it is already reserved).
var gcra = redis.NewScript(`
local tat = tonumber(redis.call('GET', KEYS[1]) or ARGV[3])
local now = tonumber(ARGV[3])
local interval = tonumber(ARGV[1])
local tolerance = tonumber(ARGV[2])
if tat < now then tat = now end
local delay = tat - tolerance - now
if delay < 0 then delay = 0 end
local maxwait = tonumber(ARGV[4])
if delay > maxwait then return -delay end
local newtat = tat + interval
redis.call('SET', KEYS[1], newtat, 'PX', math.ceil(newtat - now + tolerance + 1000))
return delay
`)

// RedisBucket shares pacing across replicas. If Redis is unavailable it falls
// back to the local bucket so requests keep flowing.
type RedisBucket struct {
	Client   redis.UniversalClient
	Prefix   string
	Fallback Bucket
	Log      *slog.Logger
}

func (b RedisBucket) Wait(ctx context.Context, key string, r Rate, maxWait time.Duration) error {
	interval := 1000 / r.PerSecond
	tolerance := interval * float64(r.Burst-1)
	now := time.Now().UnixMilli()
	res, err := gcra.Run(ctx, b.Client, []string{b.Prefix + key},
		strconv.FormatFloat(interval, 'f', 3, 64), strconv.FormatFloat(tolerance, 'f', 3, 64),
		now, maxWait.Milliseconds()).Float64()
	if err != nil {
		if b.Log != nil {
			b.Log.Warn("redis bucket failed; using local pacing", "err", err)
		}
		return b.Fallback.Wait(ctx, key, r, maxWait)
	}
	if res < 0 {
		e := domain.NewError(domain.KindRateLimit, 429, "Request pacing for this API key exceeds the wait budget; retry shortly.")
		e.RetryAfter = -res / 1000
		return e
	}
	if res == 0 {
		return nil
	}
	t := time.NewTimer(time.Duration(res) * time.Millisecond)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

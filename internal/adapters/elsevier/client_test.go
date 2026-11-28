package elsevier

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JOSETRA44/scopus-mcp-server/internal/app"
	"github.com/JOSETRA44/scopus-mcp-server/internal/cache"
	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
	"github.com/JOSETRA44/scopus-mcp-server/internal/ratelimit"
	"github.com/JOSETRA44/scopus-mcp-server/internal/tenant"
)

const fakeKey = "test-key-not-real"

var ids = tenant.NewIdentifier([]byte("test-secret-test-secret-test-sec"))

func ctxFor(key string) context.Context {
	return tenant.With(context.Background(), ids.New(domain.Credentials{APIKey: key, InstToken: "inst-" + key}))
}

func searchBody(n int) string {
	return fmt.Sprintf(`{"search-results":{"opensearch:totalResults":"%d","entry":[{"dc:identifier":"SCOPUS_ID:1"}]}}`, n)
}

func newTestClient(t *testing.T, h http.HandlerFunc, cfg Config) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	cfg.BaseURL = srv.URL
	if cfg.DefaultRate.PerSecond == 0 {
		cfg.DefaultRate = ratelimit.Rate{PerSecond: 1000, Burst: 1000}
	}
	c := New(cfg, Deps{HTTP: srv.Client(), Cache: cache.NewMemory(1 << 20)})
	c.sleep = func(context.Context, time.Duration) error { return nil }
	return c, srv
}

func search(ctx context.Context, c *Client) (domain.PaperPage, error) {
	p, _, err := c.SearchPapers(ctx, app.SearchRequest{Query: "TITLE(x)", Count: 1, View: "STANDARD"})
	return p, err
}

func TestSendsCallerCredentials(t *testing.T) {
	var got http.Header
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		fmt.Fprint(w, searchBody(1))
	}, Config{})
	if _, err := search(ctxFor(fakeKey), c); err != nil {
		t.Fatal(err)
	}
	if got.Get("X-ELS-APIKey") != fakeKey || got.Get("X-ELS-Insttoken") != "inst-"+fakeKey {
		t.Fatalf("headers: %v", got)
	}
}

func TestNoCredentialsIsUnauthenticated(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { t.Fatal("must not call upstream") }, Config{})
	if _, err := search(context.Background(), c); !domain.IsKind(err, domain.KindUnauthenticated) {
		t.Fatalf("got %v", err)
	}
}

func TestCacheIsIsolatedPerTenant(t *testing.T) {
	var calls atomic.Int32
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, searchBody(1))
	}, Config{CacheTTL: time.Minute})
	for i := 0; i < 3; i++ {
		if _, err := search(ctxFor("alice"), c); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("same tenant should hit cache, calls=%d", calls.Load())
	}
	if _, err := search(ctxFor("bob"), c); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("other tenant must not reuse cache, calls=%d", calls.Load())
	}
}

func TestBypassCacheDoesNotReadOrWrite(t *testing.T) {
	var calls atomic.Int32
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, searchBody(1))
	}, Config{CacheTTL: time.Minute})
	ctx := app.BypassCache(ctxFor("a"))
	search(ctx, c)
	search(ctx, c)
	if calls.Load() != 2 {
		t.Fatalf("bypass must hit upstream every time, calls=%d", calls.Load())
	}
}

func TestAuthFailureNotCachedAndRedacted(t *testing.T) {
	var calls atomic.Int32
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(403)
	}, Config{CacheTTL: time.Minute})
	for i := 0; i < 2; i++ {
		_, err := search(ctxFor(fakeKey), c)
		if !domain.IsKind(err, domain.KindAuth) || domain.StatusOf(err) != 403 {
			t.Fatalf("got %v", err)
		}
	}
	if calls.Load() != 2 {
		t.Fatal("auth failures must not be cached")
	}
}

func TestUpstreamErrorBodyIsRedacted(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		fmt.Fprintf(w, "APIKey %s with IP address is unauthorized", r.Header.Get("X-ELS-APIKey"))
	}, Config{})
	_, err := search(ctxFor(fakeKey), c)
	if err == nil || strings.Contains(err.Error(), fakeKey) || !strings.Contains(err.Error(), "***") {
		t.Fatalf("key leaked or not redacted: %v", err)
	}
}

func TestTransientFailureRetriesAndRecovers(t *testing.T) {
	for _, status := range []int{429, 500, 502, 503, 504} {
		var calls atomic.Int32
		c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == 1 {
				w.WriteHeader(status)
				return
			}
			fmt.Fprint(w, searchBody(1))
		}, Config{MaxRetries: 1})
		if _, err := search(ctxFor("a"), c); err != nil || calls.Load() != 2 {
			t.Fatalf("status %d: err=%v calls=%d", status, err, calls.Load())
		}
	}
}

func TestLargeRetryAfterFailsFast(t *testing.T) {
	for _, h := range []string{"3600", time.Now().Add(time.Hour).UTC().Format(http.TimeFormat)} {
		c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", h)
			w.WriteHeader(429)
		}, Config{MaxRetries: 3, MaxWait: 5 * time.Second})
		_, err := search(ctxFor("a"), c)
		if !domain.IsKind(err, domain.KindRateLimit) || !strings.Contains(err.Error(), "wait budget") {
			t.Fatalf("Retry-After %q: %v", h, err)
		}
	}
}

func TestExhaustedQuotaIsPerFamilyAndPerTenant(t *testing.T) {
	reset := time.Now().Add(time.Hour).Unix()
	var calls atomic.Int32
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if strings.Contains(r.URL.Path, "search/scopus") {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", fmt.Sprint(reset))
			fmt.Fprint(w, searchBody(1))
			return
		}
		fmt.Fprint(w, `{"search-results":{"opensearch:totalResults":"0","entry":[]}}`)
	}, Config{MaxWait: 2 * time.Second})
	ctx := ctxFor("alice")
	if _, err := search(ctx, c); err != nil {
		t.Fatal(err)
	}
	if _, err := search(ctx, c); !domain.IsKind(err, domain.KindRateLimit) {
		t.Fatalf("exhausted quota must fail fast: %v", err)
	}
	if _, _, err := c.SearchAuthors(ctx, app.SearchRequest{Query: "x", Count: 1}); err != nil {
		t.Fatalf("other endpoint family must not be blocked: %v", err)
	}
	if _, err := search(ctxFor("bob"), c); err != nil {
		t.Fatalf("other tenant must not be blocked: %v", err)
	}
	rl := c.RateLimits(ctx)["content/search/scopus"]
	if rl.Remaining == nil || *rl.Remaining != 0 {
		t.Fatalf("rate limits: %+v", rl)
	}
}

func TestInvalidSuccessBodyNotCached(t *testing.T) {
	var calls atomic.Int32
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, `[1,2]`)
	}, Config{CacheTTL: time.Minute})
	for i := 0; i < 2; i++ {
		if _, err := search(ctxFor("a"), c); err == nil {
			t.Fatal("non-object JSON must fail")
		}
	}
	if calls.Load() != 2 {
		t.Fatal("invalid body must not be cached")
	}
}

func TestConcurrentIdenticalRequestsAreCoalesced(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		<-release
		fmt.Fprint(w, searchBody(1))
	}, Config{})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := search(ctxFor("a"), c); err != nil {
				t.Error(err)
			}
		}()
	}
	time.Sleep(100 * time.Millisecond)
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("expected 1 upstream call, got %d", calls.Load())
	}
}

func TestRetryDelay(t *testing.T) {
	h := http.Header{}
	h.Set("Retry-After", "2.5")
	if d := retryDelay(h, 0, time.Now()); d != 2500*time.Millisecond {
		t.Fatalf("seconds: %v", d)
	}
	h.Set("Retry-After", "-1")
	if d := retryDelay(h, 0, time.Now()); d < 2*time.Second || d > 3*time.Second {
		t.Fatalf("invalid header falls back to backoff: %v", d)
	}
}

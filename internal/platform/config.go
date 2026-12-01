// Package platform holds process-level concerns: configuration, logging and
// metrics.
package platform

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is read from the environment (12-factor). See docs/CONFIGURATION.md.
type Config struct {
	// HTTP (remote, multi-tenant) mode.
	Addr        string
	PublicURL   string // e.g. https://scopus-mcp.example.org (no trailing slash)
	Secret      []byte // tenant HMAC + default sealing key derivation
	SealingKeys []SealingKey
	// RetireDerivedKey stops accepting tokens sealed with the key derived
	// from Secret (finishes the first rotation to explicit keys).
	RetireDerivedKey bool
	HeaderAuth       bool // accept X-Scopus-Api-Key headers
	ValidateKeys     bool // check keys against Elsevier during OAuth consent
	AccessTokenTTL   time.Duration
	RefreshTokenTTL  time.Duration
	RedisURL         string
	UpstreamURL      string // Elsevier base URL; override only for testing
	MaxRequestBytes  int64
	AllowedOrigins   []string
	ShutdownTimeout  time.Duration

	// Local (stdio) mode: the single user's own key.
	APIKey    string
	InstToken string

	// Upstream behaviour.
	CacheTTL          time.Duration
	CacheMaxBytes     int
	MaxRetries        int
	MaxWait           time.Duration
	MaxInFlight       int
	MaxInFlightPerKey int
	QueueWait         time.Duration
	RatePerSecond     float64
	RateBurst         int

	LogLevel  string
	LogFormat string
}

// SealingKey is one AES-256 key of the token keyring.
type SealingKey struct {
	ID  string
	Key []byte
}

// Load reads configuration from env.
func Load(env func(string) string) (Config, error) {
	if env == nil {
		env = os.Getenv
	}
	var errs []error
	get := func(k, def string) string {
		if v := strings.TrimSpace(env(k)); v != "" {
			return v
		}
		return def
	}
	integer := func(k string, def, lo, hi int) int {
		v := get(k, strconv.Itoa(def))
		n, err := strconv.Atoi(v)
		if err != nil || n < lo || n > hi {
			errs = append(errs, fmt.Errorf("%s must be an integer in [%d, %d]", k, lo, hi))
			return def
		}
		return n
	}
	float := func(k string, def, lo, hi float64) float64 {
		v := get(k, strconv.FormatFloat(def, 'f', -1, 64))
		n, err := strconv.ParseFloat(v, 64)
		if err != nil || n < lo || n > hi {
			errs = append(errs, fmt.Errorf("%s must be a number in [%g, %g]", k, lo, hi))
			return def
		}
		return n
	}
	boolean := func(k string, def bool) bool {
		v := strings.ToLower(get(k, strconv.FormatBool(def)))
		switch v {
		case "1", "true", "on", "yes":
			return true
		case "0", "false", "off", "no":
			return false
		}
		errs = append(errs, fmt.Errorf("%s must be true or false", k))
		return def
	}
	dur := func(k string, def time.Duration) time.Duration {
		v := get(k, def.String())
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("%s must be a positive duration like 1h or 30m", k))
			return def
		}
		return d
	}

	c := Config{
		Addr:              get("SCOPUS_MCP_ADDR", ":8080"),
		PublicURL:         strings.TrimRight(get("SCOPUS_MCP_PUBLIC_URL", ""), "/"),
		HeaderAuth:        boolean("SCOPUS_MCP_HEADER_AUTH", true),
		RetireDerivedKey:  boolean("SCOPUS_MCP_RETIRE_DERIVED_KEY", false),
		ValidateKeys:      boolean("SCOPUS_MCP_VALIDATE_KEYS", true),
		AccessTokenTTL:    dur("SCOPUS_MCP_ACCESS_TOKEN_TTL", time.Hour),
		RefreshTokenTTL:   dur("SCOPUS_MCP_REFRESH_TOKEN_TTL", 30*24*time.Hour),
		RedisURL:          get("REDIS_URL", ""),
		UpstreamURL:       get("SCOPUS_MCP_UPSTREAM_URL", "https://api.elsevier.com"),
		MaxRequestBytes:   int64(integer("SCOPUS_MCP_MAX_REQUEST_KB", 256, 1, 10240)) << 10,
		ShutdownTimeout:   dur("SCOPUS_MCP_SHUTDOWN_TIMEOUT", 25*time.Second),
		APIKey:            get("SCOPUS_API_KEY", ""),
		InstToken:         get("SCOPUS_INST_TOKEN", ""),
		CacheTTL:          time.Duration(integer("SCOPUS_CACHE_TTL", 300, 0, 86400)) * time.Second,
		CacheMaxBytes:     integer("SCOPUS_MCP_CACHE_MAX_MB", 256, 1, 65536) << 20,
		MaxRetries:        integer("SCOPUS_MAX_RETRIES", 3, 0, 10),
		MaxWait:           time.Duration(float("SCOPUS_MAX_WAIT_SECONDS", 10, 0, 60) * float64(time.Second)),
		MaxInFlight:       integer("SCOPUS_MCP_MAX_INFLIGHT", 1024, 1, 1<<20),
		MaxInFlightPerKey: integer("SCOPUS_MCP_MAX_INFLIGHT_PER_KEY", 8, 1, 1024),
		QueueWait:         dur("SCOPUS_MCP_QUEUE_WAIT", 5*time.Second),
		RatePerSecond:     float("SCOPUS_MCP_RATE_PER_KEY", 5, 0.01, 1000),
		RateBurst:         integer("SCOPUS_MCP_RATE_BURST", 5, 1, 1000),
		LogLevel:          strings.ToLower(get("LOG_LEVEL", "info")),
		LogFormat:         strings.ToLower(get("LOG_FORMAT", "json")),
	}
	for _, o := range strings.Split(get("SCOPUS_MCP_ALLOWED_ORIGINS", ""), ",") {
		if o = strings.TrimSpace(o); o != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, o)
		}
	}
	if s := get("SCOPUS_MCP_SECRET", ""); s != "" {
		b, err := decodeKey(s)
		if err != nil || len(b) < 32 {
			errs = append(errs, errors.New("SCOPUS_MCP_SECRET must be base64 of at least 32 random bytes (openssl rand -base64 32)"))
		} else {
			c.Secret = b
		}
	}
	if s := get("SCOPUS_MCP_SEALING_KEYS", ""); s != "" {
		for _, part := range strings.Split(s, ",") {
			id, k, ok := strings.Cut(strings.TrimSpace(part), ":")
			b, err := decodeKey(k)
			if !ok || id == "" || len(id) > 16 || err != nil || len(b) != 32 {
				errs = append(errs, errors.New("SCOPUS_MCP_SEALING_KEYS must be 'kid:base64(32 bytes)' entries separated by commas, newest first"))
				break
			}
			c.SealingKeys = append(c.SealingKeys, SealingKey{ID: id, Key: b})
		}
	}
	return c, errors.Join(errs...)
}

// ValidateHTTP checks what remote mode needs.
func (c Config) ValidateHTTP() error {
	var errs []error
	if len(c.Secret) == 0 {
		errs = append(errs, errors.New("SCOPUS_MCP_SECRET is required in HTTP mode (openssl rand -base64 32)"))
	}
	if c.PublicURL == "" {
		errs = append(errs, errors.New("SCOPUS_MCP_PUBLIC_URL is required in HTTP mode (the https URL clients use)"))
	} else if !strings.HasPrefix(c.PublicURL, "https://") && !strings.HasPrefix(c.PublicURL, "http://localhost") &&
		!strings.HasPrefix(c.PublicURL, "http://127.0.0.1") {
		errs = append(errs, errors.New("SCOPUS_MCP_PUBLIC_URL must use https (http only for localhost)"))
	}
	if c.APIKey != "" {
		errs = append(errs, errors.New("SCOPUS_API_KEY must not be set in HTTP mode: every user brings their own key"))
	}
	return errors.Join(errs...)
}

func decodeKey(s string) ([]byte, error) {
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(strings.TrimSpace(s)); err == nil {
			return b, nil
		}
	}
	return nil, errors.New("invalid base64")
}

package domain

import (
	"fmt"
	"strings"
)

// Credentials are a user's own Elsevier credentials. The server never holds a
// default key: every request runs with the caller's key and spends the
// caller's quota.
type Credentials struct {
	APIKey    string `json:"k"`
	InstToken string `json:"i,omitempty"`
}

// Validate rejects empty or multi-line values (header injection) and absurd sizes.
func (c Credentials) Validate() error {
	if err := checkSecret("API key", c.APIKey, true); err != nil {
		return err
	}
	return checkSecret("institutional token", c.InstToken, false)
}

func checkSecret(name, v string, required bool) error {
	if v == "" {
		if required {
			return Validation("Elsevier %s is required.", name)
		}
		return nil
	}
	if len(v) > 256 || strings.ContainsAny(v, "\r\n\x00 \t") {
		return Validation("Elsevier %s must be a single-line value without spaces.", name)
	}
	return nil
}

// Normalize trims surrounding whitespace.
func (c Credentials) Normalize() Credentials {
	return Credentials{APIKey: strings.TrimSpace(c.APIKey), InstToken: strings.TrimSpace(c.InstToken)}
}

// String never reveals secrets, so accidental logging is safe.
func (c Credentials) String() string {
	return fmt.Sprintf("Credentials{APIKey:%s, InstToken:%s}", mask(c.APIKey), mask(c.InstToken))
}

// GoString keeps %#v safe too.
func (c Credentials) GoString() string { return c.String() }

func mask(v string) string {
	if v == "" {
		return "<none>"
	}
	return "***"
}

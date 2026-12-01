package platform

import (
	"strings"
	"testing"
)

func envMap(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestDefaultsAndHTTPValidation(t *testing.T) {
	c, err := Load(envMap(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != ":8080" || !c.HeaderAuth || c.MaxRetries != 3 {
		t.Fatalf("defaults: %+v", c)
	}
	if err := c.ValidateHTTP(); err == nil {
		t.Fatal("HTTP mode needs secret and public URL")
	}
	c, err = Load(envMap(map[string]string{
		"SCOPUS_MCP_SECRET":     "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=",
		"SCOPUS_MCP_PUBLIC_URL": "https://mcp.example.org/",
	}))
	if err != nil || c.ValidateHTTP() != nil || c.PublicURL != "https://mcp.example.org" {
		t.Fatalf("valid config rejected: %v %v", err, c.ValidateHTTP())
	}
}

func TestOperatorKeyForbiddenInHTTPMode(t *testing.T) {
	c, _ := Load(envMap(map[string]string{
		"SCOPUS_MCP_SECRET":     "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=",
		"SCOPUS_MCP_PUBLIC_URL": "https://mcp.example.org",
		"SCOPUS_API_KEY":        "shared",
	}))
	if err := c.ValidateHTTP(); err == nil || !strings.Contains(err.Error(), "own key") {
		t.Fatalf("a shared operator key must be refused: %v", err)
	}
}

func TestInvalidValues(t *testing.T) {
	_, err := Load(envMap(map[string]string{"SCOPUS_MAX_RETRIES": "99", "SCOPUS_MCP_SECRET": "short", "SCOPUS_MCP_SEALING_KEYS": "nokid"}))
	if err == nil || !strings.Contains(err.Error(), "SCOPUS_MAX_RETRIES") || !strings.Contains(err.Error(), "SCOPUS_MCP_SECRET") ||
		!strings.Contains(err.Error(), "SEALING_KEYS") {
		t.Fatalf("errors: %v", err)
	}
}

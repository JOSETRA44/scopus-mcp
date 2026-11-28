package elsevier

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
)

// Helpers for traversing Elsevier's loosely-typed JSON (port of _safe_get).

// at walks nested maps/lists; any missing or mistyped step yields nil.
func at(v any, keys ...any) any {
	for _, k := range keys {
		switch key := k.(type) {
		case string:
			m, ok := v.(map[string]any)
			if !ok {
				return nil
			}
			v = m[key]
		case int:
			l, ok := v.([]any)
			if !ok || key < 0 || key >= len(l) {
				return nil
			}
			v = l[key]
		}
	}
	return v
}

// str renders scalars as strings; maps, lists and nil become "".
func str(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case map[string]any, []any:
		return ""
	default:
		return fmt.Sprint(x)
	}
}

// sp returns a pointer to s, or nil for "".
func sp(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// list normalises Elsevier's "object or array" fields.
func list(v any) []any {
	switch x := v.(type) {
	case []any:
		return x
	case map[string]any:
		return []any{x}
	default:
		return nil
	}
}

// maps keeps only the object elements of list(v).
func maps(v any) []map[string]any {
	var out []map[string]any
	for _, e := range list(v) {
		if m, ok := e.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// optCount: missing metrics are unknown (nil); malformed ones are upstream errors.
func optCount(v any) (*int, error) {
	s := strings.TrimSpace(str(v))
	if v == nil || s == "" {
		if _, isStr := v.(string); v != nil && !isStr {
			// a map or list where a number was expected
			return nil, domain.MalformedUpstream("Scopus returned an invalid numeric metric.")
		}
		return nil, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		if f, ferr := strconv.ParseFloat(s, 64); ferr == nil && f >= 0 && f == float64(int(f)) {
			n := int(f)
			return &n, nil
		}
		return nil, domain.MalformedUpstream("Scopus returned an invalid numeric metric.")
	}
	return &n, nil
}

func openAccess(v any) *bool {
	t, f := true, false
	switch str(v) {
	case "1", "true":
		return &t
	case "0", "false":
		return &f
	}
	return nil
}

// text is the research helper: {"$": value} unwrapping, trimmed, nil if blank.
func text(v any) *string {
	if m, ok := v.(map[string]any); ok {
		v = m["$"]
	}
	switch v.(type) {
	case nil, map[string]any, []any:
		return nil
	}
	return sp(strings.TrimSpace(str(v)))
}

func stripPrefixID(raw string) string {
	if i := strings.LastIndex(raw, ":"); i >= 0 {
		return raw[i+1:]
	}
	return raw
}

func joinName(surname, givenOrInitials string) string {
	return strings.Trim(surname+", "+givenOrInitials, ", ")
}

func dollarValues(v any) []string {
	out := []string{}
	for _, m := range maps(v) {
		if s := str(m["$"]); s != "" {
			out = append(out, s)
		}
	}
	return out
}

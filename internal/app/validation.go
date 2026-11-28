package app

import (
	"regexp"
	"strings"

	"github.com/JOSETRA44/scopus-mcp-server/internal/domain"
)

// Offset limits used by this server. Larger harvests need cursor paging and
// an entitlement-aware strategy; these are not universal API limits.
const (
	PageMax   = 25
	OffsetMax = 5000
)

var (
	reDOI     = regexp.MustCompile(`^10\.\d{4,9}/\S+$`)
	reEID     = regexp.MustCompile(`^2-s2\.0-\d+$`)
	reNumeric = regexp.MustCompile(`^[0-9]+$`)
)

// Identifier normalises and validates an identifier of the given kind.
func Identifier(value, kind string) (string, error) {
	clean := strings.TrimSpace(value)
	prefixes := map[string]string{"scopus_id": "SCOPUS_ID:", "pubmed_id": "PMID:", "eid": "EID:", "author_id": "AUTHOR_ID:"}
	if p := prefixes[kind]; p != "" && strings.HasPrefix(strings.ToUpper(clean), p) {
		clean = strings.TrimSpace(clean[len(p):])
	}
	var ok bool
	switch kind {
	case "doi":
		for _, p := range []string{"https://doi.org/", "http://doi.org/", "doi:"} {
			if strings.HasPrefix(strings.ToLower(clean), p) {
				clean = strings.TrimSpace(clean[len(p):])
				break
			}
		}
		ok = reDOI.MatchString(clean)
	case "eid":
		ok = reEID.MatchString(clean)
	case "scopus_id", "pubmed_id", "author_id":
		ok = reNumeric.MatchString(clean) && len(clean) <= 32
	default:
		return "", domain.Validation("Unsupported identifier type.")
	}
	if !ok {
		return "", domain.Validation("Invalid %s: use a valid identifier.", kind)
	}
	return clean, nil
}

// SearchInput validates a search page request.
func SearchInput(query string, count, start int, view string) (string, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return "", domain.Validation("Search query must not be empty.")
	}
	if len(query) > 4096 {
		return "", domain.Validation("Search query is too long (max 4096 characters).")
	}
	if count < 1 || count > PageMax {
		return "", domain.Validation("count must be between 1 and 25.")
	}
	if start < 0 || start >= OffsetMax || start+count > OffsetMax {
		return "", domain.Validation("start + count must not exceed the 5000-record offset window.")
	}
	if view != "STANDARD" && view != "COMPLETE" {
		return "", domain.Validation("view must be STANDARD or COMPLETE.")
	}
	return query, nil
}

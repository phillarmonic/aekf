package index

import (
	"strings"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/stale"
)

// recordRefs returns the citation tokens a record contributes to the
// citation-overlap index: the decoded loc: paths stale.CitedPaths resolves
// (including @def|root expansion and X/A targets), plus any sym: tokens in the
// record's reference fields. Tokens are deduplicated in source order and feed
// aekf.RefOverlapsPath.
func recordRefs(doc *aekf.Document, rec aekf.Record) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	for _, p := range stale.CitedPaths(doc, rec) {
		add(p)
	}
	proj, err := doc.ProjectRecord(rec)
	if err != nil {
		return out
	}
	for _, field := range []string{"evidence", "basis", "source", "target", "location", "canonical_key"} {
		for _, tok := range splitRefTokens(proj.Fields[field]) {
			if strings.HasPrefix(tok, "sym:") {
				add(tok)
			}
		}
	}
	return out
}

// splitRefTokens splits a comma-separated reference field into trimmed tokens.
func splitRefTokens(field string) []string {
	if strings.TrimSpace(field) == "" {
		return nil
	}
	parts := strings.Split(field, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// refOverlapsAny reports whether any token overlaps any pattern.
func refOverlapsAny(refs, patterns []string) bool {
	for _, ref := range refs {
		for _, pattern := range patterns {
			if aekf.RefOverlapsPath(ref, pattern) {
				return true
			}
		}
	}
	return false
}

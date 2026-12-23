package aekf

import (
	"path"
	"strings"
)

// RefOverlapsPath reports whether a citation reference overlaps a path or
// symbol pattern. A loc: citation is compared by its decoded filesystem path;
// a sym: citation is compared by its package path (each `.` becomes a `/`); a
// bare token is compared as a path. An external reference (scheme://...)
// never overlaps.
//
// A pattern ending in "/**" matches the named directory and everything under
// it at a segment boundary, so `internal/store/**` matches
// `internal/store/foo.go` but not the sibling `internal/storex`. Any other
// pattern is a single-segment glob matched with path.Match, where `*` never
// spans `/`.
func RefOverlapsPath(ref, pattern string) bool {
	pattern = strings.TrimSpace(pattern)
	pattern = strings.TrimPrefix(pattern, "loc:")
	if pattern == "" {
		return false
	}
	cited := citationPath(ref)
	if cited == "" {
		return false
	}
	return matchCitationPattern(cited, pattern)
}

// citationPath decodes a citation token to the path a pattern is matched
// against: the loc: path, the sym: package path, or a bare path. It returns
// "" for a token that cannot overlap a path (empty or an external scheme).
func citationPath(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.Contains(ref, "://") {
		return ""
	}
	if p, _, ok := parseLocRef(ref); ok {
		return p
	}
	if sym, ok := strings.CutPrefix(ref, "sym:"); ok {
		sym, _, _ = strings.Cut(sym, "#")
		return strings.ReplaceAll(sym, ".", "/")
	}
	base, _, _ := strings.Cut(ref, "#")
	return base
}

// matchCitationPattern matches a decoded path against a pattern. A trailing
// "/**" is a recursive subtree match at a segment boundary; every other
// pattern is a single-segment glob.
func matchCitationPattern(cited, pattern string) bool {
	if pattern == "**" {
		return true
	}
	if prefix, ok := strings.CutSuffix(pattern, "/**"); ok {
		return prefix == "" || cited == prefix || strings.HasPrefix(cited, prefix+"/")
	}
	ok, err := path.Match(pattern, cited)
	return err == nil && ok
}

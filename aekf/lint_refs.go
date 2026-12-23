package aekf

import (
	"fmt"
	"regexp"
	"strings"
)

// Canonical reference fragment grammars (Section 6). Line ranges and byte
// ranges have a fixed shape; anything else after `#` is treated as a
// source-specific extension and is not flagged.
var (
	lineFragmentRe = regexp.MustCompile(`^L\d+(-L\d+)?$`)
	byteFragmentRe = regexp.MustCompile(`^bytes=\d+-\d+$`)
)

// isExternalRef reports whether a reference token is a scheme-qualified external
// reference such as loc:path, repo://..., or https://.... External references
// point outside the document and are not required to resolve to a record id.
func isExternalRef(ref string) bool {
	i := strings.IndexByte(ref, ':')
	if i <= 0 {
		return false
	}
	for j := range i {
		c := ref[j]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case j > 0 && (c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.'):
		default:
			return false
		}
	}
	return true
}

// knownIdentifiers builds the set of resolvable identifiers: record ids plus
// declared @def ids.
func knownIdentifiers(doc *Document, recordIDs map[string]int) map[string]bool {
	known := make(map[string]bool, len(recordIDs)+len(doc.Defs))
	for id := range recordIDs {
		known[id] = true
	}
	for key := range doc.Defs {
		if _, after, ok := strings.Cut(key, ":"); ok {
			known[after] = true
		}
	}
	return known
}

func (ctx *lintCtx) reportUnknownRef(add func(Severity, string, string), field, ref string) {
	if ctx.known[ref] {
		return
	}
	if ctx.journalAgent != "" {
		if parsed, ok := ParseRecordID(ref); ok && parsed.Namespaced() && parsed.Agent != ctx.journalAgent {
			add(SevInfo, "ref-cross-agent", fmt.Sprintf("%s references cross-agent id %q (resolves after merge or lint -with)", field, ref))
			return
		}
	}
	add(SevWarning, "ref", fmt.Sprintf("%s references unknown id %q", field, ref))
}

// splitRefs parses a reference field into base identifiers, dropping fragments
// (the part after `#`) and splitting comma lists.
func splitRefs(field string) []string {
	parts := strings.Split(field, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if i := strings.IndexByte(p, '#'); i >= 0 {
			p = p[:i]
		}
		out = append(out, p)
	}
	return out
}

// fragmentsOf returns the fragment portions (after `#`) of each comma-separated
// token in a reference field, skipping tokens without a fragment.
func fragmentsOf(field string) []string {
	var out []string
	for p := range strings.SplitSeq(field, ",") {
		p = strings.TrimSpace(p)
		if i := strings.IndexByte(p, '#'); i >= 0 && i+1 < len(p) {
			out = append(out, p[i+1:])
		}
	}
	return out
}

// canonicalFragmentOK reports whether a reference fragment is well formed. Line
// ranges (`Lx` or `Lx-Ly`) and byte ranges (`bytes=a-b`) must match their fixed
// grammar; `symbol=name` requires a non-empty name. Any other fragment is a
// source-specific extension and is accepted as-is.
func canonicalFragmentOK(frag string) bool {
	switch {
	case strings.HasPrefix(frag, "bytes="):
		return byteFragmentRe.MatchString(frag)
	case strings.HasPrefix(frag, "symbol="):
		return frag != "symbol="
	case len(frag) >= 2 && frag[0] == 'L' && frag[1] >= '0' && frag[1] <= '9':
		return lineFragmentRe.MatchString(frag)
	default:
		return true
	}
}

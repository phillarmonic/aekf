package journal

import (
	"strings"

	"github.com/phillarmonic/aekf/aekf"
)

func encodeRecord(r aekf.Record) string {
	parts := make([]string, 0, 1+len(r.Fields))
	parts = append(parts, escapeField(r.Type))
	for _, f := range r.Fields {
		parts = append(parts, escapeField(f))
	}
	return strings.Join(parts, "|")
}

func encodeDirective(name string, args []string) string {
	parts := make([]string, 0, 1+len(args))
	parts = append(parts, "@"+escapeField(name))
	for _, a := range args {
		parts = append(parts, escapeField(a))
	}
	return strings.Join(parts, "|")
}

func escapeField(s string) string {
	if !strings.ContainsAny(s, "\\\n|") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b.WriteString(`\\`)
		case '|':
			b.WriteString(`\|`)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func withProvenance(raw, id string) string {
	if raw == "" {
		return ""
	}
	if hasProvenance(raw) {
		return raw
	}
	return raw + "|provenance=" + escapeField(id)
}

func withoutProvenance(raw string) string {
	if raw == "" {
		return ""
	}
	parts := strings.Split(raw, "|")
	kept := make([]string, 0, len(parts))
	for _, f := range parts {
		if strings.HasPrefix(f, "provenance=") {
			continue
		}
		kept = append(kept, f)
	}
	return strings.Join(kept, "|")
}

func hasProvenance(raw string) bool {
	for f := range strings.SplitSeq(raw, "|") {
		if strings.HasPrefix(f, "provenance=") {
			return true
		}
	}
	return false
}

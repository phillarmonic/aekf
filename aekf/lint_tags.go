package aekf

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// validateTrailing checks optional fields after a record's required schema
// fields. Each trailing field is either a bare ISO-8601 UTC timestamp (the
// `at` shorthand) or a `key=value` tag. Defined tags are `at`, `topic`, `sev`,
// `prio`, `rationale`, `tokens`, `subject`, `answer`, `provenance`, and
// `stale_after`; an unknown tag warns but does not invalidate the record, which
// keeps the format forward compatible. When any `@def|topic|...` declaration
// exists, a `topic` value outside the declared set warns, mirroring the
// controlled relation-type check.
func (doc *Document) validateTrailing(r Record, schema []string, req int, ctx *lintCtx) []Issue {
	var issues []Issue
	add := func(sev Severity, code, msg string) {
		issues = append(issues, Issue{Line: r.Line, Sev: sev, Code: code, Msg: msg})
	}
	var endedAt string
	staleAfterCount := 0
	for _, f := range r.Fields[req:] {
		if key, _, ok := strings.Cut(f, "="); ok && key == "stale_after" {
			staleAfterCount++
		}
	}
	for _, f := range r.Fields[req:] {
		if !strings.Contains(f, "=") {
			// A bare trailing field is the `at` timestamp shorthand.
			if !validTimestamp(f) {
				add(SevError, "timestamp", "trailing at field is not ISO-8601 UTC")
				continue
			}
			endedAt = f
			continue
		}
		eq := strings.IndexByte(f, '=')
		key, val := f[:eq], f[eq+1:]
		switch key {
		case "at":
			if !validTimestamp(val) {
				add(SevError, "timestamp", "at tag is not ISO-8601 UTC")
			} else {
				endedAt = val
			}
		case "topic":
			if val == "" {
				add(SevError, "tag", "topic tag must not be empty")
			} else if ctx.topicsDeclared && !ctx.topics[val] {
				add(SevWarning, "topic", fmt.Sprintf("undeclared topic %q (declare it with @def|topic|%s|...)", val, val))
			}
		case "sev":
			if !severityEnum[val] {
				add(SevError, "severity", fmt.Sprintf("invalid severity %q", val))
			}
			if r.Type != "O" && r.Type != "H" && r.Type != "C" {
				add(SevWarning, "severity", "sev tag is only meaningful on O, H, C")
			}
		case "prio":
			if !validPriority(val) {
				add(SevError, "priority", fmt.Sprintf("invalid priority %q; expected a positive integer", val))
			}
			if r.Type != "D" && r.Type != "N" {
				add(SevWarning, "priority", "prio tag is only meaningful on D, N")
			}
		case "tokens":
			if !validTokens(val) {
				add(SevError, "tokens", fmt.Sprintf("invalid tokens %q; expected a non-negative integer", val))
			}
		case "rationale":
			if val == "" {
				add(SevError, "tag", "rationale tag must not be empty")
			}
		case "subject":
			if val == "" {
				add(SevError, "subject", "subject tag must not be empty")
			} else if len(ctx.subjects) == 0 {
				add(SevWarning, "subject", "subject tag used but no @subject is declared")
			} else if _, ok := ctx.subjects[val]; !ok {
				add(SevWarning, "subject", fmt.Sprintf("subject tag references undeclared subject %q", val))
			}
		case "answer":
			if r.Type != "Q" {
				add(SevWarning, "tag", "answer tag is only meaningful on Q")
			}
			for _, ref := range splitRefs(val) {
				if ref == "" || isExternalRef(ref) {
					continue
				}
				ctx.reportUnknownRef(add, "answer", ref)
			}
		case "provenance":
			if val == "" {
				add(SevError, "tag", "provenance tag must not be empty")
			} else if !ctx.snapshot {
				add(SevWarning, "provenance", "provenance tag is only meaningful on @snapshot documents")
			}
		case "stale_after":
			if !validTimestamp(val) {
				add(SevWarning, "expiry", fmt.Sprintf("stale_after %q is not ISO-8601 UTC; freshness is unresolved and the record is treated as stale", val))
			}
			if r.Type != "O" && r.Type != "H" && r.Type != "C" && r.Type != "D" {
				add(SevWarning, "expiry", "stale_after tag is only meaningful on O, H, C, D")
			}
		default:
			if !trailingTagKeys[key] {
				add(SevWarning, "tag", fmt.Sprintf("unknown trailing tag %q", key))
			}
		}
	}
	if staleAfterCount > 1 {
		add(SevWarning, "expiry", "repeated stale_after tag; freshness is unresolved and the record is treated as stale")
	}
	if r.Type == "E" && endedAt != "" {
		if idx := fieldIndex(schema, "started_at"); idx >= 0 && idx < len(r.Fields) {
			if t0, ok0 := parseTS(r.Fields[idx]); ok0 {
				if t1, ok1 := parseTS(endedAt); ok1 && t1.Before(t0) {
					add(SevWarning, "timestamp", "exploration ended_at is before started_at")
				}
			}
		}
	}
	return issues
}

// validPriority reports whether a prio tag value is a positive integer.
func validPriority(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 1
}

// validTokens reports whether a tokens tag value is a non-negative integer, the
// production-cost accounting form defined in Section 5.1.
func validTokens(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 0
}

// parseTS parses the AEKF basic timestamp form YYYYMMDDTHHMMSSZ or RFC3339,
// both required to be UTC (trailing Z).
func parseTS(s string) (time.Time, bool) {
	if t, err := time.Parse("20060102T150405Z", s); err == nil {
		return t, true
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	return time.Time{}, false
}

// validTimestamp accepts the AEKF basic form YYYYMMDDTHHMMSSZ as well as
// RFC3339, both required to be UTC (trailing Z).
func validTimestamp(s string) bool {
	if s == "" || !strings.HasSuffix(s, "Z") {
		return false
	}
	_, ok := parseTS(s)
	return ok
}

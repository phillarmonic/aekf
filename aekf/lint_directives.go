package aekf

import (
	"strings"
)

// checkHeader verifies the first meaningful directive is the @aekf version
// header. The value is validated separately so a missing header and an
// unsupported version report distinct codes.
func (doc *Document) checkHeader() []Issue {
	if len(doc.Directives) == 0 || doc.Directives[0].Name != "aekf" {
		firstLine := 1
		if len(doc.Directives) > 0 {
			firstLine = doc.Directives[0].Line
		} else if len(doc.Records) > 0 {
			firstLine = doc.Records[0].Line
		}
		return []Issue{{Line: firstLine, Sev: SevError, Code: "header", Msg: "first non-comment line must be @aekf|" + Version}}
	}
	return nil
}

func (doc *Document) validateDirectives() []Issue {
	var issues []Issue
	add := func(line int, sev Severity, code, msg string) {
		issues = append(issues, Issue{Line: line, Sev: sev, Code: code, Msg: msg})
	}

	// Directive-level checks.
	for _, d := range doc.Directives {
		switch d.Name {
		case "aekf":
			if len(d.Args) != 1 || !SupportedVersion(d.Args[0]) {
				add(d.Line, SevError, "version", "unsupported AEKF version; expected @aekf|"+Version+" (or @aekf|"+LegacyVersion+")")
			}
		case "def":
			switch {
			case len(d.Args) >= 1 && d.Args[0] == "topics":
				// Batch topic declaration: @def|topics|name1,name2,...
				if len(d.Args) != 2 || strings.TrimSpace(d.Args[1]) == "" {
					add(d.Line, SevError, "directive", "@def|topics requires a comma-separated topic list")
				} else {
					for name := range strings.SplitSeq(d.Args[1], ",") {
						if strings.TrimSpace(name) == "" {
							add(d.Line, SevError, "directive", "@def|topics has an empty topic name")
						}
					}
				}
			case len(d.Args) != 3:
				add(d.Line, SevError, "directive", "@def requires namespace|id|value")
			case d.Args[0] == "root" && strings.TrimSpace(d.Args[2]) == "":
				// A path root abbreviates a loc: prefix, so an empty value would expand to nothing and silently drop the prefix.
				add(d.Line, SevError, "directive", "@def|root requires a non-empty path value")
			}
		case "schema":
			if len(d.Args) < 2 {
				add(d.Line, SevError, "directive", "@schema requires TYPE and at least one field")
			}
		case "snapshot":
			if len(d.Args) != 3 {
				add(d.Line, SevError, "directive", "@snapshot requires source_id|created_at|through")
			} else if !validTimestamp(d.Args[1]) {
				add(d.Line, SevWarning, "timestamp", "@snapshot created_at is not ISO-8601 UTC")
			}
		case "subject":
			if len(d.Args) != 3 {
				add(d.Line, SevError, "directive", "@subject requires id|version|uri")
			}
		case "fingerprint", "fingerprints", "journal", "merge", "retired":
			// Argument and journal/merge/retired rules: checkMemoryDirectives
			// and checkRetired below.
		default:
			add(d.Line, SevWarning, "directive", "unknown directive @"+d.Name)
		}
	}
	return issues
}

// declaredTopics returns the set of topic names declared via @def|topic|name|...
// and whether any were declared. When at least one topic is declared the
// document opts in to a controlled vocabulary and undeclared topics warn.
func (doc *Document) declaredTopics() (map[string]bool, bool) {
	topics := map[string]bool{}
	for key := range doc.Defs {
		if name, ok := strings.CutPrefix(key, "topic:"); ok {
			topics[name] = true
		}
	}
	return topics, len(topics) > 0
}

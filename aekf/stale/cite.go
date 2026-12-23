package stale

import (
	"strings"

	"github.com/phillarmonic/aekf/aekf"
)

type subjectInfo struct {
	ID      string
	Version string
	URI     string
	Line    int
}

func subjects(doc *aekf.Document) []subjectInfo {
	var out []subjectInfo
	seen := map[string]bool{}
	for _, d := range doc.Directives {
		if d.Name != "subject" || len(d.Args) < 1 || d.Args[0] == "" {
			continue
		}
		id := d.Args[0]
		if seen[id] {
			continue
		}
		seen[id] = true
		info := subjectInfo{ID: id, Line: d.Line}
		if len(d.Args) > 1 {
			info.Version = d.Args[1]
		}
		if len(d.Args) > 2 {
			info.URI = d.Args[2]
		}
		out = append(out, info)
	}
	return out
}

func defaultSubjectID(subs []subjectInfo) string {
	if len(subs) == 1 {
		return subs[0].ID
	}
	return ""
}

func recordSubject(doc *aekf.Document, r aekf.Record, fallback string) string {
	proj, err := doc.ProjectRecord(r)
	if err != nil {
		return fallback
	}
	if id := proj.Metadata["subject"]; id != "" {
		return id
	}
	return fallback
}

// CitedPaths returns the filesystem paths a record names, after loc: stripping,
// fragment removal, and @def|root expansion. Terse actions and inherited
// observation locations are already canonical on Document.Records after Parse.
func CitedPaths(doc *aekf.Document, r aekf.Record) []string {
	byID := make(map[string]aekf.Record, len(doc.Records))
	for _, rec := range doc.Records {
		if id := rec.ID(); id != "" {
			byID[id] = rec
		}
	}
	return citedPaths(doc, r, byID)
}

func citedPaths(doc *aekf.Document, r aekf.Record, byID map[string]aekf.Record) []string {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if i := strings.IndexByte(p, '#'); i >= 0 {
			p = p[:i]
		}
		p = strings.TrimPrefix(p, "loc:")
		p = doc.ExpandPath(p)
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}

	proj, err := doc.ProjectRecord(r)
	if err != nil {
		return nil
	}

	switch r.Type {
	case "A":
		if t := proj.Fields["target"]; t != "" && looksLikeFilePath(t) && !hasScheme(t) {
			add(t)
		}
	case "F":
		addLocation(proj.Fields["location"], add)
	case "X":
		addLocation(proj.Fields["canonical_key"], add)
		if n := proj.Fields["name"]; looksLikeFilePath(n) && !hasScheme(n) {
			add(n)
		}
	}

	for _, field := range []string{"evidence", "basis", "target", "source"} {
		val := proj.Fields[field]
		if val == "" {
			continue
		}
		for _, tok := range splitRefs(val) {
			if path, ok := locPath(tok); ok {
				add(path)
				continue
			}
			base := stripFragment(tok)
			if rec, ok := byID[base]; ok {
				rp, err := doc.ProjectRecord(rec)
				if err != nil {
					continue
				}
				switch rec.Type {
				case "F":
					addLocation(rp.Fields["location"], add)
				case "X":
					addLocation(rp.Fields["canonical_key"], add)
					if n := rp.Fields["name"]; looksLikeFilePath(n) && !hasScheme(n) {
						add(n)
					}
				case "A":
					if t := rp.Fields["target"]; t != "" && looksLikeFilePath(t) && !hasScheme(t) {
						add(t)
					}
				}
			}
		}
	}
	return out
}

func addLocation(loc string, add func(string)) {
	if path, ok := locPath(loc); ok {
		add(path)
		return
	}
	if looksLikeFilePath(loc) && !hasScheme(loc) {
		add(loc)
	}
}

func locPath(tok string) (string, bool) {
	if !strings.HasPrefix(tok, "loc:") {
		return "", false
	}
	p := strings.TrimPrefix(tok, "loc:")
	if i := strings.IndexByte(p, '#'); i >= 0 {
		p = p[:i]
	}
	return p, p != ""
}

func stripFragment(tok string) string {
	if before, _, ok := strings.Cut(tok, "#"); ok {
		return before
	}
	return tok
}

func splitRefs(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func looksLikeFilePath(s string) bool {
	if s == "" || strings.Contains(s, "://") {
		return false
	}
	if strings.HasPrefix(s, "loc:") || strings.HasPrefix(s, "sym:") {
		return true
	}
	return strings.Contains(s, "/") || strings.Contains(s, ".")
}

func hasScheme(s string) bool {
	i := strings.IndexByte(s, ':')
	if i <= 0 {
		return false
	}
	if strings.HasPrefix(s, "loc:") {
		return false
	}
	return true
}

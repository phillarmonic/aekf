package aekf

import (
	"fmt"
	"slices"
	"strings"
)

// checkMemoryDirectives validates @fingerprint, @journal, and @merge argument
// shape plus journal/merge exclusivity. It returns the journal agent id (empty
// when the document is not a journal) and whether any @snapshot is present.
func (doc *Document) checkMemoryDirectives() (journalAgent string, snapshot bool, issues []Issue) {
	add := func(line int, sev Severity, code, msg string) {
		issues = append(issues, Issue{Line: line, Sev: sev, Code: code, Msg: msg})
	}

	var journalLine int
	var mergeLine int
	seenTriple := map[string]int{}

	for _, d := range doc.Directives {
		switch d.Name {
		case "snapshot":
			snapshot = true
		case "journal":
			if len(d.Args) != 1 || strings.TrimSpace(d.Args[0]) == "" {
				add(d.Line, SevError, "directive", "@journal requires agent_id")
				continue
			}
			if journalAgent != "" {
				add(d.Line, SevError, "journal", fmt.Sprintf("duplicate @journal (first at line %d)", journalLine))
				continue
			}
			journalAgent = d.Args[0]
			journalLine = d.Line
			if _, ok := doc.Defs["agent:"+journalAgent]; !ok {
				add(d.Line, SevError, "journal", fmt.Sprintf("@journal agent %q is not a declared @def|agent", journalAgent))
			}
		case "merge":
			if len(d.Args) != 2 {
				add(d.Line, SevError, "directive", "@merge requires created_at|agent_id,agent_id,...")
				continue
			}
			if mergeLine != 0 {
				add(d.Line, SevError, "directive", fmt.Sprintf("duplicate @merge (first at line %d)", mergeLine))
			}
			mergeLine = d.Line
			if !validTimestamp(d.Args[0]) {
				add(d.Line, SevWarning, "timestamp", "@merge created_at is not ISO-8601 UTC")
			}
			agents := splitComma(d.Args[1])
			if len(agents) == 0 {
				add(d.Line, SevError, "directive", "@merge requires at least one agent id")
				continue
			}
			seen := map[string]bool{}
			sorted := true
			for i, a := range agents {
				if a == "" {
					add(d.Line, SevError, "directive", "@merge has an empty agent id")
					continue
				}
				if seen[a] {
					add(d.Line, SevError, "directive", fmt.Sprintf("@merge lists duplicate agent %q", a))
				}
				seen[a] = true
				if i > 0 && a < agents[i-1] {
					sorted = false
				}
			}
			if !sorted {
				add(d.Line, SevError, "directive", "@merge agent list must be sorted lexicographically")
			}
		case "fingerprint":
			if len(d.Args) != 3 {
				add(d.Line, SevError, "directive", "@fingerprint requires subject_id|path|sha256")
				continue
			}
			doc.lintFingerprintEntry(d.Line, d.Args[0], d.Args[1], d.Args[2], seenTriple, add)
		case "fingerprints":
			if len(d.Args) != 2 || strings.TrimSpace(d.Args[1]) == "" {
				add(d.Line, SevError, "directive", "@fingerprints requires subject_id|path=sha256,...")
				continue
			}
			malformed := false
			var entries [][2]string
			for _, ent := range splitComma(d.Args[1]) {
				path, digest, ok := strings.Cut(ent, "=")
				if !ok || strings.TrimSpace(path) == "" || strings.TrimSpace(digest) == "" {
					malformed = true
					continue
				}
				entries = append(entries, [2]string{path, digest})
			}
			if malformed || len(entries) == 0 {
				add(d.Line, SevError, "fingerprint", "@fingerprints entry must be path=sha256")
			}
			for _, e := range entries {
				doc.lintFingerprintEntry(d.Line, d.Args[0], e[0], e[1], seenTriple, add)
			}
		}
	}

	if journalAgent != "" && mergeLine != 0 {
		add(mergeLine, SevError, "journal", "@merge output must not include @journal")
	}
	return journalAgent, snapshot, issues
}

// checkRetired validates the @retired directive: it is valid only in a
// snapshot document, appears at most once, sits among the header directives,
// lists well-formed ids, and names no retained data record. It returns the set
// of retired ids so the caller can resolve cites to them (Section 8.1).
func (doc *Document) checkRetired(snapshot bool, records map[string]int) (map[string]bool, []Issue) {
	var issues []Issue
	add := func(line int, sev Severity, code, msg string) {
		issues = append(issues, Issue{Line: line, Sev: sev, Code: code, Msg: msg})
	}
	retired := map[string]bool{}
	firstRecordLine := 0
	if len(doc.Records) > 0 {
		firstRecordLine = doc.Records[0].Line
	}
	seenLine := 0
	for _, d := range doc.Directives {
		if d.Name != "retired" {
			continue
		}
		if seenLine != 0 {
			add(d.Line, SevError, "retired", fmt.Sprintf("duplicate @retired (first at line %d)", seenLine))
			continue
		}
		seenLine = d.Line
		if !snapshot {
			add(d.Line, SevError, "retired", "@retired requires a @snapshot document")
		}
		if firstRecordLine != 0 && d.Line > firstRecordLine {
			add(d.Line, SevError, "retired", "@retired must appear among the header directives")
		}
		if len(d.Args) != 1 || strings.TrimSpace(d.Args[0]) == "" {
			add(d.Line, SevError, "directive", "@retired requires a non-empty id,id,... list")
			continue
		}
		for _, id := range splitComma(d.Args[0]) {
			if id == "" {
				add(d.Line, SevError, "retired", "@retired has an empty id")
				continue
			}
			if _, ok := ParseRecordID(id); !ok {
				add(d.Line, SevError, "retired", fmt.Sprintf("@retired names malformed id %q", id))
				continue
			}
			if _, retained := records[id]; retained {
				add(d.Line, SevError, "retired", fmt.Sprintf("@retired id %q is also a retained record", id))
			}
			retired[id] = true
		}
	}
	return retired, issues
}

func (doc *Document) lintFingerprintEntry(line int, subj, path, digest string, seenTriple map[string]int, add func(int, Severity, string, string)) {
	if subj == "" {
		add(line, SevError, "fingerprint", "fingerprint subject_id must not be empty")
	} else {
		declLine := 0
		for _, s := range doc.Directives {
			if s.Name == "subject" && len(s.Args) > 0 && s.Args[0] == subj {
				declLine = s.Line
				break
			}
		}
		if declLine == 0 {
			add(line, SevError, "fingerprint", fmt.Sprintf("fingerprint subject %q is not a declared @subject", subj))
		} else if declLine >= line {
			add(line, SevError, "fingerprint", fmt.Sprintf("fingerprint subject %q must be declared earlier (line %d)", subj, declLine))
		}
	}
	if !validFingerprintPath(path) {
		add(line, SevError, "fingerprint", fmt.Sprintf("invalid fingerprint path %q", path))
	}
	if !validSHA256Digest(digest) {
		add(line, SevError, "fingerprint", fmt.Sprintf("fingerprint digest %q is not SHA-256 hex", digest))
	}
	key := subj + "\x00" + path + "\x00" + normalizeDigest(digest)
	if prev, dup := seenTriple[key]; dup {
		add(line, SevWarning, "fingerprint", fmt.Sprintf("redundant fingerprint (same subject, path, digest as line %d)", prev))
	} else {
		seenTriple[key] = line
	}
}

// checkFingerprintCoverage warns (single-writer) or errors (journal) when a
// cited filesystem path has no @fingerprint for the record's subject.
func (doc *Document) checkFingerprintCoverage(ctx *lintCtx) []Issue {
	latest := map[string]string{} // subject\x00path -> digest
	for _, fp := range doc.Fingerprints {
		if fp.SubjectID == "" || fp.Path == "" {
			continue
		}
		latest[fp.SubjectID+"\x00"+fp.Path] = fp.SHA256
	}

	var issues []Issue
	add := func(line int, code, msg string) {
		sev := SevWarning
		if ctx.journalAgent != "" {
			sev = SevError
		}
		issues = append(issues, Issue{Line: line, Sev: sev, Code: code, Msg: msg})
	}

	defaultSubject := ""
	if len(ctx.subjects) == 1 {
		for id := range ctx.subjects {
			defaultSubject = id
		}
	}

	for _, r := range doc.Records {
		subj := doc.trailingTags(r)["subject"]
		if subj == "" {
			subj = defaultSubject
		}
		if subj == "" {
			continue
		}
		for _, path := range doc.citedPaths(r) {
			if _, ok := latest[subj+"\x00"+path]; !ok {
				add(r.Line, "fingerprint", fmt.Sprintf("cited path %q has no @fingerprint for subject %q", path, subj))
			}
		}
	}
	return issues
}

func (doc *Document) citedPaths(r Record) []string {
	schema, ok := doc.schemaFor(r.Type)
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	addPath := func(p string) {
		p = strings.TrimSpace(p)
		if i := strings.IndexByte(p, '#'); i >= 0 {
			p = p[:i]
		}
		p = doc.ExpandPath(p)
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}

	if r.Type == "A" {
		if idx := fieldIndex(schema, "target"); idx >= 0 && idx < len(r.Fields) {
			t := r.Fields[idx]
			if t != "" && !isExternalRef(t) && looksLikeFilePath(t) {
				addPath(t)
			}
		}
	}

	scan := func(field string) {
		for tok := range strings.SplitSeq(field, ",") {
			tok = strings.TrimSpace(tok)
			path, _, isLoc := parseLocRef(tok)
			if isLoc {
				addPath(path)
			}
		}
	}
	for _, fname := range referenceFields[r.Type] {
		idx := fieldIndex(schema, fname)
		if idx >= 0 && idx < len(r.Fields) {
			scan(r.Fields[idx])
		}
	}
	if r.Type == "F" {
		if idx := fieldIndex(schema, "location"); idx >= 0 && idx < len(r.Fields) {
			loc := r.Fields[idx]
			if strings.HasPrefix(loc, "loc:") {
				path, _, _ := parseLocRef(loc)
				addPath(path)
			} else if looksLikeFilePath(loc) && !isExternalRef(loc) {
				addPath(loc)
			}
		}
	}
	if r.Type == "X" {
		if idx := fieldIndex(schema, "canonical_key"); idx >= 0 && idx < len(r.Fields) {
			key := r.Fields[idx]
			if strings.HasPrefix(key, "loc:") {
				path, _, _ := parseLocRef(key)
				addPath(path)
			}
		}
	}
	return out
}

func looksLikeFilePath(s string) bool {
	if s == "" || strings.Contains(s, "://") {
		return false
	}
	return strings.Contains(s, "/") || strings.Contains(s, ".")
}

func validFingerprintPath(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	if slices.Contains(strings.Split(p, "/"), "..") {
		return false
	}
	return true
}

func validSHA256Digest(s string) bool {
	hex := normalizeDigest(s)
	if len(hex) != 64 {
		return false
	}
	for i := 0; i < len(hex); i++ {
		c := hex[i]
		if c >= '0' && c <= '9' || c >= 'a' && c <= 'f' {
			continue
		}
		return false
	}
	return true
}

func normalizeDigest(s string) string {
	return strings.TrimPrefix(strings.ToLower(s), "sha256:")
}

func splitComma(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = strings.TrimSpace(p)
	}
	return out
}

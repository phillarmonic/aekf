package aekf

import (
	"sort"
	"strconv"
	"strings"
)

// trailingTags returns the projected trailing metadata for report builders.
// Projection is the single structural parser for both public consumers and
// internal reports; Lint remains responsible for deciding whether values are
// semantically valid.
func (doc *Document) trailingTags(r Record) map[string]string {
	projection, err := doc.ProjectRecord(r)
	if err != nil {
		return nil
	}
	return projection.Metadata
}

// severityRank orders severities from most to least urgent. Unknown or empty
// severities sort last.
func severityRank(sev string) int {
	switch sev {
	case "critical":
		return 0
	case "high":
		return 1
	case "warn":
		return 2
	case "info":
		return 3
	default:
		return 4
	}
}

// Risk is a single hypothesis-shaped risk: an H record together with its impact
// (sev), certainty (confidence), status, and grouping topic.
type Risk struct {
	ID         string `json:"id"`
	Text       string `json:"text"`
	Severity   string `json:"severity"`
	Confidence string `json:"confidence"`
	Status     string `json:"status"`
	Topic      string `json:"topic"`
	Line       int    `json:"line"`
}

// NextAction is an N record together with its urgency (prio), status, and topic.
type NextAction struct {
	ID       string `json:"id"`
	Text     string `json:"text"`
	Status   string `json:"status"`
	Topic    string `json:"topic"`
	Line     int    `json:"line"`
	Priority int    `json:"priority"`
}

// OpenQuestion is a Q record still awaiting an answer.
type OpenQuestion struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Topic string `json:"topic"`
	Line  int    `json:"line"`
}

// RiskRegister is the canonical, deterministically extractable view of a
// document's risk surface: the H + sev risks, the N next actions, and the open
// Q questions. This encodes the H/sev/N convention as structured output so
// consumers do not each reinvent the extraction.
type RiskRegister struct {
	Risks     []Risk         `json:"risks"`
	Actions   []NextAction   `json:"actions"`
	Questions []OpenQuestion `json:"questions"`
}

// Empty reports whether the register holds nothing.
func (rr RiskRegister) Empty() bool {
	return len(rr.Risks) == 0 && len(rr.Actions) == 0 && len(rr.Questions) == 0
}

// RiskRegister extracts the risk register from a parsed document. Risks are H
// records ordered by severity then source line; actions are N records ordered by
// priority (1 most urgent, unset last) then line; questions are open Q records
// in source order.
func (doc *Document) RiskRegister() RiskRegister {
	var reg RiskRegister
	for _, r := range doc.Records {
		switch r.Type {
		case "H":
			tags := doc.trailingTags(r)
			reg.Risks = append(reg.Risks, Risk{
				ID:         r.ID(),
				Line:       r.Line,
				Text:       fieldValue(doc, r, "text"),
				Severity:   tags["sev"],
				Confidence: fieldValue(doc, r, "confidence"),
				Status:     fieldValue(doc, r, "status"),
				Topic:      tags["topic"],
			})
		case "N":
			tags := doc.trailingTags(r)
			prio := 0
			if p, err := strconv.Atoi(tags["prio"]); err == nil {
				prio = p
			}
			reg.Actions = append(reg.Actions, NextAction{
				ID:       r.ID(),
				Line:     r.Line,
				Text:     fieldValue(doc, r, "text"),
				Priority: prio,
				Status:   fieldValue(doc, r, "status"),
				Topic:    tags["topic"],
			})
		case "Q":
			if fieldValue(doc, r, "status") != "open" {
				continue
			}
			reg.Questions = append(reg.Questions, OpenQuestion{
				ID:    r.ID(),
				Line:  r.Line,
				Text:  fieldValue(doc, r, "text"),
				Topic: doc.trailingTags(r)["topic"],
			})
		}
	}

	sort.SliceStable(reg.Risks, func(i, j int) bool {
		ri, rj := severityRank(reg.Risks[i].Severity), severityRank(reg.Risks[j].Severity)
		if ri != rj {
			return ri < rj
		}
		return reg.Risks[i].Line < reg.Risks[j].Line
	})
	sort.SliceStable(reg.Actions, func(i, j int) bool {
		pi, pj := actionPrio(reg.Actions[i].Priority), actionPrio(reg.Actions[j].Priority)
		if pi != pj {
			return pi < pj
		}
		return reg.Actions[i].Line < reg.Actions[j].Line
	})
	return reg
}

// SubjectStat summarizes one declared @subject and the records attributed to it
// through the subject= trailing tag.
type SubjectStat struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	URI     string `json:"uri"`
	Line    int    `json:"line"`
	Records int    `json:"records"`
}

// SubjectBreakdown groups a document by declared subject. It reports how many
// records each subject carries, how many records are left unattributed, and any
// subject= tags that reference a subject that was never declared. It makes a
// multi-subject port-comparison document navigable per subject.
type SubjectBreakdown struct {
	Undeclared   map[string]int `json:"undeclared,omitempty"`
	Subjects     []SubjectStat  `json:"subjects"`
	Unattributed int            `json:"unattributed"`
}

// Empty reports whether the document declares no subjects and attributes nothing.
func (bd SubjectBreakdown) Empty() bool {
	return len(bd.Subjects) == 0 && len(bd.Undeclared) == 0
}

// SubjectBreakdown extracts the per-subject view of a document. Subjects appear
// in declaration order. Only typed data records count toward attribution. A
// record with an explicit subject= tag counts toward that subject; a value that
// matches no @subject directive is collected under Undeclared (lint flags these
// too). A record with no subject= tag defaults to the sole subject when exactly
// one is declared, and is otherwise counted as unattributed.
func (doc *Document) SubjectBreakdown() SubjectBreakdown {
	var bd SubjectBreakdown
	index := map[string]int{}
	for _, d := range doc.Directives {
		if d.Name != "subject" || len(d.Args) < 1 || d.Args[0] == "" {
			continue
		}
		id := d.Args[0]
		if _, seen := index[id]; seen {
			continue
		}
		stat := SubjectStat{ID: id, Line: d.Line}
		if len(d.Args) > 1 {
			stat.Version = d.Args[1]
		}
		if len(d.Args) > 2 {
			stat.URI = d.Args[2]
		}
		index[id] = len(bd.Subjects)
		bd.Subjects = append(bd.Subjects, stat)
	}
	for _, r := range doc.Records {
		if _, ok := doc.schemaFor(r.Type); !ok {
			continue
		}
		subj := doc.trailingTags(r)["subject"]
		if subj == "" {
			// With exactly one declared subject, attribution defaults to it and
			// the subject= tag may be omitted (see the @subject spec section).
			if len(bd.Subjects) == 1 {
				bd.Subjects[0].Records++
				continue
			}
			bd.Unattributed++
			continue
		}
		if pos, ok := index[subj]; ok {
			bd.Subjects[pos].Records++
			continue
		}
		if bd.Undeclared == nil {
			bd.Undeclared = map[string]int{}
		}
		bd.Undeclared[subj]++
	}
	return bd
}

// actionPrio maps an unset priority (0) to the end of the ordering so explicit
// priorities always sort ahead of unranked actions.
func actionPrio(p int) int {
	if p <= 0 {
		return 1 << 30
	}
	return p
}

// fieldValue returns a record's named schema field, or "" when the schema or
// field is unknown.
func fieldValue(doc *Document, r Record, name string) string {
	schema, ok := doc.schemaFor(r.Type)
	if !ok {
		return ""
	}
	idx := fieldIndex(schema, name)
	if idx < 0 || idx >= len(r.Fields) {
		return ""
	}
	return r.Fields[idx]
}

// multiSubject reports whether the document declares two or more distinct
// @subject directives. Promotion hints only split by subject in that case; a
// document with zero or one declared subject stays a single group so its output
// is unchanged.
func (doc *Document) multiSubject() bool {
	seen := map[string]bool{}
	for _, d := range doc.Directives {
		if d.Name != "subject" || len(d.Args) < 1 || d.Args[0] == "" {
			continue
		}
		seen[d.Args[0]] = true
		if len(seen) >= 2 {
			return true
		}
	}
	return false
}

// hintSubject returns the subject key used to group a record's promotion hints.
// With fewer than two declared subjects every record shares the empty key, so
// single-subject documents behave exactly as before. With two or more subjects
// the key is the record's subject= tag; a record without the tag groups under
// the empty key, keeping unattributed citations separate from any subject.
func (doc *Document) hintSubject(r Record, multi bool) string {
	if !multi {
		return ""
	}
	return doc.trailingTags(r)["subject"]
}

// LocHint suggests promoting a source path that is cited repeatedly through the
// lightweight `loc:` scheme into a single `X` entity that records can reference
// by fragment (for example `x1#L24-L44`). Promotion stores the path once instead
// of on every citation. In a multi-subject document the hint is scoped to the
// subject the citations belong to, so a repo-relative path shared by two
// subjects (for example `README.md`) yields one hint per subject.
type LocHint struct {
	Subject   string   `json:"subject,omitempty"`
	Path      string   `json:"path"`
	Lines     []int    `json:"lines"`
	Fragments []string `json:"fragments"`
	Count     int      `json:"count"`
}

// DefaultLocHintThreshold is the citation count at or above which a path is
// worth promoting from repeated `loc:` refs to an `X` entity plus fragments.
const DefaultLocHintThreshold = 3

// LocHints scans every field of every record for `loc:` citations and reports
// the paths cited at least `threshold` times, so a writer (or a tool) can
// promote them to an `X` entity. A threshold below 2 is treated as 2, since a
// single citation never benefits from promotion. Results are ordered by
// descending citation count, then by path.
func (doc *Document) LocHints(threshold int) []LocHint {
	if threshold < 2 {
		threshold = 2
	}
	multi := doc.multiSubject()
	type acc struct {
		subject   string
		path      string
		lines     []int
		fragments []string
		count     int
	}
	byKey := map[string]*acc{}
	var order []string
	for _, r := range doc.Records {
		subject := doc.hintSubject(r, multi)
		inheritedEv := r.Type == "O" && hasInheritedLocation(r)
		for fi, f := range r.Fields {
			// An observation with an inherited location writes a bare `#fragment`
			// in the source; the full loc: path is materialized only in memory.
			// Counting it as a citation would double-count a path that is free in
			// the source and would wrongly recommend promoting it to an X entity,
			// which would defeat the inherited-location compression it already uses.
			if inheritedEv && fi == evidenceFieldIndex {
				continue
			}
			for tok := range strings.SplitSeq(f, ",") {
				tok = strings.TrimSpace(tok)
				path, frag, ok := parseLocRef(tok)
				if !ok {
					continue
				}
				path = doc.ExpandPath(path)
				key := subject + "\x00" + path
				a := byKey[key]
				if a == nil {
					a = &acc{subject: subject, path: path}
					byKey[key] = a
					order = append(order, key)
				}
				a.count++
				a.lines = append(a.lines, r.Line)
				if frag != "" {
					a.fragments = append(a.fragments, frag)
				}
			}
		}
	}

	var hints []LocHint
	for _, key := range order {
		a := byKey[key]
		if a.count < threshold {
			continue
		}
		hints = append(hints, LocHint{
			Subject:   a.subject,
			Path:      a.path,
			Count:     a.count,
			Lines:     a.lines,
			Fragments: a.fragments,
		})
	}
	sort.SliceStable(hints, func(i, j int) bool {
		if hints[i].Count != hints[j].Count {
			return hints[i].Count > hints[j].Count
		}
		if hints[i].Subject != hints[j].Subject {
			return hints[i].Subject < hints[j].Subject
		}
		return hints[i].Path < hints[j].Path
	})
	return hints
}

// parseLocRef splits a `loc:path#fragment` token into its path and fragment.
// The second result is the fragment without the leading `#`; the third reports
// whether the token was a loc: reference at all.
func parseLocRef(tok string) (path, fragment string, ok bool) {
	rest, ok := strings.CutPrefix(tok, "loc:")
	if !ok || rest == "" {
		return "", "", false
	}
	if before, after, ok := strings.Cut(rest, "#"); ok {
		return before, after, true
	}
	return rest, "", true
}

// PathRoots returns the path-root abbreviations declared with
// `@def|root|id|value`. Each maps a short root id (for example `srv`) to the
// path prefix it stands for (for example `apps/server/src`), letting a `loc:`
// reference write `loc:srv/orchestration/Engine.ts` instead of repeating the
// full prefix on every citation.
func (doc *Document) PathRoots() map[string]string {
	var roots map[string]string
	for key, val := range doc.Defs {
		id, ok := strings.CutPrefix(key, "root:")
		if !ok || id == "" || val == "" {
			continue
		}
		if roots == nil {
			roots = map[string]string{}
		}
		roots[id] = val
	}
	return roots
}

// ExpandPath resolves a path whose first `/`-separated segment is a declared
// path root (see PathRoots) into its full form. A path whose first segment is
// not a declared root, or a document with no roots, is returned unchanged, so
// expansion is a no-op unless a matching root was declared.
func (doc *Document) ExpandPath(path string) string {
	roots := doc.PathRoots()
	if len(roots) == 0 {
		return path
	}
	seg0, rest := path, ""
	if before, after, ok0 := strings.Cut(path, "/"); ok0 {
		seg0, rest = before, after
	}
	prefix, ok := roots[seg0]
	if !ok {
		return path
	}
	if rest == "" {
		return prefix
	}
	return prefix + "/" + rest
}

// SymbolIndex maps each `sym:`-shaped X canonical key to the id of the X entity
// that declares it. It lets a symbol reference (`sym:pkg.Symbol`) resolve to the
// entity that owns that symbol's identity, so symbol identity and symbol
// references share one mechanism instead of duplicating the symbol string.
func (doc *Document) SymbolIndex() map[string]string {
	idx := map[string]string{}
	for _, r := range doc.Records {
		if r.Type != "X" {
			continue
		}
		schema, ok := doc.schemaFor("X")
		if !ok {
			continue
		}
		ci := fieldIndex(schema, "canonical_key")
		if ci < 0 || ci >= len(r.Fields) {
			continue
		}
		key := strings.TrimSpace(r.Fields[ci])
		if strings.HasPrefix(key, "sym:") && key != "sym:" {
			idx[key] = r.ID()
		}
	}
	return idx
}

// SymHint suggests promoting a language symbol that is cited repeatedly through
// the `sym:` scheme into a single `X` entity whose canonical key is that symbol.
// Promotion lets records reference the entity by its short id and gives the
// symbol a stable identity, mirroring the loc:-to-X promotion for source paths.
// In a multi-subject document the hint is scoped to the subject the citations
// belong to.
type SymHint struct {
	Subject string `json:"subject,omitempty"`
	Symbol  string `json:"symbol"`
	Lines   []int  `json:"lines"`
	Count   int    `json:"count"`
}

// SymHints scans every field of every record for `sym:` citations and reports
// the symbols cited at least `threshold` times that are not already owned by an
// X entity (see SymbolIndex), so a writer can promote them. A threshold below 2
// is treated as 2. In a multi-subject document citations are grouped by
// (subject, symbol). Results are ordered by descending citation count, then by
// subject, then by symbol.
func (doc *Document) SymHints(threshold int) []SymHint {
	if threshold < 2 {
		threshold = 2
	}
	multi := doc.multiSubject()
	declared := doc.SymbolIndex()
	type acc struct {
		subject string
		symbol  string
		lines   []int
		count   int
	}
	byKey := map[string]*acc{}
	var order []string
	for _, r := range doc.Records {
		subject := doc.hintSubject(r, multi)
		for _, f := range r.Fields {
			for tok := range strings.SplitSeq(f, ",") {
				tok = strings.TrimSpace(tok)
				if !strings.HasPrefix(tok, "sym:") || tok == "sym:" {
					continue
				}
				if _, owned := declared[tok]; owned {
					continue
				}
				key := subject + "\x00" + tok
				a := byKey[key]
				if a == nil {
					a = &acc{subject: subject, symbol: tok}
					byKey[key] = a
					order = append(order, key)
				}
				a.count++
				a.lines = append(a.lines, r.Line)
			}
		}
	}

	var hints []SymHint
	for _, key := range order {
		a := byKey[key]
		if a.count < threshold {
			continue
		}
		hints = append(hints, SymHint{Subject: a.subject, Symbol: a.symbol, Count: a.count, Lines: a.lines})
	}
	sort.SliceStable(hints, func(i, j int) bool {
		if hints[i].Count != hints[j].Count {
			return hints[i].Count > hints[j].Count
		}
		if hints[i].Subject != hints[j].Subject {
			return hints[i].Subject < hints[j].Subject
		}
		return hints[i].Symbol < hints[j].Symbol
	})
	return hints
}

// RootHint suggests declaring a `@def|root` abbreviation for a directory prefix
// that many `loc:` paths share. Unlike LocHints, which promotes a whole path
// cited repeatedly, a root hint targets a prefix shared across many distinct
// single-cited paths, which is the cost the citation-count promotion cannot see.
type RootHint struct {
	Prefix  string `json:"prefix"`
	Count   int    `json:"count"`
	Savings int    `json:"savings"`
}

// DefaultRootHintThreshold is the number of `loc:` citations that must share a
// directory prefix before declaring a path root is worth the fixed directive
// cost.
const DefaultRootHintThreshold = 3

// rootIDPlaceholder approximates the length of a short root id (for example
// `srv`) plus the `/` separator, used when estimating how many characters a
// root declaration would save per citation.
const rootIDPlaceholder = 4

// RootHints scans `loc:` citations for directory prefixes shared by at least
// `threshold` citations and estimates the character savings of abbreviating each
// with a `@def|root`. Paths already written through a declared root are skipped,
// and prefixes already covered by a declared root are not re-suggested. A
// threshold below 2 is treated as 2. Results are ordered by descending estimated
// savings, then by prefix; a prefix is suppressed when a longer prefix with the
// same citation count dominates it (same citations, more savings).
func (doc *Document) RootHints(threshold int) []RootHint {
	if threshold < 2 {
		threshold = 2
	}
	roots := doc.PathRoots()
	type acc struct {
		count int
	}
	byPrefix := map[string]*acc{}
	for _, r := range doc.Records {
		inheritedEv := r.Type == "O" && hasInheritedLocation(r)
		for fi, f := range r.Fields {
			// Skip inherited-location evidence for the same reason as LocHints: the
			// materialized loc: path is free in the source (a bare `#fragment`) and
			// also bypasses the root form, so counting it would re-suggest a root
			// that is already declared.
			if inheritedEv && fi == evidenceFieldIndex {
				continue
			}
			for tok := range strings.SplitSeq(f, ",") {
				tok = strings.TrimSpace(tok)
				path, _, ok := parseLocRef(tok)
				if !ok {
					continue
				}
				seg0 := path
				if before, _, ok := strings.Cut(path, "/"); ok {
					seg0 = before
				}
				if _, rooted := roots[seg0]; rooted {
					continue
				}
				for _, prefix := range ancestorPrefixes(path) {
					a := byPrefix[prefix]
					if a == nil {
						a = &acc{}
						byPrefix[prefix] = a
					}
					a.count++
				}
			}
		}
	}

	var candidates []RootHint
	for prefix, a := range byPrefix {
		if a.count < threshold {
			continue
		}
		perCitation := len(prefix) - rootIDPlaceholder
		if perCitation <= 0 {
			continue
		}
		candidates = append(candidates, RootHint{
			Prefix:  prefix,
			Count:   a.count,
			Savings: perCitation * a.count,
		})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Savings != candidates[j].Savings {
			return candidates[i].Savings > candidates[j].Savings
		}
		return candidates[i].Prefix < candidates[j].Prefix
	})

	var hints []RootHint
	for _, c := range candidates {
		dominated := false
		for _, kept := range hints {
			// A shorter prefix with the same citation count is dominated by the
			// longer one already kept, since both cover the same citations but
			// the longer prefix saves more per citation.
			if kept.Count == c.Count && strings.HasPrefix(kept.Prefix, c.Prefix+"/") {
				dominated = true
				break
			}
		}
		if !dominated {
			hints = append(hints, c)
		}
	}
	return hints
}

// ancestorPrefixes returns the directory prefixes of a path that have at least
// two segments, from shortest to longest, excluding the full path itself. For
// `a/b/c/d.ts` it yields `a/b` and `a/b/c`. Single-segment prefixes are omitted
// because abbreviating one path segment rarely pays for a root declaration.
func ancestorPrefixes(path string) []string {
	segs := strings.Split(path, "/")
	if len(segs) < 3 {
		return nil
	}
	var out []string
	for n := 2; n < len(segs); n++ {
		out = append(out, strings.Join(segs[:n], "/"))
	}
	return out
}

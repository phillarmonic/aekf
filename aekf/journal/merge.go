package journal

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/stale"
)

// Result is a newly written merge or snapshot document (never an in-place edit).
type Result struct {
	Retention *RetentionReport
	Text      string
	Issues    []aekf.Issue
}

// MergeOptions controls merge output. CreatedAt is required (ISO-8601 UTC).
// When Compact is true the writer also emits @snapshot and applies retention.
// KeepTypes bypass the unreferenced drop rule. Explain fills per-record keep
// reasons in Retention; it does not change the document body.
// NoBatch keeps one @fingerprint line per path instead of @fingerprints batches.
type MergeOptions struct {
	CreatedAt        string
	SourceID         string
	KeepTypes        []string
	Compact          bool
	Explain          bool
	NoBatch          bool
	KeepFingerprints bool
}

type mergeItem struct {
	ts        string
	agent     string
	rec       aekf.Record
	src       int
	line      int
	emptyWarn bool
}

type headerLine struct {
	kind string
	key  string
	raw  string
	args []string
}

// Merge writes a new document from journals and/or previous merge outputs.
// Input order does not affect the body: sources are ordered by journal agent
// (then merge agent list) before records sort by timestamp, agent, line.
func Merge(docs []*aekf.Document, opts MergeOptions) (Result, error) {
	if opts.CreatedAt == "" {
		return Result{}, errors.New("merge CreatedAt is required")
	}
	if len(docs) == 0 {
		return Result{}, errors.New("merge requires at least one document")
	}

	indexed := make([]struct {
		doc *aekf.Document
		key string
	}, len(docs))
	for i, d := range docs {
		if d == nil {
			return Result{}, fmt.Errorf("merge document %d is nil", i)
		}
		indexed[i].key = sourceKey(d)
		indexed[i].doc = d
	}
	sort.SliceStable(indexed, func(i, j int) bool {
		return indexed[i].key < indexed[j].key
	})

	var items []mergeItem
	var warnings []aekf.Issue
	agents := map[string]bool{}
	var headers []headerLine

	for src, in := range indexed {
		doc := in.doc
		if ja := journalAgent(doc); ja != "" {
			agents[ja] = true
		}
		for _, a := range documentAgents(doc) {
			agents[a] = true
		}

		hs, err := collectHeaders(doc)
		if err != nil {
			return Result{}, err
		}
		headers = append(headers, hs...)

		clock := ""
		for _, r := range doc.Records {
			it := mergeItem{rec: r, src: src, line: r.Line}
			it.ts, it.emptyWarn = recordTimestamp(doc, r, clock)
			if it.ts != "" {
				clock = it.ts
			}
			id, ok := aekf.ParseRecordID(r.ID())
			if ok && id.Namespaced() {
				it.agent = id.Agent
				agents[id.Agent] = true
			}
			if it.emptyWarn {
				warnings = append(warnings, aekf.Issue{
					Line: r.Line,
					Sev:  aekf.SevWarning,
					Code: "merge",
					Msg:  fmt.Sprintf("record %q has no timestamp; sorting with empty clock", r.ID()),
				})
			}
			items = append(items, it)
		}
	}

	union, err := unionHeaders(headers)
	if err != nil {
		return Result{}, err
	}
	if !opts.KeepFingerprints {
		cited := map[string]bool{}
		for _, it := range items {
			addCitedFingerprintKeys(cited, indexed[it.src].doc, it.rec)
		}
		union = pruneUncitedFingerprints(union, cited)
	}

	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.ts != b.ts {
			if a.ts == "" {
				return true
			}
			if b.ts == "" {
				return false
			}
			return a.ts < b.ts
		}
		if a.agent != b.agent {
			return a.agent < b.agent
		}
		if a.src != b.src {
			return a.src < b.src
		}
		return a.line < b.line
	})

	agentList := sortedKeys(agents)
	var b strings.Builder
	b.WriteString("@aekf|1\n")
	b.WriteString(encodeDirective("merge", []string{opts.CreatedAt, strings.Join(agentList, ",")}))
	b.WriteByte('\n')
	writeHeaderGroups(&b, union, !opts.NoBatch)
	if len(items) > 0 {
		b.WriteByte('\n')
	}
	for _, it := range items {
		line := it.rec.Raw
		if line == "" {
			line = encodeRecord(it.rec)
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}

	text := b.String()
	if opts.Compact {
		doc, _, parseErr := aekf.Parse(strings.NewReader(text))
		if parseErr != nil {
			return Result{}, parseErr
		}
		srcID := opts.SourceID
		if srcID == "" {
			srcID = "merge-" + strings.Join(agentList, ",")
		}
		snap, parseErr := Snapshot(doc, SnapshotOptions{
			SourceID:         srcID,
			CreatedAt:        opts.CreatedAt,
			KeepTypes:        opts.KeepTypes,
			Explain:          opts.Explain,
			NoBatch:          opts.NoBatch,
			KeepFingerprints: opts.KeepFingerprints,
		})
		if parseErr != nil {
			return Result{}, parseErr
		}
		snap.Issues = append(warnings, snap.Issues...)
		return snap, nil
	}

	_, lintIssues, err := aekf.Lint(strings.NewReader(text))
	if err != nil {
		return Result{}, err
	}
	rep := fullMergeRetention(items)
	return Result{
		Text:      text,
		Issues:    append(warnings, lintIssues...),
		Retention: &rep,
	}, nil
}

func sourceKey(doc *aekf.Document) string {
	if a := journalAgent(doc); a != "" {
		return "j:" + a
	}
	if agents := mergeAgentList(doc); len(agents) > 0 {
		return "m:" + strings.Join(agents, ",")
	}
	return "x"
}

func mergeAgentList(doc *aekf.Document) []string {
	for _, d := range doc.Directives {
		if d.Name == "merge" && len(d.Args) > 1 {
			return splitComma(d.Args[1])
		}
	}
	return nil
}

func documentAgents(doc *aekf.Document) []string {
	if list := mergeAgentList(doc); len(list) > 0 {
		return list
	}
	if a := journalAgent(doc); a != "" {
		return []string{a}
	}
	return nil
}

func recordTimestamp(doc *aekf.Document, r aekf.Record, prev string) (string, bool) {
	proj, err := doc.ProjectRecord(r)
	if err == nil {
		if at := strings.TrimSpace(proj.Metadata["at"]); at != "" {
			return at, false
		}
		if r.Type == "E" {
			if st := strings.TrimSpace(proj.Fields["started_at"]); st != "" {
				return st, false
			}
		}
	}
	if prev != "" {
		return prev, false
	}
	return "", true
}

func collectHeaders(doc *aekf.Document) ([]headerLine, error) {
	var out []headerLine
	for _, d := range doc.Directives {
		switch d.Name {
		case "def":
			if len(d.Args) < 2 {
				continue
			}
			key := d.Args[0] + "\x00" + d.Args[1]
			out = append(out, headerLine{kind: "def", key: key, args: append([]string{}, d.Args...), raw: d.Raw})
		case "subject":
			if len(d.Args) < 1 {
				continue
			}
			out = append(out, headerLine{kind: "subject", key: d.Args[0], args: append([]string{}, d.Args...), raw: d.Raw})
		case "fingerprint", "fingerprints":
			// Expanded into Fingerprint entries below so batch and single forms union together.
		}
	}
	out = append(out, collectFingerprintHeaders(doc)...)
	return out, nil
}

func collectFingerprintHeaders(doc *aekf.Document) []headerLine {
	latest := map[string]headerLine{}
	var order []string
	for _, fp := range doc.Fingerprints {
		if fp.SubjectID == "" || fp.Path == "" {
			continue
		}
		key := fp.SubjectID + "\x00" + fp.Path
		args := []string{fp.SubjectID, fp.Path, fp.SHA256}
		if _, ok := latest[key]; !ok {
			order = append(order, key)
		}
		latest[key] = headerLine{kind: "fingerprint", key: key, args: args}
	}
	out := make([]headerLine, 0, len(order))
	for _, key := range order {
		out = append(out, latest[key])
	}
	return out
}

func unionHeaders(in []headerLine) ([]headerLine, error) {
	seen := map[string]headerLine{}
	order := []headerLine{}
	for _, h := range in {
		id := h.kind + "\x00" + h.key
		if prev, ok := seen[id]; ok {
			if !sameArgs(prev.args, h.args) {
				return nil, fmt.Errorf("merge conflict on @%s %q", h.kind, strings.ReplaceAll(h.key, "\x00", "|"))
			}
			continue
		}
		seen[id] = h
		order = append(order, h)
	}
	sort.Slice(order, func(i, j int) bool {
		if order[i].kind != order[j].kind {
			return headerRank(order[i].kind) < headerRank(order[j].kind)
		}
		return headerSortKey(order[i]) < headerSortKey(order[j])
	})
	return order, nil
}

func headerRank(kind string) int {
	switch kind {
	case "def":
		return 0
	case "subject":
		return 1
	default:
		return 2
	}
}

func headerSortKey(h headerLine) string {
	return strings.Join(h.args, "|")
}

func sameArgs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func writeHeaderGroups(b *strings.Builder, headers []headerLine, batchFingerprints bool) {
	writeOne := func(h headerLine) {
		if h.raw != "" {
			b.WriteString(h.raw)
		} else {
			b.WriteString(encodeDirective(h.kind, h.args))
		}
		b.WriteByte('\n')
	}
	if !batchFingerprints {
		for _, h := range headers {
			writeOne(h)
		}
		return
	}
	for i := 0; i < len(headers); {
		h := headers[i]
		if h.kind != "fingerprint" || len(h.args) < 3 {
			writeOne(h)
			i++
			continue
		}
		subj := h.args[0]
		var entries []string
		j := i
		for j < len(headers) && headers[j].kind == "fingerprint" && len(headers[j].args) >= 3 && headers[j].args[0] == subj {
			entries = append(entries, headers[j].args[1]+"="+headers[j].args[2])
			j++
		}
		b.WriteString(encodeDirective("fingerprints", []string{subj, strings.Join(entries, ",")}))
		b.WriteByte('\n')
		i = j
	}
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		if k != "" {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func splitComma(s string) []string {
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

func addCitedFingerprintKeys(cited map[string]bool, doc *aekf.Document, r aekf.Record) {
	if cited == nil || doc == nil {
		return
	}
	subj := recordSubjectID(doc, r)
	for _, p := range stale.CitedPaths(doc, r) {
		if subj == "" || p == "" {
			continue
		}
		cited[subj+"\x00"+p] = true
	}
}

func recordSubjectID(doc *aekf.Document, r aekf.Record) string {
	fallback := ""
	n := 0
	for _, d := range doc.Directives {
		if d.Name == "subject" && len(d.Args) > 0 && d.Args[0] != "" {
			n++
			if n == 1 {
				fallback = d.Args[0]
			}
		}
	}
	if n != 1 {
		fallback = ""
	}
	proj, err := doc.ProjectRecord(r)
	if err == nil {
		if id := proj.Metadata["subject"]; id != "" {
			return id
		}
	}
	return fallback
}

func pruneUncitedFingerprints(headers []headerLine, cited map[string]bool) []headerLine {
	out := make([]headerLine, 0, len(headers))
	for _, h := range headers {
		if h.kind == "fingerprint" && !cited[h.key] {
			continue
		}
		out = append(out, h)
	}
	return out
}

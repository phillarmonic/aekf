package journal

import (
	"errors"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
)

// SnapshotOptions names the original log and the time the snapshot was written.
// KeepTypes are record types retained even when unreferenced. Explain fills
// per-record keep reasons in the retention report; it does not change the body.
type SnapshotOptions struct {
	SourceID         string
	CreatedAt        string
	Through          string
	KeepTypes        []string
	Explain          bool
	NoBatch          bool
	KeepFingerprints bool
}

var referenceFields = map[string][]string{
	"O": {"action", "evidence"},
	"H": {"evidence"},
	"C": {"evidence"},
	"D": {"basis"},
	"N": {"basis"},
	"R": {"source", "target"},
}

// Snapshot writes a new compacted document. Inputs are not modified. Retained
// data records get provenance=<source id> unless implicit provenance applies
// (merged snapshot, namespaced id whose agent is on @merge, output id unchanged).
func Snapshot(doc *aekf.Document, opts SnapshotOptions) (Result, error) {
	if doc == nil {
		return Result{}, errors.New("snapshot document is nil")
	}
	if opts.CreatedAt == "" {
		return Result{}, errors.New("snapshot CreatedAt is required")
	}
	sourceID := opts.SourceID
	if sourceID == "" {
		sourceID = "log"
	}

	byID := map[string]aekf.Record{}
	for _, r := range doc.Records {
		if id := r.ID(); id != "" {
			byID[id] = r
		}
	}
	superseded := supersedeTargets(doc)
	keep, reasons := mustKeep(doc, superseded)
	applyKeepTypes(doc, keep, reasons, superseded, opts.KeepTypes)
	retired := retiredIDs(superseded, keep)
	closeKeep(doc, keep, reasons, retired)

	// A dropped superseded id is resolved through @retired rather than by
	// rewriting cites to the superseding record, so every retained cite keeps
	// its original target and the collapse stays auditable (Section 8.1).
	rewriteTo := map[string]string{}
	for old, neu := range superseded {
		if !keep[old] && keep[neu] && !retired[old] {
			rewriteTo[old] = neu
		}
	}

	var kept []aekf.Record
	for _, r := range doc.Records {
		id := r.ID()
		if id == "" || !keep[id] {
			continue
		}
		out := cloneRecord(r)
		if len(rewriteTo) > 0 {
			rewriteRecordRefs(doc, &out, rewriteTo)
		}
		line := out.Raw
		if line == "" || len(rewriteTo) > 0 && refsRewritten(r, out) {
			line = encodeRecord(out)
		}
		if doc.OmitSnapshotProvenance(out) && out.ID() == id {
			out.Raw = withoutProvenance(line)
		} else {
			out.Raw = withProvenance(line, id)
		}
		kept = append(kept, out)
	}

	through := opts.Through
	if through == "" && len(kept) > 0 {
		through = kept[len(kept)-1].ID()
	}

	headers, err := collectHeaders(doc)
	if err != nil {
		return Result{}, err
	}
	union, err := unionHeaders(headers)
	if err != nil {
		return Result{}, err
	}
	if !opts.KeepFingerprints {
		cited := map[string]bool{}
		for _, r := range kept {
			addCitedFingerprintKeys(cited, doc, r)
		}
		union = pruneUncitedFingerprints(union, cited)
	}

	var b strings.Builder
	b.WriteString("@aekf|" + aekf.Version + "\n")
	for _, d := range doc.Directives {
		if d.Name != "merge" {
			continue
		}
		if d.Raw != "" {
			b.WriteString(d.Raw)
		} else {
			b.WriteString(encodeDirective("merge", d.Args))
		}
		b.WriteByte('\n')
		break
	}
	b.WriteString(encodeDirective("snapshot", []string{sourceID, opts.CreatedAt, through}))
	b.WriteByte('\n')
	if len(retired) > 0 {
		b.WriteString(encodeDirective("retired", []string{strings.Join(sortedKeys(retired), ",")}))
		b.WriteByte('\n')
	}
	writeHeaderGroups(&b, union, !opts.NoBatch)
	if len(kept) > 0 {
		b.WriteByte('\n')
	}
	for _, r := range kept {
		b.WriteString(r.Raw)
		b.WriteByte('\n')
	}

	report := buildRetention(doc, keep, reasons, superseded, retired, opts.Explain)
	b.WriteString(formatDroppedComments(report.DroppedRecords))

	text := b.String()
	_, lintIssues, err := aekf.Lint(strings.NewReader(text))
	if err != nil {
		return Result{}, err
	}
	return Result{Text: text, Issues: lintIssues, Retention: &report}, nil
}

func cloneRecord(r aekf.Record) aekf.Record {
	r.Fields = append([]string{}, r.Fields...)
	return r
}

func refsRewritten(a, b aekf.Record) bool {
	if len(a.Fields) != len(b.Fields) {
		return true
	}
	for i := range a.Fields {
		if a.Fields[i] != b.Fields[i] {
			return true
		}
	}
	return false
}

func supersedeTargets(doc *aekf.Document) map[string]string {
	out := map[string]string{}
	for _, r := range doc.Records {
		if r.Type != "R" {
			continue
		}
		proj, err := doc.ProjectRecord(r)
		if err != nil {
			continue
		}
		if proj.Fields["type"] != "supersedes" {
			continue
		}
		src, tgt := proj.Fields["source"], proj.Fields["target"]
		if src != "" && tgt != "" {
			out[tgt] = src
		}
	}
	return out
}

func mustKeep(doc *aekf.Document, superseded map[string]string) (map[string]bool, map[string]string) {
	keep := map[string]bool{}
	reasons := map[string]string{}
	latestSummary := map[string]aekf.Record{}
	for _, r := range doc.Records {
		id := r.ID()
		if id == "" || superseded[id] != "" {
			continue
		}
		proj, err := doc.ProjectRecord(r)
		if err != nil {
			continue
		}
		switch r.Type {
		case "C":
			if proj.Fields["status"] == "current" {
				keep[id] = true
				reasons[id] = keepStatus
			}
		case "D":
			st := proj.Fields["status"]
			if st == "accepted" || st == "implemented" {
				keep[id] = true
				reasons[id] = keepStatus
			}
		case "N":
			if proj.Fields["status"] == "open" {
				keep[id] = true
				reasons[id] = keepStatus
			}
		case "Q":
			if proj.Fields["status"] == "open" {
				keep[id] = true
				reasons[id] = keepStatus
			}
		case "S":
			sc := proj.Fields["scope"]
			if sc == "final" || sc == "handoff" {
				ex := proj.Fields["exploration"]
				prev, ok := latestSummary[ex]
				if !ok || r.Line >= prev.Line {
					latestSummary[ex] = r
				}
			}
		}
	}
	for _, r := range latestSummary {
		id := r.ID()
		keep[id] = true
		reasons[id] = keepLatestSummary
	}
	return keep, reasons
}

// retiredIDs returns the superseded ids the snapshot dropped. They are listed
// in @retired so a retained cite to one resolves instead of dangling.
func retiredIDs(superseded map[string]string, keep map[string]bool) map[string]bool {
	out := map[string]bool{}
	for id := range superseded {
		if !keep[id] {
			out[id] = true
		}
	}
	return out
}

func closeKeep(doc *aekf.Document, keep map[string]bool, reasons map[string]string, retired map[string]bool) {
	for {
		n := len(keep)
		for _, r := range doc.Records {
			if !keep[r.ID()] {
				continue
			}
			for _, ref := range recordRefs(doc, r) {
				if ref != "" && !keep[ref] && !retired[ref] {
					keep[ref] = true
					reasons[ref] = keepClosure
				}
			}
			if ex := explorationOf(doc, r); ex != "" && !keep[ex] && !retired[ex] {
				keep[ex] = true
				reasons[ex] = keepClosure
			}
		}
		for _, r := range doc.Records {
			if r.Type != "R" || keep[r.ID()] {
				continue
			}
			proj, err := doc.ProjectRecord(r)
			if err != nil {
				continue
			}
			src, tgt := proj.Fields["source"], proj.Fields["target"]
			// Keep a verifies edge for a retained target even though its source
			// is an actor id rather than a record id; the actor declaration
			// stays in the unioned headers.
			if proj.Fields["type"] == "verifies" {
				if keep[tgt] || retired[tgt] {
					keep[r.ID()] = true
					reasons[r.ID()] = keepClosure
				}
				continue
			}
			// Keep a relation whose source survives and whose target is either
			// retained or retired: a retired target resolves through @retired.
			if keep[src] && (keep[tgt] || retired[tgt]) {
				keep[r.ID()] = true
				reasons[r.ID()] = keepClosure
			}
		}
		if len(keep) == n {
			return
		}
	}
}

func explorationOf(doc *aekf.Document, r aekf.Record) string {
	proj, err := doc.ProjectRecord(r)
	if err != nil {
		return ""
	}
	return proj.Fields["exploration"]
}

func recordRefs(doc *aekf.Document, r aekf.Record) []string {
	names := referenceFields[r.Type]
	if len(names) == 0 {
		return nil
	}
	proj, err := doc.ProjectRecord(r)
	if err != nil {
		return nil
	}
	var out []string
	for _, name := range names {
		if r.Type == "R" && proj.Fields["type"] == "verifies" && name == "source" {
			continue
		}
		for _, tok := range splitRefIDs(proj.Fields[name]) {
			if tok == "" || isExternalRef(tok) {
				continue
			}
			out = append(out, tok)
		}
	}
	return out
}

func rewriteRecordRefs(doc *aekf.Document, r *aekf.Record, repl map[string]string) {
	schema, ok := aekf.CanonicalSchema(r.Type)
	if !ok {
		return
	}
	if proj, err := doc.ProjectRecord(*r); err == nil && r.Type == "R" && proj.Fields["type"] == "verifies" {
		// A verification names its actor and the exact record it checked;
		// superseding the checked record must not retarget the check.
		return
	}
	for _, name := range referenceFields[r.Type] {
		idx := -1
		for i, f := range schema {
			if f == name {
				idx = i
				break
			}
		}
		if idx < 0 || idx >= len(r.Fields) {
			continue
		}
		r.Fields[idx] = rewriteRefField(r.Fields[idx], repl)
	}
}

func rewriteRefField(field string, repl map[string]string) string {
	parts := strings.Split(field, ",")
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		base, frag := p, ""
		if j := strings.IndexByte(p, '#'); j >= 0 {
			base, frag = p[:j], p[j:]
		}
		if isExternalRef(base) {
			continue
		}
		if neu, ok := repl[base]; ok {
			parts[i] = neu + frag
		}
	}
	return strings.Join(parts, ",")
}

func splitRefIDs(field string) []string {
	parts := strings.Split(field, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if i := strings.IndexByte(p, '#'); i >= 0 {
			p = p[:i]
		}
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func isExternalRef(ref string) bool {
	if strings.Contains(ref, "://") {
		return true
	}
	return strings.HasPrefix(ref, "loc:") || strings.HasPrefix(ref, "sym:")
}

package stale

import (
	"sort"
	"strings"
	"time"

	"github.com/phillarmonic/aekf/aekf"
)

func evalNow(cfg Config) time.Time {
	if !cfg.Now.IsZero() {
		return cfg.Now
	}
	return time.Now()
}

// staleAfterDeadline returns the deadline of a record's stale_after tag, the
// number of stale_after tags present, and whether the deadline parsed. Only O,
// H, C, and D records carry an expiry; a misplaced tag is ignored.
func staleAfterDeadline(doc *aekf.Document, r aekf.Record) (time.Time, int, bool) {
	switch r.Type {
	case "O", "H", "C", "D":
	default:
		return time.Time{}, 0, false
	}
	proj, err := doc.ProjectRecord(r)
	if err != nil {
		return time.Time{}, 0, false
	}
	var deadline time.Time
	var parsed bool
	count := 0
	for _, f := range r.Fields[len(proj.Fields):] {
		key, val, ok := strings.Cut(f, "=")
		if !ok || key != "stale_after" {
			continue
		}
		count++
		deadline, parsed = parseStaleAfter(val)
	}
	return deadline, count, parsed
}

func parseStaleAfter(s string) (time.Time, bool) {
	if s == "" || !strings.HasSuffix(s, "Z") {
		return time.Time{}, false
	}
	if t, err := time.Parse("20060102T150405Z", s); err == nil {
		return t, true
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	return time.Time{}, false
}

// expiredNow reports whether a record is a direct expiry hit: its single
// valid deadline has elapsed, or its deadline is malformed or repeated and its
// freshness is therefore unresolved. Unresolved records are never fresh.
func expiredNow(doc *aekf.Document, r aekf.Record, now time.Time) bool {
	deadline, count, parsed := staleAfterDeadline(doc, r)
	switch {
	case count == 0:
		return false
	case count > 1 || !parsed:
		return true
	default:
		return !now.Before(deadline)
	}
}

// Evaluate labels each data record in doc as fresh, stale, or reverified.
func Evaluate(doc *aekf.Document, cfg Config) (Report, error) {
	subs := subjects(doc)
	fallback := defaultSubjectID(subs)
	now := evalNow(cfg)

	det, err := newDetector(doc, cfg)
	if err != nil {
		return Report{}, err
	}

	type pathFlags struct{ git, fp bool }
	changedSeen := map[string]pathFlags{}
	hits := map[string]bool{}
	direct := []string{}
	expired := []string{}

	byID := make(map[string]aekf.Record, len(doc.Records))
	for _, rec := range doc.Records {
		if id := rec.ID(); id != "" {
			byID[id] = rec
		}
	}

	for _, r := range doc.Records {
		cr := citedRecord{
			id:      r.ID(),
			line:    r.Line,
			subject: recordSubject(doc, r, fallback),
			paths:   citedPaths(doc, r, byID),
		}
		if cr.id == "" {
			continue
		}
		hit := false
		for _, path := range cr.paths {
			gitChanged, fpChanged := det.pathChanged(doc, cr.subject, path, cr.line)
			if !gitChanged && !fpChanged {
				continue
			}
			key := cr.subject + "\x00" + path
			flags := changedSeen[key]
			flags.git = flags.git || gitChanged
			flags.fp = flags.fp || fpChanged
			changedSeen[key] = flags
			hit = true
		}
		if expiredNow(doc, r, now) {
			expired = append(expired, cr.id)
			hit = true
		}
		if hit {
			hits[cr.id] = true
			direct = append(direct, cr.id)
		}
	}
	sort.Strings(direct)
	sort.Strings(expired)

	var changed []ChangedPath
	for key, flags := range changedSeen {
		subject, path, _ := strings.Cut(key, "\x00")
		changed = append(changed, ChangedPath{
			Subject: subject,
			Path:    path,
			Reason:  cause(flags.git, flags.fp),
		})
	}
	sort.Slice(changed, func(i, j int) bool {
		if changed[i].Subject != changed[j].Subject {
			return changed[i].Subject < changed[j].Subject
		}
		return changed[i].Path < changed[j].Path
	})

	g := buildGraph(doc)
	stale := propagate(hits, g, nil)
	stale, verified := applyReverifies(stale, hits, g)

	labels := map[string]Label{}
	var propagated []string
	var reList []string
	for _, r := range doc.Records {
		id := r.ID()
		if id == "" {
			continue
		}
		switch {
		case verified[id] && !stale[id]:
			labels[id] = Reverified
			reList = append(reList, id)
		case stale[id]:
			labels[id] = Stale
			if !hits[id] {
				propagated = append(propagated, id)
			}
		default:
			labels[id] = Fresh
		}
	}
	sort.Strings(propagated)
	sort.Strings(reList)

	return Report{
		Mode:       det.mode(),
		Labels:     labels,
		Changed:    changed,
		DirectHits: direct,
		Propagated: propagated,
		Expired:    expired,
		Reverified: reList,
	}, nil
}

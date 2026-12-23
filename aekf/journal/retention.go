package journal

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
)

const (
	dropSuperseded   = "superseded"
	dropRejected     = "rejected"
	dropCancelled    = "cancelled"
	dropUnreferenced = "unreferenced"

	keepStatus        = "status"
	keepLatestSummary = "latest summary"
	keepClosure       = "closure"
	keepList          = "keep list"
)

var dropReasonOrder = []string{dropSuperseded, dropRejected, dropCancelled, dropUnreferenced}

// RetentionItem is one keep-or-drop decision for a source record.
type RetentionItem struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Reason string `json:"reason"`
}

// RetentionReport is metadata about a merge or snapshot write. It is not part
// of the output document.
type RetentionReport struct {
	KeptByType      map[string]int  `json:"kept_by_type"`
	DroppedByType   map[string]int  `json:"dropped_by_type"`
	DroppedByReason map[string]int  `json:"dropped_by_reason"`
	DroppedRecords  []RetentionItem `json:"dropped_records,omitempty"`
	KeptRecords     []RetentionItem `json:"kept_records,omitempty"`
	// Retired lists the superseded ids a compacted snapshot collapsed and
	// declared in @retired, sorted.
	Retired []string `json:"retired,omitempty"`
	Kept    int      `json:"kept"`
	Dropped int      `json:"dropped"`
}

// Summary is the human-facing one-line retention count. When a compacted
// snapshot retired superseded ids, they are named so the collapse is visible.
func (r RetentionReport) Summary() string {
	s := "kept " + formatTypedCount(r.Kept, r.KeptByType) + "; dropped " + formatReasonCount(r.Dropped, r.DroppedByReason)
	if len(r.Retired) > 0 {
		s += "; retired " + strings.Join(r.Retired, ",")
	}
	return s
}

// Explain lists per-record drop and keep reasons for diagnostic output.
func (r RetentionReport) Explain() string {
	return formatExplain(r)
}

func formatTypedCount(n int, byType map[string]int) string {
	if n == 0 {
		return "0"
	}
	keys := make([]string, 0, len(byType))
	for k, v := range byType {
		if v > 0 {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s %d", k, byType[k]))
	}
	return fmt.Sprintf("%d (%s)", n, strings.Join(parts, ", "))
}

func formatReasonCount(n int, byReason map[string]int) string {
	if n == 0 {
		return "0"
	}
	parts := make([]string, 0, len(dropReasonOrder))
	for _, k := range dropReasonOrder {
		if byReason[k] > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", k, byReason[k]))
		}
	}
	extra := make([]string, 0)
	for k, v := range byReason {
		if v <= 0 || knownDropReason(k) {
			continue
		}
		extra = append(extra, k)
	}
	sort.Strings(extra)
	for _, k := range extra {
		parts = append(parts, fmt.Sprintf("%s %d", k, byReason[k]))
	}
	return fmt.Sprintf("%d (%s)", n, strings.Join(parts, ", "))
}

func knownDropReason(s string) bool {
	return slices.Contains(dropReasonOrder, s)
}

func parseKeepTypes(types []string) map[string]bool {
	out := map[string]bool{}
	for _, t := range types {
		for p := range strings.SplitSeq(t, ",") {
			p = strings.TrimSpace(p)
			if p != "" {
				out[p] = true
			}
		}
	}
	return out
}

func applyKeepTypes(doc *aekf.Document, keep map[string]bool, reasons map[string]string, superseded map[string]string, types []string) {
	want := parseKeepTypes(types)
	if len(want) == 0 {
		return
	}
	for _, r := range doc.Records {
		id := r.ID()
		if id == "" || keep[id] || !want[r.Type] {
			continue
		}
		if dropReason(doc, r, superseded) != dropUnreferenced {
			continue
		}
		keep[id] = true
		reasons[id] = keepList
	}
}

func dropReason(doc *aekf.Document, r aekf.Record, superseded map[string]string) string {
	id := r.ID()
	if id != "" && superseded[id] != "" {
		return dropSuperseded
	}
	proj, err := doc.ProjectRecord(r)
	if err != nil {
		return dropUnreferenced
	}
	if r.Type == "R" && proj.Fields["type"] == "supersedes" {
		return dropSuperseded
	}
	st := proj.Fields["status"]
	switch r.Type {
	case "H":
		if st == "rejected" {
			return dropRejected
		}
		if st == "superseded" {
			return dropSuperseded
		}
	case "C":
		if st == "rejected" || st == "disputed" {
			return dropRejected
		}
		if st == "superseded" {
			return dropSuperseded
		}
	case "D":
		if st == "rejected" {
			return dropRejected
		}
		if st == "superseded" {
			return dropSuperseded
		}
	case "N", "E":
		if st == "cancelled" {
			return dropCancelled
		}
	}
	return dropUnreferenced
}

func buildRetention(doc *aekf.Document, keep map[string]bool, reasons map[string]string, superseded map[string]string, retired map[string]bool, explain bool) RetentionReport {
	rep := RetentionReport{
		KeptByType:      map[string]int{},
		DroppedByType:   map[string]int{},
		DroppedByReason: map[string]int{},
		Retired:         sortedKeys(retired),
	}
	var dropped []RetentionItem
	var kept []RetentionItem
	for _, r := range doc.Records {
		id := r.ID()
		if id == "" {
			continue
		}
		if keep[id] {
			rep.Kept++
			rep.KeptByType[r.Type]++
			if explain {
				reason := reasons[id]
				if reason == "" {
					reason = keepStatus
				}
				kept = append(kept, RetentionItem{ID: id, Type: r.Type, Reason: reason})
			}
			continue
		}
		reason := dropReason(doc, r, superseded)
		rep.Dropped++
		rep.DroppedByType[r.Type]++
		rep.DroppedByReason[reason]++
		dropped = append(dropped, RetentionItem{ID: id, Type: r.Type, Reason: reason})
	}
	sort.Slice(dropped, func(i, j int) bool {
		if dropped[i].Reason != dropped[j].Reason {
			return dropped[i].Reason < dropped[j].Reason
		}
		return dropped[i].ID < dropped[j].ID
	})
	sort.Slice(kept, func(i, j int) bool {
		return kept[i].ID < kept[j].ID
	})
	rep.DroppedRecords = dropped
	rep.KeptRecords = kept
	return rep
}

func fullMergeRetention(items []mergeItem) RetentionReport {
	rep := RetentionReport{
		KeptByType:      map[string]int{},
		DroppedByType:   map[string]int{},
		DroppedByReason: map[string]int{},
	}
	for _, it := range items {
		id := it.rec.ID()
		if id == "" {
			continue
		}
		rep.Kept++
		rep.KeptByType[it.rec.Type]++
	}
	return rep
}

func formatDroppedComments(dropped []RetentionItem) string {
	if len(dropped) == 0 {
		return ""
	}
	byReason := map[string][]string{}
	for _, d := range dropped {
		byReason[d.Reason] = append(byReason[d.Reason], d.ID)
	}
	reasons := make([]string, 0, len(byReason))
	for r := range byReason {
		reasons = append(reasons, r)
	}
	sort.Strings(reasons)
	var b strings.Builder
	for _, reason := range reasons {
		ids := byReason[reason]
		sort.Strings(ids)
		b.WriteString("# dropped ")
		b.WriteString(reason)
		b.WriteString(": ")
		b.WriteString(strings.Join(ids, ","))
		b.WriteByte('\n')
	}
	return b.String()
}

func formatExplain(rep RetentionReport) string {
	var b strings.Builder
	for _, d := range rep.DroppedRecords {
		b.WriteString("dropped ")
		b.WriteString(d.ID)
		b.WriteByte(' ')
		b.WriteString(d.Reason)
		b.WriteByte('\n')
	}
	for _, k := range rep.KeptRecords {
		b.WriteString("kept ")
		b.WriteString(k.ID)
		b.WriteByte(' ')
		b.WriteString(k.Reason)
		b.WriteByte('\n')
	}
	return b.String()
}

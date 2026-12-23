package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/stale"
)

type staleView struct {
	File         string              `json:"file"`
	Mode         string              `json:"mode,omitempty"`
	ChangedPaths []stale.ChangedPath `json:"changed_paths"`
	Records      []staleRecordView   `json:"records"`
	Claims       []string            `json:"claims"`
	Summaries    []string            `json:"summaries"`
	Reverified   []string            `json:"reverified"`
	Expired      []string            `json:"expired"`
	freshClaims  []string
}

type staleRecordView struct {
	ID     string              `json:"id"`
	Type   string              `json:"type"`
	Label  stale.Label         `json:"label"`
	Kind   string              `json:"kind"`
	Text   string              `json:"text,omitempty"`
	Causes []stale.ChangedPath `json:"causes,omitempty"`
	via    []string
}

func cmdStale(args []string) error {
	return runStale(args, os.Stdout)
}

func runStale(args []string, out io.Writer) error {
	var jsonOut, pinOnly bool
	dir := ""
	rev := ""
	path := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-json", "--json":
			jsonOut = true
		case "-pin-only", "--pin-only":
			pinOnly = true
		case "-C", "--dir":
			if i+1 >= len(args) {
				return errors.New("-C requires a directory")
			}
			// #nosec G602 -- args[i+1] is guarded by the i+1 >= len(args) return above
			dir = args[i+1]
			i++
		case "-rev", "--rev":
			if i+1 >= len(args) {
				return errors.New("-rev requires a revision")
			}
			// #nosec G602 -- args[i+1] is guarded by the i+1 >= len(args) return above
			rev = args[i+1]
			i++
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown flag %q", args[i])
			}
			path = args[i]
		}
	}

	src, name, err := readSource(path)
	if err != nil {
		return err
	}
	doc, issues, err := aekf.Parse(strings.NewReader(src))
	if err != nil {
		return err
	}
	if aekf.HasErrors(issues) {
		return fmt.Errorf("%s: document has parse/lint errors; run aekf lint", name)
	}

	cfg := stale.Config{CompareRev: rev, PinOnly: pinOnly}
	if dir == "" {
		if path != "" && path != "-" {
			dir = filepath.Dir(path)
		} else {
			wd, getwdErr := os.Getwd()
			if getwdErr != nil {
				return getwdErr
			}
			dir = wd
		}
	}
	cfg.WorkDir = dir
	cfg.SubjectDirs = map[string]string{}
	for _, d := range doc.Directives {
		if d.Name == "subject" && len(d.Args) > 0 && d.Args[0] != "" {
			cfg.SubjectDirs[d.Args[0]] = dir
		}
	}

	rep, err := stale.Evaluate(doc, cfg)
	if err != nil {
		return err
	}
	view := buildStaleView(name, doc, rep)
	if jsonOut {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(view)
	}
	_, err = io.WriteString(out, formatStaleView(view))
	return err
}

func buildStaleView(name string, doc *aekf.Document, rep stale.Report) staleView {
	direct := map[string]bool{}
	for _, id := range rep.DirectHits {
		direct[id] = true
	}
	propagated := map[string]bool{}
	for _, id := range rep.Propagated {
		propagated[id] = true
	}
	expired := map[string]bool{}
	for _, id := range rep.Expired {
		expired[id] = true
	}
	reasonByPath := map[string]stale.ChangedPath{}
	for _, c := range rep.Changed {
		reasonByPath[c.Subject+"\x00"+c.Path] = c
	}

	view := staleView{
		File:         name,
		Mode:         rep.Mode,
		ChangedPaths: rep.Changed,
		Reverified:   append([]string(nil), rep.Reverified...),
		Expired:      append([]string{}, rep.Expired...),
	}

	var ids []string
	for id := range rep.Labels {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	byID := map[string]aekf.Record{}
	for _, r := range doc.Records {
		byID[r.ID()] = r
	}

	causesByID := map[string][]stale.ChangedPath{}
	for _, id := range ids {
		label := rep.Labels[id]
		if label == stale.Fresh {
			continue
		}
		r, ok := byID[id]
		if !ok {
			continue
		}
		subj := ""
		if proj, err := doc.ProjectRecord(r); err == nil {
			subj = proj.Metadata["subject"]
		}
		if subj == "" {
			if subjs := cfgSubjects(doc); len(subjs) == 1 {
				subj = subjs[0]
			}
		}
		var causes []stale.ChangedPath
		for _, p := range stale.CitedPaths(doc, r) {
			if c, ok := reasonByPath[subj+"\x00"+p]; ok {
				causes = append(causes, c)
				continue
			}
			for _, c := range rep.Changed {
				if c.Path == p {
					causes = append(causes, c)
					break
				}
			}
		}
		if expired[id] {
			causes = append(causes, stale.ChangedPath{Reason: "expired"})
		}
		causesByID[id] = dedupeCauses(causes)
	}

	for _, id := range ids {
		label := rep.Labels[id]
		r := byID[id]
		if label == stale.Fresh {
			if r.Type == "C" {
				view.freshClaims = append(view.freshClaims, id)
			}
			continue
		}
		kind := "propagated"
		switch {
		case label == stale.Reverified:
			kind = "reverified"
		case direct[id]:
			kind = "direct"
		case propagated[id]:
			kind = "propagated"
		}
		item := staleRecordView{
			ID:     id,
			Type:   r.Type,
			Label:  label,
			Kind:   kind,
			Causes: append([]stale.ChangedPath(nil), causesByID[id]...),
		}
		if proj, err := doc.ProjectRecord(r); err == nil {
			item.Text = firstNonEmpty(proj.Fields["text"], proj.Fields["goal"], proj.Fields["label"])
		}
		if kind == "propagated" {
			via, extra := propagationCauses(id, doc, byID, rep.Labels, causesByID, map[string]bool{})
			item.via = via
			item.Causes = dedupeCauses(append(item.Causes, extra...))
		}
		view.Records = append(view.Records, item)
		if label == stale.Stale {
			switch r.Type {
			case "C":
				view.Claims = append(view.Claims, id)
			case "S":
				view.Summaries = append(view.Summaries, id)
			}
		}
	}
	return view
}

func propagationCauses(id string, doc *aekf.Document, byID map[string]aekf.Record, labels map[string]stale.Label, causesByID map[string][]stale.ChangedPath, seen map[string]bool) ([]string, []stale.ChangedPath) {
	if seen[id] {
		return nil, nil
	}
	seen[id] = true
	r, ok := byID[id]
	if !ok {
		return nil, nil
	}
	proj, err := doc.ProjectRecord(r)
	if err != nil {
		return nil, nil
	}
	var via []string
	var causes []stale.ChangedPath
	seenVia := map[string]bool{}
	for _, field := range []string{"evidence", "basis"} {
		for tok := range strings.SplitSeq(proj.Fields[field], ",") {
			tok = strings.TrimSpace(tok)
			if i := strings.IndexByte(tok, '#'); i >= 0 {
				tok = tok[:i]
			}
			if tok == "" || labels[tok] != stale.Stale || seenVia[tok] {
				continue
			}
			seenVia[tok] = true
			via = append(via, tok)
			causes = append(causes, causesByID[tok]...)
			subVia, subCauses := propagationCauses(tok, doc, byID, labels, causesByID, seen)
			via = append(via, subVia...)
			causes = append(causes, subCauses...)
		}
	}
	return dedupeStrings(via), causes
}

func dedupeCauses(causes []stale.ChangedPath) []stale.ChangedPath {
	seen := map[stale.ChangedPath]bool{}
	out := make([]stale.ChangedPath, 0, len(causes))
	for _, c := range causes {
		if seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
	}
	return out
}

func dedupeStrings(vals []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func cfgSubjects(doc *aekf.Document) []string {
	var ids []string
	seen := map[string]bool{}
	for _, d := range doc.Directives {
		if d.Name != "subject" || len(d.Args) == 0 || d.Args[0] == "" {
			continue
		}
		if seen[d.Args[0]] {
			continue
		}
		seen[d.Args[0]] = true
		ids = append(ids, d.Args[0])
	}
	return ids
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func formatStaleView(view staleView) string {
	var b strings.Builder
	fmt.Fprintf(&b, "== stale: %s ==\n", view.File)
	if view.Mode != "" {
		fmt.Fprintf(&b, "mode: %s\n", view.Mode)
	}
	if len(view.ChangedPaths) == 0 && len(view.Records) == 0 {
		fmt.Fprintln(&b, "(no stale records)")
	}
	if len(view.ChangedPaths) > 0 {
		fmt.Fprintf(&b, "\nChanged paths (%d):\n", len(view.ChangedPaths))
		for _, c := range view.ChangedPaths {
			fmt.Fprintf(&b, "  [%s] %s (%s)\n", c.Subject, c.Path, causeLabel(c.Reason))
		}
	}
	staleN := 0
	for _, r := range view.Records {
		if r.Label == stale.Stale {
			staleN++
		}
	}
	if staleN > 0 {
		fmt.Fprintf(&b, "\nStale records (%d):\n", staleN)
		for _, r := range view.Records {
			if r.Label != stale.Stale {
				continue
			}
			fmt.Fprintf(&b, "  %s %s %s", r.ID, r.Type, r.Kind)
			if len(r.via) > 0 {
				fmt.Fprintf(&b, " via %s", strings.Join(r.via, ", "))
			}
			fmt.Fprintf(&b, "%s\n", formatCauses(r.Causes))
			if r.Text != "" {
				fmt.Fprintf(&b, "    %s\n", r.Text)
			}
		}
	}
	if len(view.Claims) > 0 {
		fmt.Fprintf(&b, "\nAffected claims: %s\n", strings.Join(view.Claims, ", "))
	}
	if len(view.Summaries) > 0 {
		fmt.Fprintf(&b, "\nAffected summaries: %s\n", strings.Join(view.Summaries, ", "))
	}
	if len(view.Reverified) > 0 {
		fmt.Fprintf(&b, "\nReverified: %s\n", strings.Join(view.Reverified, ", "))
	}
	if len(view.freshClaims) > 0 {
		fmt.Fprintf(&b, "\nFresh claims: %s\n", strings.Join(view.freshClaims, ", "))
	}
	return b.String()
}

func causeLabel(reason string) string {
	switch reason {
	case "git":
		return "git diff"
	case "fingerprint":
		return "hash mismatch"
	case "both":
		return "git diff + hash mismatch"
	case "expired":
		return "expired"
	default:
		return reason
	}
}

func formatCauses(causes []stale.ChangedPath) string {
	if len(causes) == 0 {
		return ""
	}
	parts := make([]string, 0, len(causes))
	for _, c := range causes {
		if c.Path == "" {
			parts = append(parts, causeLabel(c.Reason))
			continue
		}
		parts = append(parts, c.Path+" "+causeLabel(c.Reason))
	}
	return ": " + strings.Join(parts, "; ")
}

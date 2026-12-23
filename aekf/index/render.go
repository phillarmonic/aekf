package index

import (
	"errors"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
)

// RenderOptions controls context-pack emission. Budget 0 means no token trim.
type RenderOptions struct {
	Counter  aekf.TokenCounter
	Encoding string
	Focus    []string
	// FocusPaths keeps records whose citations overlap any path or symbol
	// pattern (aekf.RefOverlapsPath), complementing the id-based Focus.
	FocusPaths []string
	Budget     int
}

// Pack is a lean AEKF document produced for an agent.
type Pack struct {
	Encoding string `json:"encoding"`
	Text     string `json:"text"`
	Tokens   int    `json:"tokens"`
	Records  int    `json:"records"`
}

// Render builds a new AEKF context pack from doc. It does not modify doc.
func Render(doc *aekf.Document, opts RenderOptions) (Pack, error) {
	if doc == nil {
		return Pack{}, errors.New("render document is nil")
	}
	count := opts.Counter
	enc := opts.Encoding
	if count == nil {
		count = aekf.HeuristicCounter
		if enc == "" {
			enc = "heuristic"
		}
	}
	if enc == "" {
		enc = "custom"
	}

	keep := renderKeep(doc, opts.Focus, opts.FocusPaths)
	preferSummaries(doc, keep)
	records := orderRecords(doc, keep)
	if opts.Budget > 0 {
		records = trimToBudget(doc, records, opts.Budget, count)
	}
	text := emitPack(doc, records)
	st := aekf.Analyze(text, count, enc)
	return Pack{Text: text, Tokens: st.TotalTokens, Encoding: enc, Records: len(records)}, nil
}

func renderKeep(doc *aekf.Document, focus, focusPaths []string) map[string]bool {
	superseded := map[string]bool{}
	for _, r := range doc.Records {
		if r.Type != "R" {
			continue
		}
		proj, err := doc.ProjectRecord(r)
		if err != nil || proj.Fields["type"] != "supersedes" {
			continue
		}
		if tgt := proj.Fields["target"]; tgt != "" {
			superseded[tgt] = true
		}
	}
	keep := map[string]bool{}
	if len(focus) > 0 {
		for _, id := range focus {
			if id != "" && !superseded[id] {
				keep[id] = true
			}
		}
	}
	if len(focusPaths) > 0 {
		for _, r := range doc.Records {
			id := r.ID()
			if id == "" || superseded[id] {
				continue
			}
			if refOverlapsAny(recordRefs(doc, r), focusPaths) {
				keep[id] = true
			}
		}
	}
	if len(focus) == 0 && len(focusPaths) == 0 {
		latestS := map[string]aekf.Record{}
		for _, r := range doc.Records {
			id := r.ID()
			if id == "" || superseded[id] {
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
				}
			case "D":
				st := proj.Fields["status"]
				if st == "accepted" || st == "implemented" {
					keep[id] = true
				}
			case "N", "Q":
				if proj.Fields["status"] == "open" {
					keep[id] = true
				}
			case "S":
				sc := proj.Fields["scope"]
				if sc == "final" || sc == "handoff" {
					ex := proj.Fields["exploration"]
					prev, ok := latestS[ex]
					if !ok || r.Line >= prev.Line {
						latestS[ex] = r
					}
				}
			case "E":
				keep[id] = true
			}
		}
		for _, r := range latestS {
			keep[r.ID()] = true
		}
	}
	closeRenderKeep(doc, keep)
	return keep
}

func closeRenderKeep(doc *aekf.Document, keep map[string]bool) {
	for {
		n := len(keep)
		for _, r := range doc.Records {
			if !keep[r.ID()] {
				continue
			}
			proj, err := doc.ProjectRecord(r)
			if err != nil {
				continue
			}
			if ex := proj.Fields["exploration"]; ex != "" {
				keep[ex] = true
			}
			for _, field := range []string{"action", "evidence", "basis", "source", "target"} {
				if r.Type == "R" && proj.Fields["type"] == "verifies" && field == "source" {
					continue
				}
				for _, id := range splitPackRefs(proj.Fields[field]) {
					keep[id] = true
				}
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
			if proj.Fields["type"] == "verifies" {
				// The source is an actor id, not a record; keep the edge
				// whenever its verified target is present.
				if keep[proj.Fields["target"]] {
					keep[r.ID()] = true
				}
				continue
			}
			if keep[proj.Fields["source"]] && keep[proj.Fields["target"]] {
				keep[r.ID()] = true
			}
		}
		if len(keep) == n {
			return
		}
	}
}

func preferSummaries(doc *aekf.Document, keep map[string]bool) {
	hasSummary := map[string]bool{}
	done := map[string]bool{}
	needed := map[string]bool{}
	for _, r := range doc.Records {
		if !keep[r.ID()] {
			continue
		}
		proj, err := doc.ProjectRecord(r)
		if err != nil {
			continue
		}
		switch r.Type {
		case "S":
			hasSummary[proj.Fields["exploration"]] = true
		case "E":
			if proj.Fields["status"] == "done" {
				done[r.ID()] = true
			}
		case "C", "H", "D":
			for _, id := range splitPackRefs(proj.Fields["evidence"]) {
				needed[id] = true
			}
			for _, id := range splitPackRefs(proj.Fields["basis"]) {
				needed[id] = true
			}
		}
	}
	for _, r := range doc.Records {
		proj, err := doc.ProjectRecord(r)
		if err != nil {
			continue
		}
		ex := proj.Fields["exploration"]
		if !done[ex] || !hasSummary[ex] {
			continue
		}
		switch r.Type {
		case "A":
			delete(keep, r.ID())
		case "O":
			if !needed[r.ID()] {
				delete(keep, r.ID())
			}
		}
	}
}

func orderRecords(doc *aekf.Document, keep map[string]bool) []aekf.Record {
	var current, rest []aekf.Record
	for _, r := range doc.Records {
		if !keep[r.ID()] {
			continue
		}
		if r.Type == "C" {
			proj, err := doc.ProjectRecord(r)
			if err == nil && proj.Fields["status"] == "current" {
				current = append(current, r)
				continue
			}
		}
		rest = append(rest, r)
	}
	return append(current, rest...)
}

func trimToBudget(doc *aekf.Document, records []aekf.Record, budget int, count aekf.TokenCounter) []aekf.Record {
	for {
		text := emitPack(doc, records)
		if count(text) <= budget || !dropOne(&records) {
			return records
		}
	}
}

func dropOne(records *[]aekf.Record) bool {
	best := -1
	bestRank := 100
	for i, r := range *records {
		rank := dropRank(r.Type)
		if rank >= 100 {
			continue
		}
		if rank < bestRank {
			bestRank = rank
			best = i
		}
	}
	if best < 0 {
		return false
	}
	*records = append((*records)[:best], (*records)[best+1:]...)
	return true
}

func dropRank(t string) int {
	switch t {
	case "A":
		return 0
	case "Q":
		return 1
	case "H":
		return 2
	case "O":
		return 3
	case "F":
		return 4
	case "X":
		return 5
	case "R":
		return 6
	default:
		return 100
	}
}

func emitPack(doc *aekf.Document, records []aekf.Record) string {
	used := map[string]bool{}
	for _, r := range records {
		used[r.Type] = true
	}
	var b strings.Builder
	for _, d := range doc.Directives {
		if d.Name == "schema" && len(d.Args) > 0 && !used[d.Args[0]] {
			continue
		}
		if d.Raw != "" {
			b.WriteString(d.Raw)
			b.WriteByte('\n')
		}
	}
	for _, r := range records {
		if r.Raw != "" {
			b.WriteString(r.Raw)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func splitPackRefs(field string) []string {
	if field == "" {
		return nil
	}
	parts := strings.Split(field, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if i := strings.IndexByte(p, '#'); i >= 0 {
			p = p[:i]
		}
		if p == "" || strings.Contains(p, "://") || strings.HasPrefix(p, "loc:") || strings.HasPrefix(p, "sym:") {
			continue
		}
		out = append(out, p)
	}
	return out
}

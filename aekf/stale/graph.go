package stale

import (
	"maps"
	"slices"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
)

type graph struct {
	// forward: from stale source along supports and evidence/basis citations
	out map[string][]string
	// derived_from: stale target ⇒ stale source (reverse of the R edge)
	derivedFrom map[string][]string // target id -> sources (the derived records)
	reverifies  [][2]string         // source, target
}

func buildGraph(doc *aekf.Document) graph {
	g := graph{
		out:         map[string][]string{},
		derivedFrom: map[string][]string{},
	}
	add := func(m map[string][]string, from, to string) {
		if from == "" || to == "" || from == to {
			return
		}
		if slices.Contains(m[from], to) {
			return
		}
		m[from] = append(m[from], to)
	}

	for _, r := range doc.Records {
		proj, err := doc.ProjectRecord(r)
		if err != nil {
			continue
		}
		switch r.Type {
		case "R":
			src, typ, tgt := proj.Fields["source"], proj.Fields["type"], proj.Fields["target"]
			switch typ {
			case "supports":
				add(g.out, src, tgt)
			case "derived_from":
				add(g.derivedFrom, tgt, src)
			case "reverifies":
				g.reverifies = append(g.reverifies, [2]string{src, tgt})
			}
		default:
			for _, field := range []string{"evidence", "basis"} {
				for _, tok := range splitRefs(proj.Fields[field]) {
					base := stripFragment(tok)
					if base == "" || strings.Contains(base, ":") {
						continue
					}
					add(g.out, base, r.ID())
				}
			}
		}
	}
	return g
}

func propagate(hits map[string]bool, g graph, blocked map[string]bool) map[string]bool {
	stale := map[string]bool{}
	var queue []string
	for id := range hits {
		if blocked[id] {
			continue
		}
		stale[id] = true
		queue = append(queue, id)
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, nxt := range g.out[id] {
			if blocked[nxt] || stale[nxt] {
				continue
			}
			stale[nxt] = true
			queue = append(queue, nxt)
		}
		for _, nxt := range g.derivedFrom[id] {
			if blocked[nxt] || stale[nxt] {
				continue
			}
			stale[nxt] = true
			queue = append(queue, nxt)
		}
	}
	return stale
}

func applyReverifies(stale map[string]bool, hits map[string]bool, g graph) (map[string]bool, map[string]bool) {
	remaining := maps.Clone(hits)
	reverified := map[string]bool{}
	changed := true
	for changed {
		changed = false
		for _, edge := range g.reverifies {
			src, tgt := edge[0], edge[1]
			if stale[src] {
				continue
			}
			if !stale[tgt] && !remaining[tgt] {
				continue
			}
			if reverified[tgt] {
				continue
			}
			delete(stale, tgt)
			delete(remaining, tgt)
			reverified[tgt] = true
			changed = true
		}
		if changed {
			stale = propagate(remaining, g, reverified)
			for id := range reverified {
				if stale[id] {
					delete(reverified, id)
				}
			}
		}
	}
	return stale, reverified
}

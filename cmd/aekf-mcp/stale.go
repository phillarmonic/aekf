package main

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/stale"
)

type staleInput struct {
	Path    string `json:"path" jsonschema:"AEKF file under the memory root"`
	Rev     string `json:"rev,omitempty" jsonschema:"git revision to compare against the subject pin (default HEAD)"`
	PinOnly bool   `json:"pin_only,omitempty" jsonschema:"git-pin-only semantics: skip the fingerprint detector inside git work trees"`
}

type staleOutput struct {
	Labels     map[string]stale.Label         `json:"labels"`
	Trust      map[string]aekf.TrustTier      `json:"trust"`
	Causes     map[string][]stale.ChangedPath `json:"causes"`
	Mode       string                         `json:"mode,omitempty"`
	Changed    []stale.ChangedPath            `json:"changed_paths"`
	DirectHits []string                       `json:"direct_hits"`
	Propagated []string                       `json:"propagated"`
	Expired    []string                       `json:"expired"`
	Reverified []string                       `json:"reverified,omitempty"`
}

func (m *Memory) memoryStale(_ context.Context, _ *mcp.CallToolRequest, in staleInput) (*mcp.CallToolResult, staleOutput, error) {
	abs, err := m.resolve(in.Path)
	if err != nil {
		return nil, staleOutput{}, err
	}
	cfg := m.freshnessCfg(in.Rev, in.PinOnly)
	rep, err := m.reportFor(abs, cfg)
	if err != nil {
		return nil, staleOutput{}, err
	}
	// #nosec G304 -- path is confined to the memory root
	src, err := os.ReadFile(abs)
	if err != nil {
		return nil, staleOutput{}, err
	}
	doc, _, err := aekf.Parse(strings.NewReader(string(src)))
	if err != nil {
		return nil, staleOutput{}, err
	}
	out := staleOutput{
		Mode:       rep.Mode,
		Labels:     rep.Labels,
		Changed:    rep.Changed,
		DirectHits: rep.DirectHits,
		Propagated: rep.Propagated,
		Expired:    rep.Expired,
		Reverified: rep.Reverified,
	}
	staleIDs := map[string]bool{}
	for id, label := range rep.Labels {
		if label == stale.Stale {
			staleIDs[id] = true
		}
	}
	now := cfg.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	out.Trust = aekf.TrustTiers(doc, staleIDs, now)
	out.Causes = staleCauses(doc, rep)
	return nil, out, nil
}

// staleCauses maps each non-fresh record id to the paths or expiry deadline
// that made it stale.
func staleCauses(doc *aekf.Document, rep stale.Report) map[string][]stale.ChangedPath {
	causes := map[string][]stale.ChangedPath{}
	expired := map[string]bool{}
	for _, id := range rep.Expired {
		expired[id] = true
	}
	changedByPath := map[string][]stale.ChangedPath{}
	for _, c := range rep.Changed {
		changedByPath[c.Path] = append(changedByPath[c.Path], c)
	}
	byID := map[string]aekf.Record{}
	for _, r := range doc.Records {
		if id := r.ID(); id != "" {
			byID[id] = r
		}
	}
	for id, label := range rep.Labels {
		if label == stale.Fresh {
			continue
		}
		r, ok := byID[id]
		if !ok {
			continue
		}
		var list []stale.ChangedPath
		for _, p := range stale.CitedPaths(doc, r) {
			list = append(list, changedByPath[p]...)
		}
		if expired[id] {
			list = append(list, stale.ChangedPath{Reason: "expired"})
		}
		if len(list) > 0 {
			causes[id] = list
		}
	}
	return causes
}

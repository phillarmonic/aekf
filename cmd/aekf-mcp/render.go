package main

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/index"
)

type renderInput struct {
	Path          string   `json:"path" jsonschema:"AEKF file under the memory root"`
	Encoding      string   `json:"encoding,omitempty" jsonschema:"tiktoken encoding name"`
	Focus         []string `json:"focus,omitempty" jsonschema:"record ids to keep; empty uses Section 14 defaults"`
	Budget        int      `json:"budget,omitempty" jsonschema:"max tokens; 0 means no trim"`
	IncludeUnsafe bool     `json:"include_unsafe,omitempty" jsonschema:"include disputed, stale, or unverified claims; default excludes them"`
}

func (m *Memory) memoryRender(_ context.Context, _ *mcp.CallToolRequest, in renderInput) (*mcp.CallToolResult, index.Pack, error) {
	abs, err := m.resolve(in.Path)
	if err != nil {
		return nil, index.Pack{}, err
	}
	// #nosec G304 -- path is confined to the memory root
	src, err := os.ReadFile(abs)
	if err != nil {
		return nil, index.Pack{}, err
	}
	doc, issues, err := aekf.Parse(strings.NewReader(string(src)))
	if err != nil {
		return nil, index.Pack{}, err
	}
	if aekf.HasErrors(issues) {
		return nil, index.Pack{}, errors.New("document has parse errors; run aekf lint")
	}
	count, encName, err := aekf.DefaultCounter(in.Encoding)
	if err != nil {
		count = aekf.HeuristicCounter
		encName = "heuristic"
	}
	pack, err := index.Render(doc, index.RenderOptions{
		Budget:   in.Budget,
		Counter:  count,
		Encoding: encName,
		Focus:    in.Focus,
	})
	if err != nil {
		return nil, index.Pack{}, err
	}
	if in.IncludeUnsafe {
		return nil, pack, nil
	}
	// Reuse the same freshness cache and per-process memo as memory_query and
	// memory_stale, so a long-lived server answers repeat renders without
	// re-evaluating staleness.
	labels, staleErr := m.labelsFor(abs, m.freshnessCfg("", false))
	if staleErr != nil {
		return nil, index.Pack{}, staleErr
	}
	pack.Text = stripUnsafeClaimLines(pack.Text, labels, false)
	pack.Records = countDataRecords(pack.Text)
	pack.Tokens = count(pack.Text)
	return nil, pack, nil
}

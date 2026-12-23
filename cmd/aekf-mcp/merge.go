package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/journal"
)

type mergeInput struct {
	Output           string   `json:"output" jsonschema:"new output path under the memory root; must not already exist"`
	CreatedAt        string   `json:"created_at,omitempty" jsonschema:"@merge created_at (default now, YYYYMMDDTHHMMSSZ)"`
	SourceID         string   `json:"source_id,omitempty" jsonschema:"@snapshot source_id for compacted merge"`
	Keep             string   `json:"keep,omitempty" jsonschema:"comma-separated record types to retain even when unreferenced (for example Q,X)"`
	Documents        []string `json:"documents" jsonschema:"input journal paths under the memory root"`
	Full             bool     `json:"full,omitempty" jsonschema:"keep every input record and omit @snapshot"`
	Explain          bool     `json:"explain,omitempty" jsonschema:"include per-record keep reasons in the retention report"`
	KeepFingerprints bool     `json:"keep_fingerprints,omitempty" jsonschema:"retain fingerprint entries even when no kept record cites that path"`
}

type mergeOutput struct {
	Retention *journal.RetentionReport `json:"retention"`
	Path      string                   `json:"path"`
	Kind      string                   `json:"kind"`
}

func (m *Memory) memoryMerge(_ context.Context, _ *mcp.CallToolRequest, in mergeInput) (*mcp.CallToolResult, mergeOutput, error) {
	if len(in.Documents) == 0 {
		return nil, mergeOutput{}, errors.New("documents is required")
	}
	outAbs, err := m.resolve(in.Output)
	if err != nil {
		return nil, mergeOutput{}, err
	}
	if _, statErr := os.Stat(outAbs); statErr == nil {
		return nil, mergeOutput{}, fmt.Errorf("output %s already exists", in.Output)
	} else if !os.IsNotExist(statErr) {
		return nil, mergeOutput{}, statErr
	}

	docs := make([]*aekf.Document, 0, len(in.Documents))
	for _, d := range in.Documents {
		abs, resErr := m.resolve(d)
		if resErr != nil {
			return nil, mergeOutput{}, resErr
		}
		if abs == outAbs {
			return nil, mergeOutput{}, errors.New("merge output must not be an input journal")
		}
		// #nosec G304 -- path is confined to the memory root
		src, readErr := os.ReadFile(abs)
		if readErr != nil {
			return nil, mergeOutput{}, readErr
		}
		doc, issues, parseErr := aekf.Parse(strings.NewReader(string(src)))
		if parseErr != nil {
			return nil, mergeOutput{}, parseErr
		}
		if aekf.HasErrors(issues) {
			return nil, mergeOutput{}, fmt.Errorf("%s: document has errors; run aekf lint", d)
		}
		docs = append(docs, doc)
	}

	createdAt := in.CreatedAt
	if createdAt == "" {
		createdAt = time.Now().UTC().Format("20060102T150405Z")
	}
	res, err := journal.Merge(docs, journal.MergeOptions{
		CreatedAt:        createdAt,
		Compact:          !in.Full,
		SourceID:         in.SourceID,
		KeepTypes:        splitMergeKeep(in.Keep),
		Explain:          in.Explain,
		KeepFingerprints: in.KeepFingerprints,
	})
	if err != nil {
		return nil, mergeOutput{}, err
	}
	if aekf.HasErrors(res.Issues) {
		return nil, mergeOutput{}, errors.New("merge output is not a valid AEKF document")
	}
	if err := os.WriteFile(outAbs, []byte(res.Text), 0o600); err != nil {
		return nil, mergeOutput{}, err
	}
	// The merged snapshot is new content; drop any cached freshness for the
	// output and its inputs so nothing serves labels computed before the
	// merge (the inputs themselves are append-only and unchanged, but the
	// snapshot's citation graph is what freshness now tracks).
	affected := []string{outAbs}
	for _, d := range in.Documents {
		if abs, resErr := m.resolve(d); resErr == nil {
			affected = append(affected, abs)
		}
	}
	m.invalidateFreshness(affected...)
	kind := "merged snapshot"
	if in.Full {
		kind = "merge"
	}
	return nil, mergeOutput{Path: outAbs, Kind: kind, Retention: res.Retention}, nil
}

func splitMergeKeep(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return []string{s}
}

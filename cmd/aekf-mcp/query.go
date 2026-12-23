package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/embed"
	"github.com/phillarmonic/aekf/aekf/index"
	"github.com/phillarmonic/aekf/aekf/stale"
)

type queryInput struct {
	Path          string   `json:"path,omitempty" jsonschema:"path substring"`
	Model         string   `json:"model,omitempty" jsonschema:"embedding model id"`
	Status        string   `json:"status,omitempty" jsonschema:"record status"`
	Topic         string   `json:"topic,omitempty" jsonschema:"topic tag"`
	Subject       string   `json:"subject,omitempty" jsonschema:"subject tag"`
	Entity        string   `json:"entity,omitempty" jsonschema:"entity id, name, or canonical_key"`
	Freshness     string   `json:"freshness,omitempty" jsonschema:"fresh, stale, or reverified"`
	MinTrust      string   `json:"min_trust,omitempty" jsonschema:"minimum trust tier: unverified, machine-confirmed, or human-reviewed"`
	Symbol        string   `json:"symbol,omitempty" jsonschema:"symbol substring"`
	Semantic      string   `json:"semantic,omitempty" jsonschema:"optional cosine-rank query text"`
	Documents     []string `json:"documents,omitempty" jsonschema:"AEKF paths under the memory root"`
	Types         []string `json:"types,omitempty" jsonschema:"record types"`
	Limit         int      `json:"limit,omitempty" jsonschema:"keep the top N ranked hits when semantic is set; 0 keeps all"`
	Mock          bool     `json:"mock,omitempty" jsonschema:"use deterministic local vectors instead of HTTP"`
	IncludeUnsafe bool     `json:"include_unsafe,omitempty" jsonschema:"include disputed, stale, or unverified claims; default excludes them"`
	PinOnly       bool     `json:"pin_only,omitempty" jsonschema:"git-pin-only semantics: skip the fingerprint detector inside git work trees"`
}

func (m *Memory) memoryQuery(ctx context.Context, _ *mcp.CallToolRequest, in queryInput) (*mcp.CallToolResult, index.Answer, error) {
	f := index.Filter{
		Types:   in.Types,
		Status:  in.Status,
		Topic:   in.Topic,
		Subject: in.Subject,
		Entity:  in.Entity,
		Path:    in.Path,
		Symbol:  in.Symbol,
		Stale:   stale.Config{WorkDir: m.Root, PinOnly: in.PinOnly},
	}
	if in.Freshness != "" {
		lab := stale.Label(in.Freshness)
		switch lab {
		case stale.Fresh, stale.Stale, stale.Reverified:
			f.Freshness = lab
		default:
			return nil, index.Answer{}, fmt.Errorf("unknown freshness %q (want fresh, stale, or reverified)", in.Freshness)
		}
	}
	if in.MinTrust != "" {
		tier, ok := aekf.ParseTrustTier(in.MinTrust)
		if !ok {
			return nil, index.Answer{}, fmt.Errorf("unknown minimum trust tier %q (want unverified, machine-confirmed, or human-reviewed)", in.MinTrust)
		}
		f.MinTrust = tier
	}
	var docs []string
	for _, d := range in.Documents {
		abs, err := m.resolve(d)
		if err != nil {
			return nil, index.Answer{}, err
		}
		docs = append(docs, abs)
	}
	if len(docs) > 0 {
		for _, p := range docs {
			if _, err := m.DB.Ingest(p); err != nil {
				return nil, index.Answer{}, err
			}
		}
		f.Documents = docs
	}
	if in.Semantic != "" {
		model := in.Model
		if model == "" {
			model = embed.DefaultModel
		}
		var provider embed.Provider
		if in.Mock {
			provider = &embed.Mock{Dim: 8, Model: model}
		} else {
			provider = embed.NewHTTP(embed.HTTPConfig{
				URL:    os.Getenv("AEKF_EMBED_URL"),
				APIKey: firstNonEmptyEnv("AEKF_EMBED_API_KEY", "OPENAI_API_KEY"),
			})
		}
		ans, err := embed.Search(ctx, m.DB, provider, in.Semantic, f, embed.SearchOptions{
			Model: model,
			Limit: in.Limit,
		})
		if err != nil {
			return nil, index.Answer{}, err
		}
		return nil, guardQuery(ans, in.IncludeUnsafe), nil
	}
	ans, err := m.DB.Query(f)
	if err != nil {
		return nil, index.Answer{}, err
	}
	return nil, guardQuery(ans, in.IncludeUnsafe), nil
}

func firstNonEmptyEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

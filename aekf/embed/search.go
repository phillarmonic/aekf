package embed

import (
	"context"
	"errors"
	"sort"

	"github.com/phillarmonic/aekf/aekf/index"
)

// SearchOptions control semantic ranking after a structural query.
type SearchOptions struct {
	Model       string
	QueryVector []float32
	Limit       int
}

// Search applies index.Query filters, then ranks hits by dot product against
// stored unit vectors. Hits without a matching-length vector are omitted.
func Search(ctx context.Context, db *index.DB, p Provider, query string, f index.Filter, opts SearchOptions) (index.Answer, error) {
	if db == nil {
		return index.Answer{}, errors.New("embed: nil catalog")
	}
	qvec := opts.QueryVector
	if len(qvec) == 0 {
		if p == nil {
			return index.Answer{}, errors.New("embed: semantic query needs a provider or QueryVector")
		}
		text := query
		if text == "" {
			return index.Answer{}, errors.New("embed: empty semantic query")
		}
		model := opts.Model
		if model == "" {
			model = DefaultModel
		}
		resp, err := p.Embed(ctx, Request{Model: model, Input: []string{text}})
		if err != nil {
			return index.Answer{}, err
		}
		if len(resp.Vectors) != 1 {
			return index.Answer{}, errors.New("embed: expected one query vector")
		}
		qvec = resp.Vectors[0]
	}
	qvec, err := index.Normalize(qvec)
	if err != nil {
		return index.Answer{}, err
	}
	qdim := len(qvec)
	ans, err := db.Query(f)
	if err != nil {
		return index.Answer{}, err
	}
	if !ans.Explored {
		return ans, nil
	}
	stored, err := db.ListEmbeddings(f.Documents)
	if err != nil {
		return index.Answer{}, err
	}
	byKey := make(map[string][]float32, len(stored))
	byModel := make(map[string][]float32, len(stored))
	for _, e := range stored {
		key := e.Document + "\x00" + e.RecordID
		if e.Model == opts.Model {
			byKey[key] = e.Vector
		} else if _, ok := byModel[key]; !ok {
			byModel[key] = e.Vector
		}
	}
	for key, vec := range byModel {
		if _, ok := byKey[key]; !ok {
			byKey[key] = vec
		}
	}
	ranked := make([]index.Hit, 0, len(ans.Hits))
	for _, h := range ans.Hits {
		vec, ok := byKey[h.Document+"\x00"+h.ID]
		if !ok || len(vec) != qdim {
			continue
		}
		h.Score = index.Dot(qvec, vec)
		ranked = append(ranked, h)
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].Score == ranked[j].Score {
			if ranked[i].Document == ranked[j].Document {
				return ranked[i].ID < ranked[j].ID
			}
			return ranked[i].Document < ranked[j].Document
		}
		return ranked[i].Score > ranked[j].Score
	})
	if opts.Limit > 0 && len(ranked) > opts.Limit {
		ranked = ranked[:opts.Limit]
	}
	return index.Summarize(ranked), nil
}

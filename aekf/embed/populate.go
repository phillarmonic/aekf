package embed

import (
	"context"
	"errors"
	"fmt"

	"github.com/phillarmonic/aekf/aekf/index"
)

// defaultBatch is the provider request chunk size when Options.BatchSize is 0.
const defaultBatch = 64

// Options control Populate.
type Options struct {
	Model     string
	Documents []string
	BatchSize int
	Force     bool
}

// Result counts writes versus skipped existing rows.
type Result struct {
	Model    string `json:"model"`
	Embedded int    `json:"embedded"`
	Skipped  int    `json:"skipped"`
	Total    int    `json:"total"`
}

// Populate embeds Q/O/H/C/D/S records and upserts BLOBs keyed by
// (document, record_id, text_hash, model). A record whose current text
// already has a vector for the same model is skipped unless Force is set.
// Provider calls are chunked into fixed-size batches (Options.BatchSize,
// default 64). AEKF files are not modified.
func Populate(ctx context.Context, db *index.DB, p Provider, opts Options) (Result, error) {
	if p == nil {
		return Result{}, errors.New("embed: nil provider")
	}
	if db == nil {
		return Result{}, errors.New("embed: nil catalog")
	}
	batch := opts.BatchSize
	if batch <= 0 {
		batch = defaultBatch
	}
	model := opts.Model
	if model == "" {
		model = DefaultModel
	}

	rows, err := db.EmbeddableRecords(index.EmbeddableFilter{Documents: opts.Documents})
	if err != nil {
		return Result{}, err
	}

	// Which (document, record_id) already carry a live vector for this model?
	// ListEmbeddings joins on the current record text hash, so a row appears
	// here only when its stored text matches what the record says today.
	have := map[string]bool{}
	if !opts.Force {
		stored, err := db.ListEmbeddings(opts.Documents)
		if err != nil {
			return Result{}, err
		}
		for _, e := range stored {
			if e.Model == model {
				have[e.Document+"\x00"+e.RecordID] = true
			}
		}
	}

	var pending []index.Embeddable
	skipped := 0
	for _, row := range rows {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		if have[row.Document+"\x00"+row.RecordID] {
			skipped++
			continue
		}
		pending = append(pending, row)
	}

	embedded := 0
	for i := 0; i < len(pending); i += batch {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		end := min(i+batch, len(pending))
		chunk := pending[i:end]
		inputs := make([]string, len(chunk))
		for j, row := range chunk {
			inputs[j] = row.Text
		}
		resp, embedErr := p.Embed(ctx, Request{Model: model, Input: inputs})
		if embedErr != nil {
			return Result{}, embedErr
		}
		if len(resp.Vectors) != len(chunk) {
			return Result{}, fmt.Errorf("embed: got %d vectors for %d texts", len(resp.Vectors), len(chunk))
		}
		storedModel := resp.Model
		if storedModel == "" {
			storedModel = model
		}
		batch := make([]index.Embedding, len(chunk))
		for j, row := range chunk {
			batch[j] = index.Embedding{
				Document: row.Document,
				RecordID: row.RecordID,
				Model:    storedModel,
				Dim:      len(resp.Vectors[j]),
				Vector:   resp.Vectors[j],
			}
		}
		if putErr := db.PutEmbeddings(batch); putErr != nil {
			return Result{}, fmt.Errorf("store batch: %w", putErr)
		}
		embedded += len(chunk)
	}
	return Result{Embedded: embedded, Skipped: skipped, Total: embedded + skipped, Model: model}, nil
}

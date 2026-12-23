package embed

import (
	"context"
	"errors"
	"hash/fnv"
)

// Mock is a deterministic in-process provider for tests.
type Mock struct {
	Model string
	Dim   int
	Calls int
}

// Embed implements Provider. Each input hashes to a unit-ish vector of Dim
// float32 values so store/retrieve tests do not need a network.
func (m *Mock) Embed(ctx context.Context, req Request) (Response, error) {
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	if len(req.Input) == 0 {
		return Response{}, errors.New("embed: empty input")
	}
	dim := m.Dim
	if dim <= 0 {
		dim = 8
	}
	model := req.Model
	if model == "" {
		model = m.Model
	}
	if model == "" {
		model = "mock"
	}
	m.Calls++
	vectors := make([][]float32, len(req.Input))
	for i, text := range req.Input {
		vectors[i] = hashVector(text, dim)
	}
	return Response{Model: model, Vectors: vectors}, nil
}

func hashVector(text string, dim int) []float32 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(text))
	seed := h.Sum64()
	out := make([]float32, dim)
	for i := range dim {
		seed = seed*6364136223846793005 + 1
		out[i] = float32(seed&0xffff)/32768 - 1
	}
	return out
}

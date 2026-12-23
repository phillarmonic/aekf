package embed

import "context"

// Request is one embedding call. Input order is preserved in Response.Vectors.
type Request struct {
	Model string
	Input []string
}

// Response holds one vector per input string.
type Response struct {
	Model   string
	Vectors [][]float32
}

// Provider turns texts into vectors.
type Provider interface {
	Embed(ctx context.Context, req Request) (Response, error)
}

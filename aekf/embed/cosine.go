package embed

import (
	"errors"
	"math"
)

// Cosine returns the cosine similarity of two equal-length vectors.
func Cosine(a, b []float32) (float32, error) {
	if len(a) == 0 || len(b) == 0 {
		return 0, errors.New("cosine: empty vector")
	}
	if len(a) != len(b) {
		return 0, errors.New("cosine: dimension mismatch")
	}
	var dot, na, nb float64
	for i := range a {
		av := float64(a[i])
		bv := float64(b[i])
		dot += av * bv
		na += av * av
		nb += bv * bv
	}
	if na == 0 || nb == 0 {
		return 0, errors.New("cosine: zero vector")
	}
	return float32(dot / (math.Sqrt(na) * math.Sqrt(nb))), nil
}

package embed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/aekf/aekf/index"
)

var benchSizes = []int{1000, 10_000, 100_000}

func benchmarkSizes(tb testing.TB) []int {
	tb.Helper()
	if testing.Short() {
		return []int{1000, 10_000}
	}
	return benchSizes
}

func openEmbeddedCatalog(tb testing.TB, n int) *index.DB {
	tb.Helper()
	dir := tb.TempDir()
	src := filepath.Join(dir, "log.aekf")
	var b strings.Builder
	b.Grow(n*48 + 128)
	b.WriteString("@aekf|1\nE|e1|g1|20260715T102200Z|open|goal\nO|o1|e1|a1|loc:x#L1|seen\n")
	texts := make([]string, n)
	for i := 1; i <= n; i++ {
		texts[i-1] = fmt.Sprintf("claim %d", i)
		fmt.Fprintf(&b, "C|c%d|e1|o1|%s|0.9|current\n", i, texts[i-1])
	}
	if err := os.WriteFile(src, []byte(b.String()), 0o644); err != nil {
		tb.Fatal(err)
	}
	db, err := index.Open(":memory:")
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = db.Close() })
	if _, err := db.Rebuild([]string{src}); err != nil {
		tb.Fatal(err)
	}
	rows := make([]index.Embedding, n)
	for i := 1; i <= n; i++ {
		text := texts[i-1]
		sum := sha256.Sum256([]byte(text))
		rows[i-1] = index.Embedding{
			Document: src,
			RecordID: fmt.Sprintf("c%d", i),
			TextHash: hex.EncodeToString(sum[:]),
			Model:    "bench",
			Dim:      8,
			Vector:   hashVector(text, 8),
		}
	}
	if err := db.PutEmbeddings(rows); err != nil {
		tb.Fatal(err)
	}
	return db
}

func BenchmarkSemanticRank(b *testing.B) {
	q := hashVector("token rotation", 8)
	for _, n := range benchmarkSizes(b) {
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			db := openEmbeddedCatalog(b, n)
			opts := SearchOptions{Model: "bench", QueryVector: q, Limit: 20}
			b.ResetTimer()
			for b.Loop() {
				ans, err := Search(context.Background(), db, nil, "", index.Filter{Types: []string{"C"}, SkipFresh: true}, opts)
				if err != nil {
					b.Fatal(err)
				}
				if len(ans.Hits) == 0 {
					b.Fatal("no ranked hits")
				}
			}
		})
	}
}

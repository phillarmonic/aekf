package index

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/aekf/aekf/stale"
)

var benchSizes = []int{1000, 10_000, 100_000}

func benchmarkSizes(tb testing.TB) []int {
	tb.Helper()
	if testing.Short() {
		return []int{1000, 10_000}
	}
	return benchSizes
}

func writeClaimCatalog(tb testing.TB, n int, fingerprint bool) (src string, dir string) {
	tb.Helper()
	dir = tb.TempDir()
	src = filepath.Join(dir, "log.aekf")
	var b strings.Builder
	b.Grow(n*48 + 256)
	b.WriteString("@aekf|1\n")
	if fingerprint {
		rel := "auth/session.go"
		abs := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			tb.Fatal(err)
		}
		body := []byte("old bytes\n")
		if err := os.WriteFile(abs, body, 0o644); err != nil {
			tb.Fatal(err)
		}
		sum := sha256.Sum256(body)
		fmt.Fprintf(&b, "@def|agent|g1|researcher\n@def|source|src1|repository\n@subject|auth|v1|%s\n@fingerprint|auth|%s|sha256:%s\n", escapeAEKF(dir), rel, hex.EncodeToString(sum[:]))
	}
	b.WriteString("E|e1|g1|20260715T102200Z|open|goal\n")
	b.WriteString("O|o1|e1|a1|loc:auth/session.go#L1|seen\n")
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "C|c%d|e1|o1|claim %d|0.9|current\n", i, i)
	}
	if err := os.WriteFile(src, []byte(b.String()), 0o644); err != nil {
		tb.Fatal(err)
	}
	return src, dir
}

func openClaimCatalog(tb testing.TB, n int, fingerprint bool) (*DB, string, string) {
	tb.Helper()
	src, dir := writeClaimCatalog(tb, n, fingerprint)
	db, err := Open(":memory:")
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = db.Close() })
	if _, err := db.Rebuild([]string{src}); err != nil {
		tb.Fatal(err)
	}
	return db, src, dir
}

func BenchmarkQueryStructural(b *testing.B) {
	for _, n := range benchmarkSizes(b) {
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			db, _, _ := openClaimCatalog(b, n, false)
			b.ResetTimer()
			for b.Loop() {
				ans, err := db.Query(Filter{Types: []string{"C"}, SkipFresh: true})
				if err != nil {
					b.Fatal(err)
				}
				if len(ans.Hits) != n {
					b.Fatalf("hits = %d want %d", len(ans.Hits), n)
				}
			}
		})
	}
}

func BenchmarkFreshnessCacheHit(b *testing.B) {
	for _, n := range benchmarkSizes(b) {
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			db, _, dir := openClaimCatalog(b, n, true)
			cfg := stale.Config{WorkDir: dir}
			if _, err := db.Query(Filter{Types: []string{"C"}, Stale: cfg}); err != nil {
				b.Fatal(err)
			}
			b.ResetTimer()
			for b.Loop() {
				if _, err := db.Query(Filter{Types: []string{"C"}, Stale: cfg}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkFreshnessCacheMiss(b *testing.B) {
	for _, n := range benchmarkSizes(b) {
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			db, src, dir := openClaimCatalog(b, n, true)
			cfg := stale.Config{WorkDir: dir}
			b.ResetTimer()
			for b.Loop() {
				if err := db.InvalidateFreshness(src); err != nil {
					b.Fatal(err)
				}
				if _, err := db.Query(Filter{Types: []string{"C"}, Stale: cfg}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

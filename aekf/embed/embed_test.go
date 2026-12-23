package embed

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/aekf/aekf/index"
)

func TestMockPopulateStoreRetrieve(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := `@aekf|1
E|e1|g1|20260715T102200Z|open|Find why session refresh fails
Q|q1|e1|Why does refresh fail intermittently?|open
O|o1|e1|a1|f1#L1|Token persistence occurs after rotation
C|c1|e1|o1|Token refresh is not atomic|0.94|current
D|d1|e1|c1|Persist and rotate inside one transaction|accepted
S|s1|e1|final|Refresh failures caused by non-atomic rotation
R|r1|o1|supports|c1|0.98
F|f1|sha256:ab|text/plain|blob://ab|n
`
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := index.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, rebuildErr := db.Rebuild([]string{src}); rebuildErr != nil {
		t.Fatal(rebuildErr)
	}

	mock := &Mock{Dim: 4, Model: "mock-v1"}
	res, err := Populate(context.Background(), db, mock, Options{Model: "mock-v1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Embedded != 5 || res.Skipped != 0 || res.Total != 5 {
		t.Fatalf("first populate %+v (want 5 Q/O/C/D/S)", res)
	}
	got, ok, err := db.GetEmbedding(src, "c1")
	if err != nil || !ok {
		t.Fatalf("get c1: ok=%v err=%v", ok, err)
	}
	if got.Model != "mock-v1" || got.Dim != 4 || len(got.Vector) != 4 {
		t.Fatalf("stored %+v", got)
	}

	again, err := Populate(context.Background(), db, mock, Options{Model: "mock-v1"})
	if err != nil {
		t.Fatal(err)
	}
	if again.Embedded != 0 || again.Skipped != 5 || again.Total != 5 {
		t.Fatalf("skip existing %+v", again)
	}

	forced, err := Populate(context.Background(), db, mock, Options{Model: "mock-v1", Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if forced.Embedded != 5 || forced.Skipped != 0 {
		t.Fatalf("force %+v", forced)
	}
}

// recordingProvider records each request's input length so batch boundary
// correctness can be asserted.
type recordingProvider struct {
	sizes []int
	Mock
}

func (r *recordingProvider) Embed(ctx context.Context, req Request) (Response, error) {
	r.sizes = append(r.sizes, len(req.Input))
	return r.Mock.Embed(ctx, req)
}

func TestPopulateBatchesAtBoundary(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	var body strings.Builder
	body.WriteString("@aekf|1\nE|e1|g1|20260715T102200Z|open|goal\n")
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&body, "C|c%d|e1|o%d|Claim number %d|0.9|current\n", i, i, i)
	}
	if err := os.WriteFile(src, []byte(body.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := index.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, rebuildErr := db.Rebuild([]string{src}); rebuildErr != nil {
		t.Fatal(rebuildErr)
	}

	p := &recordingProvider{Dim: 4, Model: "mock-batch"}
	res, err := Populate(context.Background(), db, p, Options{Model: "mock-batch", BatchSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if res.Embedded != 5 || res.Skipped != 0 {
		t.Fatalf("batch populate %+v", res)
	}
	if got := len(p.sizes); got != 3 {
		t.Fatalf("provider calls = %d (want 3 for 5 items at batch 2)", got)
	}
	for i, size := range p.sizes {
		want := 2
		if i == 2 {
			want = 1
		}
		if size != want {
			t.Fatalf("batch %d had %d inputs, want %d", i, size, want)
		}
	}

	// Second run with a fresh provider instance embeds nothing.
	again := &recordingProvider{Dim: 4, Model: "mock-batch"}
	res, err = Populate(context.Background(), db, again, Options{Model: "mock-batch", BatchSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if res.Embedded != 0 || res.Skipped != 5 {
		t.Fatalf("second run %+v", res)
	}
	if len(again.sizes) != 0 {
		t.Fatalf("second run made %d provider calls", len(again.sizes))
	}

	// -force re-embeds every eligible record.
	forced := &recordingProvider{Dim: 4, Model: "mock-batch"}
	res, err = Populate(context.Background(), db, forced, Options{Model: "mock-batch", BatchSize: 2, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Embedded != 5 || res.Skipped != 0 {
		t.Fatalf("force %+v", res)
	}
	if len(forced.sizes) != 3 {
		t.Fatalf("force provider calls = %d", len(forced.sizes))
	}
}

func TestHTTPProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			t.Errorf("path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("auth %q", r.Header.Get("Authorization"))
		}
		raw, _ := io.ReadAll(r.Body)
		var req openaiReq
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Fatal(err)
		}
		if len(req.Input) != 2 {
			t.Fatalf("input %#v", req.Input)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": req.Model,
			"data": []map[string]any{
				{"index": 0, "embedding": []float64{1, 0}},
				{"index": 1, "embedding": []float64{0, 1}},
			},
		})
	}))
	t.Cleanup(srv.Close)

	p := NewHTTP(HTTPConfig{URL: srv.URL, APIKey: "test-key", HTTPClient: srv.Client()})
	resp, err := p.Embed(context.Background(), Request{Model: "nomic", Input: []string{"a", "b"}})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Model != "nomic" || len(resp.Vectors) != 2 || resp.Vectors[0][0] != 1 || resp.Vectors[1][1] != 1 {
		t.Fatalf("%+v", resp)
	}
}

func TestCosineAndSemanticRank(t *testing.T) {
	same, err := Cosine([]float32{1, 0}, []float32{1, 0})
	if err != nil || same < 0.999 {
		t.Fatalf("same = %v %v", same, err)
	}
	orth, err := Cosine([]float32{1, 0}, []float32{0, 1})
	if err != nil || orth > 0.001 {
		t.Fatalf("orth = %v %v", orth, err)
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := `@aekf|1
E|e1|g1|20260715T102200Z|open|goal
O|o1|e1|a1|f1#L1|unrelated observation about logging
C|c1|e1|o1|Token refresh is not atomic|0.94|current
`
	if writeErr := os.WriteFile(src, []byte(body), 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	db, err := index.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, rebuildErr := db.Rebuild([]string{src}); rebuildErr != nil {
		t.Fatal(rebuildErr)
	}
	if putErr := db.PutEmbedding(index.Embedding{Document: src, RecordID: "o1", Vector: []float32{4, 3}, Dim: 2}); putErr != nil {
		t.Fatal(putErr)
	}
	if putErr := db.PutEmbedding(index.Embedding{Document: src, RecordID: "c1", Vector: []float32{3, 4}, Dim: 2}); putErr != nil {
		t.Fatal(putErr)
	}

	q := []float32{3, 4}
	cScore, err := Cosine(q, []float32{3, 4})
	if err != nil {
		t.Fatal(err)
	}
	oScore, err := Cosine(q, []float32{4, 3})
	if err != nil {
		t.Fatal(err)
	}
	if cScore <= oScore {
		t.Fatalf("fixture cosine order: c1=%v o1=%v", cScore, oScore)
	}

	ans, err := Search(context.Background(), db, nil, "", index.Filter{SkipFresh: true}, SearchOptions{QueryVector: q})
	if err != nil {
		t.Fatal(err)
	}
	if len(ans.Hits) != 2 || ans.Hits[0].ID != "c1" || ans.Hits[1].ID != "o1" {
		t.Fatalf("rank %+v", ans.Hits)
	}
	if ans.Hits[0].Score <= ans.Hits[1].Score {
		t.Fatalf("scores %v %v", ans.Hits[0].Score, ans.Hits[1].Score)
	}

	ans, err = Search(context.Background(), db, nil, "", index.Filter{Types: []string{"C"}, SkipFresh: true}, SearchOptions{QueryVector: []float32{3, 4}})
	if err != nil {
		t.Fatal(err)
	}
	if len(ans.Hits) != 1 || ans.Hits[0].ID != "c1" {
		t.Fatalf("filtered rank %+v", ans.Hits)
	}
}

func TestNormalizeEmbeddingsURL(t *testing.T) {
	cases := map[string]string{
		"http://127.0.0.1:11434":               "http://127.0.0.1:11434/v1/embeddings",
		"http://127.0.0.1:1234/v1":             "http://127.0.0.1:1234/v1/embeddings",
		"http://127.0.0.1:1234/v1/embeddings":  "http://127.0.0.1:1234/v1/embeddings",
		"https://api.openai.com/v1/embeddings": "https://api.openai.com/v1/embeddings",
	}
	for in, want := range cases {
		if got := normalizeEmbeddingsURL(in); got != want {
			t.Errorf("%s -> %s want %s", in, got, want)
		}
	}
}

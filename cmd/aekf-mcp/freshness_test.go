package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/index"
	"github.com/phillarmonic/aekf/aekf/stale"
)

// TestMCPSharesFreshnessMemoAcrossTools proves memory_stale, memory_render,
// and memory_query labels come from one evaluation: repeat calls reuse the
// per-process memo (counted via evaluateForMCP), and a document change forces
// a fresh evaluation.
func TestMCPSharesFreshnessMemoAcrossTools(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"E|e1|g1|20260715T102200Z|open|goal",
		"O|o1|e1|a1|loc:x#L1|evidence",
		"C|c1|e1|o1|Token refresh is not atomic|0.94|current",
		"",
	}, "\n")
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := index.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mem := &Memory{DB: db, Root: dir}
	mem.ensureMemo()

	count := 0
	orig := evaluateForMCP
	evaluateForMCP = func(doc *aekf.Document, cfg stale.Config) (stale.Report, error) {
		count++
		return orig(doc, cfg)
	}
	t.Cleanup(func() { evaluateForMCP = orig })

	cfg := stale.Config{WorkDir: dir}
	if _, err := mem.reportFor(src, cfg); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("first reportFor evaluated %d times", count)
	}
	// memory_stale's report and memory_render's labels reuse the memo.
	if _, err := mem.reportFor(src, cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := mem.labelsFor(src, cfg); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("repeat reads should reuse the memo (%d evaluations)", count)
	}

	// A document change invalidates the memo: digest differs.
	if err := os.WriteFile(src, []byte(body+"# comment\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := mem.reportFor(src, cfg); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("changed document should re-evaluate (%d evaluations)", count)
	}
}

// TestMCPAppendInvalidatesFreshness: appending a line drops the memo entry
// and the catalog freshness row, so the next report recomputes.
func TestMCPAppendInvalidatesFreshness(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "g1.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"@journal|g1",
		"@def|agent|g1|researcher",
		"E|g1.e1|g1|20260715T102200Z|open|goal",
		"",
	}, "\n")
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := index.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mem := &Memory{DB: db, Root: dir}
	mem.ensureMemo()

	cfg := stale.Config{WorkDir: dir}
	if _, rerr := mem.reportFor(src, cfg); rerr != nil {
		t.Fatal(rerr)
	}
	if _, _, ok := mem.memo.get(src); !ok {
		t.Fatal("report not memoized")
	}

	ctx := context.Background()
	cs := startClient(ctx, t, mem)
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "memory_append",
		Arguments: map[string]any{
			"path":  "g1.aekf",
			"agent": "g1",
			"line":  "O|g1.o1|g1.e1|g1.a1|loc:x#L1|an observation",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("append: %+v", res.Content)
	}
	if _, _, ok := mem.memo.get(src); ok {
		t.Fatal("append should drop the memo entry")
	}
	// The next report recomputes and sees the appended record.
	rep, err := mem.reportFor(src, stale.Config{WorkDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := rep.Labels["g1.o1"]; !ok {
		t.Fatalf("recomputed report should include the appended record, labels=%v", rep.Labels)
	}
}

// TestMCPQueryReusesLabelsOnUnchangedRoot drives memory_query twice over the
// same document and asserts the answer is identical (catalog freshness row is
// reused; no re-evaluation).
func TestMCPQueryReusesLabelsOnUnchangedRoot(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"E|e1|g1|20260715T102200Z|open|goal",
		"O|o1|e1|a1|loc:x#L1|evidence",
		"C|c1|e1|o1|Token refresh is not atomic|0.94|current",
		"",
	}, "\n")
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := index.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mem := &Memory{DB: db, Root: dir}
	mem.ensureMemo()
	ctx := context.Background()
	cs := startClient(ctx, t, mem)

	query := func() (string, error) {
		res, qerr := cs.CallTool(ctx, &mcp.CallToolParams{
			Name: "memory_query",
			Arguments: map[string]any{
				"types":     []string{"C"},
				"documents": []string{"log.aekf"},
			},
		})
		if qerr != nil {
			return "", qerr
		}
		if res.IsError {
			return "", errors.New("query tool failed")
		}
		b, merr := json.Marshal(res.StructuredContent)
		if merr != nil {
			return "", merr
		}
		return string(b), nil
	}
	first, err := query()
	if err != nil {
		t.Fatal(err)
	}
	second, err := query()
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("repeat query should return identical labels:\n%s\n%s", first, second)
	}
}

// TestMCPMemoExpiresAtDeadline: the per-process memo flips a fresh document
// to stale when the query clock reaches stale_after, without a file change.
func TestMCPMemoExpiresAtDeadline(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"E|e1|g1|20260715T102200Z|open|goal",
		"O|o1|e1|a1|loc:x#L1|expiring evidence|stale_after=20261223T000000Z",
		"C|c1|e1|o1|claim from expiring evidence|0.94|current",
		"",
	}, "\n")
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := index.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mem := &Memory{DB: db, Root: dir}
	mem.ensureMemo()

	count := 0
	orig := evaluateForMCP
	evaluateForMCP = func(doc *aekf.Document, cfg stale.Config) (stale.Report, error) {
		count++
		return orig(doc, cfg)
	}
	t.Cleanup(func() { evaluateForMCP = orig })

	before := time.Date(2026, 12, 22, 23, 59, 59, 0, time.UTC)
	rep, err := mem.reportFor(src, stale.Config{WorkDir: dir, Now: before})
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("first reportFor evaluated %d times", count)
	}
	if rep.Labels["o1"] != stale.Fresh {
		t.Fatalf("before deadline o1 = %s, want fresh", rep.Labels["o1"])
	}
	if _, err = mem.reportFor(src, stale.Config{WorkDir: dir, Now: before}); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("memo should hit before deadline (%d evaluations)", count)
	}

	after := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	rep, err = mem.reportFor(src, stale.Config{WorkDir: dir, Now: after})
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("memo should miss at deadline (%d evaluations)", count)
	}
	if rep.Labels["o1"] != stale.Stale || rep.Labels["c1"] != stale.Stale {
		t.Fatalf("at deadline o1=%s c1=%s, want stale", rep.Labels["o1"], rep.Labels["c1"])
	}
}

func startClient(ctx context.Context, t *testing.T, mem *Memory) *mcp.ClientSession {
	t.Helper()
	server := newServer(mem)
	t1, t2 := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, t1, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0"}, nil)
	cs, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

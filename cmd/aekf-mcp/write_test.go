package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/phillarmonic/aekf/aekf/index"
)

func startMCP(t *testing.T, mem *Memory) (context.Context, *mcp.ClientSession) {
	t.Helper()
	ctx := context.Background()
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
	return ctx, cs
}

func TestWriteToolsAndGuards(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"E|e1|g1|20260715T102200Z|open|goal",
		"O|o1|e1|a1|loc:x#L1|evidence",
		"C|c1|e1|o1|Token refresh is not atomic|0.94|current",
		"C|c2|e1|o1|A disputed claim|0.2|disputed",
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
	ctx, cs := startMCP(t, mem)

	listed, err := cs.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range listed.Tools {
		names[tool.Name] = true
	}
	for _, want := range []string{"memory_query", "memory_render", "memory_append", "memory_stale", "memory_merge"} {
		if !names[want] {
			t.Fatalf("missing tool %s in %v", want, names)
		}
	}

	qres, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "memory_query",
		Arguments: map[string]any{
			"types":     []string{"C"},
			"documents": []string{"log.aekf"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if qres.IsError {
		t.Fatalf("query error: %+v", qres.Content)
	}
	qJSON, err := json.Marshal(qres.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	got := string(qJSON)
	if !strings.Contains(got, `"id":"c1"`) && !strings.Contains(got, `"id": "c1"`) {
		t.Fatalf("expected c1: %s", got)
	}
	if strings.Contains(got, `"id":"c2"`) || strings.Contains(got, `"id": "c2"`) {
		t.Fatalf("disputed c2 should be guarded: %s", got)
	}

	unsafe, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "memory_query",
		Arguments: map[string]any{
			"types":          []string{"C"},
			"documents":      []string{"log.aekf"},
			"include_unsafe": true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if unsafe.IsError {
		t.Fatalf("unsafe query: %+v", unsafe.Content)
	}
	uJSON, err := json.Marshal(unsafe.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(uJSON), "c2") {
		t.Fatalf("include_unsafe should return c2: %s", uJSON)
	}

	rres, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "memory_render",
		Arguments: map[string]any{"path": "log.aekf"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rres.IsError {
		t.Fatalf("render: %+v", rres.Content)
	}
	rJSON, err := json.Marshal(rres.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rJSON), "C|c2|") {
		t.Fatalf("render leaked disputed claim: %s", rJSON)
	}

	staleRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "memory_stale",
		Arguments: map[string]any{"path": "log.aekf"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if staleRes.IsError {
		t.Fatalf("stale: %+v", staleRes.Content)
	}

	g1 := filepath.Join(dir, "g1.aekf")
	app, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "memory_append",
		Arguments: map[string]any{
			"path":  "g1.aekf",
			"agent": "g1",
			"line":  "E||g1|20260715T102200Z|open|Find a bug",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if app.IsError {
		t.Fatalf("append: %+v", app.Content)
	}
	raw, err := os.ReadFile(g1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "E|g1.e1|") {
		t.Fatalf("journal = %s", raw)
	}
	before := string(raw)
	bad, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "memory_append",
		Arguments: map[string]any{
			"path":  "g1.aekf",
			"agent": "g1",
			"line":  "C||g1.e1||unverified claim|0.9|current",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bad.IsError {
		t.Fatal("expected unverified claim append to fail")
	}
	after, err := os.ReadFile(g1)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != before {
		t.Fatal("failed append mutated the journal")
	}

	g2 := filepath.Join(dir, "g2.aekf")
	if writeErr := os.WriteFile(g2, []byte(strings.Join([]string{
		"@aekf|1",
		"@journal|g2",
		"@def|agent|g2|reviewer",
		"E|g2.e1|g2|20260715T103000Z|open|Review",
		"",
	}, "\n")), 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	mres, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "memory_merge",
		Arguments: map[string]any{
			"documents":  []string{"g1.aekf", "g2.aekf"},
			"output":     "merged.aekf",
			"created_at": "20260715T110000Z",
			"full":       true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if mres.IsError {
		t.Fatalf("merge: %+v", mres.Content)
	}
	mJSON, err := json.Marshal(mres.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mJSON), `"kept"`) {
		t.Fatalf("merge result missing retention: %s", mJSON)
	}
	merged, err := os.ReadFile(filepath.Join(dir, "merged.aekf"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(merged), "@merge|") || !strings.Contains(string(merged), "E|g1.e1|") {
		t.Fatalf("merged = %s", merged)
	}
}

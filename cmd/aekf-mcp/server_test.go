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

func TestParseConfigRootAndDB(t *testing.T) {
	dir := t.TempDir()
	cfg, err := parseConfig([]string{"-root", dir, "-db", "custom.sqlite"})
	if err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Root != abs {
		t.Fatalf("root = %q want %q", cfg.Root, abs)
	}
	wantDB := filepath.Join(abs, "custom.sqlite")
	if cfg.DBPath != wantDB {
		t.Fatalf("db = %q want %q", cfg.DBPath, wantDB)
	}
}

func TestMemoryQueryAndRender(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"E|e1|g1|20260715T102200Z|open|goal",
		"C|c1|e1|o1|Token refresh is not atomic|0.94|current",
		"O|o1|e1|a1|loc:x#L1|evidence",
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

	listed, err := cs.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range listed.Tools {
		names[tool.Name] = true
	}
	if !names["memory_query"] || !names["memory_render"] {
		t.Fatalf("tools = %v", names)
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
	if !strings.Contains(string(qJSON), `"id":"c1"`) && !strings.Contains(string(qJSON), `"id": "c1"`) {
		t.Fatalf("query structured = %s", qJSON)
	}

	rres, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "memory_render",
		Arguments: map[string]any{"path": "log.aekf"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rres.IsError {
		t.Fatalf("render error: %+v", rres.Content)
	}
	rJSON, err := json.Marshal(rres.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rJSON), "C|c1|") {
		t.Fatalf("render structured = %s", rJSON)
	}

	bad, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "memory_render",
		Arguments: map[string]any{"path": "../outside.aekf"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bad.IsError {
		t.Fatal("expected outside-root path to fail")
	}
}

func TestResolveRejectsEscape(t *testing.T) {
	dir := t.TempDir()
	mem := &Memory{Root: dir}
	if _, err := mem.resolve("../secret"); err == nil {
		t.Fatal("expected error")
	}
}

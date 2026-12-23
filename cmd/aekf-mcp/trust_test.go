package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/phillarmonic/aekf/aekf/index"
)

func TestMemoryAppendHumanVerificationFlag(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "g1.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"@journal|g1",
		"@def|agent|g1|writer",
		"@def|agent|h1|human:maya",
		"E|g1.e1|g1|20260715T102200Z|open|goal",
		"O|g1.o1|g1.e1|g1.a1|loc:x.go#L1|fact",
		"C|g1.c1|g1.e1|g1.o1|Token refresh is not atomic|0.9|current|20260715T102300Z",
		"",
	}, "\n")
	if err := os.WriteFile(src, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := index.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mem := &Memory{DB: db, Root: dir}
	ctx, cs := startMCP(t, mem)

	call := func() *mcp.CallToolResult {
		res, callErr := cs.CallTool(ctx, &mcp.CallToolParams{
			Name: "memory_append",
			Arguments: map[string]any{
				"path":  "g1.aekf",
				"agent": "g1",
				"line":  "R||h1|verifies|g1.c1||at=20260715T110000Z",
			},
		})
		if callErr != nil {
			t.Fatal(callErr)
		}
		return res
	}

	refused := call()
	if !refused.IsError {
		t.Fatal("expected human: verification append to be refused by default")
	}
	msg, err := json.Marshal(refused.Content)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(msg), "-allow-human-verification") {
		t.Fatalf("refusal should name the allow flag: %s", msg)
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != body {
		t.Fatal("refused append mutated the journal")
	}

	mem.AllowHumanVerification = true
	accepted := call()
	if accepted.IsError {
		t.Fatalf("allow flag should accept human verification: %+v", accepted.Content)
	}
	after, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(after), body) || !strings.Contains(string(after), "|verifies|g1.c1||at=20260715T110000Z") {
		t.Fatalf("journal after accepted append:\n%s", after)
	}
}

func TestMCPQueryMinTrustAndStaleTrustCauses(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|writer",
		"@def|agent|g2|team:reviewers",
		"@def|agent|h1|human:maya",
		"E|g1.e1|g1|20260715T102200Z|open|goal",
		"O|g1.o1|g1.e1|g1.a1|loc:x.go#L1|expiring fact|stale_after=20200101T000000Z",
		"O|g1.o2|g1.e1|g1.a1|loc:y.go#L1|fresh fact",
		"C|g1.c1|g1.e1|g1.o1|claim from expired fact|0.9|current|20260715T102300Z",
		"C|g1.c2|g1.e1|g1.o2|human claim|0.9|current|20260715T102300Z",
		"C|g1.c3|g1.e1|g1.o2|machine claim|0.9|current|20260715T102300Z",
		"C|g1.c4|g1.e1|g1.o2|plain claim|0.9|current|20260715T102300Z",
		"R|g1.r1|h1|verifies|g1.c2||at=20260715T110000Z",
		"R|g1.r2|g2|verifies|g1.c3||at=20260715T110000Z",
		"",
	}, "\n")
	if err := os.WriteFile(src, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := index.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	mem := &Memory{DB: db, Root: dir}
	ctx, cs := startMCP(t, mem)

	qres, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "memory_query",
		Arguments: map[string]any{
			"types":     []string{"C"},
			"documents": []string{"log.aekf"},
			"min_trust": "human-reviewed",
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
	if !strings.Contains(got, "g1.c2") || !strings.Contains(got, "human-reviewed") {
		t.Fatalf("min_trust query missing human claim: %s", got)
	}
	for _, excluded := range []string{"g1.c1", "g1.c3", "g1.c4"} {
		if strings.Contains(got, excluded) {
			t.Fatalf("min_trust human-reviewed leaked %s: %s", excluded, got)
		}
	}

	sres, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "memory_stale",
		Arguments: map[string]any{"path": "log.aekf"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if sres.IsError {
		t.Fatalf("stale error: %+v", sres.Content)
	}
	sJSON, err := json.Marshal(sres.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	staleJSON := string(sJSON)
	if !strings.Contains(staleJSON, "human-reviewed") || !strings.Contains(staleJSON, "unverified") {
		t.Fatalf("memory_stale trust missing: %s", staleJSON)
	}
	if !strings.Contains(staleJSON, "\"expired\"") {
		t.Fatalf("memory_stale expired cause missing: %s", staleJSON)
	}
}

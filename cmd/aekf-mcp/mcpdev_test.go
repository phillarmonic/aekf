package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestMCPDevInterface drives the built aekf-mcp stdio server through the mcpdev
// CLI. It locks the public tool surface with `inspect` and then runs the
// declarative suite in testdata/mcpdev/smoke.yaml. The test is skipped when
// mcpdev is not installed, so `go test ./...` still passes without the optional
// tool. Install it with:
//
//	go install github.com/phillarmonic/mcpdev/cmd/mcpdev@latest
func TestMCPDevInterface(t *testing.T) {
	mcpdev, err := exec.LookPath("mcpdev")
	if err != nil {
		t.Skip("mcpdev not installed; skipping MCP interface test")
	}
	bin := buildMCPBinary(t)
	root := t.TempDir()
	seed := "@aekf|1\n" +
		"@def|agent|g1|writer\n" +
		"@def|agent|g2|team:reviewers\n" +
		"@def|agent|h1|human:maya\n" +
		"E|e1|g1|20260715T102200Z|open|goal\n" +
		"O|o1|e1|a1|loc:x#L1|evidence\n" +
		"O|o2|e1|a1|loc:y#L1|expiring evidence|stale_after=20200101T000000Z\n" +
		"C|c1|e1|o1|Token refresh is not atomic|0.94|current|20260715T102300Z\n" +
		"C|c2|e1|o2|Expired claim|0.5|current|20260715T102300Z\n" +
		"C|c3|e1|o1|Machine claim|0.8|current|20260715T102300Z\n" +
		"C|c4|e1|o1|Plain claim|0.7|current|20260715T102300Z\n" +
		"R|r1|h1|verifies|c1||at=20260715T110000Z\n" +
		"R|r2|g2|verifies|c3||at=20260715T110000Z\n"
	if err := os.WriteFile(filepath.Join(root, "log.aekf"), []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	journal := strings.Join([]string{
		"@aekf|1",
		"@journal|g1",
		"@def|agent|g1|writer",
		"@def|agent|h1|human:maya",
		"E|g1.e1|g1|20260715T102200Z|open|goal",
		"O|g1.o1|g1.e1|g1.a1|loc:x.go#L1|evidence",
		"C|g1.c1|g1.e1|g1.o1|Token refresh is not atomic|0.94|current|20260715T102300Z",
		"",
	}, "\n")
	if err := os.WriteFile(filepath.Join(root, "g1.aekf"), []byte(journal), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("inspect locks the tool surface", func(t *testing.T) {
		out := runMCPDev(t, mcpdev, "--format", "json",
			"--command", bin, "--command", "-root", "--command", root, "inspect")
		type toolSchema struct {
			InputSchema  map[string]any `json:"input_schema"`
			OutputSchema map[string]any `json:"output_schema"`
			Name         string         `json:"name"`
		}
		var got struct {
			Result struct {
				Tools struct {
					Items []toolSchema `json:"items"`
				} `json:"tools"`
			} `json:"result"`
			OK         bool `json:"ok"`
			Incomplete bool `json:"incomplete"`
		}
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("mcpdev inspect did not emit JSON: %v\n%s", err, out)
		}
		if !got.OK || got.Incomplete {
			t.Fatalf("inspect incomplete: ok=%v incomplete=%v", got.OK, got.Incomplete)
		}
		names := map[string]bool{}
		schemas := map[string]toolSchema{}
		for _, tool := range got.Result.Tools.Items {
			names[tool.Name] = true
			schemas[tool.Name] = tool
		}
		for _, want := range []string{"memory_query", "memory_render", "memory_append", "memory_stale", "memory_merge"} {
			if !names[want] {
				t.Fatalf("missing tool %s; got %v", want, names)
			}
		}
		if !schemaPath(schemas["memory_query"].InputSchema, "min_trust") {
			t.Fatal("memory_query input schema missing min_trust")
		}
		if !schemaPath(schemas["memory_query"].OutputSchema, "hits", "items", "trust") {
			t.Fatal("memory_query output schema missing hits trust")
		}
		if !schemaPath(schemas["memory_stale"].OutputSchema, "trust") || !schemaPath(schemas["memory_stale"].OutputSchema, "causes") {
			t.Fatal("memory_stale output schema missing trust or causes")
		}
	})

	t.Run("declarative smoke suite", func(t *testing.T) {
		runMCPDev(t, mcpdev,
			"--command", bin, "--command", "-root", "--command", root,
			"--jobs", "1",
			"test", filepath.Join("testdata", "mcpdev", "smoke.yaml"))
	})

	t.Run("allow human verification smoke suite", func(t *testing.T) {
		runMCPDev(t, mcpdev,
			"--command", bin, "--command", "-root", "--command", root,
			"--command", "-allow-human-verification",
			"--jobs", "1",
			"test", filepath.Join("testdata", "mcpdev", "smoke-allow-human.yaml"))
	})
}

// schemaPath checks that an inspected input/output schema declares a property
// path ("items" steps into an array's item schema; other keys step through
// properties).
func schemaPath(schema map[string]any, keys ...string) bool {
	cur := schema
	for _, key := range keys {
		if key == "items" {
			next, ok := cur["items"].(map[string]any)
			if !ok {
				return false
			}
			cur = next
			continue
		}
		props, ok := cur["properties"].(map[string]any)
		if !ok {
			return false
		}
		next, ok := props[key].(map[string]any)
		if !ok {
			return false
		}
		cur = next
	}
	return true
}

// buildMCPBinary builds the current package (the aekf-mcp command) to a temp
// path for mcpdev to spawn over stdio.
func buildMCPBinary(t *testing.T) string {
	t.Helper()
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not found on PATH")
	}
	out := filepath.Join(t.TempDir(), "aekf-mcp")
	if runtime.GOOS == "windows" {
		out += ".exe"
	}
	cmd := exec.Command(goBin, "build", "-o", out, ".")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("build aekf-mcp: %v", err)
	}
	return out
}

// runMCPDev runs mcpdev and returns its stdout, failing the test on a non-zero
// exit with the captured streams.
func runMCPDev(t *testing.T, mcpdev string, args ...string) string {
	t.Helper()
	cmd := exec.Command(mcpdev, args...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("mcpdev %s failed: %v\n--- stdout ---\n%s\n--- stderr ---\n%s",
			strings.Join(args, " "), err, stdout.String(), stderr.String())
	}
	return stdout.String()
}

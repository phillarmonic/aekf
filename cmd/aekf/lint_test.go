package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLintMemoryLoopG2NoWarnings(t *testing.T) {
	root := findRepoRoot(t)
	g2 := filepath.Join(root, "examples", "memory-loop-g2.aekf")
	g1 := filepath.Join(root, "examples", "memory-loop-g1.aekf")

	var out bytes.Buffer
	if err := runLint([]string{g2}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "0 warning(s)") && !strings.HasSuffix(strings.TrimSpace(out.String()), ": ok") {
		t.Fatalf("g2 should have no warnings:\n%s", out.String())
	}

	var withOut bytes.Buffer
	if err := runLint([]string{"-with", g1, g2}, &withOut); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(withOut.String(), "ref-cross-agent") {
		t.Fatalf("-with should resolve g1 cites:\n%s", withOut.String())
	}
}

func findRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderCLI(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"E|e1|g1|20260715T102200Z|open|goal",
		"C|c1|e1|o1|Current claim|0.9|current",
		"O|o1|e1|a1|loc:x#L1|evidence",
		"",
	}, "\n")
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runRender([]string{src}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "C|c1|") {
		t.Fatalf("stdout = %q", out.String())
	}
}

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIndexBuild(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"E|e1|g1|20260715T102200Z|open|goal",
		"R|r1|e1|supports|e1|1",
		"F|f1|sha256:ab|text/plain|blob://ab|n",
		"X|x1|file|n|loc:n",
		"",
	}, "\n")
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "idx.sqlite")
	var out bytes.Buffer
	if err := runIndexBuild([]string{"-db", dbPath, src}, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, "records=4") || !strings.Contains(got, "relations=1") {
		t.Fatalf("stdout = %q", got)
	}

	out.Reset()
	if err := runIndex([]string{"build", "-json", "-db", dbPath, src}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"records": 4`) {
		t.Fatalf("json = %q", out.String())
	}
}

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/aekf/aekf/index"
)

func TestEmbedMockCLI(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"E|e1|g1|20260715T102200Z|open|goal",
		"Q|q1|e1|Why?|open",
		"C|c1|e1|q1|Because|0.9|current",
		"",
	}, "\n")
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "idx.sqlite")
	var out bytes.Buffer
	if err := runEmbed([]string{"-mock", "-model", "mock-cli", "-db", dbPath, src}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "embedded 2") {
		t.Fatalf("stdout = %q", out.String())
	}
	db, err := index.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	got, ok, err := db.GetEmbedding(src, "c1")
	if err != nil || !ok {
		t.Fatalf("stored: ok=%v err=%v", ok, err)
	}
	if got.Model != "mock-cli" || len(got.Vector) != 8 {
		t.Fatalf("embedding %+v", got)
	}

	out.Reset()
	if err := runEmbed([]string{"-mock", "-json", "-model", "mock-cli", "-db", dbPath}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"skipped": 2`) || !strings.Contains(out.String(), `"embedded": 0`) {
		t.Fatalf("json skip = %q", out.String())
	}

	// A second consecutive run over the same files must embed nothing: the
	// content digest and text hashes are unchanged, so every record is
	// skipped.
	out.Reset()
	if err := runEmbed([]string{"-mock", "-model", "mock-cli", "-db", dbPath, src}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "embedded 0 skipped 2") {
		t.Fatalf("second run = %q", out.String())
	}

	// -force re-embeds every eligible record.
	out.Reset()
	if err := runEmbed([]string{"-mock", "-force", "-model", "mock-cli", "-db", dbPath}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "embedded 2 skipped 0") {
		t.Fatalf("force = %q", out.String())
	}
}

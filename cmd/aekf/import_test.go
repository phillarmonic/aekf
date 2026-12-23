package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/aekf/aekf"
)

func TestImportCLI(t *testing.T) {
	bundle := filepath.Join("..", "..", "aekf", "okf", "testdata", "acme_retail")
	dir := t.TempDir()
	outPath := filepath.Join(dir, "imported.aekf")
	var out bytes.Buffer
	if err := runImport([]string{"okf", "-o", outPath, bundle}, &out); err != nil {
		t.Fatalf("runImport: %v", err)
	}
	report := out.String()
	if !strings.Contains(report, "imported ") || !strings.Contains(report, "as agent import") {
		t.Fatalf("report = %q", report)
	}
	if !strings.Contains(report, "computations/gross-margin-period.md runtime: computation contract dropped; nothing executed or attested") {
		t.Fatalf("loss report missing dropped computation contract: %q", report)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	_, issues, err := aekf.Lint(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(issues) {
		t.Fatalf("imported journal has errors: %#v", issues)
	}
	before := append([]byte(nil), data...)
	out.Reset()
	if err = runImport([]string{"-o", outPath, bundle}, &out); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("overwrite error = %v", err)
	}
	after, err := os.ReadFile(outPath)
	if err != nil || !bytes.Equal(after, before) {
		t.Fatalf("refused overwrite changed the journal: %v", err)
	}

	existing := filepath.Join(dir, "existing.txt")
	if err = os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = runImport([]string{"-o", existing, bundle}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("existing file error = %v", err)
	}
	kept, err := os.ReadFile(existing)
	if err != nil || string(kept) != "keep" {
		t.Fatalf("existing file changed: %q %v", kept, err)
	}
	if err = runImport([]string{bundle}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "requires -o") {
		t.Fatalf("missing -o error = %v", err)
	}

	golden := filepath.Join("..", "..", "aekf", "okf", "testdata", "export-golden")
	agentOut := filepath.Join(dir, "g1.aekf")
	out.Reset()
	if err = runImport([]string{"okf", "-agent", "g1", "-o", agentOut, golden}, &out); err != nil {
		t.Fatalf("runImport -agent: %v", err)
	}
	if !strings.Contains(out.String(), "as agent g1") {
		t.Fatalf("agent report = %q", out.String())
	}
	agentData, err := os.ReadFile(agentOut)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(agentData), "C|g1.c1|") {
		t.Fatalf("imported golden journal did not preserve g1.c1:\n%s", agentData)
	}
}

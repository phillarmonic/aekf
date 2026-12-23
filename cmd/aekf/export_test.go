package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportCLI(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "log.aekf")
	src := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"@def|agent|g2|human:maya",
		"E|g1.e1|g1|20260701T090000Z|done|Goal",
		"A|g1.a1|g1.e1|inspect|src1|x.go|done",
		"O|g1.o1|g1.e1|g1.a1|loc:x.go#L1|Fact",
		"C|g1.c1|g1.e1|g1.o1|Fresh claim|0.9|current",
		"C|g1.c2|g1.e1|g1.o1|Stale claim|0.8|current|stale_after=20200101T000000Z",
		"C|g1.c3|g1.e1|g1.o1|Old claim|0.7|current",
		"C|g1.c4|g1.e1|g1.o1|New claim|0.9|current",
		"R|g1.r1|g1.c4|supersedes|g1.c3|",
		"",
	}, "\n")
	if err := os.WriteFile(srcPath, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(dir, "bundle")
	var out bytes.Buffer
	if err := runExport([]string{"okf", "-o", outDir, "-title", "CLI export", "-description", "Guide test", srcPath}, &out); err != nil {
		t.Fatalf("runExport: %v", err)
	}
	report := out.String()
	if !strings.Contains(report, "exported 3 concepts") {
		t.Fatalf("report = %q", report)
	}
	if !strings.Contains(report, "g1.c2 C stale") {
		t.Fatalf("report did not name stale claim: %q", report)
	}
	if !strings.Contains(report, "g1.c3 C superseded superseded_by=g1.c4") {
		t.Fatalf("report did not name superseded claim: %q", report)
	}
	if _, err := os.Stat(filepath.Join(outDir, "claims", "g1.c1.md")); err != nil {
		t.Fatalf("fresh claim missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "claims", "g1.c2.md")); !os.IsNotExist(err) {
		t.Fatalf("stale claim should be absent: %v", err)
	}
	index, err := os.ReadFile(filepath.Join(outDir, "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(index), "okf_version: \"0.3\"") || !strings.Contains(string(index), "title: CLI export") {
		t.Fatalf("index = %s", index)
	}

	beforeIndex := append([]byte(nil), index...)
	out.Reset()
	if err = runExport([]string{"-o", outDir, srcPath}, &out); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("overwrite error = %v", err)
	}
	afterIndex, err := os.ReadFile(filepath.Join(outDir, "index.md"))
	if err != nil || !bytes.Equal(afterIndex, beforeIndex) {
		t.Fatalf("existing output was modified: %v", err)
	}

	includeDir := filepath.Join(dir, "included")
	out.Reset()
	if err = runExport([]string{"-o", includeDir, "-include-skipped", srcPath}, &out); err != nil {
		t.Fatalf("include runExport: %v", err)
	}
	if strings.Contains(out.String(), "skipped ") {
		t.Fatalf("included run reported skips: %q", out.String())
	}
	staleData, err := os.ReadFile(filepath.Join(includeDir, "claims", "g1.c2.md"))
	if err != nil {
		t.Fatalf("included stale claim missing: %v", err)
	}
	if !strings.Contains(string(staleData), "stale_after: \"2020-01-01T00:00:00Z\"") || !strings.Contains(string(staleData), "x-aekf-freshness: stale") {
		t.Fatalf("included stale claim = %s", staleData)
	}
	oldData, err := os.ReadFile(filepath.Join(includeDir, "claims", "g1.c3.md"))
	if err != nil {
		t.Fatalf("included superseded claim missing: %v", err)
	}
	if !strings.Contains(string(oldData), "status: deprecated") || !strings.Contains(string(oldData), "superseded_by: g1.c4.md") {
		t.Fatalf("included superseded claim = %s", oldData)
	}

	existing := filepath.Join(dir, "existing.txt")
	if err = os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = runExport([]string{"-o", existing, srcPath}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("existing file error = %v", err)
	}
	kept, err := os.ReadFile(existing)
	if err != nil || string(kept) != "keep" {
		t.Fatalf("existing file changed: %q %v", kept, err)
	}

	if err := runExport([]string{srcPath}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "requires -o") {
		t.Fatalf("missing -o error = %v", err)
	}
}

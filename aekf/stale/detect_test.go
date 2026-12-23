package stale

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnavailablePinnedRevision(t *testing.T) {
	dir := t.TempDir()
	if output, err := exec.Command("git", "-C", dir, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("initialize subject: %v: %s", err, output)
	}
	const rel = "source.go"
	const missing = "0000000000000000000000000000000000000000"
	abs := filepath.Join(dir, rel)
	writeFile(t, abs, "package sample\n")
	doc := parseDoc(t, header("sample", missing, dir, rel, sha(t, abs))+
		"A|a1|e1|inspect|src1|source.go|done\n"+
		"O|o1|e1|a1|loc:source.go#L1|Package declaration\n")

	report, err := Evaluate(doc, Config{WorkDir: dir})
	if err == nil || !strings.Contains(err.Error(), "pinned revision \""+missing+"\" is unavailable") {
		t.Fatalf("expected a missing pin error, got %v", err)
	}
	if len(report.Labels) != 0 {
		t.Fatalf("unexpected freshness labels: %v", report.Labels)
	}
}

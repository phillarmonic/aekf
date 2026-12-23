package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/aekf/aekf"
)

func TestLLMSTxtEmbeddedJournalLints(t *testing.T) {
	root := findRepoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "docs", "llms.txt"))
	if err != nil {
		t.Fatal(err)
	}
	journal, ok := fencedBlock(string(data), "aekf")
	if !ok {
		t.Fatal("docs/llms.txt has no aekf fenced journal")
	}
	if !strings.Contains(journal, "@aekf|2") {
		t.Fatal("docs/llms.txt embedded journal is missing the @aekf|2 header")
	}
	_, issues, err := aekf.Lint(strings.NewReader(journal))
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(issues) {
		t.Fatalf("docs/llms.txt embedded journal has lint errors: %#v", issues)
	}
}

func fencedBlock(text, language string) (string, bool) {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != "```"+language {
			continue
		}
		var b strings.Builder
		for _, inner := range lines[i+1:] {
			if strings.TrimSpace(inner) == "```" {
				return b.String(), true
			}
			b.WriteString(inner)
			b.WriteByte('\n')
		}
		return "", false
	}
	return "", false
}

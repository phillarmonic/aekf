package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/aekf/aekf"
)

func TestJournalNewAndMergeSnapshot(t *testing.T) {
	dir := t.TempDir()
	g1Path := filepath.Join(dir, "g1.aekf")
	g2Path := filepath.Join(dir, "g2.aekf")
	var created bytes.Buffer
	if err := runJournalNew([]string{g1Path, "-agent", "g1", "-label", "researcher"}, &created); err != nil {
		t.Fatal(err)
	}
	if err := runJournalNew([]string{g2Path, "-agent", "g2", "-label", "reviewer"}, &created); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(created.String(), "g1") || !strings.Contains(created.String(), "g2") {
		t.Fatalf("create output = %q", created.String())
	}

	digest := "sha256:91ab4f0123456789aaaa0000bbbb1111cccc2222dddd3333eeee4444ffff5555"
	g1 := strings.Join([]string{
		"@aekf|1",
		"@journal|g1",
		"@def|agent|g1|researcher",
		"@def|source|src1|repository",
		"@subject|auth|rev1|repo://example/auth",
		"@fingerprint|auth|auth/session.go|" + digest,
		"",
		"E|g1.e1|g1|20260715T102200Z|open|Find why session refresh fails",
		"Q|g1.q1|g1.e1|Why does refresh fail intermittently?|answered",
		"O|g1.o1|g1.e1|g1.a1|loc:auth/session.go#L88|Token persistence occurs after rotation|20260715T102204Z",
		"C|g1.c1|g1.e1|g1.o1|Token refresh is not atomic|0.94|current",
		"D|g1.d1|g1.e1|g1.c1|Persist inside one transaction|accepted",
		"N|g1.n1|g1.e1|g1.c1|Add a concurrent refresh test|open",
		"",
	}, "\n")
	g2 := strings.Join([]string{
		"@aekf|1",
		"@journal|g2",
		"@def|agent|g2|reviewer",
		"@def|source|src1|repository",
		"@subject|auth|rev1|repo://example/auth",
		"",
		"E|g2.e1|g2|20260715T103000Z|open|Review the refresh finding",
		"C|g2.c1|g2.e1|g1.c1|Reviewer agrees rotation is the cause|0.91|current|20260715T103100Z",
		"",
	}, "\n")
	if err := os.WriteFile(g1Path, []byte(g1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(g2Path, []byte(g2), 0o644); err != nil {
		t.Fatal(err)
	}

	outPath := filepath.Join(dir, "snapshot.aekf")
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	err := runMerge([]string{
		"-at", "20260715T110000Z",
		"-source", "merge-g1-g2",
		"-o", outPath,
		g1Path, g2Path,
	}, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "merged snapshot") {
		t.Fatalf("stdout = %q", stdout.String())
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(stderr.String(), "kept ") {
		t.Fatalf("stderr missing retention summary: %q", stderr.String())
	}
	if strings.Contains(text, "@journal") {
		t.Fatal("snapshot must not include @journal")
	}
	if !strings.Contains(text, "@merge|20260715T110000Z|g1,g2") {
		t.Fatalf("missing merge directive:\n%s", text)
	}
	if !strings.Contains(text, "@snapshot|merge-g1-g2|20260715T110000Z|") {
		t.Fatalf("missing snapshot directive:\n%s", text)
	}
	if !strings.Contains(text, "C|g1.c1|") {
		t.Fatal("expected retained claim g1.c1")
	}
	if strings.Contains(text, "provenance=") {
		t.Fatal("merged snapshot should omit implicit provenance=")
	}
	if !strings.Contains(text, "@fingerprints|auth|") {
		t.Fatalf("expected batch fingerprints:\n%s", text)
	}
	_, issues, err := aekf.Lint(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(issues) {
		t.Fatalf("merged snapshot lint: %#v", issues)
	}

	if err = runJournalNew([]string{g1Path, "-agent", "g1"}, &bytes.Buffer{}); err == nil {
		t.Fatal("journal new should refuse an existing file")
	}

	keepOut := filepath.Join(dir, "keep.aekf")
	var keepErr bytes.Buffer
	if err = runMerge([]string{
		"-at", "20260715T110000Z",
		"-keep", "Q,X",
		"-explain",
		"-o", keepOut,
		g1Path, g2Path,
	}, &bytes.Buffer{}, &keepErr); err != nil {
		t.Fatal(err)
	}
	keepRaw, err := os.ReadFile(keepOut)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(keepRaw), "Q|g1.q1|") {
		t.Fatalf("keep Q should retain the question:\n%s", keepRaw)
	}
	if aekf.HasErrors(mustLint(t, string(keepRaw))) {
		t.Fatal("keep snapshot must lint clean")
	}
	if !strings.Contains(keepErr.String(), "dropped ") && !strings.Contains(keepErr.String(), "kept ") {
		t.Fatalf("explain stderr = %q", keepErr.String())
	}
}

func mustLint(t *testing.T, text string) []aekf.Issue {
	t.Helper()
	_, issues, err := aekf.Lint(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return issues
}

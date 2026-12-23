package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/stale"
)

func TestStaleDemoFixtureAndGolden(t *testing.T) {
	fixture, absErr := filepath.Abs(filepath.Join("..", "..", "examples", "stale-demo"))
	if absErr != nil {
		t.Fatal(absErr)
	}
	work := t.TempDir()
	for _, name := range []string{"session.go", "health.go", "stale-demo.aekf"} {
		b, err := os.ReadFile(filepath.Join(fixture, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(work, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(work)

	docPath := "stale-demo.aekf"
	src, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, issues, err := aekf.Parse(bytes.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(issues) {
		t.Fatalf("parse issues: %#v", issues)
	}
	cfg := stale.Config{WorkDir: work, SubjectDirs: map[string]string{"demo": work}}
	rep, err := stale.Evaluate(doc, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"g1.a1", "g1.a2", "g1.o1", "g1.o2", "g1.c1", "g1.c2", "g1.c3"} {
		if rep.Labels[id] != stale.Fresh {
			t.Fatalf("%s before edit = %s, want fresh", id, rep.Labels[id])
		}
	}

	var before bytes.Buffer
	if beforeErr := runStale([]string{"-C", ".", docPath}, &before); beforeErr != nil {
		t.Fatal(beforeErr)
	}
	assertStaleGolden(t, filepath.Join(fixture, "expected", "before.txt"), before.String())

	sessionPath := filepath.Join(work, "session.go")
	b, err := os.ReadFile(sessionPath)
	if err != nil {
		t.Fatal(err)
	}
	old := []byte("const SessionTimeout = 30 * time.Minute")
	updated := bytes.Replace(b, old, []byte("const SessionTimeout = 45 * time.Minute"), 1)
	if bytes.Equal(updated, b) {
		t.Fatal("session.go did not contain the expected timeout line")
	}
	if writeErr := os.WriteFile(sessionPath, updated, 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}

	rep, err = stale.Evaluate(doc, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"g1.a1", "g1.o1", "g1.c1", "g1.c2"} {
		if rep.Labels[id] != stale.Stale {
			t.Fatalf("%s after edit = %s, want stale", id, rep.Labels[id])
		}
	}
	for _, id := range []string{"g1.a2", "g1.o2", "g1.c3"} {
		if rep.Labels[id] != stale.Fresh {
			t.Fatalf("%s after edit = %s, want fresh", id, rep.Labels[id])
		}
	}
	if len(rep.Changed) != 1 || rep.Changed[0].Path != "session.go" || rep.Changed[0].Reason != "fingerprint" {
		t.Fatalf("changed paths = %#v", rep.Changed)
	}

	var after bytes.Buffer
	if afterErr := runStale([]string{"-C", ".", docPath}, &after); afterErr != nil {
		t.Fatal(afterErr)
	}
	assertStaleGolden(t, filepath.Join(fixture, "expected", "after.txt"), after.String())
}

func assertStaleGolden(t *testing.T, path, got string) {
	t.Helper()
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("output does not match %s:\n--- got ---\n%s--- want ---\n%s", path, got, want)
	}
}

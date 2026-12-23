package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQueryCLI(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"E|e1|g1|20260715T102200Z|open|goal",
		"C|c1|e1|o1|Token refresh is not atomic|0.94|current",
		"",
	}, "\n")
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "idx.sqlite")
	var out bytes.Buffer
	if err := runQuery([]string{"-db", dbPath, "-json", "-type", "C", src}, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, `"explored": true`) || !strings.Contains(got, `"id": "c1"`) {
		t.Fatalf("json = %q", got)
	}
}

func TestQuerySemanticCLI(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"E|e1|g1|20260715T102200Z|open|goal",
		"O|o1|e1|a1|f1#L1|unrelated logging note",
		"C|c1|e1|o1|Token refresh is not atomic|0.94|current",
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
	out.Reset()
	if err := runQuery([]string{"-mock", "-model", "mock-cli", "-semantic", "Token refresh is not atomic", "-type", "C,O", "-json", "-db", dbPath, src}, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	cIdx := strings.Index(got, `"id": "c1"`)
	oIdx := strings.Index(got, `"id": "o1"`)
	if cIdx < 0 || oIdx < 0 || cIdx > oIdx {
		t.Fatalf("expected c1 before o1: %s", got)
	}
	if !strings.Contains(got, `"score"`) {
		t.Fatalf("missing score: %s", got)
	}
}

func TestQueryCLINoCacheFlag(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"E|e1|g1|20260715T102200Z|open|goal",
		"C|c1|e1|o1|Token refresh is not atomic|0.94|current",
		"",
	}, "\n")
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "idx.sqlite")
	var out bytes.Buffer
	if err := runQuery([]string{"-db", dbPath, "-json", "-no-cache", "-type", "C", src}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"explored": true`) {
		t.Fatalf("json = %q", out.String())
	}
}

func TestQueryCLIMinTrust(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "trust.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|writer",
		"@def|agent|h1|human:maya",
		"E|g1.e1|g1|20261222T100000Z|open|goal",
		"O|g1.o1|g1.e1|g1.a1|loc:x.go#L1|fact",
		"C|g1.c1|g1.e1|g1.o1|human claim|0.9|current|20261222T101000Z",
		"C|g1.c2|g1.e1|g1.o1|plain claim|0.9|current|20261222T101000Z",
		"R|g1.r1|h1|verifies|g1.c1||at=20261222T110000Z",
		"",
	}, "\n")
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "idx.sqlite")
	var out bytes.Buffer
	if err := runQuery([]string{"-db", dbPath, "-json", "-min-trust", "human-reviewed", "-type", "C", src}, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, "\"id\": \"g1.c1\"") || !strings.Contains(got, "\"trust\": \"human-reviewed\"") {
		t.Fatalf("human min-trust json = %q", got)
	}
	if strings.Contains(got, "g1.c2") {
		t.Fatalf("human min-trust leaked unverified claim: %q", got)
	}
	out.Reset()
	if err := runQuery([]string{"-db", dbPath, "-json", "-min-trust", "machine-confirmed", "-type", "C", src}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "g1.c1") || strings.Contains(out.String(), "g1.c2") {
		t.Fatalf("machine min-trust json = %q", out.String())
	}
	if err := runQuery([]string{"-db", dbPath, "-min-trust", "bogus", "-type", "C", src}, &bytes.Buffer{}); err == nil {
		t.Fatal("expected invalid min-trust to fail")
	}
}

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOKFMayImportYAML(t *testing.T) {
	root := t.TempDir()
	pkg := filepath.Join(root, "aekf", "okf")
	if err := os.MkdirAll(pkg, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "fixture.go"), []byte("package okf\nimport \"go.yaml.in/yaml/v3\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if exit := run([]string{"-root", root}, &stderr); exit != 0 {
		t.Fatalf("exit %d, stderr %q", exit, stderr.String())
	}
}

func TestDependencyBoundary(t *testing.T) {
	root := t.TempDir()
	pkg := filepath.Join(root, "aekf")
	if err := os.Mkdir(pkg, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, imports, diagnostic string
	}{
		{name: "pure", imports: `import "io"`},
		{name: "disk access", imports: `import "os"`, diagnostic: "operate on supplied data"},
		{name: "wrong owner", imports: `import "github.com/phillarmonic/aekf/aekf/journal"`, diagnostic: "outside the allowed dependency list"},
		{name: "yaml", imports: `import "gopkg.in/yaml.v3"`, diagnostic: "YAML parsing belongs in aekf/okf"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(pkg, "fixture.go"), []byte("package aekf\n"+test.imports+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			var stderr bytes.Buffer
			wantExit := 0
			if test.diagnostic != "" {
				wantExit = 1
			}
			exit := run([]string{"-root", root}, &stderr)
			if exit != wantExit || !strings.Contains(stderr.String(), test.diagnostic) {
				t.Fatalf("exit %d, want %d with %q, got %q", exit, wantExit, test.diagnostic, stderr.String())
			}
		})
	}
}

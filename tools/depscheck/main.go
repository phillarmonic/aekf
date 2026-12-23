package main

import (
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func checkRepository(root string) ([]string, error) {
	repo := os.DirFS(root)
	fset := token.NewFileSet()
	var violations []string
	err := fs.WalkDir(repo, ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != "." && skipDir(entry.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		source, err := fs.ReadFile(repo, path)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(fset, path, source, parser.ImportsOnly)
		if err != nil {
			return err
		}
		pkg := filepath.ToSlash(filepath.Dir(path))
		test := strings.HasSuffix(path, "_test.go")
		for _, spec := range file.Imports {
			importPath, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if reason := forbiddenImport(pkg, importPath, test); reason != "" {
				line := fset.Position(spec.Pos()).Line
				violations = append(violations, fmt.Sprintf("%s:%d: %s: %s", path, line, importPath, reason))
			}
		}
		return nil
	})
	return violations, err
}

func skipDir(name string) bool {
	switch name {
	case "bin", "data", "graphify-out", "node_modules", "site", "testdata", "vendor":
		return true
	}
	return strings.HasPrefix(name, ".")
}

func run(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("depscheck", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "repository root")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	violations, err := checkRepository(*root)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "depscheck: %v\n", err)
		return 2
	}
	for _, violation := range violations {
		_, _ = fmt.Fprintln(stderr, violation)
	}
	if len(violations) > 0 {
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

package main

import (
	"slices"
	"strings"
)

const modulePath = "github.com/phillarmonic/aekf/"

// Each entry lists the direct dependencies that package can use within AEKF.
var localImports = map[string][]string{
	"aekf":               nil,
	"aekf/embed":         {"aekf/index"},
	"aekf/index":         {"aekf", "aekf/stale"},
	"aekf/journal":       {"aekf", "aekf/stale"},
	"aekf/okf":           {"aekf", "aekf/journal", "aekf/stale"},
	"aekf/stale":         {"aekf"},
	"cmd/aekf":           {"aekf", "aekf/embed", "aekf/index", "aekf/journal", "aekf/okf", "aekf/stale", "internal/mcpconfig", "internal/version"},
	"cmd/aekf-mcp":       {"aekf", "aekf/embed", "aekf/index", "aekf/journal", "aekf/stale", "internal/tools", "internal/version"},
	"internal/mcpconfig": {"internal/tools"},
	"internal/tools":     nil,
	"internal/version":   nil,
	"tools/benchreport":  {"aekf", "aekf/index", "aekf/okf", "aekf/stale"},
}

func forbiddenImport(pkg, importPath string, test bool) string {
	switch {
	case strings.HasPrefix(importPath, "gopkg.in/yaml.") ||
		strings.HasPrefix(importPath, "go.yaml.in/yaml/") ||
		importPath == "github.com/goccy/go-yaml" ||
		importPath == "sigs.k8s.io/yaml":
		if pkg != "aekf/okf" {
			return "YAML parsing belongs in aekf/okf"
		}
	case importPath == "database/sql" || importPath == "modernc.org/sqlite" ||
		importPath == "github.com/mattn/go-sqlite3":
		if pkg != "aekf/index" {
			return "SQLite access belongs in aekf/index"
		}
	case pkg == "aekf" && !test:
		switch importPath {
		case "embed", "io/fs", "io/ioutil", "os", "os/exec", "syscall", "net", "net/http":
			return "format code must operate on supplied data"
		}
	}

	target, local := strings.CutPrefix(importPath, modulePath)
	if !local || test && target == pkg {
		return ""
	}
	if !slices.Contains(localImports[pkg], target) {
		return "package is outside the allowed dependency list for " + pkg
	}
	return ""
}

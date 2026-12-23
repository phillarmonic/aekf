package mcpconfig

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/phillarmonic/aekf/internal/tools"
)

// mdToolName matches the numbered markdown tool headings, e.g.
// "1. **`memory_query`** — ...".
var mdToolName = regexp.MustCompile("(?m)^\\d+\\. \\*\\*`([a-z][a-z0-9_]*)`\\*\\*")

type structuredGuidance struct {
	MCPTools struct {
		Priority []struct {
			Name string `json:"name"`
		} `json:"priority"`
	} `json:"mcp_tools"`
}

// TestGuidanceListsEveryTool fails when an advertised tool is missing from any
// embedded guidance file, so the instructions cannot drift from the server.
func TestGuidanceListsEveryTool(t *testing.T) {
	registered := tools.Names()
	dir := "guidance"
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		// #nosec G304 -- path is the embedded guidance directory under the repo
		data, readErr := os.ReadFile(filepath.Join(dir, entry.Name()))
		if readErr != nil {
			t.Fatal(readErr)
		}

		var names []string
		if strings.HasSuffix(entry.Name(), ".json") {
			var parsed structuredGuidance
			if err := json.Unmarshal(data, &parsed); err != nil {
				t.Fatalf("%s is not valid JSON: %v", entry.Name(), err)
			}
			for _, item := range parsed.MCPTools.Priority {
				names = append(names, item.Name)
			}
		} else {
			for _, match := range mdToolName.FindAllStringSubmatch(string(data), -1) {
				names = append(names, match[1])
			}
		}

		for _, want := range registered {
			if !slices.Contains(names, want) {
				t.Fatalf("%s is missing tool %q (found %v)", entry.Name(), want, names)
			}
		}
	}
}

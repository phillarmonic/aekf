package aekf

import (
	"os"
	"strings"
	"testing"
)

func TestRetiredSnapshotResolves(t *testing.T) {
	t.Parallel()
	src := "@aekf|1\n" +
		"@snapshot|log-9f2|20260715T110000Z|r9\n" +
		"@retired|o5,c1\n" +
		"R|r9|r9|supersedes|c1|1|provenance=r9\n"
	issues := lintErrors(t, src)
	if HasErrors(issues) {
		t.Fatalf("retired snapshot should lint without errors: %#v", issues)
	}
	if hasCode(issues, "ref", SevWarning) {
		t.Fatalf("cite to retired c1 must resolve: %#v", issues)
	}
}

func TestRetiredValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		src  string
		code string
	}{
		{
			name: "without snapshot",
			src:  "@aekf|1\n@retired|o5,c1\nE|e1|g1|20260715T102200Z|open|g\n",
			code: "retired",
		},
		{
			name: "empty list",
			src:  "@aekf|1\n@snapshot|src|20260715T120000Z|e1\n@retired|\n",
			code: "directive",
		},
		{
			name: "missing list",
			src:  "@aekf|1\n@snapshot|src|20260715T120000Z|e1\n@retired\n",
			code: "directive",
		},
		{
			name: "malformed id",
			src:  "@aekf|1\n@snapshot|src|20260715T120000Z|e1\n@retired|not-an-id!\n",
			code: "retired",
		},
		{
			name: "duplicate directive",
			src:  "@aekf|1\n@snapshot|src|20260715T120000Z|e1\n@retired|o1\n@retired|o2\n",
			code: "retired",
		},
		{
			name: "retained collision",
			src:  "@aekf|1\n@snapshot|src|20260715T120000Z|c1\n@retired|c1\nC|c1|e1|o1|t|0.9|current|provenance=c1\n",
			code: "retired",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			issues := lintErrors(t, tt.src)
			if !hasCode(issues, tt.code, SevError) {
				t.Fatalf("expected %s error: %#v", tt.code, issues)
			}
		})
	}
}

func TestRetiredFixture(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("testdata/retired.aekf")
	if err != nil {
		t.Fatal(err)
	}
	doc, issues, err := Lint(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if HasErrors(issues) {
		for _, is := range issues {
			t.Logf("line %d: %s [%s] %s", is.Line, is.Sev, is.Code, is.Msg)
		}
		t.Fatal("retired fixture should lint without errors")
	}
	if len(doc.Retired) != 3 {
		t.Fatalf("Retired = %#v, want 3 ids", doc.Retired)
	}
}

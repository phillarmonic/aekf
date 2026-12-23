package aekf

import (
	"strings"
	"testing"
)

func TestParseRecordID(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in         string
		agent      string
		local      string
		ok         bool
		namespaced bool
	}{
		{in: "o7", ok: true, local: "o7"},
		{in: "c2f", ok: true, local: "c2f"},
		{in: "g1.o7", ok: true, agent: "g1", local: "o7", namespaced: true},
		{in: "g1.e1", ok: true, agent: "g1", local: "e1", namespaced: true},
		{in: "", ok: false},
		{in: "1o", ok: false},
		{in: "g1.", ok: false},
		{in: ".o7", ok: false},
		{in: "g1.o.7", ok: false},
		{in: "g-1.o7", ok: false},
		{in: "o_7", ok: false},
	}
	for _, tt := range tests {
		got, ok := ParseRecordID(tt.in)
		if ok != tt.ok {
			t.Errorf("ParseRecordID(%q) ok=%v, want %v", tt.in, ok, tt.ok)
			continue
		}
		if !ok {
			continue
		}
		if got.Raw != tt.in || got.Agent != tt.agent || got.Local != tt.local || got.Namespaced() != tt.namespaced {
			t.Errorf("ParseRecordID(%q) = %+v namespaced=%v", tt.in, got, got.Namespaced())
		}
	}
}

func TestParseFingerprintDirective(t *testing.T) {
	src := "@aekf|1\n" +
		"@subject|auth|abc123|repo://example/app\n" +
		"@fingerprint|auth|auth/session.go|sha256:91ab4f0123456789aaaa0000bbbb1111cccc2222dddd3333eeee4444ffff5555\n" +
		"@fingerprint|auth|auth/token.go|0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\n" +
		"E|e1|g1|20260715T102200Z|open|g\n"
	doc, issues, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("parse issues = %#v", issues)
	}
	if len(doc.Fingerprints) != 2 {
		t.Fatalf("fingerprints = %d, want 2: %#v", len(doc.Fingerprints), doc.Fingerprints)
	}
	fp := doc.Fingerprints[0]
	if fp.SubjectID != "auth" || fp.Path != "auth/session.go" {
		t.Errorf("first fingerprint = %+v", fp)
	}
	if !strings.HasPrefix(fp.SHA256, "sha256:") {
		t.Errorf("sha256 = %q", fp.SHA256)
	}
	if doc.Fingerprints[1].Path != "auth/token.go" {
		t.Errorf("second path = %q", doc.Fingerprints[1].Path)
	}

	_, lintIssues, err := Lint(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if hasCode(lintIssues, "directive", SevWarning) {
		t.Fatalf("fingerprint should not warn as unknown directive: %#v", lintIssues)
	}
}

func TestParseFingerprintsBatch(t *testing.T) {
	d1 := "sha256:91ab4f0123456789aaaa0000bbbb1111cccc2222dddd3333eeee4444ffff5555"
	d2 := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	src := "@aekf|1\n" +
		"@subject|auth|abc123|repo://example/app\n" +
		"@fingerprints|auth|auth/session.go=" + d1 + ",auth/token.go=" + d2 + "\n" +
		"E|e1|g1|20260715T102200Z|open|g\n"
	doc, issues, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("parse issues = %#v", issues)
	}
	if len(doc.Fingerprints) != 2 {
		t.Fatalf("fingerprints = %d, want 2: %#v", len(doc.Fingerprints), doc.Fingerprints)
	}
	if doc.Fingerprints[0].Path != "auth/session.go" || doc.Fingerprints[1].Path != "auth/token.go" {
		t.Fatalf("paths = %#v", doc.Fingerprints)
	}
	if doc.Fingerprints[0].Line != doc.Fingerprints[1].Line {
		t.Fatal("batch entries must share the directive line")
	}
	if HasErrors(lintErrors(t, src)) {
		t.Fatalf("batch fingerprints should lint clean: %#v", lintErrors(t, src))
	}
}

func TestNamespacedIDsAndRefs(t *testing.T) {
	src := "@aekf|1\n" +
		"@def|agent|g1|researcher\n" +
		"E|g1.e1|g1|20260715T102200Z|open|g\n" +
		"A|g1.a1|g1.e1|inspect|s|t|done\n" +
		"O|g1.o7|g1.e1|g1.a1|g1.a1#L88-L121|token rotation\n" +
		"C|g1.c1|g1.e1|g1.o7|claim|0.9|current\n" +
		"R|g1.r1|g1.o7|supports|g1.c1|\n"
	issues := lintErrors(t, src)
	if HasErrors(issues) {
		for _, is := range issues {
			t.Logf("line %d: %s [%s] %s", is.Line, is.Sev, is.Code, is.Msg)
		}
		t.Fatal("namespaced ids and refs should lint clean")
	}
	if hasCode(issues, "ref", SevWarning) {
		t.Fatalf("namespaced refs should resolve: %#v", issues)
	}
}

func TestNamespacedIDRequiresDeclaredAgent(t *testing.T) {
	src := "@aekf|1\nE|g1.e1|g1|20260715T102200Z|open|g\n"
	if !hasCode(lintErrors(t, src), "id", SevError) {
		t.Fatal("expected id error for undeclared agent prefix")
	}
}

func TestBareAndNamespacedLocalCollision(t *testing.T) {
	src := "@aekf|1\n" +
		"@def|agent|g1|researcher\n" +
		"E|e1|g1|20260715T102200Z|open|g\n" +
		"O|o7|e1|a1|f1|bare\n" +
		"O|g1.o7|e1|a1|f1|namespaced\n"
	if !hasCode(lintErrors(t, src), "id", SevError) {
		t.Fatal("expected collision between o7 and g1.o7")
	}
}

func TestReverifiesRelationAndProvenanceTag(t *testing.T) {
	src := "@aekf|1\n" +
		"@def|agent|g1|researcher\n" +
		"E|e1|g1|20260715T102200Z|open|g\n" +
		"O|o1|e1|a1|f1|old observation\n" +
		"O|o9|e1|a1|f1|recheck\n" +
		"R|r9|o9|reverifies|o1|\n" +
		"C|c1|e1|o9|still holds|0.8|current|provenance=o1\n"
	issues := lintErrors(t, src)
	if hasCode(issues, "relation-type", SevWarning) {
		t.Fatal("reverifies should be a known relation type")
	}
	if hasCode(issues, "tag", SevWarning) {
		t.Fatalf("provenance should be a known trailing tag: %#v", issues)
	}
	if HasErrors(issues) {
		for _, is := range issues {
			t.Logf("line %d: %s [%s] %s", is.Line, is.Sev, is.Code, is.Msg)
		}
		t.Fatal("reverifies + provenance document should have no errors")
	}

	empty := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\nO|o1|e1|a1|f1|t|provenance=\n"
	if !hasCode(lintErrors(t, empty), "tag", SevError) {
		t.Fatal("expected error for empty provenance tag")
	}
}

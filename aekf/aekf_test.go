package aekf

import (
	"os"
	"strings"
	"testing"
)

func TestSplitFields(t *testing.T) {
	got, err := splitFields(`F|f1|sha256:91ab4f|text/plain|blob://host/a\|b|session.go`)
	if err != nil {
		t.Fatalf("splitFields error: %v", err)
	}
	want := []string{"F", "f1", "sha256:91ab4f", "text/plain", `blob://host/a\|b`, "session.go"}
	if len(got) != len(want) {
		t.Fatalf("got %d fields, want %d: %#v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("field %d = %q, want %q", i, got[i], want[i])
		}
	}
	if dec := decode(got[4]); dec != "blob://host/a|b" {
		t.Errorf("decode = %q, want %q", dec, "blob://host/a|b")
	}
}

func TestSplitFieldsBadEscape(t *testing.T) {
	if _, err := splitFields(`O|o1|e1|a1|f1|bad \x escape`); err == nil {
		t.Fatal("expected error for invalid escape")
	}
	if _, err := splitFields(`O|o1|trailing backslash \`); err == nil {
		t.Fatal("expected error for dangling backslash")
	}
}

func TestLintValid(t *testing.T) {
	src, err := os.ReadFile("testdata/valid.aekf")
	if err != nil {
		t.Fatal(err)
	}
	_, issues, err := Lint(strings.NewReader(string(src)))
	if err != nil {
		t.Fatal(err)
	}
	if HasErrors(issues) {
		for _, is := range issues {
			t.Logf("line %d: %s [%s] %s", is.Line, is.Sev, is.Code, is.Msg)
		}
		t.Fatalf("valid document reported %d issues with errors", len(issues))
	}
}

func TestLintInvalid(t *testing.T) {
	src, err := os.ReadFile("testdata/invalid.aekf")
	if err != nil {
		t.Fatal(err)
	}
	_, issues, err := Lint(strings.NewReader(string(src)))
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string]int{}
	for _, is := range issues {
		codes[is.Code]++
	}
	for _, want := range []string{"timestamp", "status", "confidence", "dup-id", "unknown-type", "field-count"} {
		if codes[want] == 0 {
			t.Errorf("expected at least one %q issue; got codes %v", want, codes)
		}
	}
	if !HasErrors(issues) {
		t.Error("expected errors for invalid document")
	}
}

func TestMissingHeader(t *testing.T) {
	_, issues, err := Lint(strings.NewReader("E|e1|g1|20260715T102200Z|open|goal\n"))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, is := range issues {
		if is.Code == "header" {
			found = true
		}
	}
	if !found {
		t.Error("expected header issue when @aekf|1 missing")
	}
}

func TestOptionalAtField(t *testing.T) {
	// O with valid trailing at should be clean; with invalid at should error.
	base := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\nA|a1|e1|inspect|s|t|done\n"
	good := base + "O|o1|e1|a1|f1|text here|20260715T102204Z\n"
	bad := base + "O|o2|e1|a1|f1|text here|nope\n"

	_, gi, _ := Lint(strings.NewReader(good))
	for _, is := range gi {
		if is.Code == "timestamp" && is.Sev == SevError {
			t.Errorf("unexpected timestamp error on good at: %v", is)
		}
	}
	_, bi, _ := Lint(strings.NewReader(bad))
	found := false
	for _, is := range bi {
		if is.Code == "timestamp" && is.Sev == SevError {
			found = true
		}
	}
	if !found {
		t.Error("expected timestamp error for invalid at field")
	}
}

func TestAnalyzeHeuristic(t *testing.T) {
	src, err := os.ReadFile("testdata/valid.aekf")
	if err != nil {
		t.Fatal(err)
	}
	st := Analyze(string(src), HeuristicCounter, "heuristic")
	if st.Records != 11 {
		t.Errorf("records = %d, want 11", st.Records)
	}
	if st.Directives != 3 {
		t.Errorf("directives = %d, want 3", st.Directives)
	}
	if st.TotalTokens <= 0 {
		t.Error("expected positive token total")
	}
	if st.AvgTokensPerRecord() <= 0 {
		t.Error("expected positive avg tokens per record")
	}
}

func TestHotspots(t *testing.T) {
	src, err := os.ReadFile("testdata/valid.aekf")
	if err != nil {
		t.Fatal(err)
	}
	st := Analyze(string(src), HeuristicCounter, "heuristic")
	if len(st.PerRecord) != st.Records {
		t.Fatalf("per-record len = %d, want %d", len(st.PerRecord), st.Records)
	}
	top := st.Hotspots(3)
	if len(top) != 3 {
		t.Fatalf("Hotspots(3) len = %d, want 3", len(top))
	}
	for i := 1; i < len(top); i++ {
		if top[i-1].Tokens < top[i].Tokens {
			t.Errorf("hotspots not sorted descending: %d < %d", top[i-1].Tokens, top[i].Tokens)
		}
	}
	if all := st.Hotspots(0); len(all) != st.Records {
		t.Errorf("Hotspots(0) len = %d, want %d", len(all), st.Records)
	}
}

func lintErrors(t *testing.T, src string) []Issue {
	t.Helper()
	_, issues, err := Lint(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	return issues
}

func hasCode(issues []Issue, code string, sev Severity) bool {
	for _, is := range issues {
		if is.Code == code && is.Sev == sev {
			return true
		}
	}
	return false
}

func TestFeaturesClean(t *testing.T) {
	src, err := os.ReadFile("testdata/features.aekf")
	if err != nil {
		t.Fatal(err)
	}
	issues := lintErrors(t, string(src))
	if HasErrors(issues) {
		for _, is := range issues {
			t.Logf("line %d: %s [%s] %s", is.Line, is.Sev, is.Code, is.Msg)
		}
		t.Fatal("features document should have no errors")
	}
}

func TestOptionalConfidence(t *testing.T) {
	base := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\n"
	issues := lintErrors(t, base+"C|c1|e1|o1|claim||current\n")
	if hasCode(issues, "confidence", SevError) {
		t.Error("empty confidence should be valid")
	}
	issues = lintErrors(t, base+"C|c1|e1|o1|claim|1.4|current\n")
	if !hasCode(issues, "confidence", SevError) {
		t.Error("out-of-range confidence should still error")
	}
}

func TestTerseHint(t *testing.T) {
	base := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\nA|a1|e1|inspect|s|t|done\n"
	long := strings.Repeat("verbose descriptive prose about the system ", 6)
	short := "brief"

	issues := lintErrors(t, base+"O|o1|e1|a1|loc:src/x.go|"+long+"\n")
	if !hasCode(issues, "terse", SevInfo) {
		t.Error("a large O body should earn a terse hint")
	}
	issues = lintErrors(t, base+"O|o2|e1|a1|loc:src/x.go|"+short+"\n")
	if hasCode(issues, "terse", SevInfo) {
		t.Error("a small O body should not earn a terse hint")
	}
	issues = lintErrors(t, base+"A|a2|e1|inspect|s|"+long+"|done\n")
	if hasCode(issues, "terse", SevInfo) {
		t.Error("structural A records are excluded from the terse hint")
	}
	if HasErrors(issues) {
		t.Error("terse hint must never make a document invalid")
	}
}

func TestTerseAction(t *testing.T) {
	src := "@aekf|1\n@def|source|src1|repository\n" +
		"E|e1|g1|20260715T102200Z|open|find\n" +
		"¤a1|inspect|apps/server/src/bin.ts\n" +
		"O|o1|e1|a1|loc:x|the entry exists\n"
	doc, issues, err := Lint(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if HasErrors(issues) {
		t.Fatalf("terse action document should be valid, got %v", issues)
	}
	var a *Record
	for i := range doc.Records {
		if doc.Records[i].ID() == "a1" {
			a = &doc.Records[i]
		}
	}
	if a == nil {
		t.Fatal("terse action a1 not found")
	}
	if a.Type != "A" {
		t.Errorf("terse action should expand to type A, got %q", a.Type)
	}
	want := []string{"a1", "e1", "inspect", "src1", "apps/server/src/bin.ts", "done"}
	for i, w := range want {
		if i >= len(a.Fields) || a.Fields[i] != w {
			t.Fatalf("expanded fields = %v, want %v", a.Fields, want)
		}
	}
	// The O that references the terse action by id must resolve (no ref warning).
	if hasCode(issues, "ref", SevWarning) {
		t.Error("O referencing a terse action id should resolve")
	}
}

func TestTerseActionStatusOverride(t *testing.T) {
	src := "@aekf|1\n@def|source|src1|repository\n" +
		"E|e1|g1|20260715T102200Z|open|find\n" +
		"¤a1|execute|build|open\n"
	doc, _, err := Lint(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	a := doc.Records[len(doc.Records)-1]
	if a.Fields[5] != "open" {
		t.Errorf("status override = %q, want open", a.Fields[5])
	}
}

func TestTerseActionSavesTokens(t *testing.T) {
	full := "A|a1|e1|inspect|src1|apps/server/src/bin.ts|done"
	terse := "¤a1|inspect|apps/server/src/bin.ts"
	if HeuristicCounter(terse) >= HeuristicCounter(full) {
		t.Errorf("terse form (%d) should be smaller than full form (%d)", HeuristicCounter(terse), HeuristicCounter(full))
	}
}

func TestTerseActionMissingContext(t *testing.T) {
	src := "@aekf|1\n¤a1|read|README.md\n"
	_, issues, err := Lint(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if !hasCode(issues, "terse-action", SevWarning) {
		t.Error("terse action without a preceding E should warn")
	}
	if !hasCode(issues, "terse-action", SevInfo) {
		t.Error("terse action without a resolvable source should hint")
	}
	if HasErrors(issues) {
		t.Error("terse action context problems must not invalidate the document")
	}
}

func TestInheritedLocation(t *testing.T) {
	src := "@aekf|1\n@def|source|src1|repository\n" +
		"E|e1|g1|20260715T102200Z|open|find\n" +
		"A|a1|e1|inspect|src1|apps/server/src/bin.ts|done\n" +
		"O|o1|e1|a1|#L1-L15|the entry builds an Effect CLI\n"
	doc, issues, err := Lint(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	o := doc.Records[len(doc.Records)-1]
	if got := o.Fields[3]; got != "loc:apps/server/src/bin.ts#L1-L15" {
		t.Errorf("inherited evidence = %q, want loc:apps/server/src/bin.ts#L1-L15", got)
	}
	if o.Raw != "O|o1|e1|a1|#L1-L15|the entry builds an Effect CLI" {
		t.Errorf("raw should stay terse, got %q", o.Raw)
	}
	if hasCode(issues, "loc-inherit", SevWarning) {
		t.Error("resolvable inherited location should not warn")
	}
}

func TestInheritedLocationUnresolved(t *testing.T) {
	src := "@aekf|1\n" +
		"E|e1|g1|20260715T102200Z|open|find\n" +
		"O|o1|e1|a9|#L1-L15|dangling fragment\n"
	_, issues, err := Lint(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if !hasCode(issues, "loc-inherit", SevWarning) {
		t.Error("bare fragment with no resolvable action target should warn")
	}
	if HasErrors(issues) {
		t.Error("unresolved inherited location must not invalidate the document")
	}
}

func TestExternalReference(t *testing.T) {
	base := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\nA|a1|e1|inspect|s|t|done\n"
	issues := lintErrors(t, base+"O|o1|e1|a1|loc:src/x.go#L1-L9|fact\n")
	if hasCode(issues, "ref", SevWarning) {
		t.Error("scheme-qualified external ref should not warn")
	}
	issues = lintErrors(t, base+"O|o1|e1|a1|nope9|fact\n")
	if !hasCode(issues, "ref", SevWarning) {
		t.Error("unknown bare ref should warn")
	}
}

func TestIsExternalRef(t *testing.T) {
	cases := map[string]bool{
		"loc:internal/x.go": true,
		"repo://a/b":        true,
		"https://x":         true,
		"o1":                false,
		"c2f":               false,
		"":                  false,
		":oops":             false,
	}
	for in, want := range cases {
		if got := isExternalRef(in); got != want {
			t.Errorf("isExternalRef(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestTrailingTags(t *testing.T) {
	base := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\nA|a1|e1|inspect|s|t|done\n"

	if issues := lintErrors(t, base+"O|o1|e1|a1|f1|fact|sev=high|topic=perf\n"); HasErrors(issues) {
		t.Error("valid sev and topic tags should be clean")
	}
	if issues := lintErrors(t, base+"O|o1|e1|a1|f1|fact|sev=urgent\n"); !hasCode(issues, "severity", SevError) {
		t.Error("invalid severity should error")
	}
	if issues := lintErrors(t, base+"O|o1|e1|a1|f1|fact|topic=\n"); !hasCode(issues, "tag", SevError) {
		t.Error("empty topic should error")
	}
	if issues := lintErrors(t, base+"O|o1|e1|a1|f1|fact|mystery=1\n"); !hasCode(issues, "tag", SevWarning) {
		t.Error("unknown tag should warn")
	}
	if issues := lintErrors(t, base+"C|c1|e1|o1|claim|0.9|current|sev=high\n"); HasErrors(issues) {
		t.Error("sev on C should be clean")
	}
}

func TestSubjectDirective(t *testing.T) {
	good := "@aekf|1\n@subject|other|46f288a|repo://x\nE|e1|g1|20260715T102200Z|open|g\n"
	if issues := lintErrors(t, good); hasCode(issues, "directive", SevError) || hasCode(issues, "directive", SevWarning) {
		t.Error("well-formed @subject should not be flagged")
	}
	bad := "@aekf|1\n@subject|other\nE|e1|g1|20260715T102200Z|open|g\n"
	if issues := lintErrors(t, bad); !hasCode(issues, "directive", SevError) {
		t.Error("malformed @subject should error")
	}
}

func TestEndedAtOrdering(t *testing.T) {
	before := "@aekf|1\nE|e1|g1|20260715T102200Z|done|g|20260715T100000Z\n"
	if issues := lintErrors(t, before); !hasCode(issues, "timestamp", SevWarning) {
		t.Error("ended_at before started_at should warn")
	}
	after := "@aekf|1\nE|e1|g1|20260715T102200Z|done|g|20260715T104500Z\n"
	if issues := lintErrors(t, after); hasCode(issues, "timestamp", SevWarning) {
		t.Error("ended_at after started_at should be clean")
	}
}

func TestControlledTopics(t *testing.T) {
	base := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\nA|a1|e1|inspect|s|t|done\n"

	// With no @def|topic declarations, any topic is permitted (backward compat).
	if issues := lintErrors(t, base+"O|o1|e1|a1|f1|fact|topic=concurency\n"); hasCode(issues, "topic", SevWarning) {
		t.Error("undeclared topic should not warn when no topics are declared")
	}

	declared := "@aekf|1\n@def|topic|concurrency|Thread safety\nE|e1|g1|20260715T102200Z|open|g\nA|a1|e1|inspect|s|t|done\n"
	if issues := lintErrors(t, declared+"O|o1|e1|a1|f1|fact|topic=concurrency\n"); hasCode(issues, "topic", SevWarning) {
		t.Error("declared topic should be clean")
	}
	if issues := lintErrors(t, declared+"O|o1|e1|a1|f1|fact|topic=concurency\n"); !hasCode(issues, "topic", SevWarning) {
		t.Error("typo'd topic should warn once a controlled vocabulary is declared")
	}
}

func TestBatchTopics(t *testing.T) {
	// @def|topics|a,b,c declares several topics in one directive.
	declared := "@aekf|1\n@def|topics|purpose, concurrency ,domain\nE|e1|g1|20260715T102200Z|open|g\nA|a1|e1|inspect|s|t|done\n"

	doc, _, err := Parse(strings.NewReader(declared))
	if err != nil {
		t.Fatal(err)
	}
	topics, ok := doc.declaredTopics()
	if !ok || !topics["purpose"] || !topics["concurrency"] || !topics["domain"] {
		t.Fatalf("batch form should declare all three topics, got %+v", topics)
	}

	// A declared batch topic is clean; an undeclared one still warns.
	if issues := lintErrors(t, declared+"O|o1|e1|a1|f1|fact|topic=concurrency\n"); hasCode(issues, "topic", SevWarning) {
		t.Error("batch-declared topic should be clean")
	}
	if issues := lintErrors(t, declared+"O|o1|e1|a1|f1|fact|topic=concurency\n"); !hasCode(issues, "topic", SevWarning) {
		t.Error("undeclared topic should warn once a batch vocabulary exists")
	}

	// A batch list with an empty entry, or no list at all, is a directive error.
	if issues := lintErrors(t, "@aekf|1\n@def|topics|a,,b\nE|e1|g1|20260715T102200Z|open|g\n"); !hasCode(issues, "directive", SevError) {
		t.Error("empty topic name in a batch list should error")
	}
	if issues := lintErrors(t, "@aekf|1\n@def|topics\nE|e1|g1|20260715T102200Z|open|g\n"); !hasCode(issues, "directive", SevError) {
		t.Error("@def|topics with no list should error")
	}
}

func TestPrioTag(t *testing.T) {
	base := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\n"

	if issues := lintErrors(t, base+"N|n1|e1|c1|do the thing|open|prio=1\n"); HasErrors(issues) {
		t.Error("prio on N should be clean")
	}
	if issues := lintErrors(t, base+"D|d1|e1|c1|decide|accepted|prio=2\n"); HasErrors(issues) {
		t.Error("prio on D should be clean")
	}
	if issues := lintErrors(t, base+"N|n1|e1|c1|do the thing|open|prio=0\n"); !hasCode(issues, "priority", SevError) {
		t.Error("non-positive prio should error")
	}
	if issues := lintErrors(t, base+"N|n1|e1|c1|do the thing|open|prio=high\n"); !hasCode(issues, "priority", SevError) {
		t.Error("non-integer prio should error")
	}
	if issues := lintErrors(t, base+"O|o1|e1|a1|f1|fact|prio=1\n"); !hasCode(issues, "priority", SevWarning) {
		t.Error("prio on a non-D/N record should warn")
	}
}

func TestFragmentGrammar(t *testing.T) {
	base := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\nA|a1|e1|inspect|s|t|done\n"

	clean := []string{
		"O|o1|e1|a1|loc:x.go#L42-L83|fact\n",
		"O|o1|e1|a1|loc:x.go#L42|fact\n",
		"O|o1|e1|a1|loc:x.go#bytes=100-400|fact\n",
		"O|o1|e1|a1|loc:x.go#symbol=Handler|fact\n",
		"O|o1|e1|a1|loc:x.go#custom-scheme|fact\n",
	}
	for _, src := range clean {
		if issues := lintErrors(t, base+src); hasCode(issues, "fragment", SevWarning) {
			t.Errorf("fragment should be accepted: %q", src)
		}
	}

	bad := []string{
		"O|o1|e1|a1|loc:x.go#L42-83|fact\n",
		"O|o1|e1|a1|loc:x.go#bytes=100|fact\n",
		"O|o1|e1|a1|loc:x.go#symbol=|fact\n",
	}
	for _, src := range bad {
		if issues := lintErrors(t, base+src); !hasCode(issues, "fragment", SevWarning) {
			t.Errorf("malformed fragment should warn: %q", src)
		}
	}
}

func TestSubjectTag(t *testing.T) {
	base := "@aekf|1\n@subject|caphsule|f0e70e7|repo://x\n@subject|other|46f288a|repo://y\n" +
		"E|e1|g1|20260715T102200Z|open|g\nA|a1|e1|inspect|s|t|done\n"

	if issues := lintErrors(t, base+"O|o1|e1|a1|f1|fact|subject=caphsule\n"); hasCode(issues, "subject", SevWarning) {
		t.Error("subject referencing a declared subject should be clean")
	}
	if issues := lintErrors(t, base+"O|o1|e1|a1|f1|fact|subject=nope\n"); !hasCode(issues, "subject", SevWarning) {
		t.Error("subject referencing an undeclared subject should warn")
	}
	if issues := lintErrors(t, base+"O|o1|e1|a1|f1|fact|subject=\n"); !hasCode(issues, "subject", SevError) {
		t.Error("empty subject tag should error")
	}

	noSubjects := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\nA|a1|e1|inspect|s|t|done\n"
	if issues := lintErrors(t, noSubjects+"O|o1|e1|a1|f1|fact|subject=caphsule\n"); !hasCode(issues, "subject", SevWarning) {
		t.Error("subject tag with no declared @subject should warn")
	}
}

func TestDuplicateSubject(t *testing.T) {
	dup := "@aekf|1\n@subject|caphsule|f0e70e7|repo://x\n@subject|caphsule|46f288a|repo://y\n" +
		"E|e1|g1|20260715T102200Z|open|g\n"
	if issues := lintErrors(t, dup); !hasCode(issues, "subject", SevError) {
		t.Error("duplicate @subject id should error")
	}
	ok := "@aekf|1\n@subject|caphsule|f0e70e7|repo://x\n@subject|other|46f288a|repo://y\n" +
		"E|e1|g1|20260715T102200Z|open|g\n"
	if issues := lintErrors(t, ok); hasCode(issues, "subject", SevError) {
		t.Error("distinct @subject ids should be clean")
	}
}

func TestSymScheme(t *testing.T) {
	base := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\nA|a1|e1|inspect|s|t|done\n"
	issues := lintErrors(t, base+"O|o1|e1|a1|sym:phpruntime.VariantMismatchError|fact\n")
	if hasCode(issues, "ref", SevWarning) {
		t.Error("sym: reference should be treated as external and not warn")
	}
	if !isExternalRef("sym:pkg.Symbol") {
		t.Error("sym: should be recognized as an external scheme")
	}
}

func TestRiskRegister(t *testing.T) {
	src := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\n" +
		"Q|q1|e1|still open?|open\n" +
		"Q|q2|e1|answered?|answered|answer=c1\n" +
		"H|h1|e1|o1|low impact risk|0.5|open|sev=warn\n" +
		"H|h2|e1|o1|critical risk|0.5|open|sev=critical\n" +
		"N|n1|e1|c1|do later|open|prio=3\n" +
		"N|n2|e1|c1|do first|open|prio=1\n" +
		"N|n3|e1|c1|no prio|open\n"
	doc, _, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	reg := doc.RiskRegister()

	if len(reg.Risks) != 2 || reg.Risks[0].ID != "h2" {
		t.Fatalf("expected critical risk first, got %+v", reg.Risks)
	}
	if len(reg.Actions) != 3 || reg.Actions[0].ID != "n2" || reg.Actions[1].ID != "n1" || reg.Actions[2].ID != "n3" {
		t.Fatalf("actions should be prio-ordered with unranked last, got %+v", reg.Actions)
	}
	if len(reg.Questions) != 1 || reg.Questions[0].ID != "q1" {
		t.Fatalf("only open questions should appear, got %+v", reg.Questions)
	}
}

func TestLocHints(t *testing.T) {
	src := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\n" +
		"O|o1|e1|a1|loc:pkg/a.go#L1-L9|f\n" +
		"O|o2|e1|a1|loc:pkg/a.go#L20-L30|f\n" +
		"O|o3|e1|a1|loc:pkg/a.go#L40|f\n" +
		"O|o4|e1|a1|loc:pkg/b.go#L1|f\n" +
		"O|o5|e1|a1|loc:pkg/b.go#L2|f\n"
	doc, _, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	hints := doc.LocHints(3)
	if len(hints) != 1 || hints[0].Path != "pkg/a.go" || hints[0].Count != 3 {
		t.Fatalf("expected a.go promoted at count 3, got %+v", hints)
	}
	// A lower threshold surfaces b.go too; the busier path sorts first.
	hints = doc.LocHints(2)
	if len(hints) != 2 || hints[0].Path != "pkg/a.go" {
		t.Fatalf("expected both paths with a.go first, got %+v", hints)
	}
	// A threshold below 2 is floored to 2, so single citations never appear.
	if got := doc.LocHints(1); len(got) != 2 {
		t.Fatalf("threshold below 2 should floor to 2, got %+v", got)
	}
}

func TestHintsIgnoreInheritedLocations(t *testing.T) {
	// a1 inspects a hub file; three observations inherit its path via bare
	// fragments. In the source the path appears once (the action target), so the
	// hint counters must not treat the inherited evidence as repeat citations and
	// must not recommend promoting the hub or declaring a redundant root.
	src := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\n" +
		"A|a1|e1|inspect|src1|docs/narrative/core.md|done\n" +
		"O|o1|e1|a1|#L1-L9|f\n" +
		"O|o2|e1|a1|#L20-L30|f\n" +
		"O|o3|e1|a1|#L40-L50|f\n"
	doc, _, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if hints := doc.LocHints(2); len(hints) != 0 {
		t.Fatalf("inherited locations must not be counted as loc citations, got %+v", hints)
	}
	if hints := doc.RootHints(2); len(hints) != 0 {
		t.Fatalf("inherited locations must not drive root hints, got %+v", hints)
	}
	// A genuine repeated whole-path loc: reference is still promoted, and a real
	// shared prefix across distinct loc: paths still yields a root hint.
	src2 := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\n" +
		"A|a1|e1|inspect|src1|docs/narrative/core.md|done\n" +
		"O|o1|e1|a1|#L1-L9|f\n" +
		"O|o2|e1|a1|loc:docs/systems/x.md|f\n" +
		"O|o3|e1|a1|loc:docs/systems/x.md|f\n"
	doc2, _, err := Parse(strings.NewReader(src2))
	if err != nil {
		t.Fatal(err)
	}
	locs := doc2.LocHints(2)
	if len(locs) != 1 || locs[0].Path != "docs/systems/x.md" || locs[0].Count != 2 {
		t.Fatalf("a genuine repeated loc: ref should still be promoted, got %+v", locs)
	}
}

func TestSymHints(t *testing.T) {
	// sym:pkg.A is cited three times and not owned by any X, so it should be
	// suggested for promotion. sym:pkg.B is already declared by an X entity, so
	// neither its declaration nor its citations should be suggested.
	src := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\n" +
		"X|x1|struct|B|sym:pkg.B\n" +
		"O|o1|e1|a1|sym:pkg.A|f\n" +
		"O|o2|e1|a1|sym:pkg.A|f\n" +
		"O|o3|e1|a1|sym:pkg.A|f\n" +
		"O|o4|e1|a1|sym:pkg.B|f\n" +
		"O|o5|e1|a1|sym:pkg.B|f\n"
	doc, _, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}

	idx := doc.SymbolIndex()
	if idx["sym:pkg.B"] != "x1" {
		t.Fatalf("SymbolIndex should map sym:pkg.B to x1, got %+v", idx)
	}

	hints := doc.SymHints(3)
	if len(hints) != 1 || hints[0].Symbol != "sym:pkg.A" || hints[0].Count != 3 {
		t.Fatalf("expected sym:pkg.A promoted at count 3, got %+v", hints)
	}
	// A symbol already owned by an X entity is never suggested.
	for _, h := range hints {
		if h.Symbol == "sym:pkg.B" {
			t.Error("a symbol already declared by an X entity should not be suggested")
		}
	}
}

func TestSubjectAwareHints(t *testing.T) {
	// Two subjects each cite a shared repo-relative path (README.md) and a
	// shared symbol (sym:pkg.Run). With multiple subjects declared, the hints
	// must split per subject instead of merging the two different files that
	// happen to share a path.
	src := "@aekf|1\n" +
		"@subject|drun|b4e9f36|repo://phillarmonic/drun\n" +
		"@subject|caphsule|f0e70e7|repo://phillarmonic/caphsule\n" +
		"E|e1|g1|20260715T102200Z|open|g\n" +
		"O|o1|e1|a1|loc:README.md#L1|t|subject=drun\n" +
		"O|o2|e1|a1|loc:README.md#L2|t|subject=drun\n" +
		"O|o3|e1|a1|loc:README.md#L1|t|subject=caphsule\n" +
		"O|o4|e1|a1|loc:README.md#L2|t|subject=caphsule\n" +
		"O|o5|e1|a1|sym:pkg.Run|t|subject=drun\n" +
		"O|o6|e1|a1|sym:pkg.Run|t|subject=drun\n" +
		"O|o7|e1|a1|sym:pkg.Run|t|subject=caphsule\n" +
		"O|o8|e1|a1|sym:pkg.Run|t|subject=caphsule\n"
	doc, _, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}

	loc := doc.LocHints(2)
	if len(loc) != 2 {
		t.Fatalf("expected README.md split into 2 subject-scoped hints, got %+v", loc)
	}
	for _, h := range loc {
		if h.Path != "README.md" || h.Count != 2 {
			t.Fatalf("each subject should cite README.md twice, got %+v", h)
		}
		if h.Subject != "drun" && h.Subject != "caphsule" {
			t.Fatalf("loc hint should be scoped to a declared subject, got %+v", h)
		}
	}
	if loc[0].Subject == loc[1].Subject {
		t.Fatalf("the two README hints should belong to different subjects, got %+v", loc)
	}

	sym := doc.SymHints(2)
	if len(sym) != 2 {
		t.Fatalf("expected sym:pkg.Run split into 2 subject-scoped hints, got %+v", sym)
	}
	for _, h := range sym {
		if h.Symbol != "sym:pkg.Run" || h.Count != 2 {
			t.Fatalf("each subject should cite sym:pkg.Run twice, got %+v", h)
		}
	}
	if sym[0].Subject == sym[1].Subject {
		t.Fatalf("the two symbol hints should belong to different subjects, got %+v", sym)
	}
}

func TestHintsSingleSubjectUnscoped(t *testing.T) {
	// With a single declared subject the hints are not split and carry no
	// subject label, preserving the original single-subject behavior.
	src := "@aekf|1\n" +
		"@subject|only|v1|repo://x/only\n" +
		"E|e1|g1|20260715T102200Z|open|g\n" +
		"O|o1|e1|a1|loc:README.md#L1|t\n" +
		"O|o2|e1|a1|loc:README.md#L2|t|subject=only\n"
	doc, _, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	loc := doc.LocHints(2)
	if len(loc) != 1 || loc[0].Count != 2 || loc[0].Subject != "" {
		t.Fatalf("single subject should yield one unscoped README hint, got %+v", loc)
	}
}

func TestPathRoots(t *testing.T) {
	src := "@aekf|1\n" +
		"@def|root|srv|apps/server/src\n" +
		"E|e1|g1|20260715T102200Z|open|g\n" +
		"O|o1|e1|a1|loc:srv/orchestration/Engine.ts|t\n" +
		"O|o2|e1|a1|loc:apps/server/src/orchestration/Engine.ts|t\n" +
		"O|o3|e1|a1|loc:web/App.tsx|t\n"
	doc, _, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}

	roots := doc.PathRoots()
	if roots["srv"] != "apps/server/src" {
		t.Fatalf("PathRoots should map srv to apps/server/src, got %+v", roots)
	}
	// A rooted reference expands; a fragment is untouched by ExpandPath since it
	// operates on the path portion only.
	if got := doc.ExpandPath("srv/orchestration/Engine.ts"); got != "apps/server/src/orchestration/Engine.ts" {
		t.Fatalf("ExpandPath should expand a declared root, got %q", got)
	}
	// A bare root id expands to just the prefix.
	if got := doc.ExpandPath("srv"); got != "apps/server/src" {
		t.Fatalf("a bare root id should expand to the prefix, got %q", got)
	}
	// An undeclared first segment is left literal.
	if got := doc.ExpandPath("web/App.tsx"); got != "web/App.tsx" {
		t.Fatalf("an undeclared first segment should be left literal, got %q", got)
	}

	// The rooted and literal citations of the same file coalesce into one hint
	// because LocHints groups by expanded path.
	loc := doc.LocHints(2)
	if len(loc) != 1 || loc[0].Path != "apps/server/src/orchestration/Engine.ts" || loc[0].Count != 2 {
		t.Fatalf("rooted and literal citations should coalesce at the expanded path, got %+v", loc)
	}

	// An empty root value is a lint error.
	bad := "@aekf|1\n@def|root|srv|\nE|e1|g1|20260715T102200Z|open|g\n"
	_, issues, err := Lint(strings.NewReader(bad))
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, iss := range issues {
		if iss.Sev == SevError && strings.Contains(iss.Msg, "@def|root requires a non-empty path value") {
			found = true
		}
	}
	if !found {
		t.Fatal("an empty @def|root value should be a lint error")
	}
}

func TestRootHints(t *testing.T) {
	// Three distinct files share the apps/server/src prefix, each cited once, so
	// the citation-count LocHints promotion cannot see them but RootHints can.
	src := "@aekf|1\n" +
		"E|e1|g1|20260715T102200Z|open|g\n" +
		"O|o1|e1|a1|loc:apps/server/src/a/One.ts|t\n" +
		"O|o2|e1|a1|loc:apps/server/src/b/Two.ts|t\n" +
		"O|o3|e1|a1|loc:apps/server/src/c/Three.ts|t\n"
	doc, _, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.LocHints(3); len(got) != 0 {
		t.Fatalf("single-cited paths should not be LocHints candidates, got %+v", got)
	}
	hints := doc.RootHints(3)
	if len(hints) == 0 {
		t.Fatal("RootHints should surface the shared apps/server/src prefix")
	}
	top := hints[0]
	if top.Prefix != "apps/server/src" || top.Count != 3 {
		t.Fatalf("top root hint should be apps/server/src shared by 3, got %+v", top)
	}
	// Once a root covers the prefix, its citations are no longer suggested.
	rooted := "@aekf|1\n@def|root|srv|apps/server/src\n" +
		"E|e1|g1|20260715T102200Z|open|g\n" +
		"O|o1|e1|a1|loc:srv/a/One.ts|t\n" +
		"O|o2|e1|a1|loc:srv/b/Two.ts|t\n" +
		"O|o3|e1|a1|loc:srv/c/Three.ts|t\n"
	rdoc, _, err := Parse(strings.NewReader(rooted))
	if err != nil {
		t.Fatal(err)
	}
	if got := rdoc.RootHints(3); len(got) != 0 {
		t.Fatalf("citations already written through a root should not be re-suggested, got %+v", got)
	}
}

func TestSubjectBreakdown(t *testing.T) {
	// Two subjects are declared; records attribute to each with subject=, one
	// record is left unattributed, and one references a subject that was never
	// declared. The breakdown should group them accordingly.
	src := "@aekf|1\n" +
		"@subject|drun|b4e9f36|repo://phillarmonic/drun\n" +
		"@subject|caphsule|f0e70e7|repo://phillarmonic/caphsule\n" +
		"E|e1|g1|20260715T102200Z|open|g\n" +
		"O|o1|e1|a1|ev|t|subject=drun\n" +
		"O|o2|e1|a1|ev|t|subject=drun\n" +
		"O|o3|e1|a1|ev|t|subject=caphsule\n" +
		"O|o4|e1|a1|ev|t\n" +
		"O|o5|e1|a1|ev|t|subject=ghost\n"
	doc, _, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	bd := doc.SubjectBreakdown()

	if len(bd.Subjects) != 2 {
		t.Fatalf("expected 2 declared subjects, got %+v", bd.Subjects)
	}
	if bd.Subjects[0].ID != "drun" || bd.Subjects[0].Records != 2 {
		t.Fatalf("drun should carry 2 records in declaration order, got %+v", bd.Subjects[0])
	}
	if bd.Subjects[0].Version != "b4e9f36" || bd.Subjects[0].URI != "repo://phillarmonic/drun" {
		t.Fatalf("drun subject metadata not captured, got %+v", bd.Subjects[0])
	}
	if bd.Subjects[1].ID != "caphsule" || bd.Subjects[1].Records != 1 {
		t.Fatalf("caphsule should carry 1 record, got %+v", bd.Subjects[1])
	}
	// The E record and o4 have no subject= tag, so both are unattributed.
	if bd.Unattributed != 2 {
		t.Fatalf("expected 2 unattributed records, got %d", bd.Unattributed)
	}
	if bd.Undeclared["ghost"] != 1 {
		t.Fatalf("undeclared subject ghost should be counted, got %+v", bd.Undeclared)
	}
	if bd.Empty() {
		t.Fatal("breakdown with declared subjects should not be Empty")
	}

	// With a single declared subject, untagged records default to it.
	solo := "@aekf|1\n" +
		"@subject|only|v1|repo://x/only\n" +
		"E|e1|g1|20260715T102200Z|open|g\n" +
		"O|o1|e1|a1|ev|t\n" +
		"O|o2|e1|a1|ev|t\n"
	sdoc, _, err := Parse(strings.NewReader(solo))
	if err != nil {
		t.Fatal(err)
	}
	sbd := sdoc.SubjectBreakdown()
	if len(sbd.Subjects) != 1 || sbd.Subjects[0].Records != 3 || sbd.Unattributed != 0 {
		t.Fatalf("single subject should absorb all records by default, got %+v unattr=%d", sbd.Subjects, sbd.Unattributed)
	}
}

func TestCanonicalSchemaReturnsCopy(t *testing.T) {
	schema, ok := CanonicalSchema("C")
	if !ok {
		t.Fatal("expected canonical C schema")
	}
	if got, want := strings.Join(schema, ","), "id,exploration,evidence,text,confidence,status"; got != want {
		t.Fatalf("schema = %q, want %q", got, want)
	}
	schema[0] = "changed"
	again, _ := CanonicalSchema("C")
	if again[0] != "id" {
		t.Fatal("caller mutation changed canonical schema")
	}
	if schema, ok := CanonicalSchema("Z"); ok || schema != nil {
		t.Fatalf("unknown schema = %#v, %v; want nil, false", schema, ok)
	}
}

func TestDocumentProjectRecordCanonical(t *testing.T) {
	src := "@aekf|1\nO|o1|e1|a1|f1|observed|20260715T102204Z|topic=session|sev=high|future=value\n"
	doc, issues, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("parse issues = %#v", issues)
	}

	got, err := doc.ProjectRecord(doc.Records[0])
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"id": "o1", "exploration": "e1", "action": "a1",
		"evidence": "f1", "text": "observed",
	} {
		if got.Fields[key] != want {
			t.Errorf("Fields[%q] = %q, want %q", key, got.Fields[key], want)
		}
	}
	for key, want := range map[string]string{
		"at": "20260715T102204Z", "topic": "session",
		"sev": "high", "future": "value",
	} {
		if got.Metadata[key] != want {
			t.Errorf("Metadata[%q] = %q, want %q", key, got.Metadata[key], want)
		}
	}
}

func TestDocumentProjectRecordUsesDeclaredSchema(t *testing.T) {
	src := "@aekf|1\n@schema|Z|id|name\nZ|z1|custom|topic=extension\n"
	doc, _, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	got, err := doc.ProjectRecord(doc.Records[0])
	if err != nil {
		t.Fatal(err)
	}
	if got.Fields["id"] != "z1" || got.Fields["name"] != "custom" {
		t.Fatalf("declared fields = %#v", got.Fields)
	}
	if got.Metadata["topic"] != "extension" {
		t.Fatalf("metadata = %#v", got.Metadata)
	}
}

func TestProjectRecordFailures(t *testing.T) {
	if _, err := ProjectRecord(Record{Type: "Z"}, nil); err == nil {
		t.Fatal("expected error for empty schema")
	}
	if _, err := ProjectRecord(Record{Type: "Q", Fields: []string{"q1"}}, []string{"id", "text"}); err == nil {
		t.Fatal("expected error for too few fields")
	}
	doc := &Document{Schemas: map[string][]string{}}
	if _, err := doc.ProjectRecord(Record{Type: "Z"}); err == nil {
		t.Fatal("expected error for unknown record type")
	}
}

func TestTrailingTagsUseProjection(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{
			name: "canonical metadata",
			src:  "@aekf|1\nO|o1|e1|a1|f1|observed|20260715T102204Z|topic=session|sev=high|subject=repo\n",
		},
		{
			name: "declared schema",
			src:  "@aekf|1\n@schema|Z|id|name\nZ|z1|custom|prio=1|future=value\n",
		},
		{
			name: "structurally visible invalid timestamp",
			src:  "@aekf|1\nQ|q1|e1|question|open|not-a-timestamp\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, _, err := Parse(strings.NewReader(tt.src))
			if err != nil {
				t.Fatal(err)
			}
			projection, err := doc.ProjectRecord(doc.Records[0])
			if err != nil {
				t.Fatal(err)
			}
			tags := doc.trailingTags(doc.Records[0])
			if len(tags) != len(projection.Metadata) {
				t.Fatalf("report metadata = %#v, projection metadata = %#v", tags, projection.Metadata)
			}
			for key, want := range projection.Metadata {
				if tags[key] != want {
					t.Errorf("report metadata[%q] = %q, want projected value %q", key, tags[key], want)
				}
			}
		})
	}
}

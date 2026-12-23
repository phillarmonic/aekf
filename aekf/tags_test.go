package aekf

import (
	"os"
	"strings"
	"testing"
)

func TestTopicsPreserveRepeatedTopics(t *testing.T) {
	t.Parallel()
	src := "@aekf|1\n" +
		"@def|topic|runtime|Runtime selection\n" +
		"@def|topic|shims|Shim resolution\n" +
		"O|o1|e1|a1|f1|observed|topic=runtime|topic=shims\n"
	doc, issues, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("parse issues = %#v", issues)
	}
	got := doc.Topics(doc.Records[0])
	want := []string{"runtime", "shims"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("Topics = %#v, want %#v", got, want)
	}
}

func TestValidateTokensAndRationale(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		src     string
		code    string
		wantErr bool
	}{
		{
			name: "valid tokens zero",
			src:  "@aekf|1\nO|o1|e1|a1|f1|t|tokens=0\n",
		},
		{
			name: "valid tokens on any record type",
			src:  "@aekf|1\nC|c1|e1|o1|t|0.9|current|tokens=120\n",
		},
		{
			name:    "negative tokens",
			src:     "@aekf|1\nO|o1|e1|a1|f1|t|tokens=-1\n",
			code:    "tokens",
			wantErr: true,
		},
		{
			name:    "non-integer tokens",
			src:     "@aekf|1\nO|o1|e1|a1|f1|t|tokens=lots\n",
			code:    "tokens",
			wantErr: true,
		},
		{
			name:    "empty tokens",
			src:     "@aekf|1\nO|o1|e1|a1|f1|t|tokens=\n",
			code:    "tokens",
			wantErr: true,
		},
		{
			name: "valid rationale",
			src:  "@aekf|1\nD|d1|e1|o1|t|accepted|rationale=because it works\n",
		},
		{
			name:    "empty rationale",
			src:     "@aekf|1\nD|d1|e1|o1|t|accepted|rationale=\n",
			code:    "tag",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			issues := lintErrors(t, tt.src)
			if got := hasCode(issues, tt.code, SevError); got != tt.wantErr {
				t.Fatalf("hasCode(%q, error) = %v, want %v; issues = %#v", tt.code, got, tt.wantErr, issues)
			}
			if !tt.wantErr && HasErrors(issues) {
				t.Fatalf("unexpected errors: %#v", issues)
			}
		})
	}
}

func TestStaleAfterTagValidation(t *testing.T) {
	base := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\n"
	for _, row := range []string{
		"O|o1|e1|a1|f1|fact|stale_after=20261223T000000Z\n",
		"H|h1|e1|o1|hyp|0.5|open|stale_after=20261223T000000Z\n",
		"C|c1|e1|o1|claim|0.9|current|stale_after=20261223T000000Z\n",
		"D|d1|e1|o1|decide|accepted|stale_after=20261223T000000Z\n",
	} {
		if issues := lintErrors(t, base+row); hasCode(issues, "expiry", SevWarning) || hasCode(issues, "expiry", SevError) {
			t.Errorf("valid stale_after flagged: %s: %#v", row, issues)
		}
	}
	if issues := lintErrors(t, base+"O|o1|e1|a1|f1|fact|stale_after=tomorrow\n"); !hasCode(issues, "expiry", SevWarning) {
		t.Error("malformed stale_after should warn")
	}
	if issues := lintErrors(t, base+"O|o1|e1|a1|f1|fact|stale_after=20261223T000000Z|stale_after=20261224T000000Z\n"); !hasCode(issues, "expiry", SevWarning) {
		t.Error("repeated stale_after should warn")
	}
	if issues := lintErrors(t, base+"N|n1|e1|c1|do it|open|stale_after=20261223T000000Z\n"); !hasCode(issues, "expiry", SevWarning) {
		t.Error("stale_after on N should warn")
	}
}

func TestExpiryFixture(t *testing.T) {
	src, err := os.ReadFile("testdata/expiry.aekf")
	if err != nil {
		t.Fatal(err)
	}
	doc, issues, err := Lint(strings.NewReader(string(src)))
	if err != nil {
		t.Fatal(err)
	}
	if HasErrors(issues) {
		for _, is := range issues {
			t.Logf("line %d: %s [%s] %s", is.Line, is.Sev, is.Code, is.Msg)
		}
		t.Fatal("expiry fixture should lint without errors")
	}
	for _, is := range issues {
		if is.Code == "expiry" {
			t.Fatalf("expiry fixture should not warn about expiry: %#v", is)
		}
	}
	if len(doc.Records) == 0 {
		t.Fatal("expiry fixture has no records")
	}
}

func TestTrailingTagsFixture(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("testdata/tags.aekf")
	if err != nil {
		t.Fatal(err)
	}
	doc, issues, err := Lint(strings.NewReader(string(src)))
	if err != nil {
		t.Fatal(err)
	}
	if HasErrors(issues) {
		for _, is := range issues {
			t.Logf("line %d: %s [%s] %s", is.Line, is.Sev, is.Code, is.Msg)
		}
		t.Fatal("tags fixture should lint without errors")
	}
	var o1 *Record
	for i := range doc.Records {
		if doc.Records[i].ID() == "o1" {
			o1 = &doc.Records[i]
			break
		}
	}
	if o1 == nil {
		t.Fatal("o1 not found in fixture")
	}
	topics := doc.Topics(*o1)
	if len(topics) != 2 || topics[0] != "runtime" || topics[1] != "shims" {
		t.Fatalf("Topics(o1) = %#v, want [runtime shims]", topics)
	}
}

func TestProjectRecordExposesRationaleTokensAndTopics(t *testing.T) {
	t.Parallel()
	src := "@aekf|1\n" +
		"@def|topic|runtime|Runtime selection\n" +
		"@def|topic|shims|Shim resolution\n" +
		"D|d1|e1|o1|Adopt precedence-selected shims|accepted|topic=runtime|topic=shims|rationale=Matches observed load order|tokens=48\n"
	doc, _, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	proj, err := doc.ProjectRecord(doc.Records[0])
	if err != nil {
		t.Fatal(err)
	}
	if proj.Metadata["rationale"] != "Matches observed load order" || proj.Metadata["tokens"] != "48" {
		t.Fatalf("metadata = %#v", proj.Metadata)
	}
	if proj.Rationale != "Matches observed load order" || proj.Tokens != 48 {
		t.Fatalf("typed projection = rationale %q, tokens %d", proj.Rationale, proj.Tokens)
	}
	if len(proj.Topics) != 2 || proj.Topics[0] != "runtime" || proj.Topics[1] != "shims" {
		t.Fatalf("Topics = %#v, want [runtime shims]", proj.Topics)
	}
}

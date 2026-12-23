package aekf

import (
	"strings"
	"testing"
)

// liveDoc is a minimal AEKF/2 document exercising work-graph X entities,
// production cost via tokens=, and the live/superseded correction chain.
const liveDoc = "@aekf|2\n" +
	"@def|topic|runtime|Runtime selection\n" +
	"@subject|ctx|abc1234|repo://example/ctx\n" +
	"E|e1|g1|20260715T102200Z|open|map context\n" +
	"X|x1|plan|context-assembly|context-assembly\n" +
	"X|x2|task|packet-source|packet-source\n" +
	"X|x3|struct|TaskContext|sym:postgres.TaskContext\n" +
	"O|o1|e1|e1|sym:postgres.TaskContext|Verification attaches after snippets|tokens=30\n" +
	"C|c1|e1|sym:postgres.TaskContext|The store assembles snippets in one layer|0.9|current|topic=runtime|tokens=120\n" +
	"C|c2|e1|sym:postgres.TaskContext|A superseded claim|0.5|current|topic=runtime\n" +
	"R|r1|c1|supersedes|c2|1\n"

func parseLiveDoc(t *testing.T, src string) *Document {
	t.Helper()
	doc, _, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if issues := doc.Validate(); HasErrors(issues) {
		t.Fatalf("validate: %#v", issues)
	}
	return doc
}

func TestFormatVersion(t *testing.T) {
	t.Parallel()
	doc := parseLiveDoc(t, liveDoc)
	if doc.FormatVersion != "2" {
		t.Fatalf("FormatVersion = %q, want 2", doc.FormatVersion)
	}
	for _, v := range []string{"1", "2"} {
		if !SupportedVersion(v) {
			t.Errorf("SupportedVersion(%q) = false, want true", v)
		}
	}
	if SupportedVersion("3") || SupportedVersion("") {
		t.Error("SupportedVersion accepted an unsupported version")
	}
}

func TestLegacyVersionStillReads(t *testing.T) {
	t.Parallel()
	legacy := strings.Replace(liveDoc, "@aekf|2", "@aekf|1", 1)
	doc, _, err := Parse(strings.NewReader(legacy))
	if err != nil {
		t.Fatal(err)
	}
	if issues := doc.Validate(); HasErrors(issues) {
		t.Fatalf("an @aekf|1 document must stay valid: %#v", issues)
	}
	if doc.FormatVersion != "1" {
		t.Fatalf("FormatVersion = %q, want 1", doc.FormatVersion)
	}
}

func TestUnsupportedVersionFails(t *testing.T) {
	t.Parallel()
	src := strings.Replace(liveDoc, "@aekf|2", "@aekf|9", 1)
	_, issues, err := Lint(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if !hasCode(issues, "version", SevError) {
		t.Fatalf("expected a version error, got %#v", issues)
	}
}

func TestWorkEntities(t *testing.T) {
	t.Parallel()
	doc := parseLiveDoc(t, liveDoc)
	work := doc.WorkEntities()
	if len(work) != 2 {
		t.Fatalf("WorkEntities = %#v, want the plan and task", work)
	}
	if work[0].Kind != EntityKindPlan || work[0].Ref != "context-assembly" {
		t.Errorf("work[0] = %#v", work[0])
	}
	if work[1].Kind != EntityKindTask || work[1].Ref != "packet-source" {
		t.Errorf("work[1] = %#v", work[1])
	}
	if len(doc.Entities()) != 3 {
		t.Errorf("Entities = %d, want 3", len(doc.Entities()))
	}
}

func TestLiveKnowledgeAndCorrection(t *testing.T) {
	t.Parallel()
	doc := parseLiveDoc(t, liveDoc)
	superseded := doc.SupersededIDs()
	if !superseded["c2"] || len(superseded) != 1 {
		t.Fatalf("SupersededIDs = %#v, want {c2}", superseded)
	}
	live := doc.LiveClaims()
	if len(live) != 1 || live[0].ID() != "c1" {
		t.Fatalf("LiveClaims = %#v, want [c1]", live)
	}
	if len(doc.LiveObservations()) != 1 {
		t.Errorf("LiveObservations = %d, want 1", len(doc.LiveObservations()))
	}
	if topics := doc.AllTopics(); len(topics) != 1 || topics[0] != "runtime" {
		t.Errorf("AllTopics = %#v, want [runtime]", topics)
	}
}

func TestExplorationTokens(t *testing.T) {
	t.Parallel()
	doc := parseLiveDoc(t, liveDoc)
	if got := doc.ExplorationTokens(); got != 150 {
		t.Fatalf("ExplorationTokens = %d, want 150", got)
	}
}

func TestSeverityLowMedium(t *testing.T) {
	t.Parallel()
	for _, sev := range []string{"low", "medium", "high", "critical", "info", "warn"} {
		src := "@aekf|2\n" +
			"@subject|ctx|abc1234|repo://example/ctx\n" +
			"O|o1|e1|a1|sym:postgres.TaskContext|notable|sev=" + sev + "\n"
		_, issues, err := Lint(strings.NewReader(src))
		if err != nil {
			t.Fatal(err)
		}
		if hasCode(issues, "severity", SevError) {
			t.Errorf("sev=%s rejected: %#v", sev, issues)
		}
	}
}

func TestUnknownEntityTypeWarnsNotErrors(t *testing.T) {
	t.Parallel()
	src := "@aekf|2\n" +
		"@subject|ctx|abc1234|repo://example/ctx\n" +
		"X|x1|widget|Thing|ref:thing\n"
	_, issues, err := Lint(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if HasErrors(issues) {
		t.Fatalf("an unknown entity type must not be an error: %#v", issues)
	}
	if !hasCode(issues, "entity-type", SevWarning) {
		t.Fatalf("expected an entity-type warning, got %#v", issues)
	}
}

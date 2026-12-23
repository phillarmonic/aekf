package aekf

import (
	"strings"
	"testing"
)

const verifiesBase = "@aekf|1\n" +
	"@def|agent|g1|writer\n" +
	"@def|agent|g2|human:maya\n" +
	"@def|agent|g3|process:nightly\n" +
	"@def|agent|g4|team:release\n" +
	"@def|agent|g5|human:\n" +
	"E|e1|g1|20261222T100000Z|open|goal\n" +
	"O|o1|e1|a1|loc:x.go#L1|fact\n" +
	"C|c1|e1|o1|claim|0.9|current|20261222T101000Z\n"

func TestVerifiesKnownRelationAndValid(t *testing.T) {
	src := verifiesBase + "R|r1|g2|verifies|c1||20261222T103000Z\n"
	issues := lintErrors(t, src)
	if HasErrors(issues) {
		t.Fatalf("valid verifies should lint without errors: %#v", issues)
	}
	for _, is := range issues {
		if is.Code == "relation-type" {
			t.Fatalf("verifies should be a known relation type: %#v", is)
		}
		if is.Code == "verification" {
			t.Fatalf("valid independent verifies should not warn: %#v", is)
		}
	}
	if hasCode(issues, "timestamp", SevError) {
		t.Fatalf("valid at should not error: %#v", issues)
	}
}

func TestReservedPrefixDeclarationRemainsValid(t *testing.T) {
	issues := lintErrors(t, verifiesBase)
	// The empty human: identity on line 6 is still a valid legacy declaration;
	// only using it as a verifier is invalid.
	for _, is := range issues {
		if is.Line == 6 {
			t.Fatalf("actor declaration should not produce a diagnostic: %#v", is)
		}
	}
	if HasErrors(issues) {
		t.Fatalf("base document should have no errors: %#v", issues)
	}
}

func TestVerifiesValidationErrors(t *testing.T) {
	tests := []struct {
		name string
		row  string
		code string
	}{
		{"missing at", "R|r1|g2|verifies|c1|\n", "timestamp"},
		{"repeated at", "R|r1|g2|verifies|c1||20261222T103000Z|at=20261222T104000Z\n", "timestamp"},
		{"malformed at", "R|r1|g2|verifies|c1||at=tomorrow\n", "timestamp"},
		{"undeclared source", "R|r1|g9|verifies|c1||20261222T103000Z\n", "verification"},
		{"namespaced source", "R|r1|g1.r9|verifies|c1||20261222T103000Z\n", "verification"},
		{"source list", "R|r1|g2,g3|verifies|c1||20261222T103000Z\n", "verification"},
		{"empty reserved identity", "R|r1|g5|verifies|c1||20261222T103000Z\n", "verification"},
		{"missing target", "R|r1|g2|verifies|missing||20261222T103000Z\n", "verification"},
		{"target fragment", "R|r1|g2|verifies|c1#L1||20261222T103000Z\n", "verification"},
		{"target list", "R|r1|g2|verifies|c1,o1||20261222T103000Z\n", "verification"},
		{"target wrong type", "R|r1|g2|verifies|e1||20261222T103000Z\n", "verification"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			issues := lintErrors(t, verifiesBase+tt.row)
			if !hasCode(issues, tt.code, SevError) {
				t.Fatalf("expected error %q; issues = %#v", tt.code, issues)
			}
		})
	}
}

func TestVerifiesSelfCheckWarns(t *testing.T) {
	src := verifiesBase + "R|r1|g1|verifies|c1||20261222T103000Z\n"
	issues := lintErrors(t, src)
	found := false
	for _, is := range issues {
		if is.Code == "verification" && is.Sev == SevWarning && strings.Contains(is.Msg, "self-check") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected self-check warning: %#v", issues)
	}
	if HasErrors(issues) {
		t.Fatalf("self-check should be a warning, not an error: %#v", issues)
	}

	alias := verifiesBase + "@def|agent|g6|writer\nR|r1|g6|verifies|c1||20261222T103000Z\n"
	aliasIssues := lintErrors(t, alias)
	found = false
	for _, is := range aliasIssues {
		if is.Code == "verification" && is.Sev == SevWarning && strings.Contains(is.Msg, "self-check") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected alias self-check warning: %#v", aliasIssues)
	}
}

func TestJournalVerifiesBareActorSource(t *testing.T) {
	good := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|writer",
		"@def|agent|g2|human:maya",
		"@journal|g1",
		"E|g1.e1|g1|20261222T100000Z|open|goal",
		"A|g1.a1|g1.e1|inspect|src1|auth/session.go|done",
		"O|g1.o1|g1.e1|g1.a1|loc:x.go#L1|fact|20261222T100500Z",
		"C|g1.c1|g1.e1|g1.o1|claim|0.9|current|20261222T101000Z",
		"R|g1.r1|g2|verifies|g1.c1||20261222T103000Z",
		"",
	}, "\n")
	issues := lintErrors(t, good)
	if HasErrors(issues) {
		t.Fatalf("journal verifies with bare declared actor source should lint clean: %#v", issues)
	}
	if hasCode(issues, "journal", SevError) {
		t.Fatalf("verifies source should be exempt from the journal bare-id error: %#v", issues)
	}
	if hasCode(issues, "relation-type", SevWarning) {
		t.Fatalf("verifies should be a known relation type: %#v", issues)
	}

	supports := strings.Replace(good, "|verifies|", "|supports|", 1)
	if !hasCode(lintErrors(t, supports), "journal", SevError) {
		t.Fatal("non-verifies row must keep the journal bare-id error")
	}

	undeclared := strings.Replace(good, "|g2|verifies|", "|g9|verifies|", 1)
	if !hasCode(lintErrors(t, undeclared), "journal", SevError) {
		t.Fatal("undeclared bare verifies source must keep the journal error")
	}
	if !hasCode(lintErrors(t, undeclared), "verification", SevError) {
		t.Fatal("undeclared verifies source must be an invalid verification")
	}

	bareTarget := strings.Replace(good, "|verifies|g1.c1|", "|verifies|c1|", 1)
	if !hasCode(lintErrors(t, bareTarget), "journal", SevError) {
		t.Fatal("bare journal target must keep the journal bare-id error")
	}
}

func TestJournalVerifiesCrossAgentTargetPendingMerge(t *testing.T) {
	g2 := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g2|human:maya",
		"@journal|g2",
		"E|g2.e1|g2|20261222T102000Z|open|Review",
		"R|g2.r1|g2|verifies|g1.c1||20261222T110000Z",
		"",
	}, "\n")
	issues := lintErrors(t, g2)
	if HasErrors(issues) {
		t.Fatalf("journal cross-agent verifies target should wait for merge, not error: %#v", issues)
	}
	if !hasCode(issues, "ref-cross-agent", SevInfo) {
		t.Fatalf("expected ref-cross-agent info for g1.c1: %#v", issues)
	}
}

package aekf

import (
	"strings"
	"testing"
)

func TestCurrentClaimRequiresEvidence(t *testing.T) {
	base := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g\n"
	if !hasCode(lintErrors(t, base+"C|c1|e1||claim||current\n"), "evidence", SevError) {
		t.Fatal("expected evidence error for current claim with empty evidence")
	}
	if hasCode(lintErrors(t, base+"C|c1|e1||withdrawn||rejected\n"), "evidence", SevError) {
		t.Fatal("rejected claim may have empty evidence")
	}
	if hasCode(lintErrors(t, base+"C|c1|e1|o1|claim||current\n"), "evidence", SevError) {
		t.Fatal("current claim with evidence should be clean")
	}
}

func TestJournalNamespace(t *testing.T) {
	good := "@aekf|1\n" +
		"@def|agent|g1|researcher\n" +
		"@journal|g1\n" +
		"@subject|auth|rev1|repo://example/auth\n" +
		"E|g1.e1|g1|20260715T102200Z|open|g\n" +
		"A|g1.a1|g1.e1|inspect|s|t|done\n" +
		"O|g1.o1|g1.e1|g1.a1|g1.a1|fact\n"
	if HasErrors(lintErrors(t, good)) {
		t.Fatalf("valid journal should have no errors: %#v", lintErrors(t, good))
	}

	bare := "@aekf|1\n@def|agent|g1|researcher\n@journal|g1\nE|e1|g1|20260715T102200Z|open|g\n"
	if !hasCode(lintErrors(t, bare), "journal", SevError) {
		t.Fatal("expected journal error for bare id")
	}

	wrongAgent := "@aekf|1\n@def|agent|g1|researcher\n@journal|g1\nE|g1.e1|other|20260715T102200Z|open|g\n"
	if !hasCode(lintErrors(t, wrongAgent), "journal", SevError) {
		t.Fatal("expected journal error when E.agent mismatches")
	}

	undeclared := "@aekf|1\n@journal|g1\nE|g1.e1|g1|20260715T102200Z|open|g\n"
	if !hasCode(lintErrors(t, undeclared), "journal", SevError) {
		t.Fatal("expected journal error for undeclared agent")
	}

	bareRef := "@aekf|1\n" +
		"@def|agent|g1|researcher\n" +
		"@journal|g1\n" +
		"E|g1.e1|g1|20260715T102200Z|open|g\n" +
		"A|g1.a1|g1.e1|inspect|s|t|done\n" +
		"O|g1.o1|g1.e1|a1|f1|fact\n"
	if !hasCode(lintErrors(t, bareRef), "journal", SevError) {
		t.Fatal("expected journal error for bare reference")
	}
}

func TestFingerprintDirectiveRules(t *testing.T) {
	digest := "sha256:91ab4f0123456789aaaa0000bbbb1111cccc2222dddd3333eeee4444ffff5555"
	good := "@aekf|1\n@subject|auth|rev1|repo://example/auth\n@fingerprint|auth|auth/session.go|" + digest + "\nE|e1|g1|20260715T102200Z|open|g\n"
	if HasErrors(lintErrors(t, good)) {
		t.Fatalf("valid fingerprint should have no errors: %#v", lintErrors(t, good))
	}

	arity := "@aekf|1\n@fingerprint|auth|p\nE|e1|g1|20260715T102200Z|open|g\n"
	if !hasCode(lintErrors(t, arity), "directive", SevError) {
		t.Fatal("expected directive error for fingerprint arity")
	}

	forward := "@aekf|1\n@fingerprint|auth|auth/session.go|" + digest + "\n@subject|auth|rev1|repo://example/auth\nE|e1|g1|20260715T102200Z|open|g\n"
	if !hasCode(lintErrors(t, forward), "fingerprint", SevError) {
		t.Fatal("expected fingerprint error for subject declared later")
	}

	badDigest := "@aekf|1\n@subject|auth|rev1|repo://example/auth\n@fingerprint|auth|p.go|not-a-hash\nE|e1|g1|20260715T102200Z|open|g\n"
	if !hasCode(lintErrors(t, badDigest), "fingerprint", SevError) {
		t.Fatal("expected fingerprint error for bad digest")
	}

	dotdot := "@aekf|1\n@subject|auth|rev1|repo://example/auth\n@fingerprint|auth|../secret.go|" + digest + "\nE|e1|g1|20260715T102200Z|open|g\n"
	if !hasCode(lintErrors(t, dotdot), "fingerprint", SevError) {
		t.Fatal("expected fingerprint error for .. path segment")
	}

	dup := good + "@fingerprint|auth|auth/session.go|" + digest + "\n"
	if !hasCode(lintErrors(t, dup), "fingerprint", SevWarning) {
		t.Fatal("expected warning for identical fingerprint triple")
	}
}

func TestFingerprintsBatchLint(t *testing.T) {
	digest := "sha256:91ab4f0123456789aaaa0000bbbb1111cccc2222dddd3333eeee4444ffff5555"
	good := "@aekf|1\n@subject|auth|rev1|repo://example/auth\n@fingerprints|auth|auth/session.go=" + digest + "\nE|e1|g1|20260715T102200Z|open|g\n"
	if HasErrors(lintErrors(t, good)) {
		t.Fatalf("valid batch should have no errors: %#v", lintErrors(t, good))
	}

	arity := "@aekf|1\n@fingerprints|auth\nE|e1|g1|20260715T102200Z|open|g\n"
	if !hasCode(lintErrors(t, arity), "directive", SevError) {
		t.Fatal("expected directive error for fingerprints arity")
	}

	badEntry := "@aekf|1\n@subject|auth|rev1|repo://example/auth\n@fingerprints|auth|auth/session.go\nE|e1|g1|20260715T102200Z|open|g\n"
	if !hasCode(lintErrors(t, badEntry), "fingerprint", SevError) {
		t.Fatal("expected fingerprint error for entry without =")
	}

	covered := "@aekf|1\n@subject|auth|rev1|repo://example/auth\n@fingerprints|auth|auth/session.go=" + digest + "\nE|e1|g1|20260715T102200Z|open|g\nA|a1|e1|inspect|s|auth/session.go|done|subject=auth\n"
	if hasCode(lintErrors(t, covered), "fingerprint", SevWarning) || hasCode(lintErrors(t, covered), "fingerprint", SevError) {
		t.Fatalf("batch coverage should satisfy cited paths: %#v", lintErrors(t, covered))
	}
}

func TestFingerprintCoverage(t *testing.T) {
	digest := "sha256:91ab4f0123456789aaaa0000bbbb1111cccc2222dddd3333eeee4444ffff5555"
	missing := "@aekf|1\n@subject|auth|rev1|repo://example/auth\nE|e1|g1|20260715T102200Z|open|g\nA|a1|e1|inspect|s|auth/session.go|done|subject=auth\n"
	if !hasCode(lintErrors(t, missing), "fingerprint", SevWarning) {
		t.Fatal("expected fingerprint warning for missing coverage in single-writer doc")
	}

	journalMissing := "@aekf|1\n@def|agent|g1|researcher\n@journal|g1\n@subject|auth|rev1|repo://example/auth\nE|g1.e1|g1|20260715T102200Z|open|g\nA|g1.a1|g1.e1|inspect|s|auth/session.go|done|subject=auth\n"
	if !hasCode(lintErrors(t, journalMissing), "fingerprint", SevError) {
		t.Fatal("expected fingerprint error for missing coverage in a journal")
	}

	covered := "@aekf|1\n@subject|auth|rev1|repo://example/auth\n@fingerprint|auth|auth/session.go|" + digest + "\nE|e1|g1|20260715T102200Z|open|g\nA|a1|e1|inspect|s|auth/session.go|done|subject=auth\n"
	if hasCode(lintErrors(t, covered), "fingerprint", SevWarning) || hasCode(lintErrors(t, covered), "fingerprint", SevError) {
		t.Fatalf("covered path should not fingerprint-warn: %#v", lintErrors(t, covered))
	}
}

func TestSnapshotProvenance(t *testing.T) {
	snap := "@aekf|1\n@snapshot|src|20260715T120000Z|e1\nE|e1|g1|20260715T102200Z|open|g|provenance=src.e1\n"
	if HasErrors(lintErrors(t, snap)) {
		t.Fatalf("snapshot with provenance should be clean of errors: %#v", lintErrors(t, snap))
	}

	missing := "@aekf|1\n@snapshot|src|20260715T120000Z|e1\nE|e1|g1|20260715T102200Z|open|g\n"
	if !hasCode(lintErrors(t, missing), "provenance", SevError) {
		t.Fatal("expected provenance error when snapshot record omits the tag")
	}

	bad := "@aekf|1\n@snapshot|src|20260715T120000Z|e1\nE|e1|g1|20260715T102200Z|open|g|provenance=not-an-id!\n"
	if !hasCode(lintErrors(t, bad), "provenance", SevError) {
		t.Fatal("expected provenance error for invalid identifier")
	}

	outside := "@aekf|1\nE|e1|g1|20260715T102200Z|open|g|provenance=o1\n"
	if !hasCode(lintErrors(t, outside), "provenance", SevWarning) {
		t.Fatal("expected provenance warning outside a snapshot")
	}
}

func TestImplicitProvenanceOnMergedSnapshot(t *testing.T) {
	merged := strings.Join([]string{
		"@aekf|1",
		"@merge|20260715T110000Z|g1,g2",
		"@snapshot|merge-g1-g2|20260715T110000Z|g1.e1",
		"@def|agent|g1|researcher",
		"E|g1.e1|g1|20260715T102200Z|open|goal",
		"",
	}, "\n")
	issues := lintErrors(t, merged)
	if HasErrors(issues) {
		t.Fatalf("merged snapshot may omit provenance=: %#v", issues)
	}

	rewritten := strings.Join([]string{
		"@aekf|1",
		"@merge|20260715T110000Z|g1",
		"@snapshot|src|20260715T110000Z|c2",
		"E|c2|g1|20260715T102200Z|open|goal",
		"",
	}, "\n")
	if !hasCode(lintErrors(t, rewritten), "provenance", SevError) {
		t.Fatal("rewritten bare id still requires provenance=")
	}

	foreign := strings.Join([]string{
		"@aekf|1",
		"@merge|20260715T110000Z|g1",
		"@snapshot|src|20260715T110000Z|g2.e1",
		"E|g2.e1|g2|20260715T102200Z|open|goal",
		"",
	}, "\n")
	if !hasCode(lintErrors(t, foreign), "provenance", SevError) {
		t.Fatal("agent not on @merge still requires provenance=")
	}

	doc, _, err := Parse(strings.NewReader(merged))
	if err != nil {
		t.Fatal(err)
	}
	proj, err := doc.ProjectRecord(doc.Records[0])
	if err != nil {
		t.Fatal(err)
	}
	if proj.Metadata["provenance"] != "g1.e1" {
		t.Fatalf("effective provenance = %q, want g1.e1", proj.Metadata["provenance"])
	}
	if !doc.ImplicitProvenance(doc.Records[0]) {
		t.Fatal("expected ImplicitProvenance")
	}
}

func TestMergeDirective(t *testing.T) {
	unsorted := "@aekf|1\n@merge|20260715T120000Z|g2,g1\nE|e1|g1|20260715T102200Z|open|g\n"
	if !hasCode(lintErrors(t, unsorted), "directive", SevError) {
		t.Fatal("expected error for unsorted merge agents")
	}

	both := "@aekf|1\n@def|agent|g1|researcher\n@journal|g1\n@merge|20260715T120000Z|g1\nE|g1.e1|g1|20260715T102200Z|open|g\n"
	if !hasCode(lintErrors(t, both), "journal", SevError) {
		t.Fatal("expected error when merge and journal coexist")
	}
}

func TestParseFingerprintStillStored(t *testing.T) {
	src := "@aekf|1\n@subject|auth|rev1|repo://x\n@fingerprint|auth|p.go|sha256:91ab4f0123456789aaaa0000bbbb1111cccc2222dddd3333eeee4444ffff5555\n"
	doc, _, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Fingerprints) != 1 || doc.Fingerprints[0].Path != "p.go" {
		t.Fatalf("fingerprints = %#v", doc.Fingerprints)
	}
}

func TestJournalCrossAgentRefSeverity(t *testing.T) {
	g2 := strings.Join([]string{
		"@aekf|1",
		"@journal|g2",
		"@def|agent|g2|reviewer",
		"E|g2.e1|g2|20260715T103000Z|open|Review",
		"C|g2.c1|g2.e1|g1.c1|agrees|0.9|current",
		"C|g2.c2|g2.e1|g2.missing|own miss|0.5|rejected",
		"",
	}, "\n")
	issues := lintErrors(t, g2)
	if !hasCode(issues, "ref-cross-agent", SevInfo) {
		t.Fatalf("expected info for g1.c1: %#v", issues)
	}
	foundOwn := false
	foundWarn := false
	for _, is := range issues {
		if is.Sev == SevWarning && is.Code == "ref" && strings.Contains(is.Msg, "g2.missing") {
			foundOwn = true
		}
		if is.Sev == SevWarning && is.Code == "ref" && strings.Contains(is.Msg, "g1.c1") {
			foundWarn = true
		}
	}
	if !foundOwn {
		t.Fatalf("own-agent unresolved should stay warning: %#v", issues)
	}
	if foundWarn {
		t.Fatal("cross-agent cite must not be a warning")
	}

	g1 := strings.Join([]string{
		"@aekf|1",
		"@journal|g1",
		"@def|agent|g1|researcher",
		"E|g1.e1|g1|20260715T102200Z|open|Find",
		"O|g1.o1|g1.e1|g1.a1|loc:x.go#L1|fact",
		"C|g1.c1|g1.e1|g1.o1|claim|0.9|current",
		"",
	}, "\n")
	sib, _, err := Parse(strings.NewReader(g1))
	if err != nil {
		t.Fatal(err)
	}
	_, withIssues, err := Lint(strings.NewReader(g2), WithDocuments(sib))
	if err != nil {
		t.Fatal(err)
	}
	if hasCode(withIssues, "ref-cross-agent", SevInfo) {
		t.Fatalf("-with should resolve g1.c1: %#v", withIssues)
	}

	bare := strings.Join([]string{
		"@aekf|1",
		"@journal|g2",
		"@def|agent|g2|reviewer",
		"E|g2.e1|g2|20260715T103000Z|open|Review",
		"C|g2.c1|g2.e1|missing|bare cite|0.9|rejected",
		"",
	}, "\n")
	bareIssues := lintErrors(t, bare)
	if !hasCode(bareIssues, "journal", SevError) {
		t.Fatal("bare journal ref should stay an error")
	}
	if !hasCode(bareIssues, "ref", SevWarning) {
		t.Fatal("bare unresolved id should stay a warning")
	}
}

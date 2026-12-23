package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/phillarmonic/aekf/aekf"
)

func TestVerifyCLIAppendsHumanVerification(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "g1.aekf")
	initial := strings.Join([]string{
		"@aekf|1",
		"@journal|g1",
		"@def|agent|g1|writer",
		"E|g1.e1|g1|20261222T100000Z|open|goal",
		"O|g1.o1|g1.e1|g1.a1|loc:x.go#L1|fact",
		"C|g1.c1|g1.e1|g1.o1|Token refresh is not atomic|0.9|current|20261222T101000Z",
		"",
	}, "\n")
	if err := os.WriteFile(path, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := runVerify([]string{path, "g1.c1", "-as", "human:maya", "-at", "20261222T110000Z"}, &out); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(raw), initial) {
		t.Fatalf("verify rewrote earlier bytes:\n%s", raw)
	}
	if !strings.Contains(out.String(), "added actor") {
		t.Fatalf("verify output = %q", out.String())
	}
	doc, issues, err := aekf.Lint(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(issues) {
		t.Fatalf("verify output lint errors: %#v", issues)
	}
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	if got := aekf.TrustTiers(doc, nil, now)["g1.c1"]; got != aekf.TrustHumanReviewed {
		t.Fatalf("tier after verify = %s, want human-reviewed", got)
	}

	// A second verification reuses the declared actor instead of adding a
	// duplicate definition.
	beforeSecond := string(raw)
	out.Reset()
	if verifyErr := runVerify([]string{path, "g1.c1", "-as", "human:maya", "-at", "20261222T111000Z"}, &out); verifyErr != nil {
		t.Fatal(verifyErr)
	}
	afterSecond, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(afterSecond), beforeSecond) {
		t.Fatal("second verify rewrote earlier bytes")
	}
	if got := strings.Count(string(afterSecond), "@def|agent|"); got != 2 {
		t.Fatalf("actor defs = %d, want 2 (g1 and one human actor):\n%s", got, afterSecond)
	}
}

func TestVerifyCLIRejectsMissingTargetAndEmptyIdentity(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "g1.aekf")
	initial := "@aekf|1\n@journal|g1\n@def|agent|g1|writer\nE|g1.e1|g1|20261222T100000Z|open|goal\nC|g1.c1|g1.e1|g1.o1|claim|0.9|current\n"
	if err := os.WriteFile(path, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runVerify([]string{path, "g1.missing", "-as", "human:maya"}, &bytes.Buffer{}); err == nil {
		t.Fatal("expected missing target to fail")
	}
	if err := runVerify([]string{path, "g1.c1", "-as", "human:"}, &bytes.Buffer{}); err == nil {
		t.Fatal("expected empty human identity to fail")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != initial {
		t.Fatal("failed verify mutated the journal")
	}
}

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/index"
	"github.com/phillarmonic/aekf/aekf/journal"
	"github.com/phillarmonic/aekf/aekf/stale"
)

// TestTrustLoopCLI walks one claim through the whole verification and
// freshness loop using the CLI commands: unverified fresh, human-reviewed
// fresh, stale after its cited file changes, reverified, and verified again.
func TestTrustLoopCLI(t *testing.T) {
	dir := t.TempDir()
	rel := "auth/session.go"
	abs := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	oldBytes := []byte("old\n")
	if err := os.WriteFile(abs, oldBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	journalPath := filepath.Join(dir, "g1.aekf")
	if err := runJournal([]string{"new", journalPath, "-agent", "g1", "-label", "writer"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	j, err := journal.Open(journalPath, "g1", "writer")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []aekf.Directive{
		{Name: "def", Args: []string{"source", "src1", "repository"}},
		{Name: "subject", Args: []string{"auth", "v1", dir}},
		{Name: "fingerprint", Args: []string{"auth", rel, "sha256:" + sha256Hex(oldBytes)}},
	} {
		if appendErr := j.AppendDirective(d); appendErr != nil {
			t.Fatal(appendErr)
		}
	}
	for _, rec := range []aekf.Record{
		{Type: "E", Fields: []string{"g1.e1", "g1", "20261222T100000Z", "done", "Verify token refresh"}},
		{Type: "A", Fields: []string{"g1.a1", "g1.e1", "inspect", "src1", rel, "done"}},
		{Type: "O", Fields: []string{"g1.o1", "g1.e1", "g1.a1", "loc:" + rel, "saw old bytes"}},
		{Type: "C", Fields: []string{"g1.c1", "g1.e1", "g1.o1", "Token refresh is not atomic", "0.9", "current", "20261222T101000Z"}},
	} {
		if _, appendErr := j.Append(rec); appendErr != nil {
			t.Fatal(appendErr)
		}
	}

	dbPath := filepath.Join(dir, "idx.sqlite")
	assertState := func(step string, wantFresh stale.Label, wantTrust aekf.TrustTier) {
		t.Helper()
		raw, readErr := os.ReadFile(journalPath)
		if readErr != nil {
			t.Fatal(readErr)
		}
		_, issues, lintErr := aekf.Lint(strings.NewReader(string(raw)))
		if lintErr != nil {
			t.Fatalf("%s: lint error: %v", step, lintErr)
		}
		if aekf.HasErrors(issues) {
			t.Fatalf("%s: journal has lint errors: %#v", step, issues)
		}
		if got := staleCLILabel(t, dir, journalPath, "g1.c1"); got != wantFresh {
			t.Errorf("%s: stale label = %q, want %q", step, got, wantFresh)
		}
		gotFresh, gotTrust := queryClaimState(t, dbPath, dir, journalPath, "g1.c1")
		if gotFresh != wantFresh || gotTrust != wantTrust {
			t.Errorf("%s: query claim = (%q, %q), want (%q, %q)", step, gotFresh, gotTrust, wantFresh, wantTrust)
		}
	}

	assertState("claim", stale.Fresh, aekf.TrustUnverified)

	var out bytes.Buffer
	if verifyErr := runVerify([]string{journalPath, "g1.c1", "-as", "human:maya", "-at", "20261222T110000Z"}, &out); verifyErr != nil {
		t.Fatal(verifyErr)
	}
	if !strings.Contains(out.String(), "added actor") {
		t.Fatalf("verify output = %q", out.String())
	}
	assertState("after human verify", stale.Fresh, aekf.TrustHumanReviewed)

	newBytes := []byte("new\n")
	if writeErr := os.WriteFile(abs, newBytes, 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	assertState("after editing cited file", stale.Stale, aekf.TrustUnverified)

	j2, err := journal.Open(journalPath, "g1", "writer")
	if err != nil {
		t.Fatal(err)
	}
	if appendErr := j2.AppendDirective(aekf.Directive{Name: "fingerprint", Args: []string{"auth", rel, "sha256:" + sha256Hex(newBytes)}}); appendErr != nil {
		t.Fatal(appendErr)
	}
	for _, rec := range []aekf.Record{
		{Type: "O", Fields: []string{"g1.o2", "g1.e1", "g1.a1", "loc:" + rel, "saw new bytes"}},
		{Type: "R", Fields: []string{"", "g1.o2", "reverifies", "g1.c1", ""}},
	} {
		if _, appendErr := j2.Append(rec); appendErr != nil {
			t.Fatal(appendErr)
		}
	}
	assertState("after reverify", stale.Reverified, aekf.TrustHumanReviewed)

	out.Reset()
	if verifyErr := runVerify([]string{journalPath, "g1.c1", "-as", "human:maya", "-at", "20261222T120000Z"}, &out); verifyErr != nil {
		t.Fatal(verifyErr)
	}
	if strings.Contains(out.String(), "added actor") {
		t.Fatalf("second verify added a duplicate actor: %q", out.String())
	}
	assertState("after verifying again", stale.Reverified, aekf.TrustHumanReviewed)
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func staleCLILabel(t *testing.T, dir, docPath, id string) stale.Label {
	t.Helper()
	var out bytes.Buffer
	if err := runStale([]string{"-json", "-C", dir, docPath}, &out); err != nil {
		t.Fatal(err)
	}
	var view struct {
		Records []staleRecordView `json:"records"`
	}
	if err := json.Unmarshal(out.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	for _, r := range view.Records {
		if r.ID == id {
			return r.Label
		}
	}
	return stale.Fresh
}

func queryClaimState(t *testing.T, dbPath, dir, docPath, id string) (stale.Label, aekf.TrustTier) {
	t.Helper()
	var out bytes.Buffer
	if err := runQuery([]string{"-db", dbPath, "-json", "-type", "C", "-C", dir, docPath}, &out); err != nil {
		t.Fatal(err)
	}
	var ans index.Answer
	if err := json.Unmarshal(out.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	for _, h := range ans.Hits {
		if h.ID == id {
			return h.Freshness, h.Trust
		}
	}
	t.Fatalf("query output missing %s: %s", id, out.String())
	return "", ""
}

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// escapeAEKF encodes a literal value for a test AEKF field, so Windows
// paths keep their backslashes inside one valid field.
func escapeAEKF(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return s
}

func TestStaleCLIFingerprintHumanAndJSON(t *testing.T) {
	dir := t.TempDir()
	rel := "auth/session.go"
	abs := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("old\n"))
	digest := hex.EncodeToString(sum[:])
	src := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"@def|source|src1|repository",
		"@subject|auth|v1|" + escapeAEKF(dir),
		"@fingerprint|auth|" + rel + "|sha256:" + digest,
		"E|e1|g1|20260715T102200Z|open|goal",
		"A|a1|e1|inspect|src1|" + rel + "|done",
		"O|o1|e1|a1|loc:" + rel + "|saw old bytes",
		"C|c1|e1|o1|Token refresh is not atomic|0.9|current",
		"S|s1|e1|final|Refresh is not atomic",
		"R|r2|o1|supports|s1|",
	}, "\n") + "\n"
	docPath := filepath.Join(dir, "log.aekf")
	if err := os.WriteFile(docPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var human bytes.Buffer
	if err := runStale([]string{"-C", dir, docPath}, &human); err != nil {
		t.Fatal(err)
	}
	out := human.String()
	for _, want := range []string{"hash mismatch", "o1", "c1", "Affected claims", "Affected summaries", "s1"} {
		if !strings.Contains(out, want) {
			t.Fatalf("human report missing %q:\n%s", want, out)
		}
	}

	var js bytes.Buffer
	if err := runStale([]string{"-json", "-C", dir, docPath}, &js); err != nil {
		t.Fatal(err)
	}
	var view staleView
	if err := json.Unmarshal(js.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Claims) != 1 || view.Claims[0] != "c1" {
		t.Fatalf("claims = %#v", view.Claims)
	}
	if len(view.Summaries) != 1 || view.Summaries[0] != "s1" {
		t.Fatalf("summaries = %#v", view.Summaries)
	}
	found := false
	for _, r := range view.Records {
		if r.ID == "o1" && r.Label == "stale" && r.Kind == "direct" {
			found = true
		}
	}
	if !found {
		t.Fatalf("records = %#v", view.Records)
	}
}

func TestStaleCLIExpired(t *testing.T) {
	dir := t.TempDir()
	src := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"@def|source|src1|repository",
		"E|e1|g1|20260715T102200Z|open|goal",
		"A|a1|e1|inspect|src1|auth/session.go|done",
		"O|o1|e1|a1|f1|expired observation|stale_after=20200101T000000Z",
		"C|c1|e1|o1|claim from expired observation|0.9|current",
	}, "\n") + "\n"
	docPath := filepath.Join(dir, "log.aekf")
	if err := os.WriteFile(docPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	var human bytes.Buffer
	if err := runStale([]string{"-C", dir, docPath}, &human); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"o1", "expired", "Affected claims", "c1"} {
		if !strings.Contains(human.String(), want) {
			t.Fatalf("human report missing %q:\n%s", want, human.String())
		}
	}

	var js bytes.Buffer
	if err := runStale([]string{"-json", "-C", dir, docPath}, &js); err != nil {
		t.Fatal(err)
	}
	var view staleView
	if err := json.Unmarshal(js.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Expired) != 1 || view.Expired[0] != "o1" {
		t.Fatalf("expired = %#v json=%s", view.Expired, js.String())
	}
	foundCause := false
	for _, r := range view.Records {
		if r.ID == "o1" && r.Label == "stale" && r.Kind == "direct" {
			for _, c := range r.Causes {
				if c.Reason == "expired" {
					foundCause = true
				}
			}
		}
	}
	if !foundCause {
		t.Fatalf("o1 missing expired cause: %#v", view.Records)
	}
	if len(view.Claims) != 1 || view.Claims[0] != "c1" {
		t.Fatalf("claims = %#v", view.Claims)
	}
}

func TestStaleCLIGitJSON(t *testing.T) {
	dir := t.TempDir()
	rel := "tracked.txt"
	abs := filepath.Join(dir, rel)
	if err := os.WriteFile(abs, []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=generic",
			"GIT_AUTHOR_EMAIL=generic@example.com",
			"GIT_COMMITTER_NAME=generic",
			"GIT_COMMITTER_EMAIL=generic@example.com",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return string(out)
	}
	git("init", "-b", "main")
	git("config", "user.name", "generic")
	git("config", "user.email", "generic@example.com")
	git("add", rel)
	git("commit", "-m", "one")
	pinned := strings.TrimSpace(git("rev-parse", "HEAD"))
	if err := os.WriteFile(abs, []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", rel)
	git("commit", "-m", "two")
	// The fingerprint records the current (post-commit) bytes, so only the
	// git detector fires: the working tree moved on past the pin.
	b, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	digest := hex.EncodeToString(sum[:])

	src := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"@def|source|src1|repository",
		"@subject|repo|" + pinned + "|" + escapeAEKF(dir),
		"@fingerprint|repo|" + rel + "|sha256:" + digest,
		"E|e1|g1|20260715T102200Z|open|goal",
		"A|a1|e1|inspect|src1|" + rel + "|done",
		"C|c1|e1|a1|Still true at pin|0.8|current",
	}, "\n") + "\n"
	docPath := filepath.Join(dir, "log.aekf")
	if err := os.WriteFile(docPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	var js bytes.Buffer
	if err := runStale([]string{"-json", "-C", dir, docPath}, &js); err != nil {
		t.Fatal(err)
	}
	var view staleView
	if err := json.Unmarshal(js.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.ChangedPaths) != 1 || view.ChangedPaths[0].Reason != "git" {
		t.Fatalf("changed = %#v", view.ChangedPaths)
	}
	if len(view.Claims) != 1 || view.Claims[0] != "c1" {
		t.Fatalf("claims = %#v json=%s", view.Claims, js.String())
	}
}

func TestStaleCLIModeHintAndPinOnly(t *testing.T) {
	dir := t.TempDir()
	rel := "tracked.txt"
	abs := filepath.Join(dir, rel)
	if err := os.WriteFile(abs, []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=generic",
			"GIT_AUTHOR_EMAIL=generic@example.com",
			"GIT_COMMITTER_NAME=generic",
			"GIT_COMMITTER_EMAIL=generic@example.com",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return string(out)
	}
	git("init", "-b", "main")
	git("config", "user.name", "generic")
	git("config", "user.email", "generic@example.com")
	git("add", rel)
	git("commit", "-m", "one")
	pinned := strings.TrimSpace(git("rev-parse", "HEAD"))
	sum := sha256.Sum256([]byte("one\n"))
	digest := hex.EncodeToString(sum[:])

	// Uncommitted edit: only the fingerprint detector can see it.
	if err := os.WriteFile(abs, []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"@def|source|src1|repository",
		"@subject|repo|" + pinned + "|" + escapeAEKF(dir),
		"@fingerprint|repo|" + rel + "|sha256:" + digest,
		"E|e1|g1|20260715T102200Z|open|goal",
		"A|a1|e1|inspect|src1|" + rel + "|done",
	}, "\n") + "\n"
	docPath := filepath.Join(dir, "log.aekf")
	if err := os.WriteFile(docPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	var human bytes.Buffer
	if err := runStale([]string{"-C", dir, docPath}, &human); err != nil {
		t.Fatal(err)
	}
	out := human.String()
	if !strings.Contains(out, "mode: git+fingerprint") {
		t.Fatalf("human report missing union mode hint:\n%s", out)
	}
	if !strings.Contains(out, "hash mismatch") {
		t.Fatalf("human report missing fingerprint cause:\n%s", out)
	}

	// Pin-only reproduces pure git-pin behaviour: the uncommitted edit is
	// invisible because only git diff pin..HEAD is consulted.
	var pinOnly bytes.Buffer
	if err := runStale([]string{"-pin-only", "-C", dir, docPath}, &pinOnly); err != nil {
		t.Fatal(err)
	}
	pinOut := pinOnly.String()
	if !strings.Contains(pinOut, "mode: git pin only") {
		t.Fatalf("pin-only report missing mode hint:\n%s", pinOut)
	}
	if strings.Contains(pinOut, "hash mismatch") || strings.Contains(pinOut, "a1") {
		t.Fatalf("pin-only should hide the uncommitted edit:\n%s", pinOut)
	}
}

package stale

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phillarmonic/aekf/aekf"
)

func parseDoc(t *testing.T, src string) *aekf.Document {
	t.Helper()
	doc, issues, err := aekf.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(issues) {
		t.Fatalf("parse errors: %#v", issues)
	}
	return doc
}

func sha(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// escapeAEKF encodes a literal value for a test AEKF field, so Windows
// paths keep their backslashes inside one valid field.
func escapeAEKF(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return s
}

func header(subject, version, uri, path, digest string) string {
	return strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"@def|source|src1|repository",
		"@subject|" + escapeAEKF(subject) + "|" + escapeAEKF(version) + "|" + escapeAEKF(uri),
		"@fingerprint|" + escapeAEKF(subject) + "|" + escapeAEKF(path) + "|sha256:" + digest,
		"E|e1|g1|20260715T102200Z|open|goal",
	}, "\n") + "\n"
}

func TestFingerprintDirectAndPropagated(t *testing.T) {
	dir := t.TempDir()
	rel := "auth/session.go"
	abs := filepath.Join(dir, rel)
	writeFile(t, abs, "old bytes\n")
	digest := sha(t, abs)

	src := header("auth", "v1", dir, rel, digest) + strings.Join([]string{
		"A|a1|e1|inspect|src1|" + rel + "|done",
		"O|o1|e1|a1|loc:" + rel + "#L1|Token persistence after rotation",
		"C|c1|e1|o1|Token refresh is not atomic|0.9|current",
		"R|r1|o1|supports|c1|0.9",
		"H|h1|e1|o1|Failure between rotate and persist|0.7|supported",
	}, "\n") + "\n"

	doc := parseDoc(t, src)
	writeFile(t, abs, "new bytes\n")

	rep, err := Evaluate(doc, Config{WorkDir: dir, SubjectDirs: map[string]string{"auth": dir}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels["a1"] != Stale || rep.Labels["o1"] != Stale {
		t.Fatalf("direct hits: a1=%s o1=%s", rep.Labels["a1"], rep.Labels["o1"])
	}
	if rep.Labels["c1"] != Stale || rep.Labels["h1"] != Stale {
		t.Fatalf("propagated: c1=%s h1=%s", rep.Labels["c1"], rep.Labels["h1"])
	}
	if len(rep.Changed) != 1 || rep.Changed[0].Reason != "fingerprint" {
		t.Fatalf("changed = %#v", rep.Changed)
	}
}

func TestContradictsDoesNotPropagate(t *testing.T) {
	dir := t.TempDir()
	rel := "lib/x.go"
	abs := filepath.Join(dir, rel)
	writeFile(t, abs, "a\n")
	digest := sha(t, abs)
	src := header("lib", "v1", dir, rel, digest) + strings.Join([]string{
		"A|a1|e1|inspect|src1|" + rel + "|done",
		"O|o1|e1|a1|loc:" + rel + "|saw A",
		"O|o2|e1|a1|loc:unrelated.md|other",
		"R|r1|o1|contradicts|o2|",
	}, "\n") + "\n"
	doc := parseDoc(t, src)
	writeFile(t, abs, "b\n")
	rep, err := Evaluate(doc, Config{SubjectDirs: map[string]string{"lib": dir}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels["o1"] != Stale {
		t.Fatalf("o1 = %s", rep.Labels["o1"])
	}
	if rep.Labels["o2"] != Fresh {
		t.Fatalf("o2 should stay fresh, got %s", rep.Labels["o2"])
	}
}

func TestDerivedFromPropagatesToSource(t *testing.T) {
	dir := t.TempDir()
	rel := "pkg/a.go"
	abs := filepath.Join(dir, rel)
	writeFile(t, abs, "a\n")
	digest := sha(t, abs)
	src := header("pkg", "v1", dir, rel, digest) + strings.Join([]string{
		"X|x1|file|" + rel + "|loc:" + rel,
		"A|a1|e1|inspect|src1|" + rel + "|done",
		"O|o1|e1|a1|x1#L1|body",
		"H|h1|e1|e1|derived claim|0.6|open",
		"R|r1|h1|derived_from|o1|",
	}, "\n") + "\n"
	doc := parseDoc(t, src)
	writeFile(t, abs, "b\n")
	rep, err := Evaluate(doc, Config{SubjectDirs: map[string]string{"pkg": dir}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels["o1"] != Stale || rep.Labels["x1"] != Stale {
		t.Fatalf("direct: o1=%s x1=%s", rep.Labels["o1"], rep.Labels["x1"])
	}
	if rep.Labels["h1"] != Stale {
		t.Fatalf("derived_from should stale h1, got %s", rep.Labels["h1"])
	}
}

func TestRootAndInheritedCitation(t *testing.T) {
	dir := t.TempDir()
	rel := "apps/server/src/bin.ts"
	abs := filepath.Join(dir, rel)
	writeFile(t, abs, "old\n")
	digest := sha(t, abs)
	src := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"@def|source|src1|repository",
		"@def|root|srv|apps/server/src",
		"@subject|app|v1|" + escapeAEKF(dir),
		"@fingerprint|app|" + rel + "|sha256:" + digest,
		"E|e1|g1|20260715T102200Z|open|goal",
		"¤a5|inspect|" + rel,
		"O|o6|e1|a5|#L1-L15|The entry builds an Effect CLI",
		"O|o7|e1|a5|loc:srv/bin.ts#L1|rooted citation",
	}, "\n") + "\n"
	doc := parseDoc(t, src)
	writeFile(t, abs, "new\n")
	rep, err := Evaluate(doc, Config{SubjectDirs: map[string]string{"app": dir}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels["a5"] != Stale || rep.Labels["o6"] != Stale || rep.Labels["o7"] != Stale {
		t.Fatalf("labels a5=%s o6=%s o7=%s", rep.Labels["a5"], rep.Labels["o6"], rep.Labels["o7"])
	}
}

func TestReverifiesClearsOldRecord(t *testing.T) {
	dir := t.TempDir()
	rel := "auth/session.go"
	abs := filepath.Join(dir, rel)
	writeFile(t, abs, "old\n")
	oldDig := sha(t, abs)
	writeFile(t, abs, "new\n")
	newDig := sha(t, abs)

	src := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"@def|source|src1|repository",
		"@subject|auth|v1|" + escapeAEKF(dir),
		"@fingerprint|auth|" + rel + "|sha256:" + oldDig,
		"E|e1|g1|20260715T102200Z|open|goal",
		"A|a1|e1|inspect|src1|" + rel + "|done",
		"O|o1|e1|a1|loc:" + rel + "|old observation",
		"C|c1|e1|o1|old claim|0.9|current",
		"R|r1|o1|supports|c1|",
		"@fingerprint|auth|" + rel + "|sha256:" + newDig,
		"O|o9|e1|a1|loc:" + rel + "|re-read after change",
		"R|r9|o9|reverifies|o1|",
	}, "\n") + "\n"
	doc := parseDoc(t, src)
	rep, err := Evaluate(doc, Config{SubjectDirs: map[string]string{"auth": dir}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels["o9"] != Fresh {
		t.Fatalf("o9 should be fresh, got %s", rep.Labels["o9"])
	}
	if rep.Labels["o1"] != Reverified {
		t.Fatalf("o1 should be reverified, got %s", rep.Labels["o1"])
	}
	if rep.Labels["c1"] != Fresh {
		t.Fatalf("c1 should clear once o1 is reverified, got %s", rep.Labels["c1"])
	}
	if rep.Labels["a1"] != Stale {
		t.Fatalf("a1 still cites the old pin, want stale got %s", rep.Labels["a1"])
	}
}

func TestGitAndFingerprintUnionAfterCommit(t *testing.T) {
	dir := initGitRepo(t)
	rel := "tracked.txt"
	abs := filepath.Join(dir, rel)
	writeFile(t, abs, "one\n")
	runGit(t, dir, "add", rel)
	runGit(t, dir, "commit", "-m", "one")
	pinned := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))
	digest := sha(t, abs) // fingerprint records the bytes at the pinned commit

	writeFile(t, abs, "two\n")
	runGit(t, dir, "add", rel)
	runGit(t, dir, "commit", "-m", "two")

	src := header("repo", pinned, dir, rel, digest) + strings.Join([]string{
		"A|a1|e1|inspect|src1|" + rel + "|done",
		"O|o1|e1|a1|loc:" + rel + "|saw one",
		"D|d1|e1|o1|Keep the old note|accepted",
	}, "\n") + "\n"
	doc := parseDoc(t, src)
	rep, err := Evaluate(doc, Config{SubjectDirs: map[string]string{"repo": dir}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels["a1"] != Stale || rep.Labels["o1"] != Stale || rep.Labels["d1"] != Stale {
		t.Fatalf("git stale a1=%s o1=%s d1=%s changed=%#v", rep.Labels["a1"], rep.Labels["o1"], rep.Labels["d1"], rep.Changed)
	}
	// The repo moved past the pin (git) and the on-disk bytes no longer match
	// the pinned fingerprint: union semantics report cause both.
	if len(rep.Changed) != 1 || rep.Changed[0].Reason != "both" {
		t.Fatalf("changed = %#v", rep.Changed)
	}
	if rep.Mode != "git+fingerprint" {
		t.Fatalf("mode = %q", rep.Mode)
	}

	fresh := header("repo", strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD")), dir, rel, sha(t, abs)) +
		"A|a1|e1|inspect|src1|" + rel + "|done\n"
	doc2 := parseDoc(t, fresh)
	rep2, err := Evaluate(doc2, Config{SubjectDirs: map[string]string{"repo": dir}})
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Labels["a1"] != Fresh {
		t.Fatalf("pinned to HEAD should be fresh, got %s %#v", rep2.Labels["a1"], rep2.Changed)
	}
}

// TestUnionGitOnlyCause pins a subject to an old commit whose file was then
// committed forward, but keeps the fingerprint current with the working tree:
// only the git detector fires.
func TestUnionGitOnlyCause(t *testing.T) {
	dir := initGitRepo(t)
	rel := "tracked.txt"
	abs := filepath.Join(dir, rel)
	writeFile(t, abs, "one\n")
	runGit(t, dir, "add", rel)
	runGit(t, dir, "commit", "-m", "one")
	pinned := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))

	writeFile(t, abs, "two\n")
	runGit(t, dir, "add", rel)
	runGit(t, dir, "commit", "-m", "two")
	current := sha(t, abs) // fingerprint matches the working tree bytes

	src := header("repo", pinned, dir, rel, current) + strings.Join([]string{
		"A|a1|e1|inspect|src1|" + rel + "|done",
		"O|o1|e1|a1|loc:" + rel + "|saw one",
	}, "\n") + "\n"
	doc := parseDoc(t, src)
	rep, err := Evaluate(doc, Config{SubjectDirs: map[string]string{"repo": dir}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels["a1"] != Stale {
		t.Fatalf("a1 should be stale via git, got %s changed=%#v", rep.Labels["a1"], rep.Changed)
	}
	if len(rep.Changed) != 1 || rep.Changed[0].Reason != "git" {
		t.Fatalf("changed = %#v", rep.Changed)
	}
}

// TestUnionFingerprintCauseIsUncommittedEdit proves an uncommitted edit to a
// fingerprinted file inside a git checkout is stale with cause fingerprint.
func TestUnionFingerprintCauseIsUncommittedEdit(t *testing.T) {
	dir := initGitRepo(t)
	rel := "tracked.txt"
	abs := filepath.Join(dir, rel)
	writeFile(t, abs, "one\n")
	runGit(t, dir, "add", rel)
	runGit(t, dir, "commit", "-m", "one")
	pinned := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))
	digest := sha(t, abs)

	writeFile(t, abs, "two\n") // working-tree edit, never committed

	src := header("repo", pinned, dir, rel, digest) + strings.Join([]string{
		"A|a1|e1|inspect|src1|" + rel + "|done",
		"O|o1|e1|a1|loc:" + rel + "|saw one",
		"C|c1|e1|o1|claim|0.9|current",
	}, "\n") + "\n"
	doc := parseDoc(t, src)
	rep, err := Evaluate(doc, Config{SubjectDirs: map[string]string{"repo": dir}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels["a1"] != Stale || rep.Labels["o1"] != Stale || rep.Labels["c1"] != Stale {
		t.Fatalf("stale a1=%s o1=%s c1=%s changed=%#v", rep.Labels["a1"], rep.Labels["o1"], rep.Labels["c1"], rep.Changed)
	}
	if len(rep.Changed) != 1 || rep.Changed[0].Reason != "fingerprint" {
		t.Fatalf("changed = %#v", rep.Changed)
	}
	if rep.Mode != "git+fingerprint" {
		t.Fatalf("mode = %q", rep.Mode)
	}
}

// TestPinOnlyReproducesPureGitPin: with cfg.PinOnly the fingerprint detector
// is skipped inside a git checkout, so an uncommitted edit is invisible and a
// committed change keeps a pure git cause.
func TestPinOnlyReproducesPureGitPin(t *testing.T) {
	dir := initGitRepo(t)
	rel := "tracked.txt"
	abs := filepath.Join(dir, rel)
	writeFile(t, abs, "one\n")
	runGit(t, dir, "add", rel)
	runGit(t, dir, "commit", "-m", "one")
	pinned := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))
	digest := sha(t, abs)

	writeFile(t, abs, "two\n") // uncommitted edit

	src := header("repo", pinned, dir, rel, digest) + strings.Join([]string{
		"A|a1|e1|inspect|src1|" + rel + "|done",
		"O|o1|e1|a1|loc:" + rel + "|saw one",
	}, "\n") + "\n"
	doc := parseDoc(t, src)
	cfg := Config{SubjectDirs: map[string]string{"repo": dir}, PinOnly: true}
	rep, err := Evaluate(doc, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels["a1"] != Fresh || rep.Labels["o1"] != Fresh {
		t.Fatalf("pin-only should ignore the uncommitted edit: a1=%s o1=%s changed=%#v", rep.Labels["a1"], rep.Labels["o1"], rep.Changed)
	}
	if len(rep.Changed) != 0 {
		t.Fatalf("pin-only changed = %#v", rep.Changed)
	}
	if rep.Mode != "git pin only" {
		t.Fatalf("mode = %q", rep.Mode)
	}

	// Commit the edit and evaluate again: git fires, fingerprint is skipped.
	runGit(t, dir, "add", rel)
	runGit(t, dir, "commit", "-m", "two")
	rep2, err := Evaluate(doc, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Labels["a1"] != Stale {
		t.Fatalf("a1 should be stale via git under pin-only, got %s changed=%#v", rep2.Labels["a1"], rep2.Changed)
	}
	if len(rep2.Changed) != 1 || rep2.Changed[0].Reason != "git" {
		t.Fatalf("pin-only changed = %#v", rep2.Changed)
	}
}

func initGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "-b", "main")
	runGit(t, dir, "config", "user.name", "generic")
	runGit(t, dir, "config", "user.email", "generic@example.com")
	return dir
}

func runGit(t *testing.T, dir string, args ...string) string {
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

func TestCacheKeyMatchDocumentDigest(t *testing.T) {
	dir := t.TempDir()
	rel := "auth/session.go"
	abs := filepath.Join(dir, rel)
	writeFile(t, abs, "old bytes\n")
	digest := sha(t, abs)

	src := header("auth", "v1", dir, rel, digest) + strings.Join([]string{
		"A|a1|e1|inspect|src1|" + rel + "|done",
		"O|o1|e1|a1|loc:" + rel + "#L1|seen",
	}, "\n") + "\n"
	doc := parseDoc(t, src)
	cfg := Config{WorkDir: dir, SubjectDirs: map[string]string{"auth": dir}}

	key := BuildCacheKeyFromDoc(doc, cfg, DigestOf([]byte(src)))
	if !key.Match(cfg, DigestOf([]byte(src))) {
		t.Fatalf("unchanged key should match: %#v", key)
	}
	// A changed document digest invalidates.
	if key.Match(cfg, DigestOf([]byte(src+"\n"))) {
		t.Fatal("changed doc digest should not match")
	}
	// A different config (compare rev / pin-only) invalidates.
	if key.Match(Config{WorkDir: dir, CompareRev: "HEAD~1", SubjectDirs: map[string]string{"auth": dir}}, DigestOf([]byte(src))) {
		t.Fatal("changed cfg should not match")
	}
}

func TestCacheKeyMatchCitedFileEdit(t *testing.T) {
	dir := t.TempDir()
	rel := "auth/session.go"
	abs := filepath.Join(dir, rel)
	writeFile(t, abs, "old bytes\n")
	digest := sha(t, abs)

	src := header("auth", "v1", dir, rel, digest) + strings.Join([]string{
		"A|a1|e1|inspect|src1|" + rel + "|done",
		"O|o1|e1|a1|loc:" + rel + "#L1|seen",
	}, "\n") + "\n"
	doc := parseDoc(t, src)
	cfg := Config{WorkDir: dir, SubjectDirs: map[string]string{"auth": dir}}

	key := BuildCacheKeyFromDoc(doc, cfg, DigestOf([]byte(src)))
	writeFile(t, abs, "new bytes\n")
	if key.Match(cfg, DigestOf([]byte(src))) {
		t.Fatal("cited-file edit should invalidate the key")
	}
}

func TestCacheKeyGitCompareMoves(t *testing.T) {
	dir := initGitRepo(t)
	rel := "tracked.txt"
	abs := filepath.Join(dir, rel)
	writeFile(t, abs, "one\n")
	runGit(t, dir, "add", rel)
	runGit(t, dir, "commit", "-m", "one")
	pinned := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))
	digest := sha(t, abs)

	src := header("repo", pinned, dir, rel, digest) + strings.Join([]string{
		"A|a1|e1|inspect|src1|" + rel + "|done",
	}, "\n") + "\n"
	doc := parseDoc(t, src)
	cfg := Config{WorkDir: dir, SubjectDirs: map[string]string{"repo": dir}}

	key := BuildCacheKeyFromDoc(doc, cfg, DigestOf([]byte(src)))
	if !key.Match(cfg, DigestOf([]byte(src))) {
		t.Fatalf("initial key should match: %#v", key)
	}
	// Move HEAD: the resolved compare revision changes.
	writeFile(t, abs, "two\n")
	runGit(t, dir, "add", rel)
	runGit(t, dir, "commit", "-m", "two")
	if key.Match(cfg, DigestOf([]byte(src))) {
		t.Fatal("HEAD move should invalidate the key")
	}
}

func TestBatchFingerprintStaleMatchesSingle(t *testing.T) {
	dir := t.TempDir()
	rel := "auth/session.go"
	abs := filepath.Join(dir, rel)
	writeFile(t, abs, "old bytes\n")
	digest := sha(t, abs)
	cfg := Config{WorkDir: dir, SubjectDirs: map[string]string{"auth": dir}}

	single := header("auth", "v1", dir, rel, digest) + "A|a1|e1|inspect|src1|" + rel + "|done\n"
	batch := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"@def|source|src1|repository",
		"@subject|auth|v1|" + escapeAEKF(dir),
		"@fingerprints|auth|" + rel + "=sha256:" + digest,
		"E|e1|g1|20260715T102200Z|open|goal",
		"A|a1|e1|inspect|src1|" + rel + "|done",
		"",
	}, "\n")

	writeFile(t, abs, "new bytes\n")
	repSingle, err := Evaluate(parseDoc(t, single), cfg)
	if err != nil {
		t.Fatal(err)
	}
	repBatch, err := Evaluate(parseDoc(t, batch), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if repSingle.Labels["a1"] != Stale || repBatch.Labels["a1"] != Stale {
		t.Fatalf("labels single=%s batch=%s", repSingle.Labels["a1"], repBatch.Labels["a1"])
	}
	if len(repSingle.Changed) != 1 || len(repBatch.Changed) != 1 {
		t.Fatalf("changed single=%#v batch=%#v", repSingle.Changed, repBatch.Changed)
	}
	if repSingle.Changed[0].Reason != repBatch.Changed[0].Reason {
		t.Fatalf("reason single=%q batch=%q", repSingle.Changed[0].Reason, repBatch.Changed[0].Reason)
	}
}

const expiryBase = "@aekf|1\n" +
	"@def|agent|g1|researcher\n" +
	"@def|source|src1|repository\n" +
	"E|e1|g1|20260715T102200Z|open|goal\n"

func TestExpiryBoundaryInstant(t *testing.T) {
	src := expiryBase +
		"O|o1|e1|a1|f1|expiring fact|stale_after=20261223T000000Z\n" +
		"O|o2|e1|a1|f1|no deadline\n"
	doc := parseDoc(t, src)
	before := time.Date(2026, 12, 22, 23, 59, 59, 0, time.UTC)
	rep, err := Evaluate(doc, Config{Now: before})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels["o1"] != Fresh || rep.Labels["o2"] != Fresh {
		t.Fatalf("one second before deadline: o1=%s o2=%s", rep.Labels["o1"], rep.Labels["o2"])
	}
	if len(rep.Expired) != 0 {
		t.Fatalf("expired before deadline = %#v", rep.Expired)
	}
	at := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	rep, err = Evaluate(doc, Config{Now: at})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels["o1"] != Stale {
		t.Fatalf("o1 at deadline = %s, want stale", rep.Labels["o1"])
	}
	if rep.Labels["o2"] != Fresh {
		t.Fatalf("o2 without a deadline = %s, want fresh", rep.Labels["o2"])
	}
	if !slices.Contains(rep.Expired, "o1") || !slices.Contains(rep.DirectHits, "o1") {
		t.Fatalf("o1 must be an expired direct hit: expired=%#v direct=%#v", rep.Expired, rep.DirectHits)
	}
}

func TestExpiryPropagationAndReverifies(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	base := expiryBase +
		"O|o1|e1|a1|f1|expired observation|stale_after=20260101T000000Z\n" +
		"C|c1|e1|o1|claim from expired observation|0.9|current\n" +
		"H|h1|e1|o1|supported hypothesis|0.5|open\n" +
		"R|r1|o1|supports|h1|\n"

	rep, err := Evaluate(parseDoc(t, base), Config{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels["o1"] != Stale || rep.Labels["c1"] != Stale || rep.Labels["h1"] != Stale {
		t.Fatalf("expiry propagation: o1=%s c1=%s h1=%s", rep.Labels["o1"], rep.Labels["c1"], rep.Labels["h1"])
	}

	reverified := base +
		"O|o9|e1|a1|f1|fresh reverification\n" +
		"R|r9|o9|reverifies|o1|\n"
	rep, err = Evaluate(parseDoc(t, reverified), Config{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels["o1"] != Reverified {
		t.Fatalf("o1 after reverifies = %s, want reverified", rep.Labels["o1"])
	}
	if rep.Labels["c1"] != Fresh || rep.Labels["h1"] != Fresh {
		t.Fatalf("dependents after reverifies: c1=%s h1=%s", rep.Labels["c1"], rep.Labels["h1"])
	}
}

func TestFreshReverifiesTargetsPropagatedClaim(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	src := expiryBase +
		"O|o1|e1|a1|f1|expired observation|stale_after=20260101T000000Z\n" +
		"C|c1|e1|o1|claim from expired observation|0.9|current\n" +
		"O|o9|e1|a1|f1|fresh check of the claim\n" +
		"R|r9|o9|reverifies|c1|\n"
	rep, err := Evaluate(parseDoc(t, src), Config{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels["o1"] != Stale {
		t.Fatalf("o1 should stay stale, got %s", rep.Labels["o1"])
	}
	if rep.Labels["c1"] != Reverified {
		t.Fatalf("c1 should be reverified, got %s", rep.Labels["c1"])
	}
}

func TestUnparseableStaleAfterNeverFresh(t *testing.T) {
	src := expiryBase +
		"O|o1|e1|a1|f1|malformed deadline|stale_after=tomorrow\n" +
		"H|h1|e1|o1|repeated deadline|0.5|open|stale_after=20990101T000000Z|stale_after=20990102T000000Z\n" +
		"C|c1|e1|o1|empty deadline|0.5|current|stale_after=\n" +
		"N|n1|e1|e1|misplaced deadline|open|stale_after=20200101T000000Z\n"
	rep, err := Evaluate(parseDoc(t, src), Config{Now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"o1", "h1", "c1"} {
		if rep.Labels[id] != Stale {
			t.Fatalf("%s with unresolved deadline = %s, want stale", id, rep.Labels[id])
		}
		if !slices.Contains(rep.Expired, id) {
			t.Fatalf("%s missing from Expired: %#v", id, rep.Expired)
		}
	}
	if rep.Labels["n1"] != Fresh {
		t.Fatalf("misplaced stale_after should not affect freshness, n1=%s", rep.Labels["n1"])
	}
}

func TestExpiryAbsentKeepsFreshnessBehavior(t *testing.T) {
	src := expiryBase + "O|o1|e1|a1|f1|ordinary observation\n"
	rep, err := Evaluate(parseDoc(t, src), Config{Now: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels["o1"] != Fresh {
		t.Fatalf("o1 = %s, want fresh", rep.Labels["o1"])
	}
	if len(rep.Expired) != 0 {
		t.Fatalf("expired = %#v, want empty", rep.Expired)
	}
}

func TestCacheKeyDeadlineInvalidatesAtInstant(t *testing.T) {
	src := expiryBase + "O|o1|e1|a1|f1|expiring fact|stale_after=20261223T000000Z\n"
	doc := parseDoc(t, src)
	digest := DigestOf([]byte(src))
	before := Config{Now: time.Date(2026, 12, 22, 23, 59, 59, 0, time.UTC)}
	key := BuildCacheKeyFromDoc(doc, before, digest)
	if !key.Match(before, digest) {
		t.Fatal("key should match before the deadline")
	}
	after := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	if key.Match(Config{Now: after}, digest) {
		t.Fatal("key should not match at the deadline")
	}
	zeroCfg := Config{}
	liveKey := BuildCacheKeyFromDoc(doc, zeroCfg, digest)
	liveKey.Deadline = time.Now().UTC().Add(-time.Second).Format(time.RFC3339Nano)
	if liveKey.Match(zeroCfg, digest) {
		t.Fatal("key should not match once its deadline has elapsed")
	}
}

func TestCacheKeyRecordsEvaluationInstant(t *testing.T) {
	src := expiryBase + "O|o1|e1|a1|f1|expiring fact|stale_after=20261223T000000Z\n"
	doc := parseDoc(t, src)
	digest := DigestOf([]byte(src))
	evaluated := Config{Now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	key := BuildCacheKeyFromDoc(doc, evaluated, digest)
	if key.EvaluatedAt != "2026-12-22T12:00:00Z" {
		t.Fatalf("EvaluatedAt = %q", key.EvaluatedAt)
	}
	if key.Deadline != "2026-12-23T00:00:00Z" {
		t.Fatalf("Deadline = %q", key.Deadline)
	}
	if key.Match(Config{Now: evaluated.Now.Add(-time.Second)}, digest) {
		t.Fatal("key should not match before its evaluation instant")
	}
	if !key.Match(Config{Now: evaluated.Now.Add(time.Hour)}, digest) {
		t.Fatal("key should match after evaluation and before its deadline")
	}
	if key.Match(evaluated, "") {
		t.Fatal("key should not match a different document digest")
	}
}

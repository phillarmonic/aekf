package index

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/stale"
)

// escapeAEKF encodes a literal value for a test AEKF field, so Windows
// paths keep their backslashes inside one valid field.
func escapeAEKF(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return s
}

// countEvaluations swaps the freshness evaluator for one that counts calls.
// Freshness cache hits must not call it.
func countEvaluations(t *testing.T) *atomic.Int64 {
	t.Helper()
	var n atomic.Int64
	old := evaluateStale
	evaluateStale = func(doc *aekf.Document, cfg stale.Config) (stale.Report, error) {
		n.Add(1)
		return old(doc, cfg)
	}
	t.Cleanup(func() { evaluateStale = old })
	return &n
}

// TestFreshnessCacheHitSkipsEvaluation proves a repeated query over an
// unchanged tree answers from the cache without re-evaluating staleness.
func TestFreshnessCacheHitSkipsEvaluation(t *testing.T) {
	dir := t.TempDir()
	rel := "auth/session.go"
	abs := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	check(t, os.WriteFile(abs, []byte("old bytes\n"), 0o644))
	sum := sha256.Sum256([]byte("old bytes\n"))
	digest := hex.EncodeToString(sum[:])

	body := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"@def|source|src1|repository",
		"@subject|auth|v1|" + escapeAEKF(dir),
		"@fingerprint|auth|" + rel + "|sha256:" + digest,
		"E|e1|g1|20260715T102200Z|open|goal",
		"A|a1|e1|inspect|src1|" + rel + "|done",
		"O|o1|e1|a1|loc:" + rel + "#L1|seen",
		"C|c1|e1|o1|claim|0.9|current",
		"",
	}, "\n")
	src := filepath.Join(dir, "log.aekf")
	check(t, os.WriteFile(src, []byte(body), 0o644))

	db, err := Open(":memory:")
	check(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Rebuild([]string{src})
	check(t, err)

	counter := countEvaluations(t)
	cfg := stale.Config{WorkDir: dir}
	if _, err := db.Query(Filter{Types: []string{"C"}, Stale: cfg}); err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 1 {
		t.Fatalf("first query evaluated %d times", counter.Load())
	}
	if _, err := db.Query(Filter{Types: []string{"C"}, Stale: cfg}); err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 1 {
		t.Fatalf("second query re-evaluated (%d calls); expected a cache hit", counter.Load())
	}
}

// TestFreshnessCacheInvalidatesOnCitedFileEdit: editing a cited file changes
// the on-disk digest, so the next query misses and recomputes labels.
func TestFreshnessCacheInvalidatesOnCitedFileEdit(t *testing.T) {
	dir := t.TempDir()
	rel := "auth/session.go"
	abs := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	check(t, os.WriteFile(abs, []byte("old bytes\n"), 0o644))
	sum := sha256.Sum256([]byte("old bytes\n"))
	digest := hex.EncodeToString(sum[:])

	body := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"@def|source|src1|repository",
		"@subject|auth|v1|" + escapeAEKF(dir),
		"@fingerprint|auth|" + rel + "|sha256:" + digest,
		"E|e1|g1|20260715T102200Z|open|goal",
		"A|a1|e1|inspect|src1|" + rel + "|done",
		"O|o1|e1|a1|loc:" + rel + "#L1|seen",
		"C|c1|e1|o1|claim|0.9|current",
		"",
	}, "\n")
	src := filepath.Join(dir, "log.aekf")
	check(t, os.WriteFile(src, []byte(body), 0o644))

	db, err := Open(":memory:")
	check(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Rebuild([]string{src})
	check(t, err)

	counter := countEvaluations(t)
	cfg := stale.Config{WorkDir: dir, SubjectDirs: map[string]string{"auth": dir}}
	if _, qerr := db.Query(Filter{Types: []string{"C"}, Stale: cfg}); qerr != nil {
		t.Fatal(qerr)
	}
	if counter.Load() != 1 {
		t.Fatalf("first query evaluated %d times", counter.Load())
	}
	check(t, os.WriteFile(abs, []byte("new bytes\n"), 0o644))
	ans, err := db.Query(Filter{Types: []string{"C"}, Stale: cfg})
	if err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 2 {
		t.Fatalf("cited-file edit should invalidate the cache (%d evaluations)", counter.Load())
	}
	if ans.Freshness != stale.Stale {
		t.Fatalf("expected stale after cited-file edit, got %s", ans.Freshness)
	}
}

// TestFreshnessCacheInvalidatesOnDocumentChange: re-ingesting a changed
// document drops its cached row and the next query re-evaluates.
func TestFreshnessCacheInvalidatesOnDocumentChange(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"E|e1|g1|20260715T102200Z|open|goal",
		"O|o1|e1|a1|loc:x#L1|evidence",
		"C|c1|e1|o1|claim|0.9|current",
		"",
	}, "\n")
	check(t, os.WriteFile(src, []byte(body), 0o644))

	db, err := Open(":memory:")
	check(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Rebuild([]string{src})
	check(t, err)

	counter := countEvaluations(t)
	cfg := stale.Config{WorkDir: dir}
	if _, err := db.Query(Filter{Types: []string{"O"}, SkipFresh: true}); err != nil {
		t.Fatal(err)
	}
	// Force one cached evaluation through a real query.
	if _, err := db.Query(Filter{Types: []string{"C"}, Stale: cfg}); err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 1 {
		t.Fatalf("first query evaluated %d times", counter.Load())
	}
	// The cache must survive a skip (no-op ingest).
	if _, err := db.Ingest(src); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Query(Filter{Types: []string{"C"}, Stale: cfg}); err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 1 {
		t.Fatalf("no-op ingest should keep the cache (%d evaluations)", counter.Load())
	}

	// A changed document invalidates: ingest writes a new digest and drops
	// the row.
	body2 := strings.Join([]string{
		"@aekf|1",
		"E|e1|g1|20260715T102200Z|open|goal",
		"O|o1|e1|a1|loc:x#L1|evidence",
		"C|c1|e1|o1|revised claim|0.9|current",
		"",
	}, "\n")
	check(t, os.WriteFile(src, []byte(body2), 0o644))
	if _, err := db.Ingest(src); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Query(Filter{Types: []string{"C"}, Stale: cfg}); err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 2 {
		t.Fatalf("document change should invalidate the cache (%d evaluations)", counter.Load())
	}
}

// TestQueryNoCacheAlwaysEvaluates verifies Filter.NoCache bypasses the
// freshness cache.
func TestQueryNoCacheAlwaysEvaluates(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"E|e1|g1|20260715T102200Z|open|goal",
		"O|o1|e1|a1|loc:x#L1|evidence",
		"C|c1|e1|o1|claim|0.9|current",
		"",
	}, "\n")
	check(t, os.WriteFile(src, []byte(body), 0o644))

	db, err := Open(":memory:")
	check(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Rebuild([]string{src})
	check(t, err)

	counter := countEvaluations(t)
	cfg := stale.Config{WorkDir: dir}
	for range 3 {
		if _, qerr := db.Query(Filter{Types: []string{"C"}, Stale: cfg, NoCache: true}); qerr != nil {
			t.Fatal(qerr)
		}
	}
	if counter.Load() != 3 {
		t.Fatalf("-no-cache should evaluate every query (%d calls)", counter.Load())
	}
}

func runGitCmd(t *testing.T, dir string, args ...string) string {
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

// TestFreshnessCacheGitHeadMoveInvalidates builds a git checkout, evaluates a
// pinned document twice (the second is a cache hit), then commits a change and
// shows HEAD movement invalidates the cached labels.
func TestFreshnessCacheGitHeadMoveInvalidates(t *testing.T) {
	dir := t.TempDir()
	rel := "tracked.txt"
	abs := filepath.Join(dir, rel)
	if err := os.WriteFile(abs, []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, dir, "init", "-b", "main")
	runGitCmd(t, dir, "config", "user.name", "generic")
	runGitCmd(t, dir, "config", "user.email", "generic@example.com")
	runGitCmd(t, dir, "add", rel)
	runGitCmd(t, dir, "commit", "-m", "one")
	pinned := strings.TrimSpace(runGitCmd(t, dir, "rev-parse", "HEAD"))

	body := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"@def|source|src1|repository",
		"@subject|repo|" + pinned + "|" + escapeAEKF(dir),
		"@fingerprint|repo|" + rel + "|sha256:" + sha256HexOf("one\n"),
		"E|e1|g1|20260715T102200Z|open|goal",
		"A|a1|e1|inspect|src1|" + rel + "|done",
		"C|c1|e1|a1|claim|0.9|current",
		"",
	}, "\n")
	src := filepath.Join(dir, "log.aekf")
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	db, err := Open(":memory:")
	check(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Rebuild([]string{src})
	check(t, err)

	counter := countEvaluations(t)
	cfg := stale.Config{WorkDir: dir, SubjectDirs: map[string]string{"repo": dir}}
	if _, err = db.Query(Filter{Types: []string{"C"}, Stale: cfg}); err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 1 {
		t.Fatalf("first query evaluated %d times", counter.Load())
	}
	if _, err = db.Query(Filter{Types: []string{"C"}, Stale: cfg}); err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 1 {
		t.Fatalf("second unchanged query should hit the cache (%d evaluations)", counter.Load())
	}

	// Commit a change to the cited file: git diff pin..HEAD now fires and the
	// cache key's compare revision moves, so the labels must be recomputed.
	if err = os.WriteFile(abs, []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitCmd(t, dir, "add", rel)
	runGitCmd(t, dir, "commit", "-m", "two")

	ans, err := db.Query(Filter{Types: []string{"C"}, Stale: cfg})
	if err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 2 {
		t.Fatalf("HEAD move should invalidate the cache (%d evaluations)", counter.Load())
	}
	if ans.Freshness != stale.Stale {
		t.Fatalf("expected stale after HEAD move, got %s", ans.Freshness)
	}
}

// TestFreshnessCacheExpiresAtDeadline: with no file or git change, a cached
// query flips from fresh to stale once the query clock reaches stale_after,
// and an earlier clock sample misses because it precedes the evaluation.
func TestFreshnessCacheExpiresAtDeadline(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"E|e1|g1|20260715T102200Z|open|goal",
		"O|o1|e1|a1|loc:x#L1|expiring evidence|stale_after=20261223T000000Z",
		"C|c1|e1|o1|claim from expiring evidence|0.9|current",
		"",
	}, "\n")
	check(t, os.WriteFile(src, []byte(body), 0o644))

	db, err := Open(":memory:")
	check(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Rebuild([]string{src})
	check(t, err)

	counter := countEvaluations(t)
	before := time.Date(2026, 12, 22, 23, 59, 59, 0, time.UTC)
	cfg := stale.Config{WorkDir: dir, Now: before}
	ans, err := db.Query(Filter{Types: []string{"C"}, Stale: cfg})
	if err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 1 {
		t.Fatalf("first query evaluated %d times", counter.Load())
	}
	if ans.Freshness != stale.Fresh {
		t.Fatalf("before deadline freshness = %s, want fresh", ans.Freshness)
	}
	if _, err = db.Query(Filter{Types: []string{"C"}, Stale: cfg}); err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 1 {
		t.Fatalf("unchanged query before deadline should hit cache (%d evaluations)", counter.Load())
	}

	after := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	cfgAfter := stale.Config{WorkDir: dir, Now: after}
	ans, err = db.Query(Filter{Types: []string{"C"}, Stale: cfgAfter})
	if err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 2 {
		t.Fatalf("reaching deadline should miss cache (%d evaluations)", counter.Load())
	}
	if ans.Freshness != stale.Stale {
		t.Fatalf("at deadline freshness = %s, want stale", ans.Freshness)
	}

	earlier := stale.Config{WorkDir: dir, Now: before}
	ans, err = db.Query(Filter{Types: []string{"C"}, Stale: earlier})
	if err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 3 {
		t.Fatalf("clock before evaluation instant should miss cache (%d evaluations)", counter.Load())
	}
	if ans.Freshness != stale.Fresh {
		t.Fatalf("before deadline after re-evaluation: freshness = %s, want fresh", ans.Freshness)
	}
}

// TestFreshnessCacheNoDeadlineHitsLater: a document without stale_after stays
// cached at any later clock sample.
func TestFreshnessCacheNoDeadlineHitsLater(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"E|e1|g1|20260715T102200Z|open|goal",
		"O|o1|e1|a1|loc:x#L1|ordinary evidence",
		"C|c1|e1|o1|ordinary claim|0.9|current",
		"",
	}, "\n")
	check(t, os.WriteFile(src, []byte(body), 0o644))

	db, err := Open(":memory:")
	check(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Rebuild([]string{src})
	check(t, err)

	counter := countEvaluations(t)
	first := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	cfg := stale.Config{WorkDir: dir, Now: first}
	if _, err = db.Query(Filter{Types: []string{"C"}, Stale: cfg}); err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 1 {
		t.Fatalf("first query evaluated %d times", counter.Load())
	}
	later := time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)
	cfgLater := stale.Config{WorkDir: dir, Now: later}
	ans, err := db.Query(Filter{Types: []string{"C"}, Stale: cfgLater})
	if err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 1 {
		t.Fatalf("document without stale_after should hit cache later (%d evaluations)", counter.Load())
	}
	if ans.Freshness != stale.Fresh {
		t.Fatalf("later freshness = %s, want fresh", ans.Freshness)
	}
}

// TestFreshnessCacheSchemaV7ReopensReevaluates: a catalog written with the
// old v7 freshness key format is migrated on open, drops its cached rows, and
// re-evaluates on the next query.
func TestFreshnessCacheSchemaV7ReopensReevaluates(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"E|e1|g1|20260715T102200Z|open|goal",
		"O|o1|e1|a1|loc:x#L1|evidence",
		"C|c1|e1|o1|claim|0.9|current",
		"",
	}, "\n")
	check(t, os.WriteFile(src, []byte(body), 0o644))
	dbPath := filepath.Join(dir, "idx.sqlite")

	db, err := Open(dbPath)
	check(t, err)
	_, err = db.Rebuild([]string{src})
	check(t, err)
	counter := countEvaluations(t)
	cfg := stale.Config{WorkDir: dir, Now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	if _, err = db.Query(Filter{Types: []string{"C"}, Stale: cfg}); err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 1 {
		t.Fatalf("first query evaluated %d times", counter.Load())
	}
	// Downgrade the catalog on disk to the previous schema version, keeping
	// the old-style freshness row it would have carried.
	if _, err = db.sql.Exec("PRAGMA user_version = 7"); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err = db.sql.QueryRow("SELECT COUNT(*) FROM freshness").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("pre-migration freshness rows = %d, want 1", rows)
	}
	check(t, db.Close())

	db, err = Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var version int
	if err = db.sql.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != schemaVersion {
		t.Fatalf("schema version after reopen = %d, want %d", version, schemaVersion)
	}
	if err = db.sql.QueryRow("SELECT COUNT(*) FROM freshness").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Fatalf("migration should clear freshness rows, have %d", rows)
	}
	if _, err = db.Query(Filter{Types: []string{"C"}, Stale: cfg}); err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 2 {
		t.Fatalf("old catalog should re-evaluate after reopen (%d evaluations)", counter.Load())
	}
	var keyJSON string
	if err = db.sql.QueryRow("SELECT cache_key FROM freshness").Scan(&keyJSON); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(keyJSON, `"evaluated_at"`) {
		t.Fatalf("rewritten cache key missing evaluated_at: %s", keyJSON)
	}
	if _, err = db.Query(Filter{Types: []string{"C"}, Stale: cfg}); err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 2 {
		t.Fatalf("rewritten cache key should hit on repeat (%d evaluations)", counter.Load())
	}
}

func sha256HexOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

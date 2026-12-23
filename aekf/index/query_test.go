package index

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/stale"
)

func TestQueryFiltersAndExplored(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	check(t, os.WriteFile(src, []byte(fixture), 0o644))
	db, err := Open(":memory:")
	check(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Rebuild([]string{src})
	check(t, err)

	ans, err := db.Query(Filter{Types: []string{"C"}, SkipFresh: true})
	check(t, err)
	if !ans.Explored || len(ans.Hits) != 1 || ans.Hits[0].ID != "g1.c1" {
		t.Fatalf("claim query = %+v", ans)
	}

	ans, err = db.Query(Filter{Path: "auth/session.go", SkipFresh: true})
	check(t, err)
	if !ans.Explored {
		t.Fatalf("path query not explored: %+v", ans)
	}
	foundX := false
	for _, h := range ans.Hits {
		if h.ID == "g1.x1" {
			foundX = true
		}
	}
	if !foundX {
		t.Fatalf("path query missing entity: %+v", ans)
	}

	ans, err = db.Query(Filter{Entity: "g1.x1", SkipFresh: true})
	check(t, err)
	if len(ans.Hits) != 1 || ans.Hits[0].ID != "g1.x1" {
		t.Fatalf("entity query = %+v", ans)
	}

	ans, err = db.Query(Filter{Types: []string{"Q"}, SkipFresh: true})
	check(t, err)
	if ans.Explored {
		t.Fatalf("missing type should be not explored: %+v", ans)
	}
}

func TestQueryFreshnessStale(t *testing.T) {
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
		"R|r1|o1|supports|c1|0.9",
		"",
	}, "\n")
	src := filepath.Join(dir, "log.aekf")
	check(t, os.WriteFile(src, []byte(body), 0o644))
	check(t, os.WriteFile(abs, []byte("new bytes\n"), 0o644))

	db, err := Open(":memory:")
	check(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Rebuild([]string{src})
	check(t, err)

	ans, err := db.Query(Filter{
		Types: []string{"C"},
		Stale: stale.Config{WorkDir: dir, SubjectDirs: map[string]string{"auth": dir}},
	})
	check(t, err)
	if !ans.Explored || ans.Freshness != stale.Stale {
		t.Fatalf("expected explored+stale, got %+v", ans)
	}

	ans, err = db.Query(Filter{
		Types:     []string{"C"},
		Freshness: stale.Fresh,
		Stale:     stale.Config{WorkDir: dir, SubjectDirs: map[string]string{"auth": dir}},
	})
	check(t, err)
	if ans.Explored {
		t.Fatalf("fresh filter should drop stale claim: %+v", ans)
	}
}

func TestQueryRefPattern(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "refs.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|researcher",
		"E|g1.e1|g1|20260715T102200Z|open|goal",
		"O|g1.o1|g1.e1|g1.a1|loc:internal/store/foo.go#L1|store fact",
		"O|g1.o2|g1.e1|g1.a2|loc:web/app.ts#L1|web fact",
		"",
	}, "\n")
	check(t, os.WriteFile(src, []byte(body), 0o644))

	db, err := Open(":memory:")
	check(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Rebuild([]string{src})
	check(t, err)

	ans, err := db.Query(Filter{Types: []string{"O"}, Pattern: "internal/store/**", SkipFresh: true})
	check(t, err)
	if len(ans.Hits) != 1 || ans.Hits[0].ID != "g1.o1" {
		t.Fatalf("overlap query = %+v, want only g1.o1", ans.Hits)
	}

	ans, err = db.Query(Filter{Types: []string{"O"}, Pattern: "internal/*/foo.go", SkipFresh: true})
	check(t, err)
	if len(ans.Hits) != 1 || ans.Hits[0].ID != "g1.o1" {
		t.Fatalf("wildcard overlap query = %+v, want only g1.o1", ans.Hits)
	}

	ans, err = db.Query(Filter{Types: []string{"O"}, Pattern: "internal/storex", SkipFresh: true})
	check(t, err)
	if len(ans.Hits) != 0 {
		t.Fatalf("sibling prefix must not match: %+v", ans.Hits)
	}
}

func TestQueryMatchesAnyTopic(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "topics.aekf")
	body := "@aekf|1\n" +
		"@def|agent|g1|researcher\n" +
		"@def|source|src1|repository\n" +
		"@def|topic|runtime|Runtime selection\n" +
		"@def|topic|shims|Shim resolution\n" +
		"E|e1|g1|20260715T102200Z|open|goal\n" +
		"A|a1|e1|inspect|src1|internal/activation.go|done\n" +
		"O|o1|e1|a1|f1|seen|topic=runtime|topic=shims\n"
	check(t, os.WriteFile(src, []byte(body), 0o644))

	db, err := Open(":memory:")
	check(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Rebuild([]string{src})
	check(t, err)

	var n int
	if scanErr := db.sql.QueryRow(`SELECT COUNT(*) FROM record_topics WHERE record_id = ?`, "o1").Scan(&n); scanErr != nil {
		t.Fatal(scanErr)
	}
	if n != 2 {
		t.Fatalf("record_topics for o1 = %d, want 2", n)
	}

	for _, topic := range []string{"runtime", "shims"} {
		ans, qerr := db.Query(Filter{Topic: topic, SkipFresh: true})
		check(t, qerr)
		if !ans.Explored || len(ans.Hits) != 1 || ans.Hits[0].ID != "o1" {
			t.Fatalf("topic %q query = %+v", topic, ans)
		}
	}

	ans, err := db.Query(Filter{Topic: "absent", SkipFresh: true})
	check(t, err)
	if ans.Explored {
		t.Fatalf("absent topic should not match: %+v", ans)
	}
}

func TestQueryTrustFieldAndMinTrustFilter(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "trust.aekf")
	body := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|writer",
		"@def|agent|g2|team:reviewers",
		"@def|agent|h1|human:maya",
		"E|g1.e1|g1|20261222T100000Z|open|goal",
		"O|g1.o1|g1.e1|g1.a1|loc:x.go#L1|fact",
		"C|g1.c1|g1.e1|g1.o1|human claim|0.9|current|20261222T101000Z",
		"C|g1.c2|g1.e1|g1.o1|machine claim|0.9|current|20261222T101000Z",
		"C|g1.c3|g1.e1|g1.o1|plain claim|0.9|current|20261222T101000Z",
		"R|g1.r1|h1|verifies|g1.c1||at=20261222T110000Z",
		"R|g1.r2|g2|verifies|g1.c2||at=20261222T110000Z",
		"",
	}, "\n")
	check(t, os.WriteFile(src, []byte(body), 0o644))
	db, err := Open(":memory:")
	check(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Rebuild([]string{src})
	check(t, err)
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	cfg := stale.Config{WorkDir: dir, Now: now}

	ans, err := db.Query(Filter{Types: []string{"C"}, Stale: cfg})
	check(t, err)
	tiers := map[string]aekf.TrustTier{}
	for _, h := range ans.Hits {
		tiers[h.ID] = h.Trust
	}
	if tiers["g1.c1"] != aekf.TrustHumanReviewed || tiers["g1.c2"] != aekf.TrustMachineConfirmed || tiers["g1.c3"] != aekf.TrustUnverified {
		t.Fatalf("trust tiers = %#v", tiers)
	}

	ans, err = db.Query(Filter{Types: []string{"C"}, Stale: cfg, MinTrust: aekf.TrustMachineConfirmed})
	check(t, err)
	ids := hitIDs(ans)
	if len(ids) != 2 || ids[0] != "g1.c1" || ids[1] != "g1.c2" {
		t.Fatalf("min machine-confirmed hits = %v, want [g1.c1 g1.c2]", ids)
	}

	ans, err = db.Query(Filter{Types: []string{"C"}, Stale: cfg, MinTrust: aekf.TrustHumanReviewed})
	check(t, err)
	ids = hitIDs(ans)
	if len(ids) != 1 || ids[0] != "g1.c1" {
		t.Fatalf("min human-reviewed hits = %v, want [g1.c1]", ids)
	}

	ans, err = db.Query(Filter{Types: []string{"C"}, Stale: cfg, MinTrust: aekf.TrustUnverified})
	check(t, err)
	if len(ans.Hits) != 3 {
		t.Fatalf("min unverified hits = %v, want all three factual claims", hitIDs(ans))
	}

	if _, err = db.Query(Filter{Types: []string{"C"}, MinTrust: "bogus"}); err == nil {
		t.Fatal("expected invalid min trust to fail")
	}
}

func hitIDs(ans Answer) []string {
	ids := make([]string, 0, len(ans.Hits))
	for _, h := range ans.Hits {
		ids = append(ids, h.ID)
	}
	return ids
}

package index

import (
	"os"
	"path/filepath"
	"testing"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

const fixture = `@aekf|1
@def|agent|g1|researcher
E|g1.e1|g1|20260715T102200Z|open|Find why session refresh fails
F|g1.f1|sha256:91ab4f|text/plain|blob://91ab4f|session.go
X|g1.x1|file|session.go|loc:auth/session.go
O|g1.o1|g1.e1|g1.a1|g1.f1#L88-L121|Token persistence occurs after rotation|20260715T102204Z
C|g1.c1|g1.e1|g1.o1|Token refresh is not atomic|0.94|current
R|g1.r1|g1.o1|supports|g1.c1|0.98
`

func TestRebuildAndReopen(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	check(t, os.WriteFile(src, []byte(fixture), 0o644))
	dbPath := filepath.Join(dir, "idx.sqlite")

	db, err := Open(dbPath)
	check(t, err)
	ing, err := db.Rebuild([]string{src})
	check(t, err)
	st, err := db.Stats()
	check(t, err)
	if ing.Ingested != 1 || ing.Skipped != 0 || ing.Removed != 0 {
		t.Fatalf("ingest stats = %+v", ing)
	}
	if st.Documents != 1 || st.Explorations != 1 || st.Records != 6 || st.Relations != 1 || st.Artifacts != 1 || st.Entities != 1 || st.Embeddings != 0 {
		t.Fatalf("stats = %+v", st)
	}
	check(t, db.Close())

	db, err = Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	st, err = db.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if st.Records != 6 {
		t.Fatalf("reopen records = %d", st.Records)
	}

	var raw string
	if err := db.sql.QueryRow(`SELECT raw FROM records WHERE id = ?`, "g1.c1").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw != "C|g1.c1|g1.e1|g1.o1|Token refresh is not atomic|0.94|current" {
		t.Fatalf("raw = %q", raw)
	}

	var relType, source, target string
	if err := db.sql.QueryRow(`SELECT rel_type, source_id, target_id FROM relations WHERE id = ?`, "g1.r1").Scan(&relType, &source, &target); err != nil {
		t.Fatal(err)
	}
	if relType != "supports" || source != "g1.o1" || target != "g1.c1" {
		t.Fatalf("relation %s %s -> %s", relType, source, target)
	}
}

func TestRebuildReplacesCatalog(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.aekf")
	b := filepath.Join(dir, "b.aekf")
	if err := os.WriteFile(a, []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte("@aekf|1\nE|e1|g1|20260715T102200Z|open|other\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	db, err := Open(":memory:")
	check(t, err)
	defer func() { _ = db.Close() }()

	ing, err := db.Rebuild([]string{a})
	check(t, err)
	if ing.Ingested != 1 {
		t.Fatalf("first rebuild %+v", ing)
	}
	ing, err = db.Rebuild([]string{b})
	check(t, err)
	if ing.Ingested != 1 || ing.Removed != 1 {
		t.Fatalf("second rebuild %+v", ing)
	}
	st, err := db.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if st.Documents != 1 || st.Records != 1 || st.Explorations != 1 {
		t.Fatalf("after rebuild %+v", st)
	}
	var id string
	if err := db.sql.QueryRow(`SELECT id FROM explorations`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if id != "e1" {
		t.Fatalf("kept old exploration %s", id)
	}
}

func TestIngestUpsertsOneDocument(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "log.aekf")
	if err := os.WriteFile(path, []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := Open(":memory:")
	check(t, err)
	defer func() { _ = db.Close() }()
	ing, err := db.Ingest(path)
	check(t, err)
	if ing.Ingested != 1 {
		t.Fatalf("first ingest %+v", ing)
	}
	check(t, os.WriteFile(path, []byte("@aekf|1\nE|e9|g1|20260715T102200Z|done|shrunk\n"), 0o644))
	ing, err = db.Ingest(path)
	check(t, err)
	if ing.Ingested != 1 {
		t.Fatalf("changed ingest %+v", ing)
	}
	st, err := db.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if st.Records != 1 {
		t.Fatalf("records after upsert = %d", st.Records)
	}
}

func TestIngestSkipsUnchangedDocument(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "log.aekf")
	if err := os.WriteFile(path, []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := Open(":memory:")
	check(t, err)
	defer func() { _ = db.Close() }()

	ing, err := db.Ingest(path)
	check(t, err)
	if ing.Ingested != 1 {
		t.Fatalf("first ingest %+v", ing)
	}
	ing, err = db.Ingest(path)
	check(t, err)
	if ing.Skipped != 1 || ing.Ingested != 0 {
		t.Fatalf("unchanged ingest should skip, got %+v", ing)
	}

	// A digest-skip performs no row writes: row ids and raw text are intact.
	var n int
	if err := db.sql.QueryRow("SELECT COUNT(*) FROM records").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 6 {
		t.Fatalf("records after skip = %d", n)
	}
}

func TestRebuildSkipsAndRemoves(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.aekf")
	b := filepath.Join(dir, "b.aekf")
	if err := os.WriteFile(a, []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte("@aekf|1\nE|e1|g1|20260715T102200Z|open|other\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	db, err := Open(":memory:")
	check(t, err)
	defer func() { _ = db.Close() }()

	ing, err := db.Rebuild([]string{a, b})
	check(t, err)
	if ing.Ingested != 2 {
		t.Fatalf("rebuild two %+v", ing)
	}

	// Same list again: everything unchanged, nothing removed.
	ing, err = db.Rebuild([]string{a, b})
	check(t, err)
	if ing.Ingested != 0 || ing.Skipped != 2 || ing.Removed != 0 {
		t.Fatalf("rebuild unchanged %+v", ing)
	}

	// Drop a from the list: b is skipped, a is removed.
	ing, err = db.Rebuild([]string{b})
	check(t, err)
	if ing.Skipped != 1 || ing.Removed != 1 {
		t.Fatalf("rebuild dropped %+v", ing)
	}
	st, err := db.Stats()
	check(t, err)
	if st.Documents != 1 {
		t.Fatalf("documents = %d", st.Documents)
	}
	var id string
	if err := db.sql.QueryRow(`SELECT id FROM explorations`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if id != "e1" {
		t.Fatalf("kept exploration %s", id)
	}
}

func TestMigrateV1AddsDigest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "idx.sqlite")
	db, err := Open(path)
	check(t, err)
	// Simulate a v1 catalog: drop the digest column and rewind the version.
	_, err = db.sql.Exec(`ALTER TABLE documents DROP COLUMN digest`)
	check(t, err)
	_, err = db.sql.Exec("PRAGMA user_version = 1")
	check(t, err)
	check(t, db.Close())

	// Reopening migrates: digest column exists with an empty value, so the
	// next ingest refreshes every document.
	db, err = Open(path)
	check(t, err)
	defer func() { _ = db.Close() }()
	has, err := hasColumn(db.sql, "documents", "digest")
	check(t, err)
	if !has {
		t.Fatal("digest column missing after migration")
	}
	var version int
	err = db.sql.QueryRow("PRAGMA user_version").Scan(&version)
	check(t, err)
	if version != schemaVersion {
		t.Fatalf("user_version = %d", version)
	}

	src := filepath.Join(dir, "log.aekf")
	err = os.WriteFile(src, []byte(fixture), 0o644)
	check(t, err)
	ing, err := db.Rebuild([]string{src})
	check(t, err)
	if ing.Ingested != 1 {
		t.Fatalf("migrated rebuild %+v", ing)
	}
	ing, err = db.Rebuild([]string{src})
	check(t, err)
	if ing.Skipped != 1 {
		t.Fatalf("second rebuild should skip after migration, got %+v", ing)
	}
}

func TestOpenRejectsNewerSchema(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "idx.sqlite")
	db, err := Open(path)
	check(t, err)
	_, execErr := db.sql.Exec("PRAGMA user_version = 99")
	check(t, execErr)
	check(t, db.Close())
	_, err = Open(path)
	if err == nil {
		t.Fatal("expected schema version error")
	}
}

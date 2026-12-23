package index

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEncodeDecodeVector(t *testing.T) {
	in := []float32{1, -2.5, 0, 3.14159}
	blob, err := EncodeVector(in)
	check(t, err)
	out, err := DecodeVector(blob)
	check(t, err)
	if len(out) != len(in) {
		t.Fatalf("len %d", len(out))
	}
	for i := range in {
		if out[i] != in[i] {
			t.Fatalf("index %d: got %v want %v", i, out[i], in[i])
		}
	}
}

func TestPutGetEmbedding(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	check(t, os.WriteFile(src, []byte(fixture), 0o644))
	db, err := Open(":memory:")
	check(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Rebuild([]string{src})
	check(t, err)

	rows, err := db.EmbeddableRecords(EmbeddableFilter{})
	check(t, err)
	if len(rows) != 2 {
		t.Fatalf("embeddable = %d %#v", len(rows), rows)
	}

	vec := []float32{0.1, 0.2, 0.3}
	check(t, db.PutEmbedding(Embedding{
		Document: src,
		RecordID: "g1.c1",
		Model:    "mock",
		Dim:      3,
		Vector:   vec,
	}))
	got, ok, err := db.GetEmbedding(src, "g1.c1")
	check(t, err)
	unit, err := Normalize(vec)
	check(t, err)
	if !ok || got.Model != "mock" || got.Dim != 3 || len(got.Vector) != 3 || got.Vector[1] != unit[1] {
		t.Fatalf("got %+v ok=%v want unit %+v", got, ok, unit)
	}
	_, ok, err = db.GetEmbedding(src, "missing")
	check(t, err)
	if ok {
		t.Fatal("expected missing")
	}

	st, err := db.Stats()
	check(t, err)
	if st.Embeddings != 1 {
		t.Fatalf("embeddings = %d", st.Embeddings)
	}

	// A rebuild over an unchanged file skips the document entirely, so the
	// stored vector survives.
	_, err = db.Rebuild([]string{src})
	check(t, err)
	st, err = db.Stats()
	check(t, err)
	if st.Embeddings != 1 {
		t.Fatalf("rebuild over unchanged file dropped embeddings = %d", st.Embeddings)
	}
}

func TestEmbeddingSurvivesChangedDocumentUnchangedText(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	check(t, os.WriteFile(src, []byte(fixture), 0o644))
	db, err := Open(":memory:")
	check(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Rebuild([]string{src})
	check(t, err)
	check(t, db.PutEmbedding(Embedding{
		Document: src,
		RecordID: "g1.c1",
		Model:    "mock",
		Dim:      3,
		Vector:   []float32{0.1, 0.2, 0.3},
	}))

	// The document changes (new line, new digest) but g1.c1's text is
	// unchanged: its vector row must survive the re-ingest.
	changed := fixture + "\nN|g1.n1|g1.e1|g1.c1|Add a regression test|open\n"
	check(t, os.WriteFile(src, []byte(changed), 0o644))
	_, err = db.Rebuild([]string{src})
	check(t, err)

	st, err := db.Stats()
	check(t, err)
	if st.Embeddings != 1 {
		t.Fatalf("changed document with unchanged text dropped vector = %d", st.Embeddings)
	}
	got, ok, err := db.GetEmbedding(src, "g1.c1")
	check(t, err)
	if !ok || got.Model != "mock" || len(got.Vector) != 3 {
		t.Fatalf("vector lost after unrelated edit: %+v ok=%v", got, ok)
	}
}

func TestEmbeddingDropsChangedText(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	check(t, os.WriteFile(src, []byte(fixture), 0o644))
	db, err := Open(":memory:")
	check(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Rebuild([]string{src})
	check(t, err)
	check(t, db.PutEmbedding(Embedding{
		Document: src,
		RecordID: "g1.c1",
		Model:    "mock",
		Dim:      3,
		Vector:   []float32{0.1, 0.2, 0.3},
	}))

	// Change g1.c1's own text: the old text hash no longer exists, so the
	// vector is garbage-collected.
	changed := `@aekf|1
@def|agent|g1|researcher
E|g1.e1|g1|20260715T102200Z|open|Find why session refresh fails
F|g1.f1|sha256:91ab4f|text/plain|blob://91ab4f|session.go
X|g1.x1|file|session.go|loc:auth/session.go
O|g1.o1|g1.e1|g1.a1|g1.f1#L88-L121|Token persistence occurs after rotation|20260715T102204Z
C|g1.c1|g1.e1|g1.o1|Refresh is not atomic after all|0.94|current
R|g1.r1|g1.o1|supports|g1.c1|0.98
`
	check(t, os.WriteFile(src, []byte(changed), 0o644))
	_, err = db.Rebuild([]string{src})
	check(t, err)

	st, err := db.Stats()
	check(t, err)
	if st.Embeddings != 0 {
		t.Fatalf("changed text kept stale vector = %d", st.Embeddings)
	}
	_, ok, err := db.GetEmbedding(src, "g1.c1")
	check(t, err)
	if ok {
		t.Fatal("GetEmbedding served a vector for changed text")
	}
}

func TestListEmbeddingsSkipsStaleText(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	check(t, os.WriteFile(src, []byte(fixture), 0o644))
	db, err := Open(":memory:")
	check(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Rebuild([]string{src})
	check(t, err)
	check(t, db.PutEmbedding(Embedding{
		Document: src,
		RecordID: "g1.c1",
		Model:    "mock",
		Dim:      3,
		Vector:   []float32{0.1, 0.2, 0.3},
	}))

	// Ingest changes g1.c1's text (document digest changes, text hash
	// changes); a stale row would be GC'd by ingest, and even before that
	// ListEmbeddings joins on the current text hash.
	changed := `@aekf|1
@def|agent|g1|researcher
E|g1.e1|g1|20260715T102200Z|open|Find why session refresh fails
F|g1.f1|sha256:91ab4f|text/plain|blob://91ab4f|session.go
X|g1.x1|file|session.go|loc:auth/session.go
O|g1.o1|g1.e1|g1.a1|g1.f1#L88-L121|Token persistence occurs after rotation|20260715T102204Z
C|g1.c1|g1.e1|g1.o1|Refresh is not atomic after all|0.94|current
R|g1.r1|g1.o1|supports|g1.c1|0.98
`
	check(t, os.WriteFile(src, []byte(changed), 0o644))
	_, err = db.Rebuild([]string{src})
	check(t, err)

	vecs, err := db.ListEmbeddings([]string{src})
	check(t, err)
	if len(vecs) != 0 {
		t.Fatalf("ListEmbeddings returned stale rows: %d", len(vecs))
	}
}

func TestMigrateV2RekeysEmbeddings(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "idx.sqlite")
	src := filepath.Join(dir, "log.aekf")
	check(t, os.WriteFile(src, []byte(fixture), 0o644))

	db, err := Open(dbPath)
	check(t, err)
	_, err = db.Rebuild([]string{src})
	check(t, err)
	check(t, db.PutEmbedding(Embedding{
		Document: src,
		RecordID: "g1.c1",
		Model:    "mock",
		Dim:      3,
		Vector:   []float32{0.1, 0.2, 0.3},
	}))
	// Downgrade the catalog to the v2 embeddings shape (no text_hash column,
	// (document, record_id) key) and rewind the user_version.
	_, err = db.sql.Exec(`ALTER TABLE embeddings RENAME TO embeddings_v2`)
	check(t, err)
	_, err = db.sql.Exec(`CREATE TABLE embeddings (
		document TEXT NOT NULL,
		record_id TEXT NOT NULL,
		model TEXT NOT NULL DEFAULT '',
		dim INTEGER NOT NULL DEFAULT 0,
		vector BLOB,
		PRIMARY KEY (document, record_id),
		FOREIGN KEY (document) REFERENCES documents(path) ON DELETE CASCADE
	)`)
	check(t, err)
	_, err = db.sql.Exec(`INSERT INTO embeddings (document, record_id, model, dim, vector)
		SELECT document, record_id, model, 0, vector FROM embeddings_v2`)
	check(t, err)
	_, err = db.sql.Exec(`DROP TABLE embeddings_v2`)
	check(t, err)
	_, err = db.sql.Exec("PRAGMA user_version = 2")
	check(t, err)
	check(t, db.Close())

	db, err = Open(dbPath)
	check(t, err)
	defer func() { _ = db.Close() }()

	has, err := hasColumn(db.sql, "embeddings", "text_hash")
	check(t, err)
	if !has {
		t.Fatal("text_hash column missing after migration")
	}
	st, err := db.Stats()
	check(t, err)
	if st.Embeddings != 1 {
		t.Fatalf("embeddings after migration = %d", st.Embeddings)
	}
	got, ok, err := db.GetEmbedding(src, "g1.c1")
	check(t, err)
	if !ok || got.Model != "mock" || len(got.Vector) != 3 {
		t.Fatalf("vector lost in migration: %+v ok=%v", got, ok)
	}
}

func TestPutEmbeddingRejectsZeroVector(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "log.aekf")
	check(t, os.WriteFile(src, []byte(fixture), 0o644))
	db, err := Open(":memory:")
	check(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Rebuild([]string{src})
	check(t, err)
	err = db.PutEmbedding(Embedding{
		Document: src,
		RecordID: "g1.c1",
		Model:    "mock",
		Dim:      3,
		Vector:   []float32{0, 0, 0},
	})
	if err == nil {
		t.Fatal("expected zero vector to be rejected")
	}
}

func TestMigrateV4NormalizesExistingVectors(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "idx.sqlite")
	src := filepath.Join(dir, "log.aekf")
	check(t, os.WriteFile(src, []byte(fixture), 0o644))

	db, err := Open(dbPath)
	check(t, err)
	_, err = db.Rebuild([]string{src})
	check(t, err)
	check(t, db.PutEmbedding(Embedding{
		Document: src,
		RecordID: "g1.c1",
		Model:    "mock",
		Dim:      2,
		Vector:   []float32{3, 4},
	}))
	raw, err := EncodeVector([]float32{3, 4})
	check(t, err)
	_, err = db.sql.Exec(`UPDATE embeddings SET vector = ?`, raw)
	check(t, err)
	_, err = db.sql.Exec(`DROP TABLE models`)
	check(t, err)
	_, err = db.sql.Exec(`CREATE TABLE embeddings_v4 (
		document TEXT NOT NULL,
		record_id TEXT NOT NULL,
		text_hash TEXT NOT NULL DEFAULT '',
		model TEXT NOT NULL DEFAULT '',
		dim INTEGER NOT NULL DEFAULT 0,
		vector BLOB,
		PRIMARY KEY (document, record_id, text_hash, model)
	)`)
	check(t, err)
	_, err = db.sql.Exec(`INSERT INTO embeddings_v4 (document, record_id, text_hash, model, dim, vector)
		SELECT document, record_id, text_hash, model, 2, vector FROM embeddings`)
	check(t, err)
	_, err = db.sql.Exec(`DROP TABLE embeddings`)
	check(t, err)
	_, err = db.sql.Exec(`ALTER TABLE embeddings_v4 RENAME TO embeddings`)
	check(t, err)
	_, err = db.sql.Exec("PRAGMA user_version = 4")
	check(t, err)
	check(t, db.Close())

	db, err = Open(dbPath)
	check(t, err)
	defer func() { _ = db.Close() }()

	got, ok, err := db.GetEmbedding(src, "g1.c1")
	check(t, err)
	if !ok {
		t.Fatal("vector lost in unit-length migration")
	}
	unit, err := Normalize([]float32{3, 4})
	check(t, err)
	if len(got.Vector) != 2 || got.Vector[0] != unit[0] || got.Vector[1] != unit[1] || got.Dim != 2 {
		t.Fatalf("migrated %+v want unit %+v", got, unit)
	}
	var modelDim int
	check(t, db.sql.QueryRow(`SELECT dim FROM models WHERE model = ?`, "mock").Scan(&modelDim))
	if modelDim != 2 {
		t.Fatalf("models.dim = %d", modelDim)
	}
	hasDim, err := hasColumn(db.sql, "embeddings", "dim")
	check(t, err)
	if hasDim {
		t.Fatal("embeddings.dim should be derived from models after migration")
	}
}

package index

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
)

// Stats is a row-count snapshot of an index.
type Stats struct {
	Documents    int `json:"documents"`
	Explorations int `json:"explorations"`
	Records      int `json:"records"`
	Relations    int `json:"relations"`
	Artifacts    int `json:"artifacts"`
	Entities     int `json:"entities"`
	Embeddings   int `json:"embeddings"`
}

// IngestStats reports what an ingest run did: how many documents were
// written, how many were skipped because their digest was unchanged, and how
// many were removed (Rebuild only, documents absent from the new path list).
type IngestStats struct {
	Ingested int `json:"ingested"`
	Skipped  int `json:"skipped"`
	Removed  int `json:"removed"`
}

// Rebuild makes the catalog match the given paths: documents not listed are
// removed, then each path is ingested, skipping files whose digest is
// unchanged. Files that cannot be read or parsed abort the whole rebuild.
func (db *DB) Rebuild(paths []string) (IngestStats, error) {
	if len(paths) == 0 {
		return IngestStats{}, errors.New("rebuild needs at least one AEKF file")
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return IngestStats{}, err
	}
	defer func() { _ = tx.Rollback() }()

	listed := make(map[string]bool, len(paths))
	for _, p := range paths {
		listed[p] = true
	}
	removed, err := dropUnlisted(tx, listed)
	if err != nil {
		return IngestStats{}, err
	}

	var stats IngestStats
	stats.Removed = removed
	for _, path := range paths {
		written, err := ingestPath(tx, path)
		if err != nil {
			return IngestStats{}, err
		}
		if written {
			stats.Ingested++
		} else {
			stats.Skipped++
		}
	}
	if err := tx.Commit(); err != nil {
		return IngestStats{}, err
	}
	return stats, nil
}

// Ingest makes the catalog match one path. When the file digest is unchanged
// the ingest is a no-op and reports the file as skipped.
func (db *DB) Ingest(path string) (IngestStats, error) {
	tx, err := db.sql.Begin()
	if err != nil {
		return IngestStats{}, err
	}
	defer func() { _ = tx.Rollback() }()
	written, err := ingestPath(tx, path)
	if err != nil {
		return IngestStats{}, err
	}
	if err := tx.Commit(); err != nil {
		return IngestStats{}, err
	}
	var stats IngestStats
	if written {
		stats.Ingested = 1
	} else {
		stats.Skipped = 1
	}
	return stats, nil
}

// Stats reports table sizes.
func (db *DB) Stats() (Stats, error) {
	var s Stats
	var err error
	if s.Documents, err = countTable(db.sql, "documents"); err != nil {
		return s, err
	}
	if s.Explorations, err = countTable(db.sql, "explorations"); err != nil {
		return s, err
	}
	if s.Records, err = countTable(db.sql, "records"); err != nil {
		return s, err
	}
	if s.Relations, err = countTable(db.sql, "relations"); err != nil {
		return s, err
	}
	if s.Artifacts, err = countTable(db.sql, "artifacts"); err != nil {
		return s, err
	}
	if s.Entities, err = countTable(db.sql, "entities"); err != nil {
		return s, err
	}
	if s.Embeddings, err = countTable(db.sql, "embeddings"); err != nil {
		return s, err
	}
	return s, nil
}

// dropUnlisted removes every indexed document whose path is not in listed and
// returns how many were removed. Derived rows are removed by ON DELETE
// CASCADE from the documents row.
func dropUnlisted(tx *sql.Tx, listed map[string]bool) (int, error) {
	rows, err := tx.Query("SELECT path FROM documents")
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	var stale []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return 0, err
		}
		if !listed[path] {
			stale = append(stale, path)
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, path := range stale {
		if _, err := tx.Exec("DELETE FROM documents WHERE path = ?", path); err != nil {
			return 0, err
		}
	}
	return len(stale), nil
}

func digestOf(src []byte) string {
	sum := sha256.Sum256(src)
	return hex.EncodeToString(sum[:])
}

// ingestPath ingests one file unless its digest is unchanged since the last
// ingest. It reports whether the document was (re)written.
func ingestPath(tx *sql.Tx, path string) (bool, error) {
	// #nosec G304 -- ingest reads the AEKF path supplied by the caller
	src, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	digest := digestOf(src)

	var stored string
	err = tx.QueryRow(`SELECT digest FROM documents WHERE path = ?`, path).Scan(&stored)
	if err == nil && stored == digest {
		return false, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if err := ingestBytes(tx, path, src, digest); err != nil {
		return false, err
	}
	return true, nil
}

func ingestBytes(tx *sql.Tx, document string, src []byte, digest string) error {
	doc, _, err := aekf.Parse(strings.NewReader(string(src)))
	if err != nil {
		return fmt.Errorf("%s: %w", document, err)
	}

	// Replace this document's derived rows without deleting the documents row:
	// embedding rows survive a re-ingest as long as the text they vectorized
	// is still present (see gcEmbeddings below).
	if err := deleteDerivedRows(tx, document); err != nil {
		return err
	}
	// A re-ingested document has new bytes, so any cached freshness labels
	// computed from the previous revision are invalid.
	if _, err := tx.Exec(`DELETE FROM freshness WHERE document = ?`, document); err != nil {
		return err
	}
	if _, err := tx.Exec(
		`INSERT INTO documents (path, digest, bytes, records) VALUES (?, ?, ?, ?)
		 ON CONFLICT(path) DO UPDATE SET digest = excluded.digest, bytes = excluded.bytes, records = excluded.records`,
		document, digest, len(src), len(doc.Records),
	); err != nil {
		return err
	}
	if err := gcEmbeddings(tx, doc, document); err != nil {
		return err
	}
	for _, rec := range doc.Records {
		if err := insertRecord(tx, doc, document, rec); err != nil {
			return fmt.Errorf("%s:%d: %w", document, rec.Line, err)
		}
	}
	return nil
}

// deleteDerivedRows drops every per-document derived table row for document,
// leaving the documents row and the embeddings table intact so vectors whose
// text is unchanged survive a re-ingest.
func deleteDerivedRows(tx *sql.Tx, document string) error {
	// Derived tables are package constants; each DELETE is written literally
	// so no SQL is built from variable input.
	if _, err := tx.Exec("DELETE FROM records WHERE document = ?", document); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM record_topics WHERE document = ?", document); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM explorations WHERE document = ?", document); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM relations WHERE document = ?", document); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM artifacts WHERE document = ?", document); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM entities WHERE document = ?", document); err != nil {
		return err
	}
	return nil
}

// gcEmbeddings drops embedding rows whose (record_id, text_hash) no longer
// matches a record in the freshly parsed doc. A vector whose embedded text is
// unchanged keeps its row; a record that was removed or whose text changed
// loses its vector so stale vectors are never served or ranked.
func gcEmbeddings(tx *sql.Tx, doc *aekf.Document, document string) error {
	want := map[string]string{} // record_id -> text digest
	for _, rec := range doc.Records {
		if !slices.Contains(DefaultEmbedTypes, rec.Type) {
			continue
		}
		text := searchableText(doc, rec)
		if text == "" {
			continue
		}
		want[rec.ID()] = digestOf([]byte(text))
	}
	rows, err := tx.Query(
		`SELECT record_id, text_hash FROM embeddings WHERE document = ?`,
		document,
	)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	type embRow struct {
		recordID string
		textHash string
	}
	var stale []embRow
	for rows.Next() {
		var r embRow
		if err := rows.Scan(&r.recordID, &r.textHash); err != nil {
			return err
		}
		if want[r.recordID] != r.textHash {
			stale = append(stale, r)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range stale {
		if _, err := tx.Exec(
			`DELETE FROM embeddings WHERE document = ? AND record_id = ? AND text_hash = ?`,
			document, r.recordID, r.textHash,
		); err != nil {
			return err
		}
	}
	return nil
}

// searchableText is the text a record contributes to the catalog (the value
// EmbeddableRecords and insertRecord use for prose-bearing rows).
func searchableText(doc *aekf.Document, rec aekf.Record) string {
	proj, err := doc.ProjectRecord(rec)
	if err != nil {
		return ""
	}
	return firstNonEmpty(proj.Fields["text"], proj.Fields["goal"])
}

func insertRecord(tx *sql.Tx, doc *aekf.Document, document string, rec aekf.Record) error {
	id := rec.ID()
	if id == "" {
		return errors.New("record has no id")
	}
	proj, projErr := doc.ProjectRecord(rec)
	fields := map[string]string{}
	meta := map[string]string{}
	if projErr == nil {
		fields = proj.Fields
		meta = proj.Metadata
	}
	fieldsJSON, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	if meta == nil {
		meta = map[string]string{}
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	refsJSON, err := json.Marshal(recordRefs(doc, rec))
	if err != nil {
		return err
	}

	exploration := fields["exploration"]
	if rec.Type == "E" {
		exploration = id
	}
	text := firstNonEmpty(fields["text"], fields["goal"])
	status := fields["status"]
	confidence := fields["confidence"]

	_, err = tx.Exec(
		`INSERT INTO records (
			document, id, type, exploration_id, text, status, confidence,
			at, topic, subject, provenance, fields_json, metadata_json, refs_json, raw, line
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		document, id, rec.Type, exploration, text, status, confidence,
		meta["at"], meta["topic"], meta["subject"], meta["provenance"],
		string(fieldsJSON), string(metaJSON), string(refsJSON), rec.Raw, rec.Line,
	)
	if err != nil {
		return err
	}

	// Store every topic the record carries, not just the last one, so a query
	// matches any of them.
	for _, topic := range doc.Topics(rec) {
		if _, execErr := tx.Exec(
			`INSERT OR IGNORE INTO record_topics (document, record_id, topic) VALUES (?, ?, ?)`,
			document, id, topic,
		); execErr != nil {
			return execErr
		}
	}

	switch rec.Type {
	case "E":
		_, err = tx.Exec(
			`INSERT INTO explorations (document, id, agent, started_at, status, goal, raw, line)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			document, id, fields["agent"], fields["started_at"], fields["status"], fields["goal"], rec.Raw, rec.Line,
		)
	case "R":
		_, err = tx.Exec(
			`INSERT INTO relations (document, id, source_id, rel_type, target_id, confidence, raw, line)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			document, id, fields["source"], fields["type"], fields["target"], fields["confidence"], rec.Raw, rec.Line,
		)
	case "F":
		_, err = tx.Exec(
			`INSERT INTO artifacts (document, id, hash, media_type, location, label, raw, line)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			document, id, fields["hash"], fields["media_type"], fields["location"], fields["label"], rec.Raw, rec.Line,
		)
	case "X":
		_, err = tx.Exec(
			`INSERT INTO entities (document, id, entity_type, name, canonical_key, raw, line)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			document, id, fields["type"], fields["name"], fields["canonical_key"], rec.Raw, rec.Line,
		)
	}
	return err
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

package index

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// DefaultPath is the on-disk catalog used when the CLI omits -db.
const DefaultPath = ".aekf/index.sqlite"

// DB is an open SQLite catalog. Close it when finished.
type DB struct {
	sql  *sql.DB
	path string
}

// Open opens (or creates) a catalog at path and applies pending schema
// migrations. Path ":memory:" is an anonymous in-memory database.
func Open(path string) (*DB, error) {
	dsn := path
	if path != ":memory:" {
		if dir := filepath.Dir(path); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o750); err != nil {
				return nil, err
			}
		}
		dsn = "file:" + filepath.ToSlash(path) + "?_pragma=foreign_keys(1)"
	}
	// #nosec G304 -- Open uses the catalog path supplied by the caller
	sqldb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db := &DB{sql: sqldb, path: path}
	if err := db.migrate(); err != nil {
		_ = sqldb.Close()
		return nil, err
	}
	return db, nil
}

// Path returns the filesystem path passed to Open.
func (db *DB) Path() string {
	return db.path
}

// Close releases the database handle.
func (db *DB) Close() error {
	if db == nil || db.sql == nil {
		return nil
	}
	return db.sql.Close()
}

func (db *DB) migrate() error {
	if _, err := db.sql.Exec("PRAGMA foreign_keys = ON"); err != nil {
		return err
	}
	var version int
	if err := db.sql.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if version > schemaVersion {
		return fmt.Errorf("index schema version %d is newer than this package (%d); rebuild with a matching aekf", version, schemaVersion)
	}
	if _, err := db.sql.Exec(ddl); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	if version < schemaVersion {
		// v1 -> v2: documents gains a content-digest column so ingest and
		// rebuild can skip unchanged files. Catalogs from v1 have no digest;
		// the empty value forces the next ingest to refresh them.
		if version < 2 {
			has, err := hasColumn(db.sql, "documents", "digest")
			if err != nil {
				return err
			}
			if !has {
				if _, err := db.sql.Exec(
					`ALTER TABLE documents ADD COLUMN digest TEXT NOT NULL DEFAULT ''`,
				); err != nil {
					return fmt.Errorf("migrate documents.digest: %w", err)
				}
			}
		}
		// v2 -> v3: embeddings is re-keyed on (document, record_id,
		// text_hash, model) so a vector whose embedded text is unchanged
		// survives re-ingest. Old rows have no text_hash and are keyed on
		// (document, record_id); rebuild the table, computing each row's
		// text_hash from the record it embeds.
		if version < 3 {
			has, err := hasColumn(db.sql, "embeddings", "text_hash")
			if err != nil {
				return err
			}
			if !has {
				if err := db.rekeyEmbeddings(); err != nil {
					return err
				}
			}
		}
		// v4 -> v5: unit-length vectors and a models table (dim lives once
		// per model). Existing catalogs still have embeddings.dim; drop it
		// while rewriting blobs as unit vectors.
		if version > 0 && version < 5 {
			if err := db.normalizeEmbeddingStore(); err != nil {
				return err
			}
		}
		// v5 -> v6 -> v7: record_topics stores every topic a record carries,
		// and records.refs_json stores the citation tokens the overlap filter
		// matches. The ddl creates record_topics and a fresh records table with
		// refs_json; an existing catalog needs the column added and its derived
		// rows rebuilt, so add it when missing and clear each document digest to
		// force the re-ingest that fills both.
		if version > 0 && version < 7 {
			has, err := hasColumn(db.sql, "records", "refs_json")
			if err != nil {
				return err
			}
			if !has {
				if _, err := db.sql.Exec(`ALTER TABLE records ADD COLUMN refs_json TEXT NOT NULL DEFAULT '[]'`); err != nil {
					return fmt.Errorf("migrate records.refs_json: %w", err)
				}
			}
			if _, err := db.sql.Exec(`UPDATE documents SET digest = ''`); err != nil {
				return fmt.Errorf("migrate records.refs_json: %w", err)
			}
		}
		// v7 -> v8: freshness cache keys record the evaluation instant and the
		// earliest future stale_after deadline. Older keys predate those fields
		// and hashed the clock into cfg, so clear cached freshness rows and let
		// the next query re-evaluate each document.
		if version > 0 && version < 8 {
			if _, err := db.sql.Exec(`DELETE FROM freshness`); err != nil {
				return fmt.Errorf("migrate freshness cache keys: %w", err)
			}
		}
		if _, err := db.sql.Exec(fmt.Sprintf("PRAGMA user_version = %d", schemaVersion)); err != nil {
			return fmt.Errorf("set schema version: %w", err)
		}
	}
	return nil
}

// rekeyEmbeddings rebuilds the embeddings table for schema v3. SQLite cannot
// alter a primary key, so the old table is renamed, the v3 DDL re-creates
// embeddings, and each row is copied with a text_hash computed from the
// embedded record's searchable text. Rows whose record no longer exists (or
// has no text) are dropped, since their vector can no longer be resolved.
func (db *DB) rekeyEmbeddings() error {
	tx, beginErr := db.sql.Begin()
	if beginErr != nil {
		return beginErr
	}
	defer func() { _ = tx.Rollback() }()

	if _, execErr := tx.Exec(`ALTER TABLE embeddings RENAME TO embeddings_v2`); execErr != nil {
		return fmt.Errorf("migrate embeddings: %w", execErr)
	}
	if _, execErr := tx.Exec(ddl); execErr != nil {
		return fmt.Errorf("recreate embeddings: %w", execErr)
	}

	rows, readErr := tx.Query(`SELECT document, record_id, model, dim, vector FROM embeddings_v2`)
	if readErr != nil {
		return fmt.Errorf("read embeddings_v2: %w", readErr)
	}
	defer func() { _ = rows.Close() }()
	var docs, recs, models []string
	var vecs [][]byte
	for rows.Next() {
		var document, recordID, model string
		var dim int
		var vector []byte
		if err := rows.Scan(&document, &recordID, &model, &dim, &vector); err != nil {
			return err
		}
		docs = append(docs, document)
		recs = append(recs, recordID)
		models = append(models, model)
		vecs = append(vecs, vector)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for i := range docs {
		var text string
		if err := tx.QueryRow(
			`SELECT text FROM records WHERE document = ? AND id = ?`,
			docs[i], recs[i],
		).Scan(&text); err != nil || text == "" {
			// The embedded record is gone or carries no searchable text; the
			// vector has nothing to attach to under the v3 key.
			continue
		}
		if _, execErr := tx.Exec(
			`INSERT INTO embeddings (document, record_id, text_hash, model, vector)
			 VALUES (?, ?, ?, ?, ?)`,
			docs[i], recs[i], digestOf([]byte(text)), models[i], vecs[i],
		); execErr != nil {
			return fmt.Errorf("copy embedding: %w", execErr)
		}
	}
	if _, execErr := tx.Exec(`DROP TABLE embeddings_v2`); execErr != nil {
		return fmt.Errorf("drop embeddings_v2: %w", execErr)
	}
	return tx.Commit()
}

// normalizeEmbeddingStore rebuilds embeddings without a per-row dim column,
// writes unit-length vectors, and fills models. Zero vectors are dropped.
func (db *DB) normalizeEmbeddingStore() error {
	tx, beginErr := db.sql.Begin()
	if beginErr != nil {
		return beginErr
	}
	defer func() { _ = tx.Rollback() }()

	if _, execErr := tx.Exec(`ALTER TABLE embeddings RENAME TO embeddings_v4`); execErr != nil {
		return fmt.Errorf("migrate embeddings unit vectors: %w", execErr)
	}
	if _, execErr := tx.Exec(ddl); execErr != nil {
		return fmt.Errorf("recreate embeddings: %w", execErr)
	}

	type row struct {
		document, recordID, textHash, model string
		vector                              []byte
	}
	copied, readErr := func() ([]row, error) {
		rows, qerr := tx.Query(`SELECT document, record_id, text_hash, model, vector FROM embeddings_v4`)
		if qerr != nil {
			return nil, fmt.Errorf("read embeddings_v4: %w", qerr)
		}
		defer func() { _ = rows.Close() }()
		var out []row
		for rows.Next() {
			var r row
			if scanErr := rows.Scan(&r.document, &r.recordID, &r.textHash, &r.model, &r.vector); scanErr != nil {
				return nil, scanErr
			}
			out = append(out, r)
		}
		return out, rows.Err()
	}()
	if readErr != nil {
		return readErr
	}

	for _, r := range copied {
		vec, decErr := DecodeVector(r.vector)
		if decErr != nil {
			continue
		}
		unit, normErr := Normalize(vec)
		if normErr != nil {
			continue
		}
		blob, encErr := EncodeVector(unit)
		if encErr != nil {
			return encErr
		}
		if _, execErr := tx.Exec(
			`INSERT INTO models (model, dim) VALUES (?, ?)
			 ON CONFLICT(model) DO NOTHING`,
			r.model, len(unit),
		); execErr != nil {
			return fmt.Errorf("copy model dim: %w", execErr)
		}
		var have int
		if err := tx.QueryRow(`SELECT dim FROM models WHERE model = ?`, r.model).Scan(&have); err != nil {
			return err
		}
		if have != len(unit) {
			return fmt.Errorf("model %q dim conflict during migration: %d vs %d", r.model, have, len(unit))
		}
		if _, execErr := tx.Exec(
			`INSERT INTO embeddings (document, record_id, text_hash, model, vector)
			 VALUES (?, ?, ?, ?, ?)`,
			r.document, r.recordID, r.textHash, r.model, blob,
		); execErr != nil {
			return fmt.Errorf("copy unit embedding: %w", execErr)
		}
	}
	if _, execErr := tx.Exec(`DROP TABLE embeddings_v4`); execErr != nil {
		return fmt.Errorf("drop embeddings_v4: %w", execErr)
	}
	return tx.Commit()
}

// hasColumn reports whether table declares column, using SQLite's PRAGMA
// table_info. table must be a constant from this package (never user input).
func hasColumn(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			cid       int
			name      string
			ctype     string
			notNull   int
			dfltValue any
			pk        int
		)
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dfltValue, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

func countTable(db *sql.DB, table string) (int, error) {
	q, ok := countQueries[table]
	if !ok {
		return 0, fmt.Errorf("unknown table %q", table)
	}
	var n int
	if err := db.QueryRow(q).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

var countQueries = map[string]string{
	"documents":    "SELECT COUNT(*) FROM documents",
	"explorations": "SELECT COUNT(*) FROM explorations",
	"records":      "SELECT COUNT(*) FROM records",
	"relations":    "SELECT COUNT(*) FROM relations",
	"artifacts":    "SELECT COUNT(*) FROM artifacts",
	"entities":     "SELECT COUNT(*) FROM entities",
	"embeddings":   "SELECT COUNT(*) FROM embeddings",
}

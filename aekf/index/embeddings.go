package index

import (
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
)

// DefaultEmbedTypes are the prose-bearing record types that receive vectors.
var DefaultEmbedTypes = []string{"Q", "O", "H", "C", "D", "S"}

// Embedding is one stored vector for a catalog record.
type Embedding struct {
	Document string
	RecordID string
	TextHash string
	Model    string
	Vector   []float32
	Dim      int
}

// Embeddable is a catalog row that can be sent to an embedding provider.
type Embeddable struct {
	Document string
	RecordID string
	Type     string
	Text     string
}

// Normalize returns a unit-length copy of v. Zero and empty vectors are rejected.
func Normalize(v []float32) ([]float32, error) {
	if len(v) == 0 {
		return nil, errors.New("empty vector")
	}
	var n float64
	for _, x := range v {
		n += float64(x) * float64(x)
	}
	if n == 0 {
		return nil, errors.New("zero vector")
	}
	inv := 1 / math.Sqrt(n)
	out := make([]float32, len(v))
	for i, x := range v {
		out[i] = float32(float64(x) * inv)
	}
	return out, nil
}

// Dot is the inner product of two equal-length vectors. The caller must not
// pass mismatched lengths; Search skips those rows before calling Dot.
func Dot(a, b []float32) float32 {
	var s float64
	for i := range a {
		s += float64(a[i]) * float64(b[i])
	}
	return float32(s)
}

// EncodeVector writes little-endian IEEE-754 float32 bytes.
func EncodeVector(v []float32) ([]byte, error) {
	if len(v) == 0 {
		return nil, errors.New("empty vector")
	}
	buf := make([]byte, 4*len(v))
	for i, f := range v {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(f))
	}
	return buf, nil
}

// DecodeVector reads little-endian IEEE-754 float32 bytes.
func DecodeVector(blob []byte) ([]float32, error) {
	if len(blob) == 0 || len(blob)%4 != 0 {
		return nil, fmt.Errorf("vector blob length %d is not a positive multiple of 4", len(blob))
	}
	n := len(blob) / 4
	out := make([]float32, n)
	for i := range n {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4:]))
	}
	return out, nil
}

// PutEmbedding upserts a unit-length vector keyed by the record's current
// searchable text: text_hash is the SHA-256 of that text, and the primary
// key is (document, record_id, text_hash, model). Zero vectors are rejected.
// Dimension is recorded in the models table. A re-ingest that leaves a
// record's text unchanged therefore leaves its vector row untouched. It does
// not touch AEKF files.
func (db *DB) PutEmbedding(e Embedding) error {
	return putEmbedding(db.sql, e)
}

// PutEmbeddings upserts many vectors in one transaction. It is the batched
// form of PutEmbedding, used by populate and by ranking benchmarks.
func (db *DB) PutEmbeddings(es []Embedding) error {
	if len(es) == 0 {
		return nil
	}
	tx, err := db.sql.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, e := range es {
		if err := putEmbedding(tx, e); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type embeddingStore interface {
	Exec(query string, args ...any) (sql.Result, error)
	QueryRow(query string, args ...any) *sql.Row
}

func putEmbedding(store embeddingStore, e Embedding) error {
	if e.Document == "" || e.RecordID == "" {
		return errors.New("embedding needs document and record id")
	}
	textHash := e.TextHash
	if textHash == "" {
		var text string
		err := store.QueryRow(
			`SELECT text FROM records WHERE document = ? AND id = ?`,
			e.Document, e.RecordID,
		).Scan(&text)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("embedding for %s %s: record not indexed", e.Document, e.RecordID)
		}
		if err != nil {
			return err
		}
		textHash = digestOf([]byte(text))
	}
	dim := e.Dim
	if dim == 0 {
		dim = len(e.Vector)
	}
	if dim != len(e.Vector) {
		return fmt.Errorf("dim %d does not match vector length %d", dim, len(e.Vector))
	}
	unit, err := Normalize(e.Vector)
	if err != nil {
		return err
	}
	blob, err := EncodeVector(unit)
	if err != nil {
		return err
	}
	if err = upsertModel(store, e.Model, dim); err != nil {
		return err
	}
	_, err = store.Exec(
		`INSERT INTO embeddings (document, record_id, text_hash, model, vector)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(document, record_id, text_hash, model) DO UPDATE SET
		   vector = excluded.vector`,
		e.Document, e.RecordID, textHash, e.Model, blob,
	)
	return err
}

func upsertModel(store embeddingStore, model string, dim int) error {
	var have sql.NullInt64
	err := store.QueryRow(`SELECT dim FROM models WHERE model = ?`, model).Scan(&have)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil && have.Valid && int(have.Int64) != dim {
		return fmt.Errorf("model %q dim %d does not match stored dim %d", model, dim, have.Int64)
	}
	_, err = store.Exec(
		`INSERT INTO models (model, dim) VALUES (?, ?)
		 ON CONFLICT(model) DO NOTHING`,
		model, dim,
	)
	return err
}

// currentTextHash resolves the searchable text a record contributes right now.
// ok is false when the record is missing or carries no text, meaning no vector
// can be attached to it under the text-hash key.
func (db *DB) currentTextHash(document, recordID string) (string, bool, error) {
	var text string
	err := db.sql.QueryRow(
		`SELECT text FROM records WHERE document = ? AND id = ?`,
		document, recordID,
	).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if text == "" {
		return "", false, nil
	}
	return digestOf([]byte(text)), true, nil
}

// GetEmbedding loads the stored vector whose text hash matches the record's
// current searchable text, so a stale vector (record text changed since
// embedding) is never returned. ok is false when no current vector exists.
func (db *DB) GetEmbedding(document, recordID string) (Embedding, bool, error) {
	textHash, ok, err := db.currentTextHash(document, recordID)
	if err != nil {
		return Embedding{}, false, err
	}
	if !ok {
		return Embedding{}, false, nil
	}
	var e Embedding
	var blob []byte
	err = db.sql.QueryRow(
		`SELECT e.document, e.record_id, e.text_hash, e.model, COALESCE(m.dim, 0), e.vector
		 FROM embeddings e
		 LEFT JOIN models m ON m.model = e.model
		 WHERE e.document = ? AND e.record_id = ? AND e.text_hash = ?
		 ORDER BY e.model LIMIT 1`,
		document, recordID, textHash,
	).Scan(&e.Document, &e.RecordID, &e.TextHash, &e.Model, &e.Dim, &blob)
	if errors.Is(err, sql.ErrNoRows) {
		return Embedding{}, false, nil
	}
	if err != nil {
		return Embedding{}, false, err
	}
	vec, err := DecodeVector(blob)
	if err != nil {
		return Embedding{}, false, err
	}
	e.Vector = vec
	if e.Dim == 0 {
		e.Dim = len(vec)
	}
	return e, true, nil
}

// EmbeddableFilter selects records to embed. Empty Types uses DefaultEmbedTypes.
type EmbeddableFilter struct {
	Types     []string
	Documents []string
}

// EmbeddableRecords lists prose rows with non-empty searchable text.
func (db *DB) EmbeddableRecords(f EmbeddableFilter) ([]Embeddable, error) {
	types := f.Types
	if len(types) == 0 {
		types = DefaultEmbedTypes
	}
	var b strings.Builder
	args := make([]any, 0, len(types)+len(f.Documents))
	b.WriteString(`SELECT document, id, type, text FROM records WHERE type IN (`)
	for i, t := range types {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString("?")
		args = append(args, t)
	}
	b.WriteString(`) AND text != ''`)
	if len(f.Documents) > 0 {
		b.WriteString(` AND document IN (`)
		for i, d := range f.Documents {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString("?")
			args = append(args, d)
		}
		b.WriteString(`)`)
	}
	b.WriteString(` ORDER BY document, line`)
	rows, err := db.sql.Query(b.String(), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Embeddable
	for rows.Next() {
		var e Embeddable
		if scanErr := rows.Scan(&e.Document, &e.RecordID, &e.Type, &e.Text); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListEmbeddings returns stored vectors whose text hash still matches the
// record's current searchable text, optionally limited to documents. Stale
// rows whose text changed since embedding are omitted even if garbage
// collection has not run yet.
func (db *DB) ListEmbeddings(documents []string) ([]Embedding, error) {
	var b strings.Builder
	var args []any
	b.WriteString(`SELECT e.document, e.record_id, e.text_hash, e.model, COALESCE(m.dim, 0), e.vector, r.text
		FROM embeddings e
		JOIN records r ON r.document = e.document AND r.id = e.record_id
		LEFT JOIN models m ON m.model = e.model`)
	if len(documents) > 0 {
		b.WriteString(` WHERE e.document IN (`)
		for i, d := range documents {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString("?")
			args = append(args, d)
		}
		b.WriteString(`)`)
	}
	rows, err := db.sql.Query(b.String(), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Embedding
	for rows.Next() {
		var e Embedding
		var blob []byte
		var text string
		if scanErr := rows.Scan(&e.Document, &e.RecordID, &e.TextHash, &e.Model, &e.Dim, &blob, &text); scanErr != nil {
			return nil, scanErr
		}
		// The join guarantees the record still exists; keep only vectors whose
		// text hash matches the record's current searchable text so stale
		// rows are never returned even before garbage collection runs.
		if text == "" || digestOf([]byte(text)) != e.TextHash {
			continue
		}
		vec, decErr := DecodeVector(blob)
		if decErr != nil {
			return nil, decErr
		}
		e.Vector = vec
		if e.Dim == 0 {
			e.Dim = len(vec)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

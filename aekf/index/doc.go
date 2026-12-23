// Package index builds a rebuildable SQLite catalog from AEKF files.
//
// AEKF documents remain the source of truth. The database stores parsed
// projections plus each data line's raw text, along with a SHA-256 digest of
// each source file. Ingest skips files whose digest is unchanged, and a
// rebuild removes only documents that are absent or changed, so the catalog
// is derived and incremental yet still fully rebuildable from the AEKF
// files. Opening a database applies schema DDL and migrations when
// PRAGMA user_version is behind the package schema.
//
// PutEmbedding stores a unit-length little-endian float32 BLOB and records
// the model dimension in the models table. GetEmbedding loads it. Package
// aekf/embed generates those vectors; this package does not call a provider.
//
// Query walks the catalog with structural filters and, when source files are
// still on disk, attaches freshness labels from package stale.
// Semantic ranking over stored vectors lives in package embed (Search).
// Render emits a lean AEKF context pack (spec Section 14) without editing
// the source document.
package index

package index

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/stale"
)

// evaluateStale runs one staleness evaluation. Tests swap it to count how
// often a document is re-evaluated instead of served from the cache.
var evaluateStale = stale.Evaluate

// InvalidateFreshness deletes the cached freshness labels for one document,
// forcing the next freshness evaluation to recompute them. It is called by
// ingest when a document's content digest changes, and by memory_append /
// memory_merge when they add or rewrite records.
func (db *DB) InvalidateFreshness(document string) error {
	if db == nil || db.sql == nil {
		return nil
	}
	_, err := db.sql.Exec(`DELETE FROM freshness WHERE document = ?`, document)
	return err
}

// FreshnessLabels returns the per-record staleness labels for one indexed
// document, reusing the freshness cache when the tree is unchanged. The
// caller must have ingested the document first (so the freshness row and its
// documents foreign key exist). It is the exported single-document entry
// point behind index.Query freshness.
func (db *DB) FreshnessLabels(document string, cfg stale.Config) (map[string]stale.Label, error) {
	return db.freshnessForFile(document, cfg, true)
}

// CacheFreshness stores one evaluation in the freshness table under the
// document's cache key so later queries (and memory_* tools) can reuse it.
// The caller must have ingested the document first. The document digest is
// computed by hashing the current file bytes.
func (db *DB) CacheFreshness(document string, cfg stale.Config, doc *aekf.Document, rep stale.Report) error {
	// #nosec G304 -- freshness reads the indexed AEKF path
	src, err := os.ReadFile(document)
	if err != nil {
		return err
	}
	storeCfg := cfg
	if storeCfg.WorkDir == "" {
		storeCfg.WorkDir = filepath.Dir(document)
	}
	return db.storeFreshness(document, storeCfg, digestOf(src), doc, rep)
}

// cachedLabels looks up the stored freshness row for document. It returns
// (labels, true) when a row exists and its cache key still matches the live
// tree, so the caller can skip parsing and stale.Evaluate entirely.
func (db *DB) cachedLabels(document string, cfg stale.Config, docDigest string) (map[string]stale.Label, bool, error) {
	var keyJSON, labelsJSON string
	err := db.sql.QueryRow(
		`SELECT cache_key, labels FROM freshness WHERE document = ?`,
		document,
	).Scan(&keyJSON, &labelsJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	key, err := stale.UnmarshalKey(keyJSON)
	if err != nil {
		return nil, false, fmt.Errorf("freshness key: %w", err)
	}
	if !key.Match(cfg, docDigest) {
		return nil, false, nil
	}
	labels := map[string]stale.Label{}
	if err := json.Unmarshal([]byte(labelsJSON), &labels); err != nil {
		return nil, false, fmt.Errorf("freshness labels: %w", err)
	}
	return labels, true, nil
}

// storeFreshness records one evaluation under the document's cache key. The
// row is keyed by document path (single row per document); a newer key
// replaces an older one.
func (db *DB) storeFreshness(document string, cfg stale.Config, docDigest string, doc *aekf.Document, rep stale.Report) error {
	key := stale.BuildCacheKeyFromDoc(doc, cfg, docDigest)
	keyJSON, err := key.MarshalKey()
	if err != nil {
		return err
	}
	labelsJSON, err := json.Marshal(rep.Labels)
	if err != nil {
		return err
	}
	changedJSON, err := json.Marshal(rep.Changed)
	if err != nil {
		return err
	}
	_, err = db.sql.Exec(
		`INSERT INTO freshness (document, cache_key, labels, changed, computed_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(document) DO UPDATE SET
			cache_key = excluded.cache_key,
			labels = excluded.labels,
			changed = excluded.changed,
			computed_at = excluded.computed_at`,
		document, keyJSON, string(labelsJSON), string(changedJSON),
		time.Now().UTC().Format(time.RFC3339),
	)
	return err
}

// freshnessForFile returns the per-record staleness labels for one indexed
// document. When the tree is unchanged since the last evaluation the cached
// row is reused: the document bytes are hashed (no parse) and stale.CacheKey
// only re-resolves each subject's git compare revision and re-hashes the
// cited paths, so neither aekf.Parse nor git diff runs. useCache=false (CLI
// -no-cache) always evaluates and skips storing.
func (db *DB) freshnessForFile(path string, cfg stale.Config, useCache bool) (map[string]stale.Label, error) {
	// #nosec G304 -- freshness reads the indexed AEKF path
	src, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]stale.Label{}, nil
		}
		return nil, err
	}
	docDigest := digestOf(src)

	cacheCfg := cfg
	if cacheCfg.WorkDir == "" {
		cacheCfg.WorkDir = filepath.Dir(path)
	}
	if useCache {
		if labels, hit, lookupErr := db.cachedLabels(path, cacheCfg, docDigest); lookupErr != nil {
			return nil, lookupErr
		} else if hit {
			return labels, nil
		}
	}

	doc, _, err := aekf.Parse(bytes.NewReader(src))
	if err != nil {
		return nil, err
	}
	evalCfg := cfg
	if evalCfg.WorkDir == "" {
		evalCfg.WorkDir = filepath.Dir(path)
	}
	if evalCfg.SubjectDirs == nil {
		evalCfg.SubjectDirs = map[string]string{}
	}
	for _, d := range doc.Directives {
		if d.Name == "subject" && len(d.Args) > 0 && d.Args[0] != "" {
			if _, exists := evalCfg.SubjectDirs[d.Args[0]]; !exists {
				evalCfg.SubjectDirs[d.Args[0]] = evalCfg.WorkDir
			}
		}
	}
	rep, err := evaluateStale(doc, evalCfg)
	if err != nil {
		return nil, err
	}
	if useCache {
		// The cache key must be stable across lookups, so it is derived from
		// cfg with only the caller-supplied SubjectDirs (doc-derived defaults
		// are a function of the document digest). stale.CacheKey.Match reads
		// the same shape on the next lookup.
		storeCfg := cfg
		if storeCfg.WorkDir == "" {
			storeCfg.WorkDir = filepath.Dir(path)
		}
		if err := db.storeFreshness(path, storeCfg, docDigest, doc, rep); err != nil {
			return nil, err
		}
	}
	return rep.Labels, nil
}

// attachFreshness labels each hit from the freshness cache or a live
// evaluation. Repeated queries over an unchanged tree reuse the cached labels
// instead of re-parsing the document and running git diff.
func (db *DB) attachFreshness(hits []Hit, cfg stale.Config, useCache bool) error {
	if len(hits) == 0 {
		return nil
	}
	type docLabels struct {
		labels map[string]stale.Label
		err    error
	}
	cache := map[string]*docLabels{}
	for i := range hits {
		path := hits[i].Document
		entry, ok := cache[path]
		if !ok {
			entry = &docLabels{}
			entry.labels, entry.err = db.freshnessForFile(path, cfg, useCache)
			cache[path] = entry
		}
		if entry.err != nil {
			return fmt.Errorf("%s: %w", path, entry.err)
		}
		hits[i].Freshness = entry.labels[hits[i].ID]
		if hits[i].Freshness == "" {
			hits[i].Freshness = stale.Fresh
		}
	}
	return nil
}

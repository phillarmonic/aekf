package main

import (
	"bytes"
	"container/list"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/stale"
)

// evaluateForMCP is the MCP-side evaluation entry point. Tests swap it to
// count real staleness evaluations instead of memo/catalog reuses.
var evaluateForMCP = stale.Evaluate

// errDocInvalid mirrors the read tools' pre-cache error for unparseable docs.
var errDocInvalid = errors.New("document has parse errors; run aekf lint")

// freshMemo is a small per-process LRU of staleness reports, keyed by
// document path. Each entry stores the stale.CacheKey it was evaluated under,
// so a repeat lookup re-validates the key against the live tree (document
// digest, git compare revisions, cited-file digests) before trusting the
// cached labels. On a memo hit neither stale.Evaluate nor the SQLite
// freshness table is consulted. The bound keeps long-lived MCP servers from
// growing without limit.
type freshMemo struct {
	entries map[string]*memoEntry
	order   *list.List
	mu      sync.Mutex
	max     int
}

type memoEntry struct {
	orderEl *list.Element
	keyJSON string
	report  stale.Report
}

func newFreshMemo(limit int) *freshMemo {
	if limit <= 0 {
		limit = 32
	}
	return &freshMemo{
		max:     limit,
		order:   list.New(),
		entries: map[string]*memoEntry{},
	}
}

func (fm *freshMemo) get(document string) (stale.Report, string, bool) {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	entry, ok := fm.entries[document]
	if !ok {
		return stale.Report{}, "", false
	}
	fm.order.MoveToFront(entry.orderEl)
	return entry.report, entry.keyJSON, true
}

func (fm *freshMemo) put(document, keyJSON string, report stale.Report) {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	if entry, ok := fm.entries[document]; ok {
		entry.keyJSON = keyJSON
		entry.report = report
		fm.order.MoveToFront(entry.orderEl)
		return
	}
	el := fm.order.PushFront(document)
	fm.entries[document] = &memoEntry{keyJSON: keyJSON, report: report, orderEl: el}
	for fm.order.Len() > fm.max {
		oldest := fm.order.Back()
		if oldest == nil {
			break
		}
		delete(fm.entries, oldest.Value.(string))
		fm.order.Remove(oldest)
	}
}

func (fm *freshMemo) drop(documents ...string) {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	for _, d := range documents {
		if entry, ok := fm.entries[d]; ok {
			fm.order.Remove(entry.orderEl)
			delete(fm.entries, d)
		}
	}
}

// freshnessCfg is the staleness configuration shared by the read tools. WorkDir
// defaults to the memory root so all tools evaluate subjects against the same
// checkout; CompareRev and PinOnly come from per-tool inputs.
func (m *Memory) freshnessCfg(compareRev string, pinOnly bool) stale.Config {
	cfg := stale.Config{WorkDir: m.Root}
	if m.Root == "" {
		if wd, err := os.Getwd(); err == nil {
			cfg.WorkDir = wd
		}
	}
	cfg.CompareRev = compareRev
	cfg.PinOnly = pinOnly
	return cfg
}

// reportFor returns the full staleness report for one document. memory_stale
// consumes the whole report; memory_render and memory_query take labels
// through labelsFor. Repeat calls over an unchanged tree hit the memo, so
// stale.Evaluate never runs again for a long-lived server.
func (m *Memory) reportFor(abs string, cfg stale.Config) (stale.Report, error) {
	m.ensureMemo()
	// #nosec G304 -- path is confined to the memory root
	src, err := os.ReadFile(abs)
	if err != nil {
		return stale.Report{}, err
	}
	docDigest := stale.DigestOf(src)
	cfg = withWorkDirDefault(cfg, abs)

	// Memo hit: same tree, reuse the full report verbatim.
	if rep, keyJSON, ok := m.memo.get(abs); ok {
		if key, kerr := stale.UnmarshalKey(keyJSON); kerr == nil && key.Match(cfg, docDigest) {
			return rep, nil
		}
		m.memo.drop(abs)
	}

	return m.evaluateAndCache(abs, cfg, docDigest, src)
}

// evaluateAndCache parses and evaluates abs, stores the full report in the
// memo, and (best effort) refreshes the catalog freshness row so memory_query
// over the same document reuses the labels too. Catalog writes require the
// document to be ingested; otherwise they are skipped without failing the
// tool.
func (m *Memory) evaluateAndCache(abs string, cfg stale.Config, docDigest string, src []byte) (stale.Report, error) {
	doc, issues, err := aekf.Parse(bytes.NewReader(src))
	if err != nil {
		return stale.Report{}, err
	}
	if aekf.HasErrors(issues) {
		return stale.Report{}, errDocInvalid
	}
	evalCfg := cfg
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
	rep, err := evaluateForMCP(doc, evalCfg)
	if err != nil {
		return stale.Report{}, err
	}
	key := stale.BuildCacheKeyFromDoc(doc, cfg, docDigest)
	if keyJSON, kerr := key.MarshalKey(); kerr == nil {
		m.memo.put(abs, keyJSON, rep)
	}
	if m.DB != nil {
		// The freshness row references the documents table; ingest the file
		// first (a digest-skip no-op when it is already current) so the cache
		// write can succeed. Failure here must not fail the read tool.
		if _, ierr := m.DB.Ingest(abs); ierr == nil {
			_ = m.DB.CacheFreshness(abs, cfg, doc, rep)
		}
	}
	return rep, nil
}

// labelsFor returns the staleness labels for one document so memory_render
// filters unsafe claims exactly like memory_query does.
func (m *Memory) labelsFor(abs string, cfg stale.Config) (map[string]stale.Label, error) {
	rep, err := m.reportFor(abs, cfg)
	if err != nil {
		return nil, err
	}
	if rep.Labels == nil {
		return map[string]stale.Label{}, nil
	}
	return rep.Labels, nil
}

// invalidateFreshness drops the memo entry and catalog freshness row for the
// given documents. memory_append and memory_merge call it after changing a
// journal, so later queries do not serve labels computed before the change.
func (m *Memory) invalidateFreshness(documents ...string) {
	if m == nil {
		return
	}
	if m.memo != nil {
		m.memo.drop(documents...)
	}
	if m.DB == nil {
		return
	}
	for _, d := range documents {
		_ = m.DB.InvalidateFreshness(d)
	}
}

func withWorkDirDefault(cfg stale.Config, abs string) stale.Config {
	if cfg.WorkDir == "" {
		cfg.WorkDir = filepath.Dir(abs)
	}
	return cfg
}

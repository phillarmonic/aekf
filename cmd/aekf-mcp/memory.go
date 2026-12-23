package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/phillarmonic/aekf/aekf/index"
)

// Memory binds a catalog to a filesystem root. Tool paths must stay inside Root.
type Memory struct {
	DB *index.DB
	// memo is a per-process freshness LRU shared by memory_query,
	// memory_render, and memory_stale so repeat questions do not re-evaluate
	// staleness or even re-check the SQLite freshness table on hot paths.
	memo                   *freshMemo
	Root                   string
	memoMu                 sync.Mutex
	AllowHumanVerification bool
}

func openMemory(cfg Config) (*Memory, error) {
	db, err := index.Open(cfg.DBPath)
	if err != nil {
		return nil, err
	}
	return &Memory{
		DB:                     db,
		Root:                   cfg.Root,
		AllowHumanVerification: cfg.AllowHumanVerification,
		memo:                   newFreshMemo(32),
	}, nil
}

// ensureMemo lazily creates the per-process freshness memo for hand-built
// Memory values (tests) as well as openMemory ones.
func (m *Memory) ensureMemo() *freshMemo {
	if m == nil {
		return nil
	}
	m.memoMu.Lock()
	defer m.memoMu.Unlock()
	if m.memo == nil {
		m.memo = newFreshMemo(32)
	}
	return m.memo
}

func (m *Memory) Close() error {
	if m == nil || m.DB == nil {
		return nil
	}
	return m.DB.Close()
}

func (m *Memory) resolve(p string) (string, error) {
	if p == "" {
		return "", errors.New("path is required")
	}
	cand := p
	if !filepath.IsAbs(cand) {
		cand = filepath.Join(m.Root, cand)
	}
	abs, err := filepath.Abs(cand)
	if err != nil {
		return "", err
	}
	root := m.Root
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q is outside memory root", p)
	}
	return abs, nil
}

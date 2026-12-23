package index

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/stale"
)

// Filter selects catalog rows. Empty fields are ignored. Multiple Types are
// OR'd; remaining predicates are AND'd.
type Filter struct {
	Stale   stale.Config
	Status  string
	Topic   string
	Subject string
	Entity  string
	Path    string
	Symbol  string
	// Pattern keeps only records with a citation overlapping a path or symbol
	// pattern (aekf.RefOverlapsPath), for example `internal/store/**` or
	// `sym:pkg.Task`.
	Pattern   string
	Freshness stale.Label
	// MinTrust keeps only factual hits at or above this trust tier. Records
	// with no trust tier (non-factual record types) are excluded.
	MinTrust  aekf.TrustTier
	Types     []string
	Documents []string
	SkipFresh bool
	// NoCache bypasses the freshness cache: every query re-parses the
	// document and re-evaluates staleness. Debugging only.
	NoCache bool
}

// Hit is one matching catalog row after optional freshness labeling.
type Hit struct {
	Document  string         `json:"document"`
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Status    string         `json:"status,omitempty"`
	Topic     string         `json:"topic,omitempty"`
	Subject   string         `json:"subject,omitempty"`
	Text      string         `json:"text,omitempty"`
	Raw       string         `json:"raw"`
	Freshness stale.Label    `json:"freshness,omitempty"`
	Trust     aekf.TrustTier `json:"trust,omitempty"`
	Score     float32        `json:"score,omitempty"`
	Line      int            `json:"line"`
}

// Answer is the deterministic already-explored / is-it-fresh result.
type Answer struct {
	Freshness stale.Label `json:"freshness,omitempty"`
	Hits      []Hit       `json:"hits"`
	Explored  bool        `json:"explored"`
}

// Query returns catalog rows matching f, then labels them with aekf/stale when
// source files are readable. Freshness labels are cached per document; repeat
// queries over an unchanged tree reuse the cached evaluation unless
// Filter.NoCache is set.
func (db *DB) Query(f Filter) (Answer, error) {
	if f.MinTrust != "" {
		if _, ok := aekf.ParseTrustTier(string(f.MinTrust)); !ok {
			return Answer{}, fmt.Errorf("unknown minimum trust tier %q (want unverified, machine-confirmed, or human-reviewed)", f.MinTrust)
		}
	}
	hits, err := db.selectHits(f)
	if err != nil {
		return Answer{}, err
	}
	if !f.SkipFresh {
		if err := db.attachFreshness(hits, f.Stale, !f.NoCache); err != nil {
			return Answer{}, err
		}
	}
	if err := db.attachTrust(hits, f.Stale); err != nil {
		return Answer{}, err
	}
	if f.Freshness != "" {
		filtered := hits[:0]
		for _, h := range hits {
			if h.Freshness == f.Freshness {
				filtered = append(filtered, h)
			}
		}
		hits = filtered
	}
	if f.MinTrust != "" {
		filtered := hits[:0]
		for _, h := range hits {
			if h.Trust == "" || !aekf.TrustTierAtLeast(h.Trust, f.MinTrust) {
				continue
			}
			filtered = append(filtered, h)
		}
		hits = filtered
	}
	return summarize(hits), nil
}

func Summarize(hits []Hit) Answer {
	return summarize(hits)
}

func summarize(hits []Hit) Answer {
	ans := Answer{Hits: hits, Explored: len(hits) > 0}
	if !ans.Explored {
		return ans
	}
	anyStale := false
	anyReverified := false
	for _, h := range hits {
		switch h.Freshness {
		case stale.Stale:
			anyStale = true
		case stale.Reverified:
			anyReverified = true
		}
	}
	switch {
	case anyStale:
		ans.Freshness = stale.Stale
	case anyReverified:
		ans.Freshness = stale.Reverified
	default:
		ans.Freshness = stale.Fresh
	}
	return ans
}

// refsOverlapJSON reports whether any stored citation token overlaps pattern.
func refsOverlapJSON(refsJSON, pattern string) bool {
	if refsJSON == "" || refsJSON == "[]" {
		return false
	}
	var refs []string
	if err := json.Unmarshal([]byte(refsJSON), &refs); err != nil {
		return false
	}
	return refOverlapsAny(refs, []string{pattern})
}

func (db *DB) selectHits(f Filter) ([]Hit, error) {
	var b strings.Builder
	var args []any
	b.WriteString(`SELECT document, id, type, status, topic, subject, text, line, raw, refs_json FROM records WHERE 1=1`)
	if len(f.Types) > 0 {
		b.WriteString(" AND type IN (")
		for i, t := range f.Types {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString("?")
			args = append(args, t)
		}
		b.WriteString(")")
	}
	addEq := func(col, val string) {
		if val == "" {
			return
		}
		b.WriteString(" AND ")
		b.WriteString(col)
		b.WriteString(" = ?")
		args = append(args, val)
	}
	addEq("status", f.Status)
	if f.Topic != "" {
		// A record matches when its primary topic equals the filter or when any
		// of its stored topics (record_topics) does, so multi-topic records are
		// found by every topic they carry.
		b.WriteString(` AND (topic = ? OR EXISTS (
			SELECT 1 FROM record_topics rt
			WHERE rt.document = records.document AND rt.record_id = records.id AND rt.topic = ?
		))`)
		args = append(args, f.Topic, f.Topic)
	}
	addEq("subject", f.Subject)
	if len(f.Documents) > 0 {
		b.WriteString(" AND document IN (")
		for i, d := range f.Documents {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString("?")
			args = append(args, d)
		}
		b.WriteString(")")
	}
	if f.Path != "" {
		b.WriteString(` AND (
			instr(raw, ?) > 0
			OR EXISTS (
				SELECT 1 FROM artifacts a
				WHERE a.document = records.document
				  AND (instr(a.label, ?) > 0 OR instr(a.location, ?) > 0 OR instr(a.raw, ?) > 0)
				  AND (records.id = a.id OR instr(records.raw, a.id) > 0)
			)
			OR EXISTS (
				SELECT 1 FROM entities e
				WHERE e.document = records.document
				  AND (instr(e.canonical_key, ?) > 0 OR instr(e.name, ?) > 0)
				  AND (records.id = e.id OR instr(records.raw, e.id) > 0)
			)
		)`)
		args = append(args, f.Path, f.Path, f.Path, f.Path, f.Path, f.Path)
	}
	if f.Symbol != "" {
		b.WriteString(" AND (instr(raw, ?) > 0 OR EXISTS (SELECT 1 FROM entities e WHERE e.document = records.document AND instr(e.canonical_key, ?) > 0 AND (records.id = e.id OR instr(records.raw, e.id) > 0)))")
		args = append(args, f.Symbol, f.Symbol)
	}
	if f.Entity != "" {
		b.WriteString(` AND (
			id = ? OR instr(raw, ?) > 0 OR EXISTS (
				SELECT 1 FROM entities e
				WHERE e.document = records.document
				  AND (e.id = ? OR e.name = ? OR e.canonical_key = ?)
				  AND (records.id = e.id OR instr(records.raw, e.id) > 0)
			)
		)`)
		args = append(args, f.Entity, f.Entity, f.Entity, f.Entity, f.Entity)
	}
	b.WriteString(" ORDER BY document, line, id")

	rows, err := db.sql.Query(b.String(), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var hits []Hit
	for rows.Next() {
		var h Hit
		var refsJSON string
		if scanErr := rows.Scan(&h.Document, &h.ID, &h.Type, &h.Status, &h.Topic, &h.Subject, &h.Text, &h.Line, &h.Raw, &refsJSON); scanErr != nil {
			return nil, scanErr
		}
		if f.Pattern != "" && !refsOverlapJSON(refsJSON, f.Pattern) {
			continue
		}
		hits = append(hits, h)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return hits, nil
}

package aekf

import (
	"fmt"
	"strconv"
	"strings"
)

func (doc *Document) validateRecord(r Record, ctx *lintCtx) []Issue {
	var issues []Issue
	add := func(sev Severity, code, msg string) {
		issues = append(issues, Issue{Line: r.Line, Sev: sev, Code: code, Msg: msg})
	}

	schema, ok := doc.schemaFor(r.Type)
	if !ok {
		add(SevError, "unknown-type", fmt.Sprintf("unknown record type %q and no @schema declared", r.Type))
		return issues
	}

	req := len(schema)
	n := len(r.Fields)
	if n < req {
		add(SevError, "field-count", fmt.Sprintf("%s expects at least %d fields, got %d", r.Type, req, n))
		return issues
	}

	// Optional trailing metadata fields (bare `at` timestamp or key=value tags).
	if n > req {
		issues = append(issues, doc.validateTrailing(r, schema, req, ctx)...)
	}

	if r.ID() == "" {
		add(SevError, "id", "id must not be empty")
	}

	// Status enum.
	if enum, has := statusEnums[r.Type]; has {
		if idx := fieldIndex(schema, "status"); idx >= 0 && idx < n {
			v := r.Fields[idx]
			if !enum[v] {
				add(SevError, "status", fmt.Sprintf("invalid %s status %q", r.Type, v))
			}
		}
	}

	if r.Type == "C" {
		statusIdx := fieldIndex(schema, "status")
		evIdx := fieldIndex(schema, "evidence")
		if statusIdx >= 0 && statusIdx < n && r.Fields[statusIdx] == "current" {
			if evIdx >= 0 && evIdx < n && strings.TrimSpace(r.Fields[evIdx]) == "" {
				add(SevError, "evidence", "current claim must cite non-empty evidence")
			}
		}
	}

	if ctx.journalAgent != "" && r.Type == "E" {
		if idx := fieldIndex(schema, "agent"); idx >= 0 && idx < n && r.Fields[idx] != ctx.journalAgent {
			add(SevError, "journal", fmt.Sprintf("E.agent %q must equal journal agent %q", r.Fields[idx], ctx.journalAgent))
		}
	}

	if ctx.snapshot {
		// trailingTags uses ProjectRecord, so omitted provenance= on a merged
		// snapshot is already filled in when ImplicitProvenance holds.
		if p := doc.trailingTags(r)["provenance"]; p == "" {
			add(SevError, "provenance", "snapshot data record requires provenance=<source record id>")
		} else if _, ok := ParseRecordID(p); !ok {
			add(SevError, "provenance", fmt.Sprintf("invalid provenance identifier %q", p))
		}
	}
	if idx := fieldIndex(schema, confidenceField); idx >= 0 && idx < n {
		if err := validConfidence(r.Fields[idx]); err != nil {
			add(SevError, "confidence", err.Error())
		}
	}

	// Scope enum for summaries.
	if r.Type == "S" {
		if idx := fieldIndex(schema, "scope"); idx >= 0 && idx < n && !scopeEnum[r.Fields[idx]] {
			add(SevError, "scope", fmt.Sprintf("invalid summary scope %q", r.Fields[idx]))
		}
	}

	// Relation type enum (advisory); verifies carries its own hard checks.
	if r.Type == "R" {
		if idx := fieldIndex(schema, "type"); idx >= 0 && idx < n {
			relType := r.Fields[idx]
			if !relationTypes[relType] {
				add(SevWarning, "relation-type", fmt.Sprintf("uncontrolled relation type %q", relType))
			}
			if relType == "verifies" {
				issues = append(issues, doc.validateVerification(r, ctx)...)
			}
		}
	}

	// Action verb (advisory).
	if r.Type == "A" {
		if idx := fieldIndex(schema, "verb"); idx >= 0 && idx < n && !actionVerbs[r.Fields[idx]] {
			add(SevWarning, "verb", fmt.Sprintf("uncommon action verb %q", r.Fields[idx]))
		}
	}

	// Entity type vocabulary (advisory). Work-graph kinds (plan, wave, task)
	// are recognised alongside code entities; an unknown type warns so the
	// vocabulary can grow without invalidating documents.
	if r.Type == "X" {
		if idx := fieldIndex(schema, "type"); idx >= 0 && idx < n && !entityTypes[r.Fields[idx]] {
			add(SevWarning, "entity-type", fmt.Sprintf("uncommon entity type %q", r.Fields[idx]))
		}
	}

	// Timestamps in required fields (E.started_at).
	if idx := fieldIndex(schema, "started_at"); idx >= 0 && idx < n {
		if !validTimestamp(r.Fields[idx]) {
			add(SevWarning, "timestamp", "started_at is not ISO-8601 UTC")
		}
	}

	// Reference resolution (warnings; forward refs allowed via pre-collected set).
	verifies := isVerifiesRecord(doc, r)
	for _, fname := range referenceFields[r.Type] {
		idx := fieldIndex(schema, fname)
		if idx < 0 || idx >= n {
			continue
		}
		for _, ref := range splitRefs(r.Fields[idx]) {
			if ref == "" || isExternalRef(ref) {
				continue
			}
			if ctx.journalAgent != "" {
				if parsed, ok := ParseRecordID(ref); ok && !parsed.Namespaced() {
					allowedActorSource := false
					if verifies && fname == "source" && strings.TrimSpace(r.Fields[idx]) == ref {
						_, allowedActorSource = doc.declaredActor(ref)
					}
					if !allowedActorSource {
						add(SevError, "journal", fmt.Sprintf("%s.%s cites bare id %q; journals must use %s.local", r.Type, fname, ref, ctx.journalAgent))
					}
				}
			}
			ctx.reportUnknownRef(add, fmt.Sprintf("%s.%s", r.Type, fname), ref)
		}
		for _, frag := range fragmentsOf(r.Fields[idx]) {
			if !canonicalFragmentOK(frag) {
				add(SevWarning, "fragment", fmt.Sprintf("%s.%s fragment %q is not canonical; expected #Lx-Ly, #bytes=a-b, or #symbol=name", r.Type, fname, frag))
			}
		}
	}

	// Prose density hint (advisory, never blocking).
	if TerseTokenThreshold > 0 && terseHintTypes[r.Type] {
		if approx := HeuristicCounter(r.Raw); approx >= TerseTokenThreshold {
			add(SevInfo, "terse", fmt.Sprintf("%s body is large (~%d tokens); consider a terser record (see the terse-style guideline)", r.Type, approx))
		}
	}

	// Terse action expansion checks (Section 5.2). The record has already been
	// rewritten to an A; its terse origin is still visible through Raw.
	if r.Type == "A" && isTerseActionRecord(r) {
		if idx := fieldIndex(schema, "exploration"); idx >= 0 && idx < n && r.Fields[idx] == "" {
			add(SevWarning, "terse-action", "terse action has no preceding E; exploration is empty (use the full A form or add an E first)")
		}
		if idx := fieldIndex(schema, "source"); idx >= 0 && idx < n && r.Fields[idx] == "" {
			add(SevInfo, "terse-action", "terse action resolved no default source; declare one source or @def|default|source|<id>")
		}
	}

	// Inherited observation location checks (Section 6). A bare-fragment evidence
	// that survived expansion means the cited action had no resolvable target.
	if r.Type == "O" && hasInheritedLocation(r) {
		if idx := fieldIndex(schema, "evidence"); idx >= 0 && idx < n && strings.HasPrefix(r.Fields[idx], "#") {
			add(SevWarning, "loc-inherit", "observation evidence is a bare fragment but its action has no resolvable target path (cite a full loc: reference)")
		}
	}

	return issues
}

func validConfidence(s string) error {
	if s == "" {
		// An empty confidence is unspecified and treated as asserted (1.0).
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return fmt.Errorf("confidence %q is not a number", s)
	}
	if v < 0 || v > 1 {
		return fmt.Errorf("confidence %s out of range [0,1]", s)
	}
	return nil
}

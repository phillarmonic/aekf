package aekf

import (
	"sort"
	"strconv"
)

// WorkEntity is an X record that names a work-graph item (a plan, wave, or
// task) rather than a code entity. AEKF/2 lets knowledge link to the work it
// informs; a consumer turns each WorkEntity into an edge from the document to
// the named item. It mirrors the plan/wave/task linkage an exploration makes.
type WorkEntity struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // plan, wave, or task
	Ref  string `json:"ref"`  // slug, alias, or id of the work item
}

// Entities returns every X record.
func (doc *Document) Entities() []Record { return doc.recordsOfType("X") }

// WorkEntities returns the X records whose type is a work-graph kind (plan,
// wave, or task), paired with the work item they name. The reference is the
// record's canonical_key, falling back to its name.
func (doc *Document) WorkEntities() []WorkEntity {
	var out []WorkEntity
	for _, r := range doc.Entities() {
		proj, err := doc.ProjectRecord(r)
		if err != nil {
			continue
		}
		kind := proj.Fields["type"]
		if !isWorkKind(kind) {
			continue
		}
		ref := proj.Fields["canonical_key"]
		if ref == "" {
			ref = proj.Fields["name"]
		}
		out = append(out, WorkEntity{ID: r.ID(), Kind: kind, Ref: ref})
	}
	return out
}

// isWorkKind reports whether t is a work-graph entity type.
func isWorkKind(t string) bool {
	return t == EntityKindPlan || t == EntityKindWave || t == EntityKindTask
}

// Claims returns every C record.
func (doc *Document) Claims() []Record { return doc.recordsOfType("C") }

// Observations returns every O record.
func (doc *Document) Observations() []Record { return doc.recordsOfType("O") }

func (doc *Document) recordsOfType(t string) []Record {
	var out []Record
	for _, r := range doc.Records {
		if r.Type == t {
			out = append(out, r)
		}
	}
	return out
}

// SupersededIDs returns the set of record ids retired by an R record whose
// relation type is "supersedes". The relation's source is the superseding
// record; its target is the retired one.
func (doc *Document) SupersededIDs() map[string]bool {
	out := map[string]bool{}
	for _, r := range doc.recordsOfType("R") {
		proj, err := doc.ProjectRecord(r)
		if err != nil {
			continue
		}
		if proj.Fields["type"] != "supersedes" {
			continue
		}
		if tgt := proj.Fields["target"]; tgt != "" {
			out[tgt] = true
		}
	}
	return out
}

// LiveClaims returns the C records not retired by a supersedes relation: the
// current best knowledge under the append-only correction discipline.
func (doc *Document) LiveClaims() []Record { return doc.liveRecords(doc.Claims()) }

// LiveObservations returns the O records not retired by a supersedes relation.
func (doc *Document) LiveObservations() []Record { return doc.liveRecords(doc.Observations()) }

func (doc *Document) liveRecords(recs []Record) []Record {
	superseded := doc.SupersededIDs()
	out := make([]Record, 0, len(recs))
	for _, r := range recs {
		if !superseded[r.ID()] {
			out = append(out, r)
		}
	}
	return out
}

// AllTopics returns the sorted union of every `topic` trailing tag across the
// document's C and O records. Unlike Topics(record) it spans the document, so
// a caller can see the knowledge's whole topic surface at once.
func (doc *Document) AllTopics() []string {
	seen := map[string]bool{}
	for _, r := range doc.Records {
		if r.Type != "C" && r.Type != "O" {
			continue
		}
		for _, t := range doc.Topics(r) {
			if t != "" {
				seen[t] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for t := range seen {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// ExplorationTokens returns the total production cost recorded in `tokens`
// trailing tags across the document: the cost of producing this knowledge, to
// compare against the replay tokens it saves. It is distinct from the
// document's own token footprint (see TokenStats).
func (doc *Document) ExplorationTokens() int64 {
	var total int64
	for _, r := range doc.Records {
		proj, err := doc.ProjectRecord(r)
		if err != nil {
			continue
		}
		if n, convErr := strconv.ParseInt(proj.Metadata["tokens"], 10, 64); convErr == nil && n > 0 {
			total += n
		}
	}
	return total
}

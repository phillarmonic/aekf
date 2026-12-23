package aekf

// canonicalSchemas maps each canonical record type to its required data field
// names, in order, including the leading id. The optional trailing `at`
// timestamp is not part of the required set.
var canonicalSchemas = map[string][]string{
	"E": {"id", "agent", "started_at", "status", "goal"},
	"Q": {"id", "exploration", "text", "status"},
	"A": {"id", "exploration", "verb", "source", "target", "status"},
	"O": {"id", "exploration", "action", "evidence", "text"},
	"H": {"id", "exploration", "evidence", "text", "confidence", "status"},
	"C": {"id", "exploration", "evidence", "text", "confidence", "status"},
	"D": {"id", "exploration", "basis", "text", "status"},
	"R": {"id", "source", "type", "target", "confidence"},
	"F": {"id", "hash", "media_type", "location", "label"},
	"S": {"id", "exploration", "scope", "text"},
	"N": {"id", "exploration", "basis", "text", "status"},
	"X": {"id", "type", "name", "canonical_key"},
}

// statusEnums lists the permitted status values per record type.
var statusEnums = map[string]map[string]bool{
	"E": set("open", "done", "blocked", "failed", "cancelled"),
	"Q": set("open", "answered", "discarded"),
	"A": set("open", "done"),
	"H": set("open", "supported", "rejected", "superseded"),
	"C": set("current", "disputed", "rejected", "superseded"),
	"D": set("proposed", "accepted", "implemented", "rejected", "superseded"),
	"N": set("open", "done", "cancelled"),
}

// scopeEnum lists permitted S.scope values.
var scopeEnum = set("current", "final", "handoff", "checkpoint")

// severityEnum lists permitted values for the optional `sev` trailing tag,
// which records impact independently of confidence. It is meaningful on O, H,
// and C records.
// AEKF/2 adds the low|medium spellings so finding-style severities
// (low, medium, high, critical) validate alongside the issue-style
// info|warn|high|critical.
var severityEnum = set("info", "warn", "low", "medium", "high", "critical")

// relationTypes lists permitted R.type values.
var relationTypes = set(
	"supports", "contradicts", "causes", "depends_on", "derived_from",
	"implements", "tested_by", "supersedes", "references", "part_of", "answers",
	"reverifies", "verifies",
)

// trailingTagKeys lists defined key=value trailing tags (Section 5.1). Unknown
// keys warn; known keys are validated individually in Validate.
var trailingTagKeys = set(
	"at", "topic", "sev", "prio", "rationale", "tokens", "subject",
	"answer", "provenance", "stale_after",
)

// entityTypes lists X.type values AEKF/2 recognises. Besides code entities
// (a symbol, a file, a component), X may name a work-graph item — a plan, a
// wave, or a task — so knowledge can link to the work it informs. Unknown
// types are accepted (forward compatible); see Document.WorkEntities.
var entityTypes = set(
	"symbol", "struct", "interface", "enum", "file", "path", "package",
	"pkg", "module", "service", "component", "tool", "cmd", "plan", "wave", "task",
)

// Work entity kinds, accepted as X.type values. A consumer maps each X record
// of one of these kinds to an edge from the document to the named work item.
const (
	EntityKindPlan = "plan"
	EntityKindWave = "wave"
	EntityKindTask = "task"
)

// actionVerbs lists recommended A.verb values (advisory, not enforced hard).
var actionVerbs = set(
	"search", "inspect", "read", "query", "execute", "compare",
	"test", "measure", "fetch", "write",
)

// confidenceFields marks which schema field name carries a confidence value.
const confidenceField = "confidence"

// referenceFields per record type lists field names whose values reference
// other record or def identifiers (comma-separated, fragments allowed).
var referenceFields = map[string][]string{
	"O": {"action", "evidence"},
	"H": {"evidence"},
	"C": {"evidence"},
	"D": {"basis"},
	"N": {"basis"},
	"R": {"source", "target"},
}

func set(vals ...string) map[string]bool {
	m := make(map[string]bool, len(vals))
	for _, v := range vals {
		m[v] = true
	}
	return m
}

// fieldIndex returns the position of a named field in a schema, or -1.
func fieldIndex(schema []string, name string) int {
	for i, f := range schema {
		if f == name {
			return i
		}
	}
	return -1
}

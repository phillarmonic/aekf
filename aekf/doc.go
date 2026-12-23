// Package aekf parses, lints, and analyzes documents in the Agent Exploration
// Knowledge Format (AEKF/2). It is safe to embed in agents and is also exposed
// through the cmd/aekf command line tool.
package aekf

// Version is the current AEKF format version this library writes.
const Version = "2"

// LegacyVersion is the previous AEKF format version this library still reads.
// AEKF/2 is a superset of AEKF/1: every AEKF/1 document stays valid, and the
// parser accepts either header.
const LegacyVersion = "1"

// SupportedVersion reports whether v is an AEKF format version this library
// reads.
func SupportedVersion(v string) bool {
	return v == Version || v == LegacyVersion
}

// Severity classifies a lint issue.
type Severity int

const (
	// SevError marks a violation that makes a document invalid.
	SevError Severity = iota
	// SevWarning marks a suspicious but non-fatal condition.
	SevWarning
	// SevInfo marks a purely advisory hint that never affects validity, such
	// as a nudge toward a terser record body. It is always non-blocking.
	SevInfo
)

func (s Severity) String() string {
	switch s {
	case SevWarning:
		return "warning"
	case SevInfo:
		return "info"
	default:
		return "error"
	}
}

// Issue is a single lint finding tied to a source line.
type Issue struct {
	Code string   `json:"code"`
	Msg  string   `json:"message"`
	Line int      `json:"line"`
	Sev  Severity `json:"severity"`
}

// Directive is a parsed `@...` line.
type Directive struct {
	Name string   `json:"name"`
	Raw  string   `json:"raw"`
	Args []string `json:"args"`
	Line int      `json:"line"`
}

// Record is a parsed data line. Fields holds the decoded data fields following
// the type token, including the id at index 0 and an optional trailing `at`
// timestamp when present.
type Record struct {
	Type   string   `json:"type"`
	Raw    string   `json:"raw"`
	Fields []string `json:"fields"`
	Line   int      `json:"line"`
}

// ID returns the record identifier (first field) or "" when absent.
func (r Record) ID() string {
	if len(r.Fields) == 0 {
		return ""
	}
	return r.Fields[0]
}

// Fingerprint is a parsed @fingerprint directive: the content hash of a cited
// file at exploration time. Semantic checks (subject declared earlier, digest
// shape, cited-path coverage) live in Validate.
type Fingerprint struct {
	SubjectID string `json:"subject_id"`
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	Raw       string `json:"raw"`
	Line      int    `json:"line"`
}

// RecordID is a parsed record identifier: either a bare local id (`o7`) or a
// namespaced `agent.local` id (`g1.o7`).
type RecordID struct {
	Raw   string `json:"raw"`
	Agent string `json:"agent,omitempty"`
	Local string `json:"local"`
}

// Namespaced reports whether the id has an agent prefix.
func (id RecordID) Namespaced() bool {
	return id.Agent != ""
}

// Document is the result of parsing an AEKF source.
type Document struct {
	// FormatVersion is the version from the @aekf header ("" when absent).
	FormatVersion string              `json:"format_version,omitempty"`
	Directives    []Directive         `json:"directives"`
	Records       []Record            `json:"records"`
	Schemas       map[string][]string `json:"schemas"`
	Defs          map[string]string   `json:"defs"`
	Fingerprints  []Fingerprint       `json:"fingerprints,omitempty"`
	// Retired lists ids a compacted snapshot collapsed (the @retired
	// directive). Shape, placement, and retained-set disjointness are
	// validated by Lint.
	Retired []string `json:"retired,omitempty"`
}

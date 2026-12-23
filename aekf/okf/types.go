package okf

import "time"

// Version is the OKF version this package reads and writes.
const Version = "0.3"

// DefaultMaxFileBytes limits how much of one Markdown file the reader loads.
const DefaultMaxFileBytes int64 = 4 << 20

// Severity classifies a finding. Warnings mark tolerated defects; errors mark
// content the reader could not use as a concept.
type Severity string

const (
	SeverityWarning Severity = "warning"
	SeverityError   Severity = "error"
)

// Finding codes.
const (
	CodePathEscape              = "path-escape"
	CodeOversizedFile           = "oversized-file"
	CodeUnreadableFile          = "unreadable-file"
	CodeFrontmatterInvalid      = "frontmatter-invalid"
	CodeFrontmatterUnterminated = "frontmatter-unterminated"
	CodeFrontmatterDuplicateKey = "frontmatter-duplicate-key"
	CodeFrontmatterNotMapping   = "frontmatter-not-mapping"
	CodeMissingType             = "missing-type"
	CodeInvalidField            = "invalid-field"
	CodeInvalidTimestamp        = "invalid-timestamp"
	CodeInvalidReference        = "invalid-reference"
	CodeUnknownVersion          = "unknown-version"
	CodeSymlinkSkipped          = "symlink-skipped"
)

// Finding is one diagnostic produced while reading a bundle.
type Finding struct {
	Path     string   `json:"path,omitempty"`
	Code     string   `json:"code"`
	Field    string   `json:"field,omitempty"`
	Message  string   `json:"message"`
	Severity Severity `json:"severity"`
}

// Timestamp keeps the source spelling and the parsed UTC instant. A present
// but invalid timestamp keeps Present true and Valid false so callers never
// mistake a malformed deadline for an absent one.
type Timestamp struct {
	Time    time.Time
	Raw     string
	Present bool
	Valid   bool
}

// Reference is one resolved link or path field. A local reference has Path
// relative to the bundle root with slashes; an external URI or a path that
// escapes the bundle root has External true. Escape is also true when the
// reference attempted to leave the bundle root.
type Reference struct {
	Raw       string
	Fragment  string
	Path      string
	ConceptID string
	External  bool
	Escape    bool
	Exists    bool
	Broken    bool
}

// Bundle is a parsed OKF bundle. Concepts, Assets, Indexes, and Logs are
// sorted by bundle-relative path.
type Bundle struct {
	Metadata BundleMetadata
	Concepts []Concept
	Assets   []string
	Indexes  []string
	Logs     []string
	Findings []Finding
}

// BundleMetadata comes from the frontmatter of the bundle-root index.md.
type BundleMetadata struct {
	Extra       map[string]any
	OKFVersion  string
	Title       string
	Description string
	License     string
}

// Concept is one OKF concept document.
type Concept struct {
	Generated   *Generated
	UsageWindow *UsageWindow
	Executor    *Executor
	Attester    *Attester
	// Frontmatter is the full decoded YAML mapping and keeps unknown keys at
	// every nesting level. Extra is the subset of unknown top-level keys.
	Frontmatter     map[string]any
	Extra           map[string]any
	ResourceRef     Reference
	SupersededByRef Reference
	ComputationRef  Reference
	StaleAfter      Timestamp
	ID              string
	Path            string
	Type            string
	Title           string
	Description     string
	Resource        string
	Status          string
	SupersededBy    string
	Runtime         string
	Computation     string
	Body            string
	Tags            []string
	Verified        []Verification
	Sources         []Source
	Parameters      []Parameter
	Footnotes       []Footnote
	FootnoteRefs    []FootnoteRef
	Links           []Link
	StatusSet       bool
}

// Generated records how the current concept content was made.
type Generated struct {
	By string
	At Timestamp
}

// Verification is one verified event. Both By and At are required by OKF.
type Verification struct {
	By string
	At Timestamp
}

// Source is one entry in the sources family.
type Source struct {
	UsageCount   *int
	UsageWindow  *UsageWindow
	ID           string
	Resource     string
	Title        string
	Author       string
	ResourceRef  Reference
	LastModified Timestamp
}

// UsageWindow bounds usage_count values.
type UsageWindow struct {
	From Timestamp
	To   Timestamp
}

// Parameter is one declared parameter of an Attested Computation.
type Parameter struct {
	Name     string
	Type     string
	Required bool
}

// Executor describes how to run an Attested Computation.
type Executor struct {
	Resource    string
	ResourceRef Reference
	Receipt     []string
}

// Attester names the deterministic checker of a receipt.
type Attester struct {
	Resource    string
	ResourceRef Reference
}

// Footnote is a Markdown footnote definition.
type Footnote struct {
	Label string
	Text  string
	Line  int
}

// FootnoteRef is one use of a [^label] footnote reference.
type FootnoteRef struct {
	Label string
	Line  int
}

// Link is one Markdown link from a concept. Reference holds the target.
type Link struct {
	Text string
	Reference
	Line int
}

// Concept returns the concept with the given id, for example
// "metrics/revenue".
func (b *Bundle) Concept(id string) (*Concept, bool) {
	for i := range b.Concepts {
		if b.Concepts[i].ID == id {
			return &b.Concepts[i], true
		}
	}
	return nil, false
}

// HasErrors reports whether any finding has SeverityError.
func (b *Bundle) HasErrors() bool {
	for _, f := range b.Findings {
		if f.Severity == SeverityError {
			return true
		}
	}
	return false
}

// Live reports whether an importer should treat the concept as current
// knowledge. The default status is stable; draft, deprecated, and unknown
// values are not live.
func (c *Concept) Live() bool {
	switch c.Status {
	case "", "stable":
		return true
	default:
		return false
	}
}

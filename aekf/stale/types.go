package stale

import "time"

// Label is a computed freshness class. It is not a C.status value.
type Label string

const (
	// Fresh means the record is not a stale hit after propagation and
	// reverifies.
	Fresh Label = "fresh"
	// Stale means a direct path hit or a propagated dependency of one.
	Stale Label = "stale"
	// Reverified means a previously stale record was cleared by a fresh
	// reverifies edge and has no remaining stale support.
	Reverified Label = "reverified"
)

// ChangedPath is one filesystem path whose live content no longer matches the
// baseline used for a subject (git pin..compare, fingerprint digest, or both).
type ChangedPath struct {
	Subject string `json:"subject"`
	Path    string `json:"path"`
	Reason  string `json:"reason"` // git, fingerprint, or both
}

// Report is the engine output for one document.
type Report struct {
	Mode       string           `json:"mode,omitempty"` // git+fingerprint, git pin only, fingerprint only
	Labels     map[string]Label `json:"labels"`
	Changed    []ChangedPath    `json:"changed_paths"`
	DirectHits []string         `json:"direct_hits"`
	Propagated []string         `json:"propagated"`
	Expired    []string         `json:"expired"`
	Reverified []string         `json:"reverified,omitempty"`
}

// Config controls where subjects are resolved and which git revision to
// compare against.
type Config struct {
	// Now is the UTC clock sample used to evaluate stale_after deadlines.
	// Zero means the current time; one evaluation uses one sample.
	Now time.Time
	// SubjectDirs maps @subject id to a local directory. It overrides URI
	// resolution for that subject.
	SubjectDirs map[string]string
	// WorkDir is the default directory for relative subject URIs and
	// fingerprint reads. Empty means the process working directory.
	WorkDir string
	// CompareRev is the git revision compared to the subject's version.
	// Empty means HEAD.
	CompareRev string
	// PinOnly reproduces pure git-pin semantics for subjects whose directory
	// is a git working tree: only the git detector runs and the fingerprint
	// detector is skipped. Subjects outside a git working tree still use
	// fingerprints, because no git pin exists there.
	PinOnly bool
}

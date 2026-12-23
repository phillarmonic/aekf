package aekf

import (
	"fmt"
	"io"
	"sort"
)

// DefaultTerseTokenThreshold is the approximate token count above which a prose
// record earns an advisory "terse" hint. The estimate is dependency-free
// (HeuristicCounter, roughly bytes/4); it errs toward under-counting dense text,
// so a record that trips it is verbose under any real tokenizer. Set to 0 to
// disable the hint via TerseTokenThreshold.
var TerseTokenThreshold = DefaultTerseTokenThreshold

// DefaultTerseTokenThreshold is the built-in threshold for the terse hint.
const DefaultTerseTokenThreshold = 50

// terseHintTypes are the prose-bearing record types the terse-style guideline
// targets. Summaries (S) and decisions (D) are excluded because they are
// expected to run long, and structural records (A, R, X) are naturally short.
var terseHintTypes = map[string]bool{
	"O": true, "C": true, "H": true, "Q": true, "N": true,
}

// LintOption configures Lint / Validate. See WithDocuments.
type LintOption func(*lintOptions)

type lintOptions struct {
	extraKnown map[string]bool
}

// WithDocuments adds sibling document record ids to the resolvable set.
// Those documents are not validated by this call; they only resolve refs.
func WithDocuments(docs ...*Document) LintOption {
	return func(o *lintOptions) {
		if o.extraKnown == nil {
			o.extraKnown = map[string]bool{}
		}
		for _, d := range docs {
			if d == nil {
				continue
			}
			for _, rec := range d.Records {
				if id := rec.ID(); id != "" {
					o.extraKnown[id] = true
				}
			}
		}
	}
}

func applyLintOptions(opts []LintOption) lintOptions {
	var o lintOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	return o
}

// Lint parses and validates an AEKF source in one call, returning all issues
// sorted by line. It is the primary entry point for the CLI and for embedders
// that only need a pass/fail plus diagnostics.
func Lint(r io.Reader, opts ...LintOption) (*Document, []Issue, error) {
	doc, issues, err := Parse(r)
	if err != nil {
		return doc, issues, err
	}
	issues = append(issues, doc.Validate(opts...)...)
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Line != issues[j].Line {
			return issues[i].Line < issues[j].Line
		}
		return issues[i].Sev < issues[j].Sev
	})
	return doc, issues, nil
}

// HasErrors reports whether any issue has error severity.
func HasErrors(issues []Issue) bool {
	for _, is := range issues {
		if is.Sev == SevError {
			return true
		}
	}
	return false
}

// Validate runs semantic checks over an already parsed document.
func (doc *Document) Validate(opts ...LintOption) []Issue {
	var issues []Issue
	add := func(line int, sev Severity, code, msg string) {
		issues = append(issues, Issue{Line: line, Sev: sev, Code: code, Msg: msg})
	}

	issues = append(issues, doc.checkHeader()...)

	issues = append(issues, doc.validateDirectives()...)

	// Collect identifiers for uniqueness and reference resolution.
	ids := map[string]int{}
	localFirst := map[string]string{} // local part -> first raw id that used it
	for _, r := range doc.Records {
		id := r.ID()
		if id == "" {
			continue
		}
		if prev, dup := ids[id]; dup {
			add(r.Line, SevError, "dup-id", fmt.Sprintf("duplicate id %q (first at line %d)", id, prev))
		} else {
			ids[id] = r.Line
		}
		parsed, ok := ParseRecordID(id)
		if !ok {
			add(r.Line, SevError, "id", fmt.Sprintf("invalid identifier %q", id))
			continue
		}
		if parsed.Namespaced() {
			if _, declared := doc.Defs["agent:"+parsed.Agent]; !declared {
				add(r.Line, SevError, "id", fmt.Sprintf("namespaced id %q uses undeclared agent %q", id, parsed.Agent))
			}
		}
		if first, seen := localFirst[parsed.Local]; seen && first != id {
			prev, prevOK := ParseRecordID(first)
			if prevOK && prev.Namespaced() != parsed.Namespaced() {
				add(r.Line, SevError, "id", fmt.Sprintf("id %q collides with %q (bare and namespaced forms of the same local part)", id, first))
			}
		} else if !seen {
			localFirst[parsed.Local] = id
		}
	}

	// Collect declared subjects (multi-subject explorations attribute records
	// with a subject= tag). Duplicate subject ids are an error.
	subjects := map[string]int{} // id -> declaration line
	for _, d := range doc.Directives {
		if d.Name != "subject" || len(d.Args) < 1 || d.Args[0] == "" {
			continue
		}
		if prev, dup := subjects[d.Args[0]]; dup {
			add(d.Line, SevError, "subject", fmt.Sprintf("duplicate subject id %q (first at line %d)", d.Args[0], prev))
			continue
		}
		subjects[d.Args[0]] = d.Line
	}

	journalAgent, snapshot, memIssues := doc.checkMemoryDirectives()
	issues = append(issues, memIssues...)

	// @retired declares ids a compacted snapshot collapsed. They join the
	// resolvable set so a retained relation citing one is not dangling.
	retired, retiredIssues := doc.checkRetired(snapshot, ids)
	issues = append(issues, retiredIssues...)

	if journalAgent != "" {
		for _, r := range doc.Records {
			id := r.ID()
			if id == "" {
				continue
			}
			parsed, ok := ParseRecordID(id)
			if !ok {
				continue
			}
			if !parsed.Namespaced() || parsed.Agent != journalAgent {
				add(r.Line, SevError, "journal", fmt.Sprintf("journal @journal|%s requires namespaced id %s.local, got %q", journalAgent, journalAgent, id))
			}
		}
	}

	topics, topicsDeclared := doc.declaredTopics()
	known := knownIdentifiers(doc, ids)
	for id := range retired {
		known[id] = true
	}
	for id := range applyLintOptions(opts).extraKnown {
		known[id] = true
	}
	ctx := &lintCtx{
		known:          known,
		topics:         topics,
		topicsDeclared: topicsDeclared,
		subjects:       subjects,
		journalAgent:   journalAgent,
		snapshot:       snapshot,
	}

	for _, r := range doc.Records {
		issues = append(issues, doc.validateRecord(r, ctx)...)
	}
	issues = append(issues, doc.checkFingerprintCoverage(ctx)...)
	return issues
}

// lintCtx bundles the document-wide state that per-record validation needs:
// resolvable identifiers, the declared topic vocabulary, and the declared
// subject set for multi-subject attribution.
type lintCtx struct {
	known          map[string]bool
	topics         map[string]bool
	subjects       map[string]int
	journalAgent   string
	topicsDeclared bool
	snapshot       bool
}

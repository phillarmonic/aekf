package aekf

import (
	"fmt"
	"strings"
)

func isVerifiesRecord(doc *Document, r Record) bool {
	if doc == nil || r.Type != "R" {
		return false
	}
	proj, err := doc.ProjectRecord(r)
	if err != nil {
		return false
	}
	return proj.Fields["type"] == "verifies"
}

// validateVerification checks the structure of a verifies relation: one bare
// declared actor source, one whole existing O/H/C/D target, and exactly one
// valid trailing at timestamp. A journal may cite a cross-agent target that
// resolves after merge, mirroring ordinary cross-agent references. A
// self-check by the record's author is recorded but warns because it gives no
// tier.
func (doc *Document) validateVerification(r Record, ctx *lintCtx) []Issue {
	var issues []Issue
	add := func(sev Severity, code, msg string) {
		issues = append(issues, Issue{Line: r.Line, Sev: sev, Code: code, Msg: msg})
	}
	proj, err := doc.ProjectRecord(r)
	if err != nil {
		return nil
	}
	srcRaw := proj.Fields["source"]
	src := strings.TrimSpace(srcRaw)
	tgtRaw := proj.Fields["target"]
	tgt := strings.TrimSpace(tgtRaw)
	byID := doc.recordsByID()

	sourceOK := false
	if parsed, ok := ParseRecordID(src); !ok || parsed.Namespaced() {
		add(SevError, "verification", fmt.Sprintf("verifies source %q must be one bare declared actor id", srcRaw))
	} else if _, declared := doc.declaredActor(src); !declared {
		add(SevError, "verification", fmt.Sprintf("verifies source %q is not a declared actor", src))
	} else if _, usable := doc.actorKind(src); !usable {
		add(SevError, "verification", fmt.Sprintf("verifies source %q has an empty identity after its reserved prefix", src))
	} else {
		sourceOK = true
	}

	parsedTarget, targetParseOK := ParseRecordID(tgt)
	target, targetExists := byID[tgt]
	targetOK := false
	switch {
	case !targetParseOK:
		add(SevError, "verification", fmt.Sprintf("verifies target %q must be one whole record id", tgtRaw))
	case !targetExists:
		// A journal's cross-agent cite resolves only after merge, like any
		// other cross-agent reference in a journal.
		if ctx.journalAgent != "" && parsedTarget.Namespaced() && parsedTarget.Agent != ctx.journalAgent {
			// Pending merge; the ordinary reference rule reports info.
		} else {
			add(SevError, "verification", fmt.Sprintf("verifies target %q does not exist", tgt))
		}
	case !trustTargetType(target.Type):
		add(SevError, "verification", fmt.Sprintf("verifies target %q must be an O, H, C, or D record", tgt))
	default:
		targetOK = true
	}

	ats := trailingAts(doc, r)
	switch {
	case len(ats) == 0:
		add(SevError, "timestamp", "verifies relation requires an at timestamp")
	case len(ats) > 1:
		add(SevError, "timestamp", "verifies relation requires exactly one at timestamp")
	}

	if sourceOK && targetOK {
		authorID, authorValue, ok := doc.authorOfTarget(target, byID)
		if ok {
			verifierValue := doc.Defs["agent:"+src]
			if sameActor(src, verifierValue, authorID, authorValue) {
				add(SevWarning, "verification", fmt.Sprintf("verifies by %q is a self-check of its own author %q; it gives no trust tier", src, authorID))
			}
		}
	}
	return issues
}

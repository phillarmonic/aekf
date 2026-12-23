package aekf

import "strings"

// evidenceFieldIndex is the position of the evidence field within an O record's
// Fields slice (id, exploration, action, evidence, text). Inherited-location
// expansion and the promotion hints both key off this field.
const evidenceFieldIndex = 3

// Observation evidence often restates a path that its action already named in
// the action's target field. When an observation cites the same location it
// just acted on, the path is redundant. An observation may instead give a bare
// canonical fragment as its evidence, and the parser fills in the path from the
// referenced action's target.
//
// For example, given `A|a5|e1|inspect|src1|apps/server/src/bin.ts|done` (or its
// terse form `¤a5|inspect|apps/server/src/bin.ts`), the observation
//
//	O|o6|e1|a5|#L1-L15|text
//
// expands to evidence `loc:apps/server/src/bin.ts#L1-L15`. A bare fragment is
// otherwise meaningless, so the form is unambiguous: evidence beginning with `#`
// always means "inherit the action's target path".

// expandInheritedLocations rewrites every observation whose evidence is a bare
// canonical fragment into a full loc: reference, taking the path from the target
// of the action the observation cites. It must run after expandTerseActions so
// that terse actions already carry a resolved target. The terse Raw is
// preserved, so token accounting reflects the compact source. When the action
// has no resolvable target the evidence is left bare and a validator flags it.
func (doc *Document) expandInheritedLocations() {
	target := map[string]string{}
	for _, r := range doc.Records {
		if r.Type == "A" && len(r.Fields) >= 5 {
			target[r.ID()] = r.Fields[4]
		}
	}
	for i := range doc.Records {
		r := &doc.Records[i]
		if r.Type != "O" || len(r.Fields) < 4 {
			continue
		}
		ev := r.Fields[evidenceFieldIndex]
		if !strings.HasPrefix(ev, "#") {
			continue
		}
		tgt := target[r.Fields[2]]
		if tgt == "" {
			continue
		}
		r.Fields[evidenceFieldIndex] = "loc:" + tgt + ev
	}
}

// hasInheritedLocation reports whether an observation's source line used the
// bare-fragment evidence form. Because expansion preserves Raw, the origin stays
// detectable after the evidence has been rewritten to a full loc: reference.
func hasInheritedLocation(r Record) bool {
	if r.Type != "O" {
		return false
	}
	fields, err := splitFields(r.Raw)
	if err != nil || len(fields) < 5 {
		return false
	}
	return strings.HasPrefix(fields[4], "#")
}

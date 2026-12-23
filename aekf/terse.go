package aekf

import "strings"

// TerseActionSigil marks a compact action record. A line of the form
//
//	¤<id>|<verb>|<target>
//
// (the target is optional, and an optional fourth field overrides the status)
// expands to a canonical A record. It exists because action records in a real
// exploration log are highly repetitive: the exploration, source, and status
// fields are near constant while only the id, verb, and target vary. Recording
// the constant fields once per action wastes tokens, so the terse form omits
// them and the parser fills them in.
//
// The sigil is U+00A4 CURRENCY SIGN, chosen because it is a single token under
// common byte-pair encodings and effectively never begins an exploration line,
// so it cannot collide with a path, an identifier, or ordinary prose.
const TerseActionSigil = "¤"

// defaultSourceDefKey is the optional directive key that names the source id a
// terse action inherits: `@def|default|source|<id>`.
const defaultSourceDefKey = "default:source"

// defaultSource resolves the source id used to fill terse action records. An
// explicit `@def|default|source|<id>` wins; otherwise the sole declared source
// is used when exactly one `@def|source|...` exists; otherwise the source is
// left empty and the writer must use the full A form.
func (doc *Document) defaultSource() string {
	if v, ok := doc.Defs[defaultSourceDefKey]; ok && v != "" {
		return v
	}
	var found string
	n := 0
	for k := range doc.Defs {
		if strings.HasPrefix(k, "source:") {
			n++
			found = strings.TrimPrefix(k, "source:")
		}
	}
	if n == 1 {
		return found
	}
	return ""
}

// splitTerseFields turns the raw fields of a ¤ line into the ordered terse
// fields [id, verb, target, status]. The id is the text glued to the sigil in
// the first token; the remaining tokens follow positionally.
func splitTerseFields(fields []string) []string {
	if len(fields) == 0 {
		return nil
	}
	id := strings.TrimPrefix(fields[0], TerseActionSigil)
	out := make([]string, 0, len(fields))
	out = append(out, id)
	out = append(out, fields[1:]...)
	return out
}

// expandTerseActions rewrites every ¤ record into a canonical A record in place,
// preserving the terse Raw text so token accounting reflects the compact source.
// The exploration is taken from the nearest preceding E record, the source from
// the document default source, and the status from the optional fourth terse
// field or `done`.
func (doc *Document) expandTerseActions() {
	src := doc.defaultSource()
	lastE := ""
	for i := range doc.Records {
		r := &doc.Records[i]
		if r.Type == "E" {
			lastE = r.ID()
			continue
		}
		if r.Type != TerseActionSigil {
			continue
		}
		var id, verb, target string
		status := "done"
		f := r.Fields
		if len(f) > 0 {
			id = f[0]
		}
		if len(f) > 1 {
			verb = f[1]
		}
		if len(f) > 2 {
			target = f[2]
		}
		if len(f) > 3 && f[3] != "" {
			status = f[3]
		}
		r.Type = "A"
		r.Fields = []string{id, lastE, verb, src, target, status}
	}
}

// isTerseActionRecord reports whether a record's source line was written in the
// terse action form. Because expansion preserves Raw, the origin stays
// detectable after a ¤ record has been rewritten to an A record.
func isTerseActionRecord(r Record) bool {
	return strings.HasPrefix(strings.TrimSpace(r.Raw), TerseActionSigil)
}

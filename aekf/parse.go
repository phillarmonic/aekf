package aekf

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

// splitFields splits a raw AEKF line on unescaped `|`. The returned fields
// still contain their escape sequences; call decode to obtain literal text.
// An error is returned for a dangling or undefined escape.
func splitFields(s string) ([]string, error) {
	var fields []string
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' {
			if i+1 >= len(s) {
				return nil, errors.New("dangling backslash at end of line")
			}
			n := s[i+1]
			if n != '|' && n != '\\' && n != 'n' {
				return nil, fmt.Errorf("invalid escape \\%c", n)
			}
			b.WriteByte('\\')
			b.WriteByte(n)
			i++
			continue
		}
		if c == '|' {
			fields = append(fields, b.String())
			b.Reset()
			continue
		}
		b.WriteByte(c)
	}
	fields = append(fields, b.String())
	return fields, nil
}

// decode resolves the three defined escape sequences to their literal bytes.
func decode(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case '|':
				b.WriteByte('|')
				i++
				continue
			case '\\':
				b.WriteByte('\\')
				i++
				continue
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func decodeAll(raw []string) []string {
	out := make([]string, len(raw))
	for i, f := range raw {
		out[i] = decode(f)
	}
	return out
}

// trailingTag is one optional field after a record's required schema fields:
// either a bare ISO-8601 timestamp (reported with key "at") or a key=value
// tag. Slice order follows the source, and repeated keys are preserved, so a
// record may carry several `topic` tags; the projected metadata map collapses
// repeats.
type trailingTag struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// splitTrailingTags parses a record's optional trailing fields into ordered
// tags. A bare field is the `at` shorthand; a field containing `=` splits at
// the first `=` into key and value. Order and repeated keys are preserved.
func splitTrailingTags(fields []string) []trailingTag {
	tags := make([]trailingTag, 0, len(fields))
	for _, field := range fields {
		key, value := "at", field
		if before, after, ok := strings.Cut(field, "="); ok {
			key, value = before, after
		}
		tags = append(tags, trailingTag{Key: key, Value: value})
	}
	return tags
}

// trailingTagList returns a record's trailing fields parsed into ordered tags,
// using the document's effective schema to locate them. It returns nil when the
// record has no trailing fields.
func (doc *Document) trailingTagList(r Record) []trailingTag {
	schema, ok := doc.schemaFor(r.Type)
	if !ok || len(r.Fields) <= len(schema) {
		return nil
	}
	return splitTrailingTags(r.Fields[len(schema):])
}

// Topics returns every `topic` trailing-tag value on a record in source order.
// Unlike the projected metadata map it keeps repeated topics, so a record that
// belongs to several topics yields all of them.
func (doc *Document) Topics(r Record) []string {
	var topics []string
	for _, tag := range doc.trailingTagList(r) {
		if tag.Key == "topic" {
			topics = append(topics, tag.Value)
		}
	}
	return topics
}

// Parse reads an AEKF source and returns the parsed document together with any
// syntax-level issues (bad escapes, malformed directives). Semantic validation
// is performed separately by Lint. Parse only returns a non-nil error when the
// underlying reader fails.
func Parse(r io.Reader) (*Document, []Issue, error) {
	doc := &Document{
		Schemas: map[string][]string{},
		Defs:    map[string]string{},
	}
	var issues []Issue

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	line := 0
	for sc.Scan() {
		line++
		raw := sc.Text()
		raw = strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		rawFields, err := splitFields(raw)
		if err != nil {
			issues = append(issues, Issue{Line: line, Sev: SevError, Code: "escape", Msg: err.Error()})
			continue
		}

		if strings.HasPrefix(raw, "@") {
			d := parseDirective(line, raw, rawFields)
			doc.Directives = append(doc.Directives, d)
			applyDirective(doc, d)
			continue
		}

		fields := decodeAll(rawFields)
		if strings.HasPrefix(fields[0], TerseActionSigil) {
			rec := Record{
				Line:   line,
				Type:   TerseActionSigil,
				Fields: splitTerseFields(fields),
				Raw:    raw,
			}
			doc.Records = append(doc.Records, rec)
			continue
		}
		rec := Record{
			Line:   line,
			Type:   fields[0],
			Fields: fields[1:],
			Raw:    raw,
		}
		doc.Records = append(doc.Records, rec)
	}
	if err := sc.Err(); err != nil {
		return doc, issues, err
	}
	doc.expandTerseActions()
	doc.expandInheritedLocations()
	return doc, issues, nil
}

func parseDirective(line int, raw string, rawFields []string) Directive {
	name := strings.TrimPrefix(rawFields[0], "@")
	args := decodeAll(rawFields[1:])
	return Directive{Line: line, Name: name, Args: args, Raw: raw}
}

func applyDirective(doc *Document, d Directive) {
	switch d.Name {
	case "aekf":
		// @aekf|VERSION — the first meaningful line. Recorded so callers can
		// branch on the format version; Lint validates the value.
		if len(d.Args) >= 1 {
			doc.FormatVersion = d.Args[0]
		}
	case "schema":
		// @schema|TYPE|field1|field2|...
		if len(d.Args) >= 1 {
			t := d.Args[0]
			doc.Schemas[t] = append([]string{}, d.Args[1:]...)
		}
	case "fingerprint":
		// @fingerprint|subject_id|path|sha256 — store whatever arguments are
		// present so Validate can check arity and digest shape.
		fp := Fingerprint{Line: d.Line, Raw: d.Raw}
		if len(d.Args) > 0 {
			fp.SubjectID = d.Args[0]
		}
		if len(d.Args) > 1 {
			fp.Path = d.Args[1]
		}
		if len(d.Args) > 2 {
			fp.SHA256 = d.Args[2]
		}
		doc.Fingerprints = append(doc.Fingerprints, fp)
	case "fingerprints":
		// @fingerprints|subject_id|path=sha256,... expands to Fingerprint
		// entries that share this directive's line and raw text.
		subj := ""
		if len(d.Args) > 0 {
			subj = d.Args[0]
		}
		list := ""
		if len(d.Args) > 1 {
			list = d.Args[1]
		}
		if strings.TrimSpace(list) == "" {
			doc.Fingerprints = append(doc.Fingerprints, Fingerprint{Line: d.Line, Raw: d.Raw, SubjectID: subj})
			return
		}
		for _, ent := range splitComma(list) {
			fp := Fingerprint{Line: d.Line, Raw: d.Raw, SubjectID: subj}
			path, digest, ok := strings.Cut(ent, "=")
			if ok {
				fp.Path = path
				fp.SHA256 = digest
			} else {
				fp.Path = ent
			}
			doc.Fingerprints = append(doc.Fingerprints, fp)
		}
	case "retired":
		// @retired|id,id,... — ids whose bodies a compacted snapshot dropped so
		// a retained relation can still cite them. Shape, placement, and
		// retained-set disjointness are validated by Lint.
		if len(d.Args) >= 1 {
			doc.Retired = append(doc.Retired, splitComma(d.Args[0])...)
		}
	case "def":
		// @def|topics|name1,name2,... is a batch shorthand that declares several
		// topics at once with no description, so a controlled vocabulary need not
		// spend one directive line per topic.
		if len(d.Args) >= 2 && d.Args[0] == "topics" {
			for name := range strings.SplitSeq(d.Args[1], ",") {
				if name = strings.TrimSpace(name); name != "" {
					doc.Defs["topic:"+name] = ""
				}
			}
			return
		}
		// @def|namespace|id|value
		if len(d.Args) >= 3 {
			key := d.Args[0] + ":" + d.Args[1]
			doc.Defs[key] = d.Args[2]
		}
	}
}

// schemaFor returns the effective field schema for a record type: a declared
// @schema overrides the canonical one. The second result reports whether any
// schema is known for the type.
func (doc *Document) schemaFor(t string) ([]string, bool) {
	if s, ok := doc.Schemas[t]; ok {
		return s, true
	}
	if s, ok := canonicalSchemas[t]; ok {
		return s, true
	}
	return nil, false
}

// isLocalID reports whether s matches Section 3: [A-Za-z][A-Za-z0-9]*. A local
// part MUST NOT contain '.'; the namespaced form uses exactly one separator.
func isLocalID(s string) bool {
	if s == "" {
		return false
	}
	c := s[0]
	if c < 'A' || c > 'z' || (c > 'Z' && c < 'a') {
		return false
	}
	for i := 1; i < len(s); i++ {
		c = s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		default:
			return false
		}
	}
	return true
}

// ParseRecordID parses a bare local identifier or a namespaced agent.local
// identifier. It returns false when the string does not match Section 3.
func ParseRecordID(s string) (RecordID, bool) {
	if s == "" {
		return RecordID{}, false
	}
	before, after, ok := strings.Cut(s, ".")
	if !ok {
		if !isLocalID(s) {
			return RecordID{}, false
		}
		return RecordID{Raw: s, Local: s}, true
	}
	if strings.IndexByte(after, '.') >= 0 {
		return RecordID{}, false
	}
	agent, local := before, after
	if !isLocalID(agent) || !isLocalID(local) {
		return RecordID{}, false
	}
	return RecordID{Raw: s, Agent: agent, Local: local}, true
}

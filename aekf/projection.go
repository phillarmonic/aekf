package aekf

import (
	"fmt"
	"strconv"
)

// RecordProjection is a schema-aware view of a parsed Record. Fields contains
// the record's required fields keyed by schema name. Metadata contains optional
// trailing fields: a bare timestamp is stored under "at", and key=value fields
// are stored under their key.
//
// Projection does not replace Record or perform semantic validation. Call Lint
// when validation is required. If a metadata key occurs more than once, the
// last value wins while Record.Fields continues to preserve the source exactly.
// Topics, Rationale, and Tokens surface the multi-valued and typed trailing
// tags directly: Topics keeps every `topic` tag in source order, Rationale
// holds a `rationale` tag, and Tokens holds a parsed non-negative `tokens` tag
// (0 when absent or malformed).
type RecordProjection struct {
	Fields    map[string]string `json:"fields"`
	Metadata  map[string]string `json:"metadata,omitempty"`
	Rationale string            `json:"rationale,omitempty"`
	Type      string            `json:"type"`
	Raw       string            `json:"raw"`
	Topics    []string          `json:"topics,omitempty"`
	Tokens    int               `json:"tokens,omitempty"`
	Line      int               `json:"line"`
}

// CanonicalSchema returns the canonical AEKF/1 field names for a record type.
// The returned slice is a copy and may be modified by the caller.
func CanonicalSchema(recordType string) ([]string, bool) {
	schema, ok := canonicalSchemas[recordType]
	if !ok {
		return nil, false
	}
	return append([]string(nil), schema...), true
}

// ProjectRecord projects a record using the supplied required-field schema.
// It returns an error when the schema is empty or the record has too few
// fields. Additional fields are parsed as trailing metadata; semantic validity
// remains the responsibility of Lint.
func ProjectRecord(record Record, schema []string) (RecordProjection, error) {
	if len(schema) == 0 {
		return RecordProjection{}, fmt.Errorf("cannot project %q record without a schema", record.Type)
	}
	if len(record.Fields) < len(schema) {
		return RecordProjection{}, fmt.Errorf(
			"%s expects at least %d fields, got %d",
			record.Type, len(schema), len(record.Fields),
		)
	}

	projection := RecordProjection{
		Line:   record.Line,
		Type:   record.Type,
		Fields: make(map[string]string, len(schema)),
		Raw:    record.Raw,
	}
	for i, name := range schema {
		projection.Fields[name] = record.Fields[i]
	}

	trailing := record.Fields[len(schema):]
	if len(trailing) > 0 {
		projection.Metadata = make(map[string]string, len(trailing))
	}
	for _, tag := range splitTrailingTags(trailing) {
		projection.Metadata[tag.Key] = tag.Value
		switch tag.Key {
		case "topic":
			projection.Topics = append(projection.Topics, tag.Value)
		case "rationale":
			projection.Rationale = tag.Value
		case "tokens":
			if n, convErr := strconv.Atoi(tag.Value); convErr == nil && n >= 0 {
				projection.Tokens = n
			}
		}
	}

	return projection, nil
}

// ProjectRecord returns a schema-aware projection using the document's
// effective schema. A declared @schema overrides the canonical AEKF/1 schema.
// On a merged snapshot, omitted provenance= is filled in as the record id
// when ImplicitProvenance holds (effective provenance).
func (doc *Document) ProjectRecord(record Record) (RecordProjection, error) {
	schema, ok := doc.schemaFor(record.Type)
	if !ok {
		return RecordProjection{}, fmt.Errorf("no schema known for record type %q", record.Type)
	}
	projection, err := ProjectRecord(record, schema)
	if err != nil {
		return RecordProjection{}, err
	}
	doc.applyImplicitProvenance(record, &projection)
	return projection, nil
}

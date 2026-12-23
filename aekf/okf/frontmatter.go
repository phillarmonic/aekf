package okf

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

var knownFrontmatterKeys = map[string]struct{}{
	"type": {}, "title": {}, "description": {}, "resource": {}, "tags": {},
	"generated": {}, "verified": {}, "sources": {}, "usage_window": {},
	"status": {}, "superseded_by": {}, "stale_after": {},
	"runtime": {}, "parameters": {}, "computation": {}, "executor": {}, "attester": {},
}

var knownMetadataKeys = map[string]struct{}{
	"okf_version": {}, "title": {}, "description": {}, "license": {},
}

type frontmatterParse struct {
	fields   map[string]*yaml.Node
	raw      map[string]any
	findings []Finding
	ok       bool
}

func splitFrontmatter(data []byte) (front, body []byte, has, closed bool) {
	if len(data) == 0 {
		return nil, data, false, false
	}
	firstLine, rest, found := bytes.Cut(data, []byte("\n"))
	first := string(firstLine)
	if !found {
		rest = nil
	}
	first = strings.TrimSuffix(first, "\r")
	if first != "---" {
		return nil, data, false, false
	}
	start := 0
	for start <= len(rest) {
		idx := bytes.IndexByte(rest[start:], '\n')
		var lineBytes []byte
		next := len(rest) + 1
		if idx < 0 {
			lineBytes = rest[start:]
		} else {
			lineBytes = rest[start : start+idx]
			next = start + idx + 1
		}
		line := strings.TrimSuffix(string(lineBytes), "\r")
		if line == "---" {
			var outBody []byte
			if idx >= 0 {
				outBody = rest[next:]
			}
			return rest[:start], outBody, true, true
		}
		if idx < 0 {
			break
		}
		start = next
	}
	return nil, data, true, false
}

func parseFrontmatter(path string, front []byte) frontmatterParse {
	res := frontmatterParse{fields: map[string]*yaml.Node{}, raw: map[string]any{}}
	if len(bytes.TrimSpace(front)) == 0 {
		res.ok = true
		return res
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(front, &doc); err != nil {
		code := CodeFrontmatterInvalid
		msg := err.Error()
		if strings.Contains(msg, "already defined") || strings.Contains(msg, "duplicate") {
			code = CodeFrontmatterDuplicateKey
		}
		res.findings = append(res.findings, Finding{Path: path, Code: code, Message: msg, Severity: SeverityError})
		return res
	}
	if len(doc.Content) == 0 {
		res.ok = true
		return res
	}
	root := resolveAlias(doc.Content[0])
	if root == nil {
		res.ok = true
		return res
	}
	if root.Kind == yaml.ScalarNode && root.Tag == "!!null" {
		res.ok = true
		return res
	}
	if root.Kind != yaml.MappingNode {
		res.findings = append(res.findings, Finding{Path: path, Code: CodeFrontmatterNotMapping, Message: "frontmatter must be a YAML mapping", Severity: SeverityError})
		return res
	}
	if dups := duplicateFindings(path, root, ""); len(dups) > 0 {
		res.findings = append(res.findings, dups...)
		return res
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		k := resolveAlias(root.Content[i])
		if k == nil {
			continue
		}
		res.fields[k.Value] = root.Content[i+1]
		res.raw[k.Value] = nodeToAny(root.Content[i+1])
	}
	res.ok = true
	return res
}

func duplicateFindings(path string, n *yaml.Node, prefix string) []Finding {
	n = resolveAlias(n)
	if n == nil {
		return nil
	}
	var out []Finding
	switch n.Kind {
	case yaml.MappingNode:
		seen := map[string]bool{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := resolveAlias(n.Content[i])
			key := ""
			if k != nil {
				key = k.Value
			}
			field := key
			if prefix != "" {
				field = prefix + "." + key
			}
			if seen[key] {
				out = append(out, Finding{
					Path: path, Code: CodeFrontmatterDuplicateKey, Field: field,
					Message: fmt.Sprintf("duplicate key %q", key), Severity: SeverityError,
				})
			}
			seen[key] = true
			out = append(out, duplicateFindings(path, n.Content[i+1], field)...)
		}
	case yaml.SequenceNode:
		for i, item := range n.Content {
			child := strconv.Itoa(i)
			if prefix != "" {
				child = prefix + "[" + strconv.Itoa(i) + "]"
			}
			out = append(out, duplicateFindings(path, item, child)...)
		}
	}
	return out
}

func resolveAlias(n *yaml.Node) *yaml.Node {
	for depth := 0; n != nil && n.Kind == yaml.AliasNode && n.Alias != nil && depth < 100; depth++ {
		n = n.Alias
	}
	return n
}

func nodeToAny(n *yaml.Node) any {
	n = resolveAlias(n)
	if n == nil {
		return nil
	}
	switch n.Kind {
	case yaml.MappingNode:
		out := make(map[string]any, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := resolveAlias(n.Content[i])
			key := ""
			if k != nil {
				key = k.Value
			}
			out[key] = nodeToAny(n.Content[i+1])
		}
		return out
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for _, item := range n.Content {
			out = append(out, nodeToAny(item))
		}
		return out
	case yaml.ScalarNode:
		if n.Tag == "!!null" {
			return nil
		}
		if n.Tag == "!!timestamp" {
			return n.Value
		}
		var v any
		if err := n.Decode(&v); err == nil {
			return v
		}
		return n.Value
	default:
		return nil
	}
}

func nodeMap(n *yaml.Node) (map[string]*yaml.Node, bool) {
	n = resolveAlias(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return nil, false
	}
	out := map[string]*yaml.Node{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := resolveAlias(n.Content[i])
		if k == nil {
			continue
		}
		out[k.Value] = n.Content[i+1]
	}
	return out, true
}

func isAbsent(n *yaml.Node) bool {
	n = resolveAlias(n)
	if n == nil {
		return true
	}
	if n.Kind == yaml.ScalarNode && (n.Tag == "!!null" || n.Value == "") {
		return true
	}
	if n.Kind == yaml.SequenceNode && len(n.Content) == 0 {
		return true
	}
	return false
}

func scalarValue(n *yaml.Node) (string, bool) {
	n = resolveAlias(n)
	if n == nil || n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
		return "", false
	}
	return n.Value, true
}

func listItems(n *yaml.Node) ([]*yaml.Node, bool) {
	n = resolveAlias(n)
	if n == nil || (n.Kind == yaml.ScalarNode && n.Tag == "!!null") {
		return nil, false
	}
	switch n.Kind {
	case yaml.MappingNode:
		return []*yaml.Node{n}, true
	case yaml.SequenceNode:
		return n.Content, true
	default:
		return nil, false
	}
}

// ParseTimestamp parses an OKF timestamp: an RFC 3339 date-time with an
// offset, or a date-only value meaning midnight UTC at the start of that day.
func ParseTimestamp(value string) (time.Time, error) {
	v := strings.TrimSpace(value)
	if v == "" {
		return time.Time{}, errors.New("empty timestamp")
	}
	if len(v) == len("2006-01-02") {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			return t.UTC(), nil
		}
	}
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

func timestampNode(n *yaml.Node) (Timestamp, bool) {
	n = resolveAlias(n)
	if n == nil {
		return Timestamp{}, false
	}
	if n.Kind == yaml.ScalarNode && (n.Tag == "!!null" || n.Value == "") {
		return Timestamp{}, false
	}
	if n.Kind != yaml.ScalarNode {
		return Timestamp{Present: true}, true
	}
	ts := Timestamp{Raw: n.Value, Present: true}
	t, err := ParseTimestamp(n.Value)
	if err == nil {
		ts.Time = t
		ts.Valid = true
		return ts, false
	}
	return ts, true
}

type fieldParser struct {
	findings *[]Finding
	path     string
}

func (p *fieldParser) add(severity Severity, code, field, format string, args ...any) {
	*p.findings = append(*p.findings, Finding{
		Path: p.path, Code: code, Field: field,
		Message: fmt.Sprintf(format, args...), Severity: severity,
	})
}

func (p *fieldParser) warn(code, field, format string, args ...any) {
	p.add(SeverityWarning, code, field, format, args...)
}

func (p *fieldParser) stringField(fields map[string]*yaml.Node, key string) string {
	n := fields[key]
	if isAbsent(n) {
		return ""
	}
	s, ok := scalarValue(n)
	if !ok {
		p.warn(CodeInvalidField, key, "field %s must be a string", key)
		return ""
	}
	return s
}

func (p *fieldParser) timestampField(fields map[string]*yaml.Node, key string) Timestamp {
	ts, bad := timestampNode(fields[key])
	if bad {
		p.warn(CodeInvalidTimestamp, key, "field %s is not a valid RFC 3339 date-time or date: %q", key, ts.Raw)
	}
	return ts
}

func scalarInt(n *yaml.Node) (int, bool) {
	n = resolveAlias(n)
	if n == nil || n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
		return 0, false
	}
	var v int
	if err := n.Decode(&v); err != nil {
		return 0, false
	}
	return v, true
}

func scalarBool(n *yaml.Node) (bool, bool) {
	n = resolveAlias(n)
	if n == nil || n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
		return false, false
	}
	var v bool
	if err := n.Decode(&v); err != nil {
		return false, false
	}
	return v, true
}

func parseConceptDocument(filePath string, data []byte) (Concept, []Finding, bool) {
	c := Concept{
		Path:        filePath,
		ID:          strings.TrimSuffix(filePath, ".md"),
		Status:      "stable",
		Frontmatter: map[string]any{},
		Extra:       map[string]any{},
	}
	var findings []Finding
	front, body, has, closed := splitFrontmatter(data)
	if !has {
		findings = append(findings, Finding{Path: filePath, Code: CodeMissingType, Message: "markdown file has no frontmatter; skipped as a concept", Severity: SeverityWarning})
		return c, findings, false
	}
	if !closed {
		findings = append(findings, Finding{Path: filePath, Code: CodeFrontmatterUnterminated, Message: "frontmatter opening delimiter has no closing delimiter", Severity: SeverityError})
		return c, findings, false
	}
	fm := parseFrontmatter(filePath, front)
	findings = append(findings, fm.findings...)
	if !fm.ok {
		return c, findings, false
	}
	c.Frontmatter = fm.raw
	for key := range fm.raw {
		if _, known := knownFrontmatterKeys[key]; !known {
			c.Extra[key] = fm.raw[key]
		}
	}
	p := &fieldParser{path: filePath, findings: &findings}
	typeVal, ok := scalarValue(fm.fields["type"])
	if !ok || strings.TrimSpace(typeVal) == "" {
		findings = append(findings, Finding{Path: filePath, Code: CodeMissingType, Message: "frontmatter has no non-empty type; skipped as a concept", Severity: SeverityWarning})
		return c, findings, false
	}
	c.Type = strings.TrimSpace(typeVal)
	c.Title = p.stringField(fm.fields, "title")
	c.Description = p.stringField(fm.fields, "description")
	c.Resource = p.stringField(fm.fields, "resource")
	c.SupersededBy = p.stringField(fm.fields, "superseded_by")
	c.Runtime = p.stringField(fm.fields, "runtime")
	c.Computation = p.stringField(fm.fields, "computation")
	if status := p.stringField(fm.fields, "status"); status != "" {
		c.Status = status
		c.StatusSet = true
	}
	c.StaleAfter = p.timestampField(fm.fields, "stale_after")

	parseTags(fm.fields["tags"], &c, p)
	parseGenerated(fm.fields["generated"], &c, p)
	parseVerified(fm.fields["verified"], &c, p)
	parseSources(fm.fields["sources"], &c, p)
	c.UsageWindow = parseUsageWindow(fm.fields["usage_window"], "usage_window", p)
	parseParameters(fm.fields["parameters"], &c, p)
	parseExecutor(fm.fields["executor"], &c, p)
	parseAttester(fm.fields["attester"], &c, p)

	c.Body = string(body)
	c.Footnotes, c.FootnoteRefs, c.Links = parseMarkdownBody(c.Body)
	return c, findings, true
}

func parseTags(n *yaml.Node, c *Concept, p *fieldParser) {
	if isAbsent(n) {
		return
	}
	n = resolveAlias(n)
	if n.Kind == yaml.ScalarNode {
		if s, ok := scalarValue(n); ok {
			c.Tags = []string{s}
		} else {
			p.warn(CodeInvalidField, "tags", "tags must be a string or a list of strings")
		}
		return
	}
	items, ok := listItems(n)
	if !ok {
		p.warn(CodeInvalidField, "tags", "tags must be a string or a list of strings")
		return
	}
	for i, item := range items {
		if isAbsent(item) {
			continue
		}
		s, ok := scalarValue(item)
		if !ok {
			p.warn(CodeInvalidField, "tags", "tags[%d] must be a string", i)
			continue
		}
		c.Tags = append(c.Tags, s)
	}
}

func parseGenerated(n *yaml.Node, c *Concept, p *fieldParser) {
	if isAbsent(n) {
		return
	}
	fields, ok := nodeMap(n)
	if !ok {
		p.warn(CodeInvalidField, "generated", "generated must be a mapping")
		return
	}
	by, okBy := scalarValue(fields["by"])
	if !okBy || by == "" {
		p.warn(CodeInvalidField, "generated.by", "generated requires a non-empty by")
		return
	}
	at, bad := timestampNode(fields["at"])
	if bad {
		p.warn(CodeInvalidTimestamp, "generated.at", "generated.at is not a valid RFC 3339 date-time or date: %q", at.Raw)
	}
	c.Generated = &Generated{By: by, At: at}
}

func parseVerified(n *yaml.Node, c *Concept, p *fieldParser) {
	if isAbsent(n) {
		return
	}
	items, ok := listItems(n)
	if !ok {
		p.warn(CodeInvalidField, "verified", "verified must be a mapping or a list of mappings")
		return
	}
	for i, item := range items {
		fields, ok := nodeMap(item)
		if !ok {
			p.warn(CodeInvalidField, "verified", "verified[%d] must be a mapping", i)
			continue
		}
		by, okBy := scalarValue(fields["by"])
		at, bad := timestampNode(fields["at"])
		if !okBy || by == "" || !at.Present || bad || !at.Valid {
			field := "verified"
			code := CodeInvalidField
			if at.Present && (bad || !at.Valid) {
				field = "verified.at"
				code = CodeInvalidTimestamp
			}
			p.warn(code, field, "verified[%d] requires by and a valid at; event ignored", i)
			continue
		}
		c.Verified = append(c.Verified, Verification{By: by, At: at})
	}
}

func parseSources(n *yaml.Node, c *Concept, p *fieldParser) {
	if isAbsent(n) {
		return
	}
	items, ok := listItems(n)
	if !ok {
		p.warn(CodeInvalidField, "sources", "sources must be a mapping or a list of mappings")
		return
	}
	for i, item := range items {
		fields, ok := nodeMap(item)
		if !ok {
			p.warn(CodeInvalidField, "sources", "sources[%d] must be a mapping", i)
			continue
		}
		resource, okRes := scalarValue(fields["resource"])
		if !okRes || resource == "" {
			p.warn(CodeInvalidField, fmt.Sprintf("sources[%d].resource", i), "sources[%d] requires a non-empty resource; entry ignored", i)
			continue
		}
		src := Source{Resource: resource}
		src.ID = p.stringField(fields, "id")
		src.Title = p.stringField(fields, "title")
		src.Author = p.stringField(fields, "author")
		last := p.timestampField(fields, "last_modified")
		src.LastModified = last
		if n := fields["usage_count"]; !isAbsent(n) {
			if v, ok := scalarInt(n); ok {
				src.UsageCount = &v
			} else {
				p.warn(CodeInvalidField, fmt.Sprintf("sources[%d].usage_count", i), "sources[%d].usage_count must be an integer", i)
			}
		}
		src.UsageWindow = parseUsageWindow(fields["usage_window"], fmt.Sprintf("sources[%d].usage_window", i), p)
		c.Sources = append(c.Sources, src)
	}
}

func parseUsageWindow(n *yaml.Node, field string, p *fieldParser) *UsageWindow {
	if isAbsent(n) {
		return nil
	}
	fields, ok := nodeMap(n)
	if !ok {
		p.warn(CodeInvalidField, field, "%s must be a mapping", field)
		return nil
	}
	w := &UsageWindow{}
	if from, bad := timestampNode(fields["from"]); from.Present || bad {
		w.From = from
		if bad {
			p.warn(CodeInvalidTimestamp, field+".from", "%s.from is not a valid RFC 3339 date-time or date: %q", field, from.Raw)
		}
	}
	if to, bad := timestampNode(fields["to"]); to.Present || bad {
		w.To = to
		if bad {
			p.warn(CodeInvalidTimestamp, field+".to", "%s.to is not a valid RFC 3339 date-time or date: %q", field, to.Raw)
		}
	}
	return w
}

func parseParameters(n *yaml.Node, c *Concept, p *fieldParser) {
	if isAbsent(n) {
		return
	}
	items, ok := listItems(n)
	if !ok {
		p.warn(CodeInvalidField, "parameters", "parameters must be a mapping or a list of mappings")
		return
	}
	for i, item := range items {
		fields, ok := nodeMap(item)
		if !ok {
			p.warn(CodeInvalidField, "parameters", "parameters[%d] must be a mapping", i)
			continue
		}
		name, okName := scalarValue(fields["name"])
		typ, okType := scalarValue(fields["type"])
		if !okName || name == "" || !okType || typ == "" {
			p.warn(CodeInvalidField, fmt.Sprintf("parameters[%d]", i), "parameters[%d] requires name and type; entry ignored", i)
			continue
		}
		param := Parameter{Name: name, Type: typ}
		if reqNode := fields["required"]; !isAbsent(reqNode) {
			if v, ok := scalarBool(reqNode); ok {
				param.Required = v
			} else {
				p.warn(CodeInvalidField, fmt.Sprintf("parameters[%d].required", i), "parameters[%d].required must be a boolean", i)
			}
		}
		c.Parameters = append(c.Parameters, param)
	}
}

func parseExecutor(n *yaml.Node, c *Concept, p *fieldParser) {
	if isAbsent(n) {
		return
	}
	fields, ok := nodeMap(n)
	if !ok {
		p.warn(CodeInvalidField, "executor", "executor must be a mapping")
		return
	}
	ex := &Executor{Resource: p.stringField(fields, "resource")}
	if rn := fields["receipt"]; !isAbsent(rn) {
		rn = resolveAlias(rn)
		if rn.Kind == yaml.ScalarNode {
			if s, ok := scalarValue(rn); ok {
				ex.Receipt = []string{s}
			}
		} else if items, ok := listItems(rn); ok {
			for i, item := range items {
				if isAbsent(item) {
					continue
				}
				s, ok := scalarValue(item)
				if !ok {
					p.warn(CodeInvalidField, "executor.receipt", "executor.receipt[%d] must be a string", i)
					continue
				}
				ex.Receipt = append(ex.Receipt, s)
			}
		} else {
			p.warn(CodeInvalidField, "executor.receipt", "executor.receipt must be a string or a list of strings")
		}
	}
	c.Executor = ex
}

func parseAttester(n *yaml.Node, c *Concept, p *fieldParser) {
	if isAbsent(n) {
		return
	}
	fields, ok := nodeMap(n)
	if !ok {
		p.warn(CodeInvalidField, "attester", "attester must be a mapping")
		return
	}
	c.Attester = &Attester{Resource: p.stringField(fields, "resource")}
}

func parseBundleMetadata(filePath string, data []byte) (BundleMetadata, []Finding) {
	md := BundleMetadata{Extra: map[string]any{}}
	var findings []Finding
	front, _, has, closed := splitFrontmatter(data)
	if !has {
		return md, findings
	}
	if !closed {
		findings = append(findings, Finding{Path: filePath, Code: CodeFrontmatterUnterminated, Message: "frontmatter opening delimiter has no closing delimiter", Severity: SeverityError})
		return md, findings
	}
	fm := parseFrontmatter(filePath, front)
	findings = append(findings, fm.findings...)
	if !fm.ok {
		return md, findings
	}
	p := &fieldParser{path: filePath, findings: &findings}
	if n := fm.fields["okf_version"]; !isAbsent(n) {
		if v, ok := scalarValue(n); ok {
			md.OKFVersion = v
			if v != Version {
				p.warn(CodeUnknownVersion, "okf_version", "bundle declares OKF version %q; using best-effort parsing", v)
			}
		} else {
			p.warn(CodeInvalidField, "okf_version", "okf_version must be a string")
		}
	}
	md.Title = p.stringField(fm.fields, "title")
	md.Description = p.stringField(fm.fields, "description")
	md.License = p.stringField(fm.fields, "license")
	for key, val := range fm.raw {
		if _, known := knownMetadataKeys[key]; !known {
			md.Extra[key] = val
		}
	}
	return md, findings
}

func finalizeConcept(c *Concept, idx bundleIndex, findings *[]Finding) {
	resolve := func(field, raw string) Reference {
		ref, err := resolveReference(c.Path, raw, idx)
		if err != nil {
			*findings = append(*findings, Finding{Path: c.Path, Code: CodeInvalidReference, Field: field, Message: err.Error(), Severity: SeverityWarning})
		}
		if ref.Escape {
			*findings = append(*findings, Finding{Path: c.Path, Code: CodePathEscape, Field: field, Message: fmt.Sprintf("reference %q leaves the bundle root", raw), Severity: SeverityError})
		}
		return ref
	}
	c.ResourceRef = resolve("resource", c.Resource)
	c.SupersededByRef = resolve("superseded_by", c.SupersededBy)
	c.ComputationRef = resolve("computation", c.Computation)
	if c.Executor != nil {
		c.Executor.ResourceRef = resolve("executor.resource", c.Executor.Resource)
	}
	if c.Attester != nil {
		c.Attester.ResourceRef = resolve("attester.resource", c.Attester.Resource)
	}
	for i := range c.Sources {
		c.Sources[i].ResourceRef = resolve(fmt.Sprintf("sources[%d].resource", i), c.Sources[i].Resource)
	}
	for i := range c.Links {
		raw := c.Links[i].Raw
		ref := resolve(fmt.Sprintf("links[%d]", i), raw)
		c.Links[i].Reference = ref
	}
}

// ParseConcept parses one Markdown document at a bundle-relative path. It
// reports ok false for a file that has no frontmatter or no type, which is
// not a concept under OKF section 3.2. Local references are resolved against
// an empty file index, so callers that need bundle existence checks should
// use Open.
func ParseConcept(filePath string, data []byte) (Concept, []Finding, bool) {
	c, findings, ok := parseConceptDocument(filePath, data)
	if !ok {
		return c, findings, false
	}
	finalizeConcept(&c, bundleIndex{
		files: map[string]struct{}{}, dirs: map[string]struct{}{}, conceptID: map[string]string{},
	}, &findings)
	return c, findings, true
}

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/journal"
)

type appendInput struct {
	Path  string `json:"path" jsonschema:"journal path under the memory root"`
	Agent string `json:"agent" jsonschema:"journal agent id"`
	Line  string `json:"line" jsonschema:"one AEKF data line to append"`
	Label string `json:"label,omitempty" jsonschema:"agent label used when creating a new journal"`
}

type appendOutput struct {
	Path string `json:"path"`
	ID   string `json:"id"`
	Line string `json:"line"`
}

func (m *Memory) memoryAppend(_ context.Context, _ *mcp.CallToolRequest, in appendInput) (*mcp.CallToolResult, appendOutput, error) {
	if strings.TrimSpace(in.Line) == "" {
		return nil, appendOutput{}, errors.New("line is required")
	}
	if strings.TrimSpace(in.Agent) == "" {
		return nil, appendOutput{}, errors.New("agent is required")
	}
	abs, err := m.resolve(in.Path)
	if err != nil {
		return nil, appendOutput{}, err
	}
	rec, ok := parseDataLine(in.Line)
	if !ok {
		return nil, appendOutput{}, errors.New("line is not a single AEKF data record")
	}

	j, err := journal.Open(abs, in.Agent, in.Label)
	if err != nil {
		return nil, appendOutput{}, err
	}
	doc, issues, err := j.Document()
	if err != nil {
		return nil, appendOutput{}, err
	}
	if aekf.HasErrors(issues) {
		return nil, appendOutput{}, fmt.Errorf("journal %s is not a valid AEKF document", in.Path)
	}
	if source, human := humanVerificationSource(doc, rec); human && !m.AllowHumanVerification {
		return nil, appendOutput{}, fmt.Errorf("append refused: verifies edge from human actor %q requires aekf-mcp -allow-human-verification", source)
	}

	id := ""
	if len(rec.Fields) > 0 {
		id = rec.Fields[0]
	}
	if strings.TrimSpace(id) == "" {
		prefix := strings.ToLower(rec.Type)
		if rec.Type == aekf.TerseActionSigil {
			prefix = "a"
		}
		alloc := journal.NewAllocator(in.Agent, doc.Records)
		id = alloc.Next(prefix)
		if len(rec.Fields) == 0 {
			rec.Fields = []string{id}
		} else {
			rec.Fields[0] = id
		}
	}

	candidateLine := encodeRecord(rec)
	// #nosec G304 -- path is confined to the memory root
	existing, err := os.ReadFile(abs)
	if err != nil {
		return nil, appendOutput{}, err
	}
	body := string(existing)
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	_, lintIssues, lintErr := aekf.Lint(strings.NewReader(body + candidateLine + "\n"))
	if lintErr != nil {
		return nil, appendOutput{}, lintErr
	}
	if aekf.HasErrors(lintIssues) {
		return nil, appendOutput{}, fmt.Errorf("append refused: candidate journal fails lint (%s)", formatIssues(lintIssues))
	}

	written, err := j.Append(rec)
	if err != nil {
		return nil, appendOutput{}, err
	}
	// The journal gained a line, so freshness cached for it is stale.
	m.invalidateFreshness(abs)
	return nil, appendOutput{Path: abs, ID: written.ID(), Line: written.Raw}, nil
}

// humanVerificationSource reports the source actor of a verifies candidate
// when that actor is declared with a human: value (or names one directly).
func humanVerificationSource(doc *aekf.Document, rec aekf.Record) (string, bool) {
	if rec.Type != "R" {
		return "", false
	}
	proj, err := doc.ProjectRecord(rec)
	if err != nil || proj.Fields["type"] != "verifies" {
		return "", false
	}
	src := strings.TrimSpace(proj.Fields["source"])
	if src == "" {
		return "", false
	}
	if strings.HasPrefix(src, "human:") {
		return src, true
	}
	if value, ok := doc.Defs["agent:"+src]; ok && strings.HasPrefix(value, "human:") {
		return src, true
	}
	return "", false
}

func encodeRecord(r aekf.Record) string {
	parts := make([]string, 0, 1+len(r.Fields))
	parts = append(parts, escapeField(r.Type))
	for _, f := range r.Fields {
		parts = append(parts, escapeField(f))
	}
	return strings.Join(parts, "|")
}

func escapeField(s string) string {
	if !strings.ContainsAny(s, "\\\n|") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b.WriteString(`\\`)
		case '|':
			b.WriteString(`\|`)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func formatIssues(issues []aekf.Issue) string {
	var parts []string
	for _, is := range issues {
		if is.Sev != aekf.SevError {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s: %s", is.Code, is.Msg))
		if len(parts) >= 5 {
			break
		}
	}
	if len(parts) == 0 {
		return "lint errors"
	}
	return strings.Join(parts, "; ")
}

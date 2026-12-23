package journal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/phillarmonic/aekf/aekf"
)

// File is a single-agent append-only journal on disk.
type File struct {
	alloc *Allocator
	Path  string
	Agent string
	Label string
	mu    sync.Mutex
}

// Open creates path if needed (header @aekf, @journal, @def|agent) or opens an
// existing journal for agent. Other agents must not write this file.
func Open(path, agent, label string) (*File, error) {
	if agent == "" {
		return nil, errors.New("journal agent id must not be empty")
	}
	if label == "" {
		label = agent
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, err
		}
	}

	f := &File{Path: path, Agent: agent, Label: label}
	info, err := os.Stat(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		if writeErr := writeNewHeader(path, agent, label); writeErr != nil {
			return nil, writeErr
		}
		f.alloc = NewAllocator(agent, nil)
		return f, nil
	}
	if info.Size() == 0 {
		if headerErr := writeNewHeader(path, agent, label); headerErr != nil {
			return nil, headerErr
		}
		f.alloc = NewAllocator(agent, nil)
		return f, nil
	}

	doc, issues, err := f.Document()
	if err != nil {
		return nil, err
	}
	if aekf.HasErrors(issues) {
		return nil, fmt.Errorf("journal %s is not a valid AEKF document", path)
	}
	got := journalAgent(doc)
	if got == "" {
		return nil, fmt.Errorf("%s is not a @journal document", path)
	}
	if got != agent {
		return nil, fmt.Errorf("%s is journal %s, not %s", path, got, agent)
	}
	f.alloc = NewAllocator(agent, doc.Records)
	return f, nil
}

func writeNewHeader(path, agent, label string) error {
	body := strings.Join([]string{
		"@aekf|" + aekf.Version,
		encodeDirective("journal", []string{agent}),
		encodeDirective("def", []string{"agent", agent, label}),
		"",
	}, "\n")
	return os.WriteFile(path, []byte(body+"\n"), 0o600)
}

// Document parses the journal from disk.
func (f *File) Document() (*aekf.Document, []aekf.Issue, error) {
	raw, err := os.ReadFile(f.Path)
	if err != nil {
		return nil, nil, err
	}
	return aekf.Parse(strings.NewReader(string(raw)))
}

// Append writes one data record, allocating a namespaced id when Fields[0] is
// empty. Existing lines are never rewritten.
func (f *File) Append(rec aekf.Record) (aekf.Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if rec.Type == "" {
		return rec, errors.New("record type must not be empty")
	}
	if rec.Type[0] == '@' {
		return rec, errors.New("use AppendDirective for @ lines")
	}

	if f.alloc == nil {
		f.alloc = NewAllocator(f.Agent, nil)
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
		id = f.alloc.Next(prefix)
	} else {
		ns, err := namespacedID(f.Agent, id)
		if err != nil {
			return rec, err
		}
		if err := f.alloc.Reserve(ns); err != nil {
			return rec, err
		}
		id = ns
	}
	if len(rec.Fields) == 0 {
		rec.Fields = []string{id}
	} else {
		rec.Fields[0] = id
	}

	if rec.Type == "E" {
		schema, _ := aekf.CanonicalSchema("E")
		if len(rec.Fields) > 1 && rec.Fields[1] == "" {
			rec.Fields[1] = f.Agent
		}
		if len(rec.Fields) == 1 && len(schema) > 1 {
			rec.Fields = append(rec.Fields, f.Agent)
		}
	}

	line := encodeRecord(rec)
	if err := appendLine(f.Path, line); err != nil {
		return rec, err
	}
	rec.Raw = line
	return rec, nil
}

// AppendDirective appends a header line (fingerprint, subject, extra defs).
// @journal and @aekf are rejected so the file stays a single-agent journal.
func (f *File) AppendDirective(d aekf.Directive) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch d.Name {
	case "", "aekf", "journal", "merge", "snapshot":
		return fmt.Errorf("cannot append @%s to a journal (append-only header already set)", d.Name)
	}
	return appendLine(f.Path, encodeDirective(d.Name, d.Args))
}

func appendLine(path, line string) error {
	// #nosec G304 -- appendLine writes only f.Path, which Open set to the agent's own journal file
	fh, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = fh.Close() }()
	_, err = fh.WriteString(line + "\n")
	return err
}

func journalAgent(doc *aekf.Document) string {
	for _, d := range doc.Directives {
		if d.Name == "journal" && len(d.Args) > 0 {
			return d.Args[0]
		}
	}
	return ""
}

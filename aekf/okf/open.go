package okf

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Options controls bundle reading. A zero MaxFileBytes uses
// DefaultMaxFileBytes.
type Options struct {
	MaxFileBytes int64
}

// Open reads an OKF bundle rooted at root. It returns an error only when the
// root cannot be opened or its top directory cannot be read; defects inside
// the bundle are returned as Findings.
func Open(root string) (*Bundle, error) {
	return OpenWithOptions(root, Options{})
}

// OpenWithOptions reads an OKF bundle with limits.
func OpenWithOptions(root string, opts Options) (*Bundle, error) {
	if opts.MaxFileBytes <= 0 {
		opts.MaxFileBytes = DefaultMaxFileBytes
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	osRoot, err := os.OpenRoot(abs)
	if err != nil {
		return nil, err
	}
	defer func() { _ = osRoot.Close() }()

	b := &Bundle{Metadata: BundleMetadata{Extra: map[string]any{}}}
	w := &walker{
		root:      osRoot,
		opts:      opts,
		bundle:    b,
		files:     map[string]struct{}{},
		dirs:      map[string]struct{}{},
		conceptID: map[string]string{},
	}
	w.dirs["."] = struct{}{}
	if err := w.walk(""); err != nil {
		return nil, err
	}
	sort.Slice(b.Concepts, func(i, j int) bool { return b.Concepts[i].Path < b.Concepts[j].Path })
	idx := bundleIndex{files: w.files, dirs: w.dirs, conceptID: w.conceptID}
	for i := range b.Concepts {
		finalizeConcept(&b.Concepts[i], idx, &b.Findings)
	}
	sort.Strings(b.Assets)
	sort.Strings(b.Indexes)
	sort.Strings(b.Logs)
	sort.SliceStable(b.Findings, func(i, j int) bool {
		if b.Findings[i].Path != b.Findings[j].Path {
			return b.Findings[i].Path < b.Findings[j].Path
		}
		if b.Findings[i].Field != b.Findings[j].Field {
			return b.Findings[i].Field < b.Findings[j].Field
		}
		if b.Findings[i].Code != b.Findings[j].Code {
			return b.Findings[i].Code < b.Findings[j].Code
		}
		return b.Findings[i].Message < b.Findings[j].Message
	})
	return b, nil
}

type walker struct {
	root      *os.Root
	bundle    *Bundle
	files     map[string]struct{}
	dirs      map[string]struct{}
	conceptID map[string]string
	opts      Options
}

func (w *walker) addFinding(rel, code, field, message string, severity Severity) {
	w.bundle.Findings = append(w.bundle.Findings, Finding{
		Path: rel, Code: code, Field: field, Message: message, Severity: severity,
	})
}

func (w *walker) walk(relDir string) error {
	openName := relDir
	if openName == "" {
		openName = "."
	}
	f, err := w.root.Open(openName)
	if err != nil {
		if relDir == "" {
			return err
		}
		w.addFinding(relDir, CodeUnreadableFile, "", fmt.Sprintf("cannot open directory: %v", err), SeverityError)
		return nil
	}
	entries, readErr := f.ReadDir(-1)
	_ = f.Close()
	if readErr != nil {
		if relDir == "" {
			return readErr
		}
		w.addFinding(relDir, CodeUnreadableFile, "", fmt.Sprintf("cannot read directory: %v", readErr), SeverityError)
		return nil
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		rel := name
		if relDir != "" {
			rel = path.Join(relDir, name)
		}
		mode := entry.Type()
		if mode&fs.ModeSymlink != 0 {
			w.handleSymlink(rel)
			continue
		}
		if entry.IsDir() {
			w.dirs[rel] = struct{}{}
			if err := w.walk(rel); err != nil {
				return err
			}
			continue
		}
		if !mode.IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			w.addFinding(rel, CodeUnreadableFile, "", fmt.Sprintf("cannot stat file: %v", err), SeverityError)
			continue
		}
		w.handleFile(rel, info.Size())
	}
	return nil
}

func (w *walker) handleSymlink(rel string) {
	target, err := w.root.Readlink(rel)
	if err != nil {
		w.addFinding(rel, CodeUnreadableFile, "", fmt.Sprintf("cannot read symbolic link: %v", err), SeverityError)
		return
	}
	slashTarget := filepath.ToSlash(target)
	if filepath.IsAbs(target) || strings.HasPrefix(slashTarget, "/") {
		w.addFinding(rel, CodePathEscape, "", fmt.Sprintf("symbolic link target %q is absolute", target), SeverityError)
		return
	}
	resolved := path.Clean(path.Join(path.Dir(rel), slashTarget))
	if resolved == ".." || strings.HasPrefix(resolved, "../") || strings.HasPrefix(resolved, "/") {
		w.addFinding(rel, CodePathEscape, "", fmt.Sprintf("symbolic link target %q leaves the bundle root", target), SeverityError)
		return
	}
	info, err := w.root.Stat(rel)
	if err != nil {
		code := CodeUnreadableFile
		lower := strings.ToLower(err.Error())
		if strings.Contains(lower, "escape") || strings.Contains(lower, "outside") {
			code = CodePathEscape
		}
		w.addFinding(rel, code, "", fmt.Sprintf("symbolic link cannot be followed safely: %v", err), SeverityError)
		return
	}
	if info.IsDir() {
		w.addFinding(rel, CodeSymlinkSkipped, "", "symbolic link to a directory is not followed", SeverityWarning)
		return
	}
	if !info.Mode().IsRegular() {
		return
	}
	w.handleFile(rel, info.Size())
}

func (w *walker) handleFile(rel string, size int64) {
	w.files[rel] = struct{}{}
	base := path.Base(rel)
	if base == "index.md" {
		w.bundle.Indexes = append(w.bundle.Indexes, rel)
		if rel == "index.md" {
			data, ok := w.readFile(rel, size)
			if !ok {
				return
			}
			md, findings := parseBundleMetadata(rel, data)
			w.bundle.Metadata = md
			w.bundle.Findings = append(w.bundle.Findings, findings...)
		}
		return
	}
	if base == "log.md" {
		w.bundle.Logs = append(w.bundle.Logs, rel)
		return
	}
	if !strings.HasSuffix(base, ".md") {
		w.bundle.Assets = append(w.bundle.Assets, rel)
		return
	}
	data, ok := w.readFile(rel, size)
	if !ok {
		return
	}
	c, findings, isConcept := parseConceptDocument(rel, data)
	w.bundle.Findings = append(w.bundle.Findings, findings...)
	if !isConcept {
		return
	}
	w.conceptID[rel] = c.ID
	w.bundle.Concepts = append(w.bundle.Concepts, c)
}

func (w *walker) readFile(rel string, size int64) ([]byte, bool) {
	if size > w.opts.MaxFileBytes {
		w.addFinding(rel, CodeOversizedFile, "", fmt.Sprintf("file is %d bytes, above the %d byte limit", size, w.opts.MaxFileBytes), SeverityError)
		return nil, false
	}
	f, err := w.root.Open(rel)
	if err != nil {
		w.addFinding(rel, CodeUnreadableFile, "", fmt.Sprintf("cannot open file: %v", err), SeverityError)
		return nil, false
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, w.opts.MaxFileBytes+1))
	if err != nil {
		w.addFinding(rel, CodeUnreadableFile, "", fmt.Sprintf("cannot read file: %v", err), SeverityError)
		return nil, false
	}
	if int64(len(data)) > w.opts.MaxFileBytes {
		w.addFinding(rel, CodeOversizedFile, "", fmt.Sprintf("file exceeds the %d byte limit", w.opts.MaxFileBytes), SeverityError)
		return nil, false
	}
	return data, true
}

package stale

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
)

func normalizeDigest(s string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "sha256:")
}

func hashFile(path string) (string, error) {
	// #nosec G304 -- hashFile reads files cited by fingerprints under the subject workdir
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func resolveSubjectDir(cfg Config, sub subjectInfo) string {
	if cfg.SubjectDirs != nil {
		if dir, ok := cfg.SubjectDirs[sub.ID]; ok && dir != "" {
			return dir
		}
	}
	uri := strings.TrimSpace(sub.URI)
	if uri == "" {
		return cfg.WorkDir
	}
	if strings.HasPrefix(uri, "file://") {
		if dir, ok := fileURIPath(uri); ok {
			return dir
		}
	}
	if strings.Contains(uri, "://") {
		return cfg.WorkDir
	}
	if filepath.IsAbs(uri) {
		return uri
	}
	if cfg.WorkDir == "" {
		return uri
	}
	return filepath.Join(cfg.WorkDir, uri)
}

// fileURIPath converts a file:// URI to a local filesystem path. It accepts
// file:///C:/dir from the importer and the older file://C:/dir form whose
// drive letter parsed as the URL host.
func fileURIPath(uri string) (string, bool) {
	u, err := url.Parse(uri)
	if err != nil {
		return "", false
	}
	p := u.Path
	if u.Host != "" && u.Host != "localhost" {
		if len(u.Host) == 2 && u.Host[1] == ':' {
			p = u.Host + p
		}
	}
	if p == "" {
		return "", false
	}
	if runtime.GOOS == "windows" {
		if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
			p = p[1:]
		}
		p = filepath.FromSlash(p)
	}
	return p, true
}

func gitArgv(dir string, args ...string) *exec.Cmd {
	dir = filepath.Clean(dir)
	argv := append([]string{"-C", dir}, args...)
	// Git is invoked with an explicit argv (no shell). Directory and revision
	// tokens are data, not command names.
	return exec.Command("git", argv...) // #nosec G204
}

// gitRevParse resolves a revision inside a git work tree. The caller checks
// isGitRepo first; an error here means the revision cannot be resolved.
func gitRevParse(dir, rev string) (string, error) {
	cmd := gitArgv(dir, "rev-parse", rev)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func isGitRepo(dir string) bool {
	if dir == "" {
		return false
	}
	cmd := gitArgv(dir, "rev-parse", "--is-inside-work-tree")
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == "true"
}

func gitChangedPaths(dir, pinned, compare string) ([]string, error) {
	if pinned == "" {
		return nil, errors.New("subject version is empty")
	}
	if compare == "" {
		compare = "HEAD"
	}
	if strings.HasPrefix(pinned, "-") || strings.HasPrefix(compare, "-") {
		return nil, errors.New("invalid git revision")
	}
	cmd := gitArgv(dir, "diff", "--name-only", pinned+".."+compare, "--")
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := errors.AsType[*exec.ExitError](err); ok {
			pin := gitArgv(dir, "rev-parse", "--verify", "--quiet", "--end-of-options", pinned+"^{commit}")
			if missing, ok := errors.AsType[*exec.ExitError](pin.Run()); ok && missing.ExitCode() == 1 {
				return nil, fmt.Errorf("pinned revision %q is unavailable in the subject checkout; fetch the history containing that revision", pinned)
			}
			return nil, fmt.Errorf("git diff %s..%s: %s", pinned, compare, strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, err
	}
	var paths []string
	for line := range strings.SplitSeq(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			paths = append(paths, line)
		}
	}
	return paths, nil
}

type detector struct {
	dirs    map[string]string
	git     map[string]map[string]bool // subject -> path set
	live    map[string]string          // abs path -> sha256, filled on first hash
	byID    map[string]subjectInfo
	pinOnly bool
}

func newDetector(doc *aekf.Document, cfg Config) (*detector, error) {
	d := &detector{
		dirs:    map[string]string{},
		git:     map[string]map[string]bool{},
		live:    map[string]string{},
		byID:    map[string]subjectInfo{},
		pinOnly: cfg.PinOnly,
	}
	for _, s := range subjects(doc) {
		d.byID[s.ID] = s
		dir := resolveSubjectDir(cfg, s)
		d.dirs[s.ID] = dir
		if !isGitRepo(dir) {
			continue
		}
		paths, err := gitChangedPaths(dir, s.Version, cfg.CompareRev)
		if err != nil {
			return nil, err
		}
		set := map[string]bool{}
		for _, p := range paths {
			set[p] = true
		}
		d.git[s.ID] = set
	}
	return d, nil
}

// pathChanged reports whether the git and fingerprint detectors flag path for
// subject at the record's line. When the subject's directory is a git working
// tree, both detectors run (unless cfg.PinOnly, which keeps the git pin as
// the only baseline, exactly as before the union change).
func (d *detector) pathChanged(doc *aekf.Document, subject, path string, line int) (gitChanged, fpChanged bool) {
	if subject == "" || path == "" {
		return false, false
	}
	if set, ok := d.git[subject]; ok {
		gitChanged = set[path]
		if d.pinOnly {
			return gitChanged, false
		}
	}
	digest := fingerprintBefore(doc, subject, path, line)
	if digest == "" {
		return gitChanged, false
	}
	dir := d.dirs[subject]
	abs := filepath.Join(dir, filepath.FromSlash(path))
	live, ok := d.live[abs]
	if !ok {
		var hashErr error
		live, hashErr = hashFile(abs)
		if hashErr != nil {
			fpChanged = true
			return gitChanged, fpChanged
		}
		d.live[abs] = live
	}
	if live != digest {
		fpChanged = true
	}
	return gitChanged, fpChanged
}

// mode is the one-line hint for the human report: the union (git+fingerprint)
// inside a git working tree, git pin only under -pin-only, or fingerprint
// only when no subject directory is a git working tree.
func (d *detector) mode() string {
	if len(d.git) == 0 {
		return "fingerprint only"
	}
	if d.pinOnly {
		return "git pin only"
	}
	return "git+fingerprint"
}

// cause combines the two detector flags into the per-path reason.
func cause(gitChanged, fpChanged bool) string {
	switch {
	case gitChanged && fpChanged:
		return "both"
	case gitChanged:
		return "git"
	case fpChanged:
		return "fingerprint"
	}
	return ""
}

func fingerprintBefore(doc *aekf.Document, subject, path string, line int) string {
	var digest string
	for _, fp := range doc.Fingerprints {
		if fp.SubjectID != subject || fp.Path != path {
			continue
		}
		if fp.Line >= line {
			continue
		}
		digest = normalizeDigest(fp.SHA256)
	}
	return digest
}

type citedRecord struct {
	id      string
	subject string
	paths   []string
	line    int
}

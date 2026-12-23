package stale

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/phillarmonic/aekf/aekf"
)

// SubjectState is one resolved @subject's cache-relevant identity: where it
// lives on disk, the revision it is pinned to, and the resolved git revision
// the engine compares against (empty when the directory is not a git work
// tree).
type SubjectState struct {
	ID      string `json:"id"`
	Dir     string `json:"dir"`
	Version string `json:"version"`
	Compare string `json:"compare,omitempty"` // resolved compare sha when in git
}

// CitedFile is one fingerprinted path the engine reads from disk while
// evaluating a document. Digest is the on-disk SHA-256 ("" when missing).
type CitedFile struct {
	Dir    string `json:"dir"`
	Path   string `json:"path"`
	Digest string `json:"digest"`
}

// CacheKey is the stable identity of one freshness evaluation of a document.
// Freshness of a record set is a function of the configuration, the document
// bytes, the resolved git compare revision per subject, the on-disk bytes of
// each fingerprinted cited path, and the evaluation clock. When all of those
// still agree the previous labels stay valid, so a caller can answer freshness
// without re-parsing the document or running git diff.
type CacheKey struct {
	DocDigest string `json:"doc_digest"`
	Cfg       string `json:"cfg"` // digest of WorkDir/SubjectDirs/CompareRev/PinOnly
	// EvaluatedAt is the UTC instant the labels were computed, as RFC3339.
	// A cached entry is usable only once the query clock is at or after it.
	EvaluatedAt string `json:"evaluated_at,omitempty"`
	// Deadline is the earliest future stale_after instant at evaluation, as
	// RFC3339 UTC. A cached entry is usable only while the clock is before it.
	Deadline string         `json:"deadline,omitempty"`
	Subjects []SubjectState `json:"subjects,omitempty"`
	Cited    []CitedFile    `json:"cited,omitempty"`
}

// MarshalKey renders the key in stable JSON so it can be stored and compared.
func (k CacheKey) MarshalKey() (string, error) {
	b, err := json.Marshal(k)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// UnmarshalKey parses a stored cache key.
func UnmarshalKey(s string) (CacheKey, error) {
	var k CacheKey
	err := json.Unmarshal([]byte(s), &k)
	return k, err
}

// DigestOf returns the hex SHA-256 of b.
func DigestOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// cfgFingerprint folds the configuration knobs that change evaluation output
// into one digest. A different subject-directory override, compare revision,
// or pin-only mode selects a different detector setup, so any difference must
// invalidate a cached evaluation. Document-derived subject-dir defaults are a
// pure function of the document bytes, which the key already covers via
// DocDigest.
func cfgFingerprint(cfg Config) string {
	var b strings.Builder
	b.WriteString("workdir=" + cfg.WorkDir + "\n")
	b.WriteString("compare=" + cfg.CompareRev + "\n")
	if cfg.PinOnly {
		b.WriteString("pinonly=1\n")
	}
	dirs := make([]string, 0, len(cfg.SubjectDirs))
	for id := range cfg.SubjectDirs {
		dirs = append(dirs, id)
	}
	sort.Strings(dirs)
	for _, id := range dirs {
		b.WriteString("dir " + id + "=" + cfg.SubjectDirs[id] + "\n")
	}
	return DigestOf([]byte(b.String()))
}

// dirFor mirrors the freshness resolution used by query: an explicit
// SubjectDirs override wins, otherwise the subject resolves to cfg.WorkDir.
func dirFor(cfg Config, id string) string {
	if cfg.SubjectDirs != nil {
		if dir, ok := cfg.SubjectDirs[id]; ok && dir != "" {
			return dir
		}
	}
	return cfg.WorkDir
}

// BuildCacheKeyFromDoc resolves every input stale.Evaluate reads from the
// live tree: one `git rev-parse` per subject whose directory is a git work
// tree, and one on-disk hash per fingerprinted cited path. Paths without a
// fingerprint never affect labels (the fingerprint detector is the only
// detector that reads file bytes), so only fingerprinted paths are recorded.
// docDigest is the SHA-256 of the document bytes.
func BuildCacheKeyFromDoc(doc *aekf.Document, cfg Config, docDigest string) CacheKey {
	now := evalNow(cfg)
	key := CacheKey{
		DocDigest:   docDigest,
		Cfg:         cfgFingerprint(cfg),
		EvaluatedAt: now.UTC().Format(time.RFC3339Nano),
		Deadline:    earliestFutureDeadline(doc, now),
	}
	for _, s := range subjects(doc) {
		dir := dirFor(cfg, s.ID)
		st := SubjectState{ID: s.ID, Dir: dir, Version: s.Version}
		if isGitRepo(dir) {
			rev := cfg.CompareRev
			if rev == "" {
				rev = "HEAD"
			}
			if out, err := gitRevParse(dir, rev); err == nil {
				st.Compare = strings.TrimSpace(out)
			}
		}
		key.Subjects = append(key.Subjects, st)
	}
	sort.Slice(key.Subjects, func(i, j int) bool {
		return key.Subjects[i].ID < key.Subjects[j].ID
	})

	seen := map[string]bool{}
	for _, fp := range doc.Fingerprints {
		dir := dirFor(cfg, fp.SubjectID)
		uniq := dir + "\x00" + fp.Path
		if seen[uniq] {
			continue
		}
		seen[uniq] = true
		digest, err := hashFile(filepath.Join(dir, filepath.FromSlash(fp.Path)))
		if err != nil {
			digest = "" // file missing or unreadable on disk
		}
		key.Cited = append(key.Cited, CitedFile{Dir: dir, Path: fp.Path, Digest: digest})
	}
	sort.Slice(key.Cited, func(i, j int) bool {
		if key.Cited[i].Dir != key.Cited[j].Dir {
			return key.Cited[i].Dir < key.Cited[j].Dir
		}
		return key.Cited[i].Path < key.Cited[j].Path
	})
	return key
}

// earliestFutureDeadline returns the earliest valid stale_after deadline after
// now on a supported record, or "" when no deadline can expire a fresh label.
func earliestFutureDeadline(doc *aekf.Document, now time.Time) string {
	var earliest time.Time
	for _, r := range doc.Records {
		deadline, count, parsed := staleAfterDeadline(doc, r)
		if count != 1 || !parsed || !deadline.After(now) {
			continue
		}
		if earliest.IsZero() || deadline.Before(earliest) {
			earliest = deadline
		}
	}
	if earliest.IsZero() {
		return ""
	}
	return earliest.UTC().Format(time.RFC3339Nano)
}

// Match reports whether the current tree still produces the labels this key
// was built from: the configuration and document digest match, and for each
// stored subject the resolved compare revision is unchanged, and each stored
// cited path still has the digest the key recorded. It shells out once per
// stored subject directory and hashes each stored cited path, but never
// parses a document and never runs git diff.
func (k CacheKey) Match(cfg Config, docDigest string) bool {
	if k.DocDigest != docDigest || k.Cfg != cfgFingerprint(cfg) {
		return false
	}
	if k.EvaluatedAt == "" {
		return false
	}
	evaluatedAt, err := time.Parse(time.RFC3339Nano, k.EvaluatedAt)
	if err != nil {
		return false
	}
	now := evalNow(cfg)
	if now.Before(evaluatedAt) {
		return false
	}
	if k.Deadline != "" {
		deadline, err := time.Parse(time.RFC3339Nano, k.Deadline)
		if err != nil || !now.Before(deadline) {
			return false
		}
	}
	for _, st := range k.Subjects {
		now := ""
		if isGitRepo(st.Dir) {
			rev := cfg.CompareRev
			if rev == "" {
				rev = "HEAD"
			}
			if out, err := gitRevParse(st.Dir, rev); err == nil {
				now = strings.TrimSpace(out)
			}
		}
		if now != st.Compare {
			return false
		}
	}
	for _, cf := range k.Cited {
		digest, err := hashFile(filepath.Join(cf.Dir, filepath.FromSlash(cf.Path)))
		if err != nil {
			digest = ""
		}
		if digest != cf.Digest {
			return false
		}
	}
	return true
}

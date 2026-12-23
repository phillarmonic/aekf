package okf

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
)

var uriScheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

type bundleIndex struct {
	files     map[string]struct{}
	dirs      map[string]struct{}
	conceptID map[string]string
}

// ResolveReference resolves one link or path field from the file at fromPath.
// It never touches the filesystem: existence checks use the bundle file and
// directory index collected while walking.
func ResolveReference(fromPath, raw string) Reference {
	ref, _ := resolveReference(fromPath, raw, bundleIndex{
		files:     map[string]struct{}{},
		dirs:      map[string]struct{}{},
		conceptID: map[string]string{},
	})
	return ref
}

func resolveReference(fromPath, raw string, idx bundleIndex) (Reference, error) {
	ref := Reference{Raw: raw}
	if raw == "" {
		return ref, nil
	}
	pathPart := raw
	if i := strings.IndexByte(pathPart, '#'); i >= 0 {
		ref.Fragment = pathPart[i+1:]
		pathPart = pathPart[:i]
	}
	if i := strings.IndexByte(pathPart, '?'); i >= 0 {
		pathPart = pathPart[:i]
	}
	if uriScheme.MatchString(pathPart) || strings.HasPrefix(pathPart, "//") {
		ref.External = true
		return ref, nil
	}
	decoded, err := url.PathUnescape(pathPart)
	if err != nil {
		ref.Broken = true
		return ref, fmt.Errorf("invalid percent-encoding: %w", err)
	}
	if decoded == "" {
		// A fragment-only link points at the current document.
		decoded = path.Base(fromPath)
		if fromPath == "" {
			decoded = ""
		}
	}
	if fromPath == "" {
		fromPath = "index.md"
	}
	var cleaned string
	if rest, ok := strings.CutPrefix(decoded, "/"); ok {
		cleaned = path.Clean(rest)
		if cleaned == "." {
			cleaned = ""
		}
	} else {
		cleaned = path.Clean(path.Join(path.Dir(fromPath), decoded))
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		ref.Escape = true
		ref.External = true
		return ref, nil
	}
	ref.Path = cleaned
	if cleaned == "." || cleaned == "" {
		ref.Exists = true
		return ref, nil
	}
	if _, ok := idx.dirs[cleaned]; ok {
		ref.Exists = true
	} else if _, ok := idx.files[cleaned]; ok {
		ref.Exists = true
	}
	if id, ok := idx.conceptID[cleaned]; ok {
		ref.ConceptID = id
	}
	if !ref.Exists {
		ref.Broken = true
	}
	return ref, nil
}

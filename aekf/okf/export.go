package okf

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/stale"
	"go.yaml.in/yaml/v3"
)

// ExportOptions controls how an AEKF document projects into an OKF bundle.
type ExportOptions struct {
	// Title, Description, and License become bundle metadata on the root index.
	// An empty Title or Description uses a deterministic default.
	Title       string
	Description string
	License     string
	// Now is the UTC clock sample used for stale_after and verification
	// eligibility. Zero means the current time.
	Now time.Time
	// WorkDir, SubjectDirs, CompareRev, and PinOnly configure freshness
	// evaluation, matching stale.Config.
	WorkDir     string
	SubjectDirs map[string]string
	CompareRev  string
	PinOnly     bool
	// IncludeSkipped exports records that selection would otherwise omit:
	// superseded rows become deprecated with superseded_by, disputed and
	// rejected claims become draft, and stale rows keep their freshness signal.
	IncludeSkipped bool
}

// ExportFile is one file in an exported OKF bundle. Path is bundle-relative
// with forward slashes.
type ExportFile struct {
	Path string
	Data []byte
}

// SkippedRecord names one O or C record omitted from an export.
type SkippedRecord struct {
	ID           string
	Type         string
	Reason       string
	SupersededBy string
}

// ExportResult is a deterministic OKF bundle projection and its skipped
// report. Files are sorted by Path and Skipped is sorted by ID.
type ExportResult struct {
	Files    []ExportFile
	Skipped  []SkippedRecord
	Concepts int
}

type exportMetadataYAML struct {
	OKFVersion  string `yaml:"okf_version"`
	Title       string `yaml:"title,omitempty"`
	Description string `yaml:"description,omitempty"`
	License     string `yaml:"license,omitempty"`
}

type exportGeneratedYAML struct {
	By string `yaml:"by"`
	At string `yaml:"at,omitempty"`
}

type exportVerifiedYAML struct {
	By string `yaml:"by"`
	At string `yaml:"at"`
}

type exportSourceYAML struct {
	ID       string `yaml:"id"`
	Resource string `yaml:"resource"`
	Title    string `yaml:"title,omitempty"`
}

type exportRelationYAML struct {
	Type      string `yaml:"type"`
	Target    string `yaml:"target"`
	Direction string `yaml:"direction,omitempty"`
}

type exportFrontmatterYAML struct {
	Type           string               `yaml:"type"`
	Title          string               `yaml:"title,omitempty"`
	Description    string               `yaml:"description,omitempty"`
	Resource       string               `yaml:"resource,omitempty"`
	Tags           []string             `yaml:"tags,omitempty"`
	Generated      *exportGeneratedYAML `yaml:"generated,omitempty"`
	Verified       []exportVerifiedYAML `yaml:"verified,omitempty"`
	Sources        []exportSourceYAML   `yaml:"sources,omitempty"`
	Status         string               `yaml:"status,omitempty"`
	SupersededBy   string               `yaml:"superseded_by,omitempty"`
	StaleAfter     string               `yaml:"stale_after,omitempty"`
	AEKFID         string               `yaml:"x-aekf-id"`
	AEKFFreshness  string               `yaml:"x-aekf-freshness,omitempty"`
	AEKFConfidence string               `yaml:"x-aekf-confidence,omitempty"`
	AEKFRelations  []exportRelationYAML `yaml:"x-aekf-relations,omitempty"`
}

type exportSubject struct {
	URI     string
	Version string
	ID      string
}

type exportCandidate struct {
	fields        map[string]string
	metadata      map[string]string
	generated     *exportGeneratedYAML
	id            string
	typ           string
	path          string
	text          string
	title         string
	description   string
	status        string
	supersededBy  string
	staleAfter    string
	freshness     string
	confidence    string
	skipReason    string
	verified      []exportVerifiedYAML
	sources       []exportSourceYAML
	relations     []exportRelationYAML
	relationLines []string
	topics        []string
	record        aekf.Record
}

type trailingItem struct {
	key   string
	value string
}

// Export projects the selected live knowledge in doc into an OKF v0.3 bundle.
// It returns the bundle files in deterministic order; call WriteExport to
// create a new output directory.
func Export(doc *aekf.Document, opts ExportOptions) (*ExportResult, error) {
	if doc == nil {
		return nil, errors.New("okf: export requires a parsed document")
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	rep, err := stale.Evaluate(doc, stale.Config{
		Now:         now,
		WorkDir:     opts.WorkDir,
		SubjectDirs: opts.SubjectDirs,
		CompareRev:  opts.CompareRev,
		PinOnly:     opts.PinOnly,
	})
	if err != nil {
		return nil, fmt.Errorf("okf: evaluate freshness: %w", err)
	}

	byID := make(map[string]aekf.Record, len(doc.Records))
	for _, r := range doc.Records {
		if id := strings.TrimSpace(r.ID()); id != "" {
			byID[id] = r
		}
	}
	supersededBy := supersededSources(doc)
	subjects, fallbackSubject := exportSubjects(doc)

	var candidates []*exportCandidate
	var skipped []SkippedRecord
	for _, r := range doc.Records {
		if r.Type != "O" && r.Type != "C" {
			continue
		}
		proj, projErr := doc.ProjectRecord(r)
		if projErr != nil {
			return nil, fmt.Errorf("okf: record %s: %w", r.ID(), projErr)
		}
		id := strings.TrimSpace(r.ID())
		if id == "" {
			return nil, fmt.Errorf("okf: %s record has an empty id", r.Type)
		}
		label := rep.Labels[id]
		if label == "" {
			label = stale.Fresh
		}
		supBy, reason, status := classifyCandidate(r.Type, proj.Fields, supersededBy[id], label)
		if reason != "" && !opts.IncludeSkipped {
			skipped = append(skipped, SkippedRecord{ID: id, Type: r.Type, Reason: reason, SupersededBy: supBy})
			continue
		}
		rawText := strings.TrimSpace(strings.ReplaceAll(proj.Fields["text"], "\r\n", "\n"))
		topics := make([]string, 0, 4)
		for _, topic := range doc.Topics(r) {
			if topic != "" {
				topics = append(topics, topic)
			}
		}
		candidates = append(candidates, &exportCandidate{
			record:       r,
			fields:       proj.Fields,
			metadata:     proj.Metadata,
			topics:       topics,
			id:           id,
			typ:          r.Type,
			path:         conceptPath(r.Type, id),
			text:         rawText,
			title:        firstNonemptyLine(rawText),
			description:  oneLine(rawText),
			status:       status,
			supersededBy: supBy,
			staleAfter:   recordStaleAfter(doc, r),
			freshness:    string(label),
			confidence:   proj.Fields["confidence"],
			skipReason:   reason,
		})
	}

	sort.Slice(candidates, func(i, j int) bool { return candidates[i].path < candidates[j].path })
	paths := make(map[string]string, len(candidates))
	exportedByID := make(map[string]*exportCandidate, len(candidates))
	for _, c := range candidates {
		if prev, exists := paths[c.path]; exists {
			return nil, fmt.Errorf("okf: records %s and %s both map to %s", prev, c.id, c.path)
		}
		paths[c.path] = c.id
		exportedByID[c.id] = c
	}

	for _, c := range candidates {
		c.generated = generatedFor(doc, c.record, c.metadata, byID)
		c.verified = eligibleVerifications(doc, c.record, byID, now)
		c.sources = buildSources(doc, c, exportedByID, subjects, fallbackSubject, byID)
		c.relations, c.relationLines = buildRelations(doc, c, exportedByID)
	}

	files := make([]ExportFile, 0, len(candidates)+3)
	counts := map[string]int{}
	for _, c := range candidates {
		fm := exportFrontmatterYAML{
			Type:           conceptType(c.typ),
			Title:          c.title,
			Description:    c.description,
			Tags:           c.topics,
			Generated:      c.generated,
			Verified:       c.verified,
			Sources:        c.sources,
			Status:         c.status,
			StaleAfter:     c.staleAfter,
			AEKFID:         c.id,
			AEKFFreshness:  c.freshness,
			AEKFConfidence: c.confidence,
			AEKFRelations:  c.relations,
		}
		if c.status == "deprecated" && c.supersededBy != "" {
			if target, ok := exportedByID[c.supersededBy]; ok {
				fm.SupersededBy = relativePath(c.path, target.path)
			}
		}
		data, renderErr := renderConceptFile(fm, renderConceptBody(c.text, c.sources, c.relationLines))
		if renderErr != nil {
			return nil, renderErr
		}
		files = append(files, ExportFile{Path: c.path, Data: data})
		counts[path.Dir(c.path)]++
	}

	rootIndex, err := renderRootIndex(opts, counts, len(candidates))
	if err != nil {
		return nil, err
	}
	files = append(files, ExportFile{Path: "index.md", Data: rootIndex})
	for _, dir := range []string{"claims", "observations"} {
		if counts[dir] == 0 {
			continue
		}
		idx, idxErr := renderDirIndex(dir, candidates)
		if idxErr != nil {
			return nil, idxErr
		}
		files = append(files, ExportFile{Path: dir + "/index.md", Data: idx})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	sort.Slice(skipped, func(i, j int) bool {
		if skipped[i].ID != skipped[j].ID {
			return skipped[i].ID < skipped[j].ID
		}
		return skipped[i].Type < skipped[j].Type
	})
	return &ExportResult{Files: files, Skipped: skipped, Concepts: len(candidates)}, nil
}

// WriteExport writes result to a new output directory. It refuses an existing
// path so an export never overwrites a previous bundle or file.
func WriteExport(root string, result *ExportResult) error {
	if result == nil {
		return errors.New("okf: nil export result")
	}
	if strings.TrimSpace(root) == "" {
		return errors.New("okf: output path must not be empty")
	}
	if _, err := os.Lstat(root); err == nil {
		return fmt.Errorf("okf: output path %q already exists", root)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		return err
	}
	for _, f := range result.Files {
		cleaned := path.Clean(f.Path)
		if cleaned == "." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
			return fmt.Errorf("okf: unsafe export path %q", f.Path)
		}
		target := filepath.Join(root, filepath.FromSlash(cleaned))
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		// #nosec G304 -- target is a validated bundle-relative path under root
		file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		if _, err := file.Write(f.Data); err != nil {
			_ = file.Close()
			return err
		}
		if err := file.Close(); err != nil {
			return err
		}
	}
	return nil
}

func classifyCandidate(recordType string, fields map[string]string, supBy string, label stale.Label) (string, string, string) {
	if recordType == "C" {
		status := fields["status"]
		if status == "superseded" || supBy != "" {
			return supBy, "superseded", "deprecated"
		}
		switch status {
		case "current":
			if label == stale.Stale {
				return "", "stale", "stable"
			}
			return "", "", "stable"
		case "disputed":
			return "", "disputed", "draft"
		case "rejected":
			return "", "rejected", "draft"
		default:
			return "", "status:" + status, "draft"
		}
	}
	if supBy != "" {
		return supBy, "superseded", "deprecated"
	}
	if label == stale.Stale {
		return "", "stale", "stable"
	}
	return "", "", "stable"
}

func supersededSources(doc *aekf.Document) map[string]string {
	all := map[string][]string{}
	for _, r := range doc.Records {
		if r.Type != "R" {
			continue
		}
		proj, err := doc.ProjectRecord(r)
		if err != nil {
			continue
		}
		if strings.TrimSpace(proj.Fields["type"]) != "supersedes" {
			continue
		}
		src := strings.TrimSpace(proj.Fields["source"])
		tgt := strings.TrimSpace(proj.Fields["target"])
		if src == "" || tgt == "" {
			continue
		}
		all[tgt] = append(all[tgt], src)
	}
	out := make(map[string]string, len(all))
	for tgt, srcs := range all {
		sort.Strings(srcs)
		out[tgt] = srcs[0]
	}
	return out
}

func exportSubjects(doc *aekf.Document) (map[string]exportSubject, string) {
	subjects := map[string]exportSubject{}
	var order []string
	for _, d := range doc.Directives {
		if d.Name != "subject" || len(d.Args) == 0 || d.Args[0] == "" {
			continue
		}
		id := d.Args[0]
		if _, exists := subjects[id]; exists {
			continue
		}
		sub := exportSubject{ID: id}
		if len(d.Args) > 1 {
			sub.Version = d.Args[1]
		}
		if len(d.Args) > 2 {
			sub.URI = d.Args[2]
		}
		subjects[id] = sub
		order = append(order, id)
	}
	fallback := ""
	if len(order) == 1 {
		fallback = order[0]
	}
	return subjects, fallback
}

func trailingItems(doc *aekf.Document, r aekf.Record) []trailingItem {
	schema, ok := doc.Schemas[r.Type]
	if !ok {
		schema, ok = aekf.CanonicalSchema(r.Type)
	}
	if !ok || len(r.Fields) <= len(schema) {
		return nil
	}
	items := make([]trailingItem, 0, len(r.Fields)-len(schema))
	for _, field := range r.Fields[len(schema):] {
		if key, value, cut := strings.Cut(field, "="); cut {
			items = append(items, trailingItem{key: key, value: value})
		} else {
			items = append(items, trailingItem{key: "at", value: field})
		}
	}
	return items
}

func recordStaleAfter(doc *aekf.Document, r aekf.Record) string {
	var values []string
	for _, item := range trailingItems(doc, r) {
		if item.key == "stale_after" {
			values = append(values, item.value)
		}
	}
	if len(values) != 1 {
		return ""
	}
	t, ok := parseAEKFTime(values[0])
	if !ok {
		return ""
	}
	return formatOKFTime(t)
}

func parseAEKFTime(value string) (time.Time, bool) {
	v := strings.TrimSpace(value)
	if v == "" || !strings.HasSuffix(v, "Z") {
		return time.Time{}, false
	}
	if t, err := time.Parse("20060102T150405Z", v); err == nil {
		return t.UTC(), true
	}
	if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
		return t.UTC(), true
	}
	return time.Time{}, false
}

func formatOKFTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func conceptPath(recordType, id string) string {
	dir := "claims"
	if recordType == "O" {
		dir = "observations"
	}
	var b strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	slug := strings.Trim(b.String(), ".")
	if slug == "" {
		slug = "record"
	}
	return dir + "/" + slug + ".md"
}

func conceptType(recordType string) string {
	if recordType == "O" {
		return "Observation"
	}
	return "Claim"
}

func firstNonemptyLine(text string) string {
	for line := range strings.SplitSeq(text, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func resolveAuthor(doc *aekf.Document, target aekf.Record, byID map[string]aekf.Record) (string, string, bool) {
	parsed, ok := aekf.ParseRecordID(strings.TrimSpace(target.ID()))
	if !ok {
		return "", "", false
	}
	var id string
	if parsed.Namespaced() {
		id = parsed.Agent
	} else {
		proj, err := doc.ProjectRecord(target)
		if err != nil {
			return "", "", false
		}
		exID := strings.TrimSpace(proj.Fields["exploration"])
		if i := strings.IndexByte(exID, '#'); i >= 0 {
			exID = exID[:i]
		}
		ex, exists := byID[exID]
		if !exists || ex.Type != "E" {
			return "", "", false
		}
		exProj, err := doc.ProjectRecord(ex)
		if err != nil {
			return "", "", false
		}
		id = strings.TrimSpace(exProj.Fields["agent"])
	}
	if id == "" {
		return "", "", false
	}
	value, declared := doc.Defs["agent:"+id]
	return id, value, declared
}

func sameActor(verifierID, verifierValue, authorID, authorValue string) bool {
	if verifierID != "" && verifierID == authorID {
		return true
	}
	if verifierValue != "" && (verifierValue == authorID || verifierValue == authorValue) {
		return true
	}
	return authorValue != "" && authorValue == verifierID
}

func generatedFor(doc *aekf.Document, r aekf.Record, metadata map[string]string, byID map[string]aekf.Record) *exportGeneratedYAML {
	authorID, authorValue, declared := resolveAuthor(doc, r, byID)
	by := authorValue
	if !declared || by == "" {
		by = authorID
	}
	if by == "" {
		return nil
	}
	g := &exportGeneratedYAML{By: okfActor(by)}
	if at := metadata["at"]; at != "" {
		if t, ok := parseAEKFTime(at); ok {
			g.At = formatOKFTime(t)
		}
	}
	return g
}

func eligibleVerifications(doc *aekf.Document, target aekf.Record, byID map[string]aekf.Record, now time.Time) []exportVerifiedYAML {
	targetID := strings.TrimSpace(target.ID())
	authorID, authorValue, authorDeclared := resolveAuthor(doc, target, byID)
	var created time.Time
	createdValid := false
	if proj, err := doc.ProjectRecord(target); err == nil {
		if at := proj.Metadata["at"]; at != "" {
			if t, ok := parseAEKFTime(at); ok {
				created, createdValid = t, true
			}
		}
	}
	var out []exportVerifiedYAML
	for _, r := range doc.Records {
		if r.Type != "R" {
			continue
		}
		proj, err := doc.ProjectRecord(r)
		if err != nil || strings.TrimSpace(proj.Fields["type"]) != "verifies" {
			continue
		}
		if strings.TrimSpace(proj.Fields["target"]) != targetID {
			continue
		}
		src := strings.TrimSpace(proj.Fields["source"])
		parsed, ok := aekf.ParseRecordID(src)
		if !ok || parsed.Namespaced() {
			continue
		}
		verifierValue, declared := doc.Defs["agent:"+src]
		if !declared {
			continue
		}
		if _, usable := aekf.ActorKindOf(verifierValue); !usable {
			continue
		}
		var ats []string
		for _, item := range trailingItems(doc, r) {
			if item.key == "at" {
				ats = append(ats, item.value)
			}
		}
		if len(ats) != 1 {
			continue
		}
		verifyAt, ok := parseAEKFTime(ats[0])
		if !ok {
			continue
		}
		if verifyAt.After(now) {
			continue
		}
		if createdValid && verifyAt.Before(created) {
			continue
		}
		if !authorDeclared {
			continue
		}
		if sameActor(src, verifierValue, authorID, authorValue) {
			continue
		}
		out = append(out, exportVerifiedYAML{By: okfActor(verifierValue), At: formatOKFTime(verifyAt)})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].At != out[j].At {
			return out[i].At < out[j].At
		}
		return out[i].By < out[j].By
	})
	return out
}

func buildSources(doc *aekf.Document, cand *exportCandidate, exportedByID map[string]*exportCandidate, subjects map[string]exportSubject, fallbackSubject string, byID map[string]aekf.Record) []exportSourceYAML {
	evidence := strings.TrimSpace(cand.fields["evidence"])
	if evidence == "" {
		return nil
	}
	subjectID := cand.metadata["subject"]
	if subjectID == "" {
		subjectID = fallbackSubject
	}
	sub := subjects[subjectID]
	seen := map[string]bool{}
	var out []exportSourceYAML
	for _, token := range splitRefList(evidence) {
		resource, title := resolveEvidenceToken(doc, cand, token, sub, exportedByID, byID)
		if resource == "" || seen[resource] {
			continue
		}
		seen[resource] = true
		out = append(out, exportSourceYAML{
			ID:       fmt.Sprintf("src-%d", len(out)+1),
			Resource: resource,
			Title:    title,
		})
	}
	return out
}

func resolveEvidenceToken(doc *aekf.Document, cand *exportCandidate, token string, sub exportSubject, exportedByID map[string]*exportCandidate, byID map[string]aekf.Record) (string, string) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", ""
	}
	if loc, ok := strings.CutPrefix(token, "loc:"); ok {
		filePath, frag, _ := strings.Cut(loc, "#")
		filePath = doc.ExpandPath(strings.TrimSpace(filePath))
		resource, ok := subjectFileURL(sub, filePath, frag)
		if !ok {
			return "", ""
		}
		title := filePath
		if frag != "" {
			title += "#" + frag
		}
		return resource, title
	}
	if strings.HasPrefix(token, "http://") || strings.HasPrefix(token, "https://") || strings.HasPrefix(token, "repo://") {
		return token, ""
	}
	base, frag, _ := strings.Cut(token, "#")
	base = strings.TrimSpace(base)
	rec, ok := byID[base]
	if !ok {
		return "", ""
	}
	switch rec.Type {
	case "O", "C":
		target, exported := exportedByID[base]
		if !exported {
			return "", ""
		}
		resource := relativePath(cand.path, target.path)
		if frag != "" {
			resource += "#" + frag
		}
		return resource, target.titleOrID()
	case "F":
		proj, err := doc.ProjectRecord(rec)
		if err != nil {
			return "", ""
		}
		resource, ok := publishableCitation(proj.Fields["location"])
		if !ok {
			return "", ""
		}
		if frag != "" && !strings.Contains(resource, "#") {
			resource += "#" + frag
		}
		return resource, strings.TrimSpace(proj.Fields["label"])
	case "X":
		proj, err := doc.ProjectRecord(rec)
		if err != nil {
			return "", ""
		}
		resource, ok := publishableCitation(proj.Fields["canonical_key"])
		if !ok {
			return "", ""
		}
		if frag != "" && !strings.Contains(resource, "#") {
			resource += "#" + frag
		}
		return resource, strings.TrimSpace(proj.Fields["name"])
	default:
		return "", ""
	}
}

func publishableCitation(value string) (string, bool) {
	v := strings.TrimSpace(value)
	if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") || strings.HasPrefix(v, "repo://") {
		return v, true
	}
	return "", false
}

func subjectFileURL(sub exportSubject, filePath, fragment string) (string, bool) {
	if strings.TrimSpace(sub.URI) == "" || strings.TrimSpace(sub.Version) == "" || strings.TrimSpace(filePath) == "" {
		return "", false
	}
	base, ok := repoBaseURL(sub.URI)
	if !ok {
		return "", false
	}
	clean := path.Clean(strings.ReplaceAll(strings.TrimSpace(filePath), "\\", "/"))
	clean = strings.TrimPrefix(clean, "/")
	if clean == "." || clean == "" {
		return "", false
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return "", false
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/blob/" + strings.TrimSpace(sub.Version) + "/" + clean
	if fragment != "" {
		u.Fragment = fragment
	}
	return u.String(), true
}

func repoBaseURL(uri string) (string, bool) {
	raw := strings.TrimSpace(uri)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return "", false
	}
	switch u.Scheme {
	case "repo":
		host := u.Host
		repoPath := strings.Trim(strings.TrimSuffix(u.Path, "/"), "/")
		if host == "" || repoPath == "" {
			return "", false
		}
		if strings.Contains(host, ".") {
			return "https://" + host + "/" + repoPath, true
		}
		return "https://github.com/" + host + "/" + repoPath, true
	case "http", "https":
		if u.Host == "" {
			return "", false
		}
		repoPath := strings.TrimSuffix(strings.TrimRight(u.Path, "/"), ".git")
		return u.Scheme + "://" + u.Host + repoPath, true
	default:
		return "", false
	}
}

var supportedExportRelations = map[string]bool{
	"supports": true, "contradicts": true, "causes": true, "depends_on": true,
	"derived_from": true, "implements": true, "tested_by": true, "supersedes": true,
	"references": true, "part_of": true, "answers": true, "reverifies": true,
}

type exportEdge struct {
	relType   string
	otherID   string
	direction string
}

func buildRelations(doc *aekf.Document, cand *exportCandidate, exportedByID map[string]*exportCandidate) ([]exportRelationYAML, []string) {
	var outgoing, incoming []exportEdge
	seen := map[string]bool{}
	for _, r := range doc.Records {
		if r.Type != "R" {
			continue
		}
		proj, err := doc.ProjectRecord(r)
		if err != nil {
			continue
		}
		relType := strings.TrimSpace(proj.Fields["type"])
		if !supportedExportRelations[relType] {
			continue
		}
		src := strings.TrimSpace(proj.Fields["source"])
		tgt := strings.TrimSpace(proj.Fields["target"])
		if src == "" || tgt == "" || src == tgt {
			continue
		}
		if src == cand.id {
			if _, ok := exportedByID[tgt]; ok {
				key := "out\x00" + relType + "\x00" + tgt
				if !seen[key] {
					seen[key] = true
					outgoing = append(outgoing, exportEdge{relType: relType, otherID: tgt, direction: "outgoing"})
				}
			}
		}
		if tgt == cand.id {
			if _, ok := exportedByID[src]; ok {
				key := "in\x00" + relType + "\x00" + src
				if !seen[key] {
					seen[key] = true
					incoming = append(incoming, exportEdge{relType: relType, otherID: src, direction: "incoming"})
				}
			}
		}
	}
	sortEdges := func(edges []exportEdge) {
		sort.Slice(edges, func(i, j int) bool {
			if edges[i].relType != edges[j].relType {
				return edges[i].relType < edges[j].relType
			}
			return edges[i].otherID < edges[j].otherID
		})
	}
	sortEdges(outgoing)
	sortEdges(incoming)
	var xrels []exportRelationYAML
	var lines []string
	for _, e := range outgoing {
		target := exportedByID[e.otherID]
		xrels = append(xrels, exportRelationYAML{Type: e.relType, Target: e.otherID, Direction: e.direction})
		lines = append(lines, fmt.Sprintf("This record %s [%s](%s).", e.relType, escapeLinkText(target.titleOrID()), relativePath(cand.path, target.path)))
	}
	for _, e := range incoming {
		source := exportedByID[e.otherID]
		xrels = append(xrels, exportRelationYAML{Type: e.relType, Target: e.otherID, Direction: e.direction})
		lines = append(lines, fmt.Sprintf("[%s](%s) %s this record.", escapeLinkText(source.titleOrID()), relativePath(cand.path, source.path), e.relType))
	}
	return xrels, lines
}

func (c *exportCandidate) titleOrID() string {
	if c.title != "" {
		return c.title
	}
	return c.id
}

func relativePath(fromFile, toFile string) string {
	rel, err := filepath.Rel(filepath.FromSlash(path.Dir(fromFile)), filepath.FromSlash(toFile))
	if err != nil {
		return toFile
	}
	return filepath.ToSlash(rel)
}

func splitRefList(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func renderConceptBody(text string, sources []exportSourceYAML, relationLines []string) string {
	var b strings.Builder
	if text != "" {
		b.WriteString(text)
		b.WriteByte('\n')
	}
	if len(sources) > 0 {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("Evidence:")
		for _, s := range sources {
			b.WriteString(" [^")
			b.WriteString(s.ID)
			b.WriteByte(']')
		}
		b.WriteByte('\n')
	}
	if len(relationLines) > 0 {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		for _, line := range relationLines {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	if len(sources) > 0 {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		for _, s := range sources {
			label := s.Title
			if label == "" {
				label = s.Resource
			}
			fmt.Fprintf(&b, "[^%s]: [%s](%s)\n", s.ID, escapeLinkText(label), s.Resource)
		}
	}
	return b.String()
}

func renderConceptFile(fm exportFrontmatterYAML, body string) ([]byte, error) {
	yamlData, err := yaml.Marshal(&fm)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("---\n")
	b.Write(yamlData)
	b.WriteString("---\n")
	if body != "" {
		b.WriteString("\n")
		b.WriteString(body)
	}
	return b.Bytes(), nil
}

func renderRootIndex(opts ExportOptions, counts map[string]int, total int) ([]byte, error) {
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		title = "AEKF knowledge export"
	}
	description := strings.TrimSpace(opts.Description)
	if description == "" {
		description = fmt.Sprintf("%d concepts exported from AEKF.", total)
	}
	meta := exportMetadataYAML{
		OKFVersion:  Version,
		Title:       title,
		Description: description,
		License:     strings.TrimSpace(opts.License),
	}
	yamlData, err := yaml.Marshal(&meta)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("---\n")
	b.Write(yamlData)
	b.WriteString("---\n\n")
	fmt.Fprintf(&b, "# %s\n\n%s\n", oneLine(title), description)
	if total == 0 {
		b.WriteString("\nNo concepts were exported.\n")
		return b.Bytes(), nil
	}
	b.WriteString("\n## Contents\n\n")
	for _, dir := range []string{"claims", "observations"} {
		n := counts[dir]
		if n == 0 {
			continue
		}
		label := "Claims"
		if dir == "observations" {
			label = "Observations"
		}
		fmt.Fprintf(&b, "- [%s](%s/index.md) (%s)\n", label, dir, conceptCountLabel(n))
	}
	return b.Bytes(), nil
}

func renderDirIndex(dir string, candidates []*exportCandidate) ([]byte, error) {
	label := "Claims"
	if dir == "observations" {
		label = "Observations"
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "# %s\n\n", label)
	for _, c := range candidates {
		if path.Dir(c.path) != dir {
			continue
		}
		fmt.Fprintf(&b, "- [%s](%s)\n", escapeLinkText(c.titleOrID()), path.Base(c.path))
	}
	return b.Bytes(), nil
}

func conceptCountLabel(n int) string {
	if n == 1 {
		return "1 concept"
	}
	return fmt.Sprintf("%d concepts", n)
}

var okfActorPattern = regexp.MustCompile(`^([^\s/:]+/\S+|[A-Za-z][A-Za-z0-9+.-]*:\S+)$`)

func okfActor(value string) string {
	v := strings.TrimSpace(value)
	if v == "" {
		return ""
	}
	if okfActorPattern.MatchString(v) {
		return v
	}
	collapsed := strings.Join(strings.Fields(v), "-")
	if collapsed == "" {
		collapsed = "unknown"
	}
	return "agent:" + collapsed
}

func escapeLinkText(value string) string {
	replacer := strings.NewReplacer("\r", " ", "\n", " ", "[", "(", "]", ")")
	return replacer.Replace(value)
}

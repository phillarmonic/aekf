package okf

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/phillarmonic/aekf/aekf"
)

// ImportOptions controls how an OKF bundle projects into a new AEKF journal.
type ImportOptions struct {
	// Now is the clock sample used for new import records and for dropping
	// future verification events. Zero uses the latest valid timestamp in the
	// bundle, or the Unix epoch when the bundle has none, so output stays
	// deterministic.
	Now time.Time
	// Agent is the journal agent id. Empty infers the single exported
	// x-aekf-id namespace when present, otherwise "import".
	Agent string
}

// ImportFinding is one deterministic note in the import report. It records
// metadata, source detail, or unsupported constructs left behind, plus any
// repaired identity or dead reference.
type ImportFinding struct {
	Path    string
	Field   string
	Message string
}

// ImportResult is a new AEKF journal plus its deterministic import report.
type ImportResult struct {
	Counts   map[string]int
	Agent    string
	Journal  []byte
	Findings []ImportFinding
	Records  int
}

type importShell struct {
	concept    *Concept
	path       string
	xID        string
	fID        string
	primaryID  string
	factualIDs []string
	restored   bool
	deprecated bool
}

type importActor struct {
	id    string
	value string
}

type importBlock struct {
	text  string
	start int
	end   int
}

type importAllocator struct {
	used  map[string]bool
	agent string
}

func newImportAllocator(agent string) *importAllocator {
	return &importAllocator{agent: agent, used: map[string]bool{}}
}

func (a *importAllocator) reserveLocal(local string) {
	a.used[local] = true
}

func (a *importAllocator) next(prefix string) string {
	for n := 1; ; n++ {
		local := prefix + strconv.Itoa(n)
		if !a.used[local] {
			a.used[local] = true
			return a.agent + "." + local
		}
	}
}

// Import reads the OKF bundle at root and projects it into one new AEKF
// journal. Bundle content is treated as escaped data; nothing in the bundle
// is executed and no confidence value is invented.
func Import(root string, opts ImportOptions) (*ImportResult, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	b, err := Open(abs)
	if err != nil {
		return nil, fmt.Errorf("okf: open bundle: %w", err)
	}
	osRoot, err := os.OpenRoot(abs)
	if err != nil {
		return nil, fmt.Errorf("okf: open bundle root: %w", err)
	}
	defer func() { _ = osRoot.Close() }()

	findings := make([]ImportFinding, 0, len(b.Findings)+16)
	for _, f := range b.Findings {
		findings = append(findings, ImportFinding{Path: f.Path, Field: f.Field, Message: f.Message})
	}
	addFinding := func(pathValue, field, message string) {
		findings = append(findings, ImportFinding{Path: pathValue, Field: field, Message: message})
	}
	addRootReports := func() {
		if title := strings.TrimSpace(b.Metadata.Title); title != "" {
			addFinding("index.md", "title", "bundle metadata title "+strconv.Quote(title)+" kept in report")
		}
		if desc := strings.TrimSpace(b.Metadata.Description); desc != "" {
			addFinding("index.md", "description", "bundle metadata description kept in report")
		}
		if lic := strings.TrimSpace(b.Metadata.License); lic != "" {
			addFinding("index.md", "license", "bundle license "+strconv.Quote(lic)+" declared; no journal field carries it")
		}
		extraKeys := make([]string, 0, len(b.Metadata.Extra))
		for k := range b.Metadata.Extra {
			extraKeys = append(extraKeys, k)
		}
		sort.Strings(extraKeys)
		for _, k := range extraKeys {
			addFinding("index.md", k, "bundle metadata extension dropped")
		}
		for _, idxPath := range b.Indexes {
			if idxPath == "index.md" {
				continue
			}
			addFinding(idxPath, "", "subdirectory index skipped; indexes carry no journal state")
		}
		for _, logPath := range b.Logs {
			addFinding(logPath, "", "log skipped; logs carry no journal state")
		}
	}
	addRootReports()

	importable := make([]*Concept, 0, len(b.Concepts))
	for i := range b.Concepts {
		c := &b.Concepts[i]
		status := strings.ToLower(strings.TrimSpace(c.Status))
		if status == "" {
			status = "stable"
		}
		if status != "stable" && status != "deprecated" {
			msg := fmt.Sprintf("skipped concept with status %q", c.Status)
			if strings.TrimSpace(c.SupersededBy) != "" {
				msg += " (superseded_by=" + strings.TrimSpace(c.SupersededBy) + ")"
			}
			addFinding(c.Path, "status", msg)
			continue
		}
		importable = append(importable, c)
	}

	agent := strings.TrimSpace(opts.Agent)
	if agent == "" {
		agent = inferImportAgent(importable)
	}
	if _, ok := aekf.ParseRecordID(agent + ".a"); !ok {
		return nil, fmt.Errorf("okf: invalid journal agent id %q", agent)
	}

	now := opts.Now.UTC()
	if opts.Now.IsZero() {
		now = bundleDefaultNow(importable)
	}

	rawFiles := map[string][]byte{}
	digests := map[string]string{}
	for _, c := range importable {
		data, readErr := readBundleFile(osRoot, c.Path)
		if readErr != nil {
			return nil, fmt.Errorf("okf: hash %s: %w", c.Path, readErr)
		}
		rawFiles[c.Path] = data
		sum := sha256.Sum256(data)
		digests[c.Path] = hex.EncodeToString(sum[:])
	}
	assetSet := map[string]bool{}
	for _, assetPath := range b.Assets {
		digest, hashErr := hashBundleFile(osRoot, assetPath)
		if hashErr != nil {
			return nil, fmt.Errorf("okf: hash %s: %w", assetPath, hashErr)
		}
		digests[assetPath] = digest
		assetSet[assetPath] = true
	}

	alloc := newImportAllocator(agent)
	preservedOwner := map[string]string{}
	for _, c := range importable {
		if !hasAEKFKeys(c) {
			continue
		}
		rawID := extraString(c, "x-aekf-id")
		if rawID == "" {
			continue
		}
		parsed, ok := aekf.ParseRecordID(rawID)
		if !ok {
			continue
		}
		if parsed.Namespaced() && parsed.Agent != agent {
			continue
		}
		if _, exists := preservedOwner[parsed.Local]; !exists {
			preservedOwner[parsed.Local] = c.Path
			alloc.reserveLocal(parsed.Local)
		}
	}

	shells := make([]*importShell, 0, len(importable))
	shellByPath := make(map[string]*importShell, len(importable))
	for _, c := range importable {
		status := strings.ToLower(strings.TrimSpace(c.Status))
		if status == "" {
			status = "stable"
		}
		sh := &importShell{
			concept:    c,
			path:       c.Path,
			deprecated: status == "deprecated",
			restored:   hasAEKFKeys(c),
		}
		sh.xID = alloc.next("x")
		sh.fID = alloc.next("f")
		shells = append(shells, sh)
		shellByPath[c.Path] = sh
	}
	explID := alloc.next("e")

	jb := &importBuilder{
		alloc:            alloc,
		explID:           explID,
		agent:            agent,
		now:              now,
		shellByPath:      shellByPath,
		digests:          digests,
		assetSet:         assetSet,
		rawFiles:         rawFiles,
		preservedOwner:   preservedOwner,
		claimedPreserved: map[string]bool{},
		actorByValue:     map[string]string{},
		usedActorIDs:     map[string]bool{},
		findings:         &findings,
	}

	for _, sh := range shells {
		jb.reportDroppedMetadata(sh)
		if sh.restored {
			jb.buildRestored(sh)
		} else {
			jb.buildConcept(sh)
		}
	}

	// Markdown links become untyped references edges.
	for _, sh := range shells {
		jb.buildLinks(sh)
	}
	// Deprecated and superseded concepts keep a native supersedes edge.
	for _, sh := range shells {
		jb.buildSupersedes(sh)
	}
	// Verifications declare independent actors and append current checks.
	for _, sh := range shells {
		jb.buildVerifications(sh, opts.Now)
	}

	subjectPath := filepath.ToSlash(abs)
	if len(subjectPath) >= 2 && subjectPath[1] == ':' {
		subjectPath = "/" + subjectPath
	}
	subjectURI := (&url.URL{Scheme: "file", Path: subjectPath}).String()
	fpPaths := make([]string, 0, len(digests))
	for p := range digests {
		fpPaths = append(fpPaths, p)
	}
	sort.Strings(fpPaths)

	var out strings.Builder
	out.WriteString("@aekf|" + aekf.Version + "\n")
	out.WriteString(encodeJournalDirective("journal", agent))
	out.WriteString(encodeJournalDirective("def", "agent", agent, "agent:okf-import"))
	out.WriteString(encodeJournalDirective("def", "source", "okf", "okf-bundle"))
	for _, a := range jb.actorDefs {
		out.WriteString(encodeJournalDirective("def", "agent", a.id, a.value))
	}
	out.WriteString(encodeJournalDirective("subject", "okf", "HEAD", subjectURI))
	for _, p := range fpPaths {
		out.WriteString(encodeJournalDirective("fingerprint", "okf", p, "sha256:"+digests[p]))
	}
	out.WriteString("\n")
	out.WriteString(encodeJournalLine("E", explID, agent, formatCompact(now), "done", journalGoal(b, abs)) + "\n")

	var xLines, fLines []string
	for _, sh := range shells {
		c := sh.concept
		name := strings.TrimSpace(c.Title)
		if name == "" {
			name = c.ID
		}
		xLines = append(xLines, encodeJournalLine("X", sh.xID, "component", name, "loc:"+c.Path))
		fLines = append(fLines, encodeJournalLine("F", sh.fID, "sha256:"+digests[c.Path], "text/markdown", "loc:"+c.Path, name))
	}
	order := []string{"E"}
	for _, line := range xLines {
		out.WriteString(line + "\n")
		order = append(order, line)
	}
	for _, line := range fLines {
		out.WriteString(line + "\n")
		order = append(order, line)
	}
	for _, line := range jb.actionLines {
		out.WriteString(line + "\n")
		order = append(order, line)
	}
	for _, line := range jb.factualLines {
		out.WriteString(line + "\n")
		order = append(order, line)
	}
	for _, line := range jb.relationLines {
		out.WriteString(line + "\n")
		order = append(order, line)
	}

	counts := map[string]int{}
	for _, line := range order {
		typ, _, _ := strings.Cut(line, "|")
		counts[typ]++
	}

	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Path != findings[j].Path {
			return findings[i].Path < findings[j].Path
		}
		if findings[i].Field != findings[j].Field {
			return findings[i].Field < findings[j].Field
		}
		return findings[i].Message < findings[j].Message
	})
	dedup := findings[:0]
	for _, f := range findings {
		if n := len(dedup); n > 0 && dedup[n-1] == f {
			continue
		}
		dedup = append(dedup, f)
	}
	findings = dedup
	return &ImportResult{
		Journal:  []byte(out.String()),
		Agent:    agent,
		Records:  len(order),
		Counts:   counts,
		Findings: findings,
	}, nil
}

// WriteImport writes result to a new journal file. It refuses an existing path
// so an import never overwrites an existing journal or file.
func WriteImport(target string, result *ImportResult) error {
	if result == nil {
		return errors.New("okf: nil import result")
	}
	if len(result.Journal) == 0 {
		return errors.New("okf: import result has no journal bytes")
	}
	if strings.TrimSpace(target) == "" {
		return errors.New("okf: output path must not be empty")
	}
	if _, err := os.Lstat(target); err == nil {
		return fmt.Errorf("okf: output path %q already exists", target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if dir := filepath.Dir(target); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return err
		}
	}
	// #nosec G304 -- target is the explicit new output journal path
	file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.Write(result.Journal); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

type importBuilder struct {
	alloc            *importAllocator
	explID           string
	agent            string
	now              time.Time
	actorByValue     map[string]string
	usedActorIDs     map[string]bool
	shellByPath      map[string]*importShell
	digests          map[string]string
	assetSet         map[string]bool
	rawFiles         map[string][]byte
	preservedOwner   map[string]string
	claimedPreserved map[string]bool
	findings         *[]ImportFinding
	actorDefs        []importActor
	actionLines      []string
	factualLines     []string
	relationLines    []string
}

func (jb *importBuilder) addFinding(pathValue, field, message string) {
	*jb.findings = append(*jb.findings, ImportFinding{Path: pathValue, Field: field, Message: message})
}

func (jb *importBuilder) trailingFor(c *Concept) []string {
	var tags []string
	for _, tag := range c.Tags {
		if strings.TrimSpace(tag) == "" {
			continue
		}
		tags = append(tags, "topic="+tag)
	}
	if c.Generated != nil && c.Generated.At.Present {
		if c.Generated.At.Valid {
			tags = append(tags, "at="+formatCompact(c.Generated.At.Time))
		} else {
			jb.addFinding(c.Path, "generated.at", fmt.Sprintf("malformed timestamp %q dropped", c.Generated.At.Raw))
		}
	}
	if c.StaleAfter.Present {
		if c.StaleAfter.Valid {
			tags = append(tags, "stale_after="+formatCompact(c.StaleAfter.Time))
		} else {
			jb.addFinding(c.Path, "stale_after", fmt.Sprintf("malformed deadline %q dropped instead of importing as fresh", c.StaleAfter.Raw))
		}
	}
	return tags
}

func (jb *importBuilder) createObservation(sh *importShell, text string, evidence []string, locToken string) string {
	return jb.createObservationWithID(sh, jb.alloc.next("o"), text, evidence, locToken)
}

func (jb *importBuilder) createObservationWithID(sh *importShell, obsID, text string, evidence []string, locToken string) string {
	text = normalizeImportedText(text)
	if text == "" {
		return ""
	}
	evidence = dropEmptyStrings(evidence)
	if len(evidence) == 0 {
		evidence = []string{sh.fID}
	}
	actionID := jb.alloc.next("a")
	target := locToken
	if target == "" {
		target = "loc:" + sh.path
	}
	jb.actionLines = append(jb.actionLines, encodeJournalLine("A", actionID, jb.explID, "read", "okf", target, "done"))
	fields := []string{obsID, jb.explID, actionID, strings.Join(evidence, ","), text}
	fields = append(fields, jb.trailingFor(sh.concept)...)
	jb.factualLines = append(jb.factualLines, encodeJournalLine("O", fields...))
	sh.factualIDs = append(sh.factualIDs, obsID)
	if sh.primaryID == "" {
		sh.primaryID = obsID
	}
	return obsID
}

func (jb *importBuilder) createClaim(sh *importShell, text, confidence, status string, evidence []string, locToken string) string {
	text = normalizeImportedText(text)
	if text == "" {
		return ""
	}
	evidence = dropEmptyStrings(evidence)
	if len(evidence) == 0 {
		evidence = []string{sh.fID}
	}
	_ = locToken
	claimID := jb.alloc.next("c")
	fields := []string{claimID, jb.explID, strings.Join(evidence, ","), text, confidence, status}
	fields = append(fields, jb.trailingFor(sh.concept)...)
	jb.factualLines = append(jb.factualLines, encodeJournalLine("C", fields...))
	sh.factualIDs = append(sh.factualIDs, claimID)
	if sh.primaryID == "" {
		sh.primaryID = claimID
	}
	return claimID
}

func (jb *importBuilder) buildRestored(sh *importShell) {
	c := sh.concept
	isObservation := c.Type == "Observation"
	prefix := "c"
	if isObservation {
		prefix = "o"
	}
	recordID := jb.restoredID(sh, extraString(c, "x-aekf-id"), prefix)
	text := stripExportBody(c.Body)
	if text == "" {
		text = strings.TrimSpace(c.Description)
	}
	if text == "" {
		text = strings.TrimSpace(c.Title)
	}
	evidence := []string{sh.fID}
	for i := range c.Sources {
		if token, ok := jb.resolveSource(c, &c.Sources[i], i); ok {
			evidence = appendUniqueStrings(evidence, token)
		}
	}
	if resource := strings.TrimSpace(c.Resource); resource != "" && isImportedURL(resource) {
		evidence = appendUniqueStrings(evidence, resource)
	}
	confidence := ""
	if _, present := extraRaw(c, "x-aekf-confidence"); present {
		value := extraString(c, "x-aekf-confidence")
		if value != "" {
			switch {
			case !validImportedConfidence(value):
				jb.addFinding(c.Path, "x-aekf-confidence", fmt.Sprintf("confidence %q is not a number in [0,1] and was dropped", value))
			case isObservation:
				jb.addFinding(c.Path, "x-aekf-confidence", "confidence dropped because observations carry no confidence field")
			default:
				confidence = value
			}
		}
	}
	if isObservation {
		jb.createObservationWithID(sh, recordID, text, evidence, "loc:"+c.Path)
		return
	}
	status := "current"
	if sh.deprecated {
		status = "superseded"
	}
	claimID := recordID
	fields := []string{claimID, jb.explID, strings.Join(evidence, ","), normalizeImportedText(text), confidence, status}
	fields = append(fields, jb.trailingFor(c)...)
	jb.factualLines = append(jb.factualLines, encodeJournalLine("C", fields...))
	sh.factualIDs = append(sh.factualIDs, claimID)
	if sh.primaryID == "" {
		sh.primaryID = claimID
	}
}

func (jb *importBuilder) restoredID(sh *importShell, raw, prefix string) string {
	if raw != "" {
		parsed, ok := aekf.ParseRecordID(raw)
		switch {
		case !ok:
			jb.addFinding(sh.path, "x-aekf-id", fmt.Sprintf("identity hint %q is not an AEKF id; allocated a new id", raw))
		case parsed.Namespaced() && parsed.Agent != jb.agent:
			jb.addFinding(sh.path, "x-aekf-id", fmt.Sprintf("identity hint %q belongs to agent %s, not %s; allocated a new id", raw, parsed.Agent, jb.agent))
		default:
			candidate := raw
			if !parsed.Namespaced() {
				candidate = jb.agent + "." + parsed.Local
			}
			if owner, exists := jb.preservedOwner[parsed.Local]; exists && owner == sh.path && !jb.claimedPreserved[parsed.Local] {
				jb.claimedPreserved[parsed.Local] = true
				return candidate
			}
			jb.addFinding(sh.path, "x-aekf-id", fmt.Sprintf("identity hint %q is already used by another concept; allocated a new id", raw))
		}
	}
	return jb.alloc.next(prefix)
}

func (jb *importBuilder) buildConcept(sh *importShell) {
	c := sh.concept
	raw := jb.rawFiles[c.Path]
	offset, descLine, titleLine := frontmatterLines(raw)
	claimStatus := "current"
	if sh.deprecated {
		claimStatus = "superseded"
	}
	resourceToken := ""
	if resource := strings.TrimSpace(c.Resource); resource != "" && isImportedURL(resource) {
		resourceToken = resource
	}
	if desc := strings.TrimSpace(c.Description); desc != "" {
		evidence := []string{sh.fID}
		if descLine > 0 {
			evidence = append(evidence, locToken(c.Path, descLine, descLine))
		}
		if resourceToken != "" {
			evidence = appendUniqueStrings(evidence, resourceToken)
		}
		loc := "loc:" + c.Path
		if descLine > 0 {
			loc = locToken(c.Path, descLine, descLine)
		}
		jb.createObservation(sh, desc, evidence, loc)
	}
	blocks := splitMarkdownBlocks(c.Body)
	for _, block := range blocks {
		actualStart := offset + block.start
		actualEnd := offset + block.end
		loc := locToken(c.Path, actualStart, actualEnd)
		labels := footnoteLabelsInRange(c.FootnoteRefs, block.start, block.end)
		var citations []string
		seenLabel := map[string]bool{}
		for _, label := range labels {
			if seenLabel[label] {
				continue
			}
			seenLabel[label] = true
			idx := -1
			for i := range c.Sources {
				if strings.TrimSpace(c.Sources[i].ID) == label {
					idx = i
					break
				}
			}
			if idx < 0 {
				jb.addFinding(c.Path, "footnotes", fmt.Sprintf("footnote %q has no matching source; paragraph imported as observation", label))
				continue
			}
			if token, ok := jb.resolveSource(c, &c.Sources[idx], idx); ok {
				citations = appendUniqueStrings(citations, token)
			}
		}
		if len(labels) > 0 && len(citations) > 0 {
			text := strings.TrimSpace(stripFootnoteMarkers(block.text))
			if text == "" {
				text = strings.TrimSpace(block.text)
			}
			evidence := []string{sh.fID, loc}
			evidence = append(evidence, citations...)
			if resourceToken != "" {
				evidence = appendUniqueStrings(evidence, resourceToken)
			}
			jb.createClaim(sh, text, "", claimStatus, evidence, loc)
			continue
		}
		evidence := []string{sh.fID, loc}
		if resourceToken != "" {
			evidence = appendUniqueStrings(evidence, resourceToken)
		}
		jb.createObservation(sh, block.text, evidence, loc)
	}
	if len(sh.factualIDs) == 0 && strings.TrimSpace(c.Title) != "" {
		evidence := []string{sh.fID}
		loc := "loc:" + c.Path
		if titleLine > 0 {
			evidence = append(evidence, locToken(c.Path, titleLine, titleLine))
			loc = locToken(c.Path, titleLine, titleLine)
		}
		if resourceToken != "" {
			evidence = appendUniqueStrings(evidence, resourceToken)
		}
		jb.createObservation(sh, c.Title, evidence, loc)
	}
}

func (jb *importBuilder) reportDroppedMetadata(sh *importShell) {
	c := sh.concept
	switch c.Type {
	case "Observation", "Claim":
	default:
		jb.addFinding(c.Path, "type", fmt.Sprintf("type %q mapped to Claim", c.Type))
	}
	if strings.TrimSpace(c.Runtime) != "" {
		jb.addFinding(c.Path, "runtime", "computation contract dropped; nothing executed or attested")
	}
	if len(c.Parameters) > 0 {
		jb.addFinding(c.Path, "parameters", "computation parameters dropped; nothing executed or attested")
	}
	if strings.TrimSpace(c.Computation) != "" {
		jb.addFinding(c.Path, "computation", "computation contract dropped; nothing executed or attested")
	}
	if c.Executor != nil {
		jb.addFinding(c.Path, "executor", "executor contract dropped; nothing executed or attested")
	}
	if c.Attester != nil {
		jb.addFinding(c.Path, "attester", "attester contract dropped; nothing executed or attested")
	}
	if c.UsageWindow != nil {
		jb.addFinding(c.Path, "usage_window", "usage window dropped")
	}
	if resource := strings.TrimSpace(c.Resource); resource != "" && !isImportedURL(resource) {
		jb.addFinding(c.Path, "resource", fmt.Sprintf("resource %q is not an HTTP(S) or repo:// URI and was dropped", resource))
	}
	for i := range c.Sources {
		src := &c.Sources[i]
		prefix := fmt.Sprintf("sources[%d]", i)
		if strings.TrimSpace(src.Title) != "" {
			jb.addFinding(c.Path, prefix+".title", "source title dropped")
		}
		if strings.TrimSpace(src.Author) != "" {
			jb.addFinding(c.Path, prefix+".author", "source author dropped")
		}
		if src.UsageCount != nil {
			jb.addFinding(c.Path, prefix+".usage_count", "source usage count dropped")
		}
		if src.LastModified.Present {
			jb.addFinding(c.Path, prefix+".last_modified", "source last_modified dropped")
		}
		if src.UsageWindow != nil {
			jb.addFinding(c.Path, prefix+".usage_window", "source usage window dropped")
		}
	}
	keys := make([]string, 0, len(c.Extra))
	for k := range c.Extra {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		switch k {
		case "x-aekf-id", "x-aekf-confidence", "x-aekf-freshness", "x-aekf-relations":
		default:
			jb.addFinding(c.Path, k, "extension key dropped")
		}
	}
	if _, present := extraRaw(c, "x-aekf-freshness"); present {
		jb.addFinding(c.Path, "x-aekf-freshness", "historical freshness metadata ignored; freshness recomputed on read")
	}
	if _, present := extraRaw(c, "x-aekf-relations"); present {
		jb.addFinding(c.Path, "x-aekf-relations", "typed relation metadata dropped; Markdown links import as references")
	}
	if c.Generated != nil {
		msg := "original author " + strconv.Quote(c.Generated.By)
		if c.Generated.At.Valid {
			msg += " at " + c.Generated.At.Time.UTC().Format(time.RFC3339)
		}
		jb.addFinding(c.Path, "generated", msg+" kept in report")
	}
	if !sh.restored && strings.TrimSpace(c.Title) != "" && (strings.TrimSpace(c.Description) != "" || strings.TrimSpace(c.Body) != "") {
		jb.addFinding(c.Path, "title", "display title dropped")
	}
}

func (jb *importBuilder) resolveSource(c *Concept, src *Source, index int) (string, bool) {
	ref := src.ResourceRef
	if ref.External {
		raw := strings.TrimSpace(src.Resource)
		if isImportedURL(raw) {
			return raw, true
		}
		jb.addFinding(c.Path, fmt.Sprintf("sources[%d].resource", index), fmt.Sprintf("external filesystem or unsupported reference %q was left unread and dropped", raw))
		return "", false
	}
	if ref.Escape {
		jb.addFinding(c.Path, fmt.Sprintf("sources[%d].resource", index), fmt.Sprintf("reference %q leaves the bundle root and was dropped", src.Resource))
		return "", false
	}
	targetPath := ref.Path
	if targetShell, ok := jb.shellByPath[targetPath]; ok && targetShell != nil {
		return targetShell.fID, true
	}
	if jb.assetSet[targetPath] {
		return "loc:" + targetPath, true
	}
	jb.addFinding(c.Path, fmt.Sprintf("sources[%d].resource", index), fmt.Sprintf("unresolvable bundle source %q was dropped", src.Resource))
	return "", false
}

func (jb *importBuilder) buildLinks(sh *importShell) {
	c := sh.concept
	srcID := sh.primaryID
	if srcID == "" {
		srcID = sh.xID
	}
	seenLinks := map[string]bool{}
	for i := range c.Links {
		link := &c.Links[i]
		rawTarget := strings.TrimSpace(link.Raw)
		if rawTarget == "" {
			continue
		}
		var targetID string
		ref := link.Reference
		switch {
		case ref.External:
			if !isImportedURL(rawTarget) {
				jb.addFinding(c.Path, fmt.Sprintf("links[%d]", i), fmt.Sprintf("unsupported external reference %q dropped", rawTarget))
				continue
			}
			targetID = rawTarget
		case ref.Escape:
			jb.addFinding(c.Path, fmt.Sprintf("links[%d]", i), fmt.Sprintf("link %q leaves the bundle root and was dropped", rawTarget))
			continue
		default:
			targetShell, ok := jb.shellByPath[ref.Path]
			if !ok || targetShell == nil {
				jb.addFinding(c.Path, fmt.Sprintf("links[%d]", i), fmt.Sprintf("unresolvable in-bundle link %q dropped", rawTarget))
				continue
			}
			targetID = targetShell.primaryID
			if targetID == "" {
				targetID = targetShell.xID
			}
		}
		if targetID == "" || targetID == srcID {
			continue
		}
		key := srcID + "\x00" + targetID
		if seenLinks[key] {
			continue
		}
		seenLinks[key] = true
		jb.addRelation(srcID, "references", targetID, "", "")
	}
}

func (jb *importBuilder) buildSupersedes(sh *importShell) {
	c := sh.concept
	if !sh.deprecated && strings.TrimSpace(c.SupersededBy) == "" {
		return
	}
	oldID := sh.primaryID
	if oldID == "" {
		oldID = sh.xID
	}
	if strings.TrimSpace(c.SupersededBy) == "" {
		jb.addFinding(c.Path, "superseded_by", "deprecated concept has no replacement hint")
		return
	}
	ref := c.SupersededByRef
	if ref.External {
		jb.addFinding(c.Path, "superseded_by", fmt.Sprintf("replacement hint %q is external and was not mapped", c.SupersededBy))
		return
	}
	if ref.Escape {
		jb.addFinding(c.Path, "superseded_by", fmt.Sprintf("replacement hint %q leaves the bundle root and was dropped", c.SupersededBy))
		return
	}
	replacement, ok := jb.shellByPath[ref.Path]
	if !ok || replacement == nil {
		jb.addFinding(c.Path, "superseded_by", fmt.Sprintf("replacement hint %q names a concept that was not imported", c.SupersededBy))
		return
	}
	newID := replacement.primaryID
	if newID == "" {
		newID = replacement.xID
	}
	if oldID != "" && newID != "" && oldID != newID {
		jb.addRelation(newID, "supersedes", oldID, "", "")
	}
}

func (jb *importBuilder) buildVerifications(sh *importShell, requestedNow time.Time) {
	c := sh.concept
	if len(c.Verified) == 0 {
		return
	}
	if len(sh.factualIDs) == 0 {
		jb.addFinding(c.Path, "verified", "verification events dropped because the concept produced no O/C record")
		return
	}
	for i, v := range c.Verified {
		by := strings.TrimSpace(v.By)
		if by == "" {
			jb.addFinding(c.Path, fmt.Sprintf("verified[%d]", i), "incomplete verification event dropped")
			continue
		}
		if c.Generated != nil && sameImportedIdentity(c.Generated.By, by) {
			jb.addFinding(c.Path, fmt.Sprintf("verified[%d]", i), "self verification event dropped")
			continue
		}
		if c.Generated != nil && c.Generated.At.Valid && v.At.Time.Before(c.Generated.At.Time) {
			jb.addFinding(c.Path, fmt.Sprintf("verified[%d]", i), "verification event precedes the concept creation time and was dropped")
			continue
		}
		if !requestedNow.IsZero() && v.At.Time.After(jb.now) {
			jb.addFinding(c.Path, fmt.Sprintf("verified[%d]", i), "future verification event dropped for the requested clock")
			continue
		}
		if _, usable := aekf.ActorKindOf(by); !usable {
			jb.addFinding(c.Path, fmt.Sprintf("verified[%d]", i), fmt.Sprintf("verifier identity %q is incomplete and was dropped", by))
			continue
		}
		actorID, ok := jb.actorByValue[by]
		if !ok {
			actorID = jb.nextActorID()
			jb.actorByValue[by] = actorID
			jb.actorDefs = append(jb.actorDefs, importActor{id: actorID, value: by})
		}
		stamp := formatCompact(v.At.Time)
		for _, targetID := range sh.factualIDs {
			jb.addRelation(actorID, "verifies", targetID, "", stamp)
		}
	}
}

func (jb *importBuilder) nextActorID() string {
	for n := 1; ; n++ {
		id := "verifier" + strconv.Itoa(n)
		if id == jb.agent || jb.usedActorIDs[id] {
			continue
		}
		jb.usedActorIDs[id] = true
		return id
	}
}

func (jb *importBuilder) addRelation(source, relType, target, confidence, at string) {
	id := jb.alloc.next("r")
	fields := []string{id, source, relType, target, confidence}
	if at != "" {
		fields = append(fields, "at="+at)
	}
	jb.relationLines = append(jb.relationLines, encodeJournalLine("R", fields...))
}

func encodeJournalField(value string) string {
	if !strings.ContainsAny(value, "\\\n|") {
		return value
	}
	var b strings.Builder
	b.Grow(len(value) + 8)
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '\\':
			b.WriteString("\\\\")
		case '|':
			b.WriteString("\\|")
		case '\n':
			b.WriteString("\\n")
		default:
			b.WriteByte(value[i])
		}
	}
	return b.String()
}

func encodeJournalLine(recordType string, fields ...string) string {
	parts := make([]string, 0, len(fields)+1)
	parts = append(parts, encodeJournalField(recordType))
	for _, f := range fields {
		parts = append(parts, encodeJournalField(f))
	}
	return strings.Join(parts, "|")
}

func encodeJournalDirective(name string, args ...string) string {
	var b strings.Builder
	b.WriteString("@")
	b.WriteString(encodeJournalField(name))
	for _, a := range args {
		b.WriteByte('|')
		b.WriteString(encodeJournalField(a))
	}
	b.WriteByte('\n')
	return b.String()
}

func normalizeImportedText(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	return strings.TrimSpace(value)
}

func formatCompact(t time.Time) string {
	return t.UTC().Format("20060102T150405Z")
}

func inferImportAgent(concepts []*Concept) string {
	agent := ""
	valid := true
	for _, c := range concepts {
		if !hasAEKFKeys(c) {
			continue
		}
		rawID := extraString(c, "x-aekf-id")
		if rawID == "" {
			continue
		}
		parsed, ok := aekf.ParseRecordID(rawID)
		if !ok || !parsed.Namespaced() {
			valid = false
			continue
		}
		if agent == "" {
			agent = parsed.Agent
		} else if agent != parsed.Agent {
			return "import"
		}
	}
	if agent != "" && valid {
		return agent
	}
	return "import"
}

func bundleDefaultNow(concepts []*Concept) time.Time {
	var latest time.Time
	consider := func(t time.Time) {
		if t.After(latest) {
			latest = t
		}
	}
	for _, c := range concepts {
		if c.Generated != nil && c.Generated.At.Valid {
			consider(c.Generated.At.Time)
		}
		for _, v := range c.Verified {
			if v.At.Valid {
				consider(v.At.Time)
			}
		}
		for _, src := range c.Sources {
			if src.LastModified.Valid {
				consider(src.LastModified.Time)
			}
		}
	}
	if latest.IsZero() {
		return time.Unix(0, 0).UTC()
	}
	return latest.UTC()
}

func journalGoal(b *Bundle, abs string) string {
	title := strings.TrimSpace(b.Metadata.Title)
	if title == "" {
		title = filepath.Base(abs)
	}
	return "Import OKF bundle " + title
}

func readBundleFile(root *os.Root, rel string) ([]byte, error) {
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, DefaultMaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > DefaultMaxFileBytes {
		return nil, fmt.Errorf("file exceeds the %d byte limit", DefaultMaxFileBytes)
	}
	return data, nil
}

func hashBundleFile(root *os.Root, rel string) (string, error) {
	f, err := root.Open(rel)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, DefaultMaxFileBytes+1)); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func hasAEKFKeys(c *Concept) bool {
	for k := range c.Extra {
		if strings.HasPrefix(k, "x-aekf-") {
			return true
		}
	}
	return false
}

func extraRaw(c *Concept, key string) (any, bool) {
	v, ok := c.Extra[key]
	return v, ok
}

func extraString(c *Concept, key string) string {
	v, ok := c.Extra[key]
	if !ok || v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	default:
		return ""
	}
}

func validImportedConfidence(value string) bool {
	v, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	return err == nil && v >= 0 && v <= 1
}

func sameImportedIdentity(a, b string) bool {
	return strings.TrimSpace(a) == strings.TrimSpace(b)
}

func isImportedURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "repo":
		return true
	default:
		return false
	}
}

func stripExportBody(body string) string {
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if body == "" {
		return ""
	}
	cut := -1
	if strings.HasPrefix(body, "Evidence: ") {
		cut = 0
	}
	if idx := strings.Index(body, "\n\nEvidence:"); idx >= 0 && (cut < 0 || idx < cut) {
		cut = idx
	}
	if idx := findExportRelationAppendix(body); idx >= 0 && (cut < 0 || idx < cut) {
		cut = idx
	}
	if cut >= 0 {
		body = body[:cut]
	}
	return strings.TrimSpace(body)
}

func findExportRelationAppendix(body string) int {
	offset := 0
	for {
		idx := strings.Index(body[offset:], "\n\n")
		if idx < 0 {
			return -1
		}
		start := offset + idx + 2
		line := body[start:]
		if end := strings.IndexByte(line, '\n'); end >= 0 {
			line = line[:end]
		}
		if isExportRelationLine(strings.TrimSpace(line)) {
			return offset + idx
		}
		offset = start
	}
}

func isExportRelationLine(line string) bool {
	if strings.HasPrefix(line, "This record ") && strings.HasSuffix(line, ").") {
		return true
	}
	return strings.HasPrefix(line, "[") && strings.Contains(line, "](") && strings.HasSuffix(line, " this record.")
}

func splitMarkdownBlocks(body string) []importBlock {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	lines := strings.Split(body, "\n")
	var out []importBlock
	i := 0
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			i++
			continue
		}
		if isFootnoteDefinition(line) {
			i++
			for i < len(lines) && (strings.HasPrefix(lines[i], "    ") || strings.HasPrefix(lines[i], "\t")) {
				i++
			}
			continue
		}
		if strings.HasPrefix(strings.TrimLeft(line, " \t"), "#") {
			i++
			continue
		}
		if isHorizontalRule(trimmed) {
			i++
			continue
		}
		if fenceChar, fenceLen, ok := fenceOpen(trimmed); ok {
			start := i
			i++
			for i < len(lines) {
				closed := false
				if ch, n := fencePrefix(strings.TrimSpace(lines[i])); ch == fenceChar && n >= fenceLen {
					closed = true
				}
				i++
				if closed {
					break
				}
			}
			text := strings.TrimSpace(strings.Join(lines[start:i], "\n"))
			if text != "" {
				out = append(out, importBlock{text: text, start: start + 1, end: i})
			}
			continue
		}
		start := i
		var blockLines []string
		for i < len(lines) {
			cur := lines[i]
			if strings.TrimSpace(cur) == "" || isFootnoteDefinition(cur) {
				break
			}
			if i > start && strings.HasPrefix(strings.TrimLeft(cur, " \t"), "#") {
				break
			}
			blockLines = append(blockLines, cur)
			i++
		}
		text := strings.TrimSpace(strings.Join(blockLines, "\n"))
		if text != "" {
			out = append(out, importBlock{text: text, start: start + 1, end: i})
		}
		if i == start {
			i++
		}
	}
	return out
}

var footnoteDefinitionPattern = regexp.MustCompile(`^[ ]{0,3}\[\^[^\]]+\]:`)

func isFootnoteDefinition(line string) bool {
	return footnoteDefinitionPattern.MatchString(line)
}

func isHorizontalRule(trimmed string) bool {
	if len(trimmed) < 3 {
		return false
	}
	ch := trimmed[0]
	if ch != '-' && ch != '*' && ch != '_' {
		return false
	}
	count := 0
	for i := 0; i < len(trimmed); i++ {
		switch trimmed[i] {
		case ch:
			count++
		case ' ', '\t':
		default:
			return false
		}
	}
	return count >= 3
}

func fenceOpen(trimmed string) (byte, int, bool) {
	ch, n := fencePrefix(trimmed)
	if n < 3 {
		return 0, 0, false
	}
	return ch, n, true
}

func fencePrefix(trimmed string) (byte, int) {
	if len(trimmed) < 3 || (trimmed[0] != '`' && trimmed[0] != '~') {
		return 0, 0
	}
	ch := trimmed[0]
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	return ch, n
}

var footnoteRefPattern = regexp.MustCompile(`\[\^[^\]]+\]`)

func stripFootnoteMarkers(text string) string {
	return strings.TrimSpace(footnoteRefPattern.ReplaceAllString(text, ""))
}

func footnoteLabelsInRange(refs []FootnoteRef, start, end int) []string {
	var labels []string
	for _, ref := range refs {
		if ref.Line >= start && ref.Line <= end {
			labels = append(labels, ref.Label)
		}
	}
	return labels
}

func frontmatterLines(raw []byte) (offset, descriptionLine, titleLine int) {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return 0, 0, 0
	}
	for i := 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "---" {
			return i + 1, descriptionLine, titleLine
		}
		if strings.HasPrefix(trimmed, "description:") && descriptionLine == 0 {
			descriptionLine = i + 1
		}
		if strings.HasPrefix(trimmed, "title:") && titleLine == 0 {
			titleLine = i + 1
		}
	}
	return len(lines), descriptionLine, titleLine
}

func locToken(conceptPath string, startLine, endLine int) string {
	if startLine <= 0 {
		return "loc:" + conceptPath
	}
	if endLine <= startLine {
		return fmt.Sprintf("loc:%s#L%d", conceptPath, startLine)
	}
	return fmt.Sprintf("loc:%s#L%d-L%d", conceptPath, startLine, endLine)
}

func appendUniqueStrings(list []string, value string) []string {
	if slices.Contains(list, value) {
		return list
	}
	return append(list, value)
}

func dropEmptyStrings(list []string) []string {
	out := list[:0]
	for _, s := range list {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

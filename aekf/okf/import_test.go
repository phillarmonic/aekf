package okf

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/stale"
)

func lintImportedJournal(t *testing.T, data []byte) (*aekf.Document, []aekf.Issue) {
	t.Helper()
	doc, issues, err := aekf.Lint(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("lint imported journal: %v", err)
	}
	for _, issue := range issues {
		if issue.Sev == aekf.SevError {
			t.Fatalf("imported journal has lint error: %#v", issue)
		}
	}
	return doc, issues
}

func recordByID(doc *aekf.Document, id string) (aekf.Record, bool) {
	for _, r := range doc.Records {
		if r.ID() == id {
			return r, true
		}
	}
	return aekf.Record{}, false
}

func recordType(doc *aekf.Document, typ string) []aekf.Record {
	var out []aekf.Record
	for _, r := range doc.Records {
		if r.Type == typ {
			out = append(out, r)
		}
	}
	return out
}

func trailingValue(rec aekf.Record, required int, key string) string {
	value := ""
	for _, f := range rec.Fields[required:] {
		if rest, ok := strings.CutPrefix(f, key+"="); ok {
			value = rest
		} else if key == "at" && !strings.Contains(f, "=") {
			value = f
		}
	}
	return value
}

func TestImportVendoredBundle(t *testing.T) {
	res, err := Import(filepath.Join("testdata", "acme_retail"), ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	doc, issues := lintImportedJournal(t, res.Journal)
	if len(issues) != 0 {
		t.Logf("import hints/warnings: %#v", issues)
	}
	if res.Agent != "import" {
		t.Fatalf("agent = %q, want import", res.Agent)
	}
	if len(recordType(doc, "X")) != 9 || len(recordType(doc, "F")) != 9 {
		t.Fatalf("entity/artifact counts = %d/%d, want 9/9", len(recordType(doc, "X")), len(recordType(doc, "F")))
	}
	claims := recordType(doc, "C")
	if len(claims) == 0 {
		t.Fatal("vendored bundle produced no claims")
	}
	for _, rec := range claims {
		proj, err := doc.ProjectRecord(rec)
		if err != nil {
			t.Fatal(err)
		}
		if proj.Fields["confidence"] != "" {
			t.Fatalf("claim %s invented confidence %q from a bundle with no confidence key", rec.ID(), proj.Fields["confidence"])
		}
		if strings.TrimSpace(proj.Fields["evidence"]) == "" {
			t.Fatalf("claim %s has empty evidence", rec.ID())
		}
	}
	foundComputationDrop := false
	for _, f := range res.Findings {
		if f.Path == "computations/gross-margin-period.md" && f.Field == "runtime" && strings.Contains(f.Message, "nothing executed or attested") {
			foundComputationDrop = true
		}
	}
	if !foundComputationDrop {
		t.Fatal("import report did not name the dropped computation contract")
	}
}

func TestImportRoundTripExportedClaims(t *testing.T) {
	doc := parseExportInput(t)
	exported, err := Export(doc, goldenExportOptions(t))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "bundle")
	if err = WriteExport(root, exported); err != nil {
		t.Fatal(err)
	}
	res, err := Import(root, ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Agent != "g1" {
		t.Fatalf("inferred agent = %q, want g1", res.Agent)
	}
	imported, _ := lintImportedJournal(t, res.Journal)

	expected := map[string]string{
		"g1.c1": "Entries expire using wall-clock time|0.92|current|20991231T000000Z",
		"g1.c2": "Write paths invalidate cache entries|0.8|current|",
		"g1.c4": "Newer expiry claim|0.9|current|",
	}
	for id, want := range expected {
		rec, ok := recordByID(imported, id)
		if !ok {
			t.Fatalf("exported claim %s missing after import", id)
		}
		if rec.Type != "C" {
			t.Fatalf("record %s type = %s, want C", id, rec.Type)
		}
		proj, err := imported.ProjectRecord(rec)
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Join([]string{
			proj.Fields["text"],
			proj.Fields["confidence"],
			proj.Fields["status"],
			trailingValue(rec, 6, "stale_after"),
		}, "|")
		if got != want {
			t.Fatalf("claim %s round trip = %q, want %q", id, got, want)
		}
	}

	checks := importedVerifications(imported, "g1.c1")
	wantChecks := map[string]string{
		"human:maya":      "20260701T120000Z",
		"process:nightly": "20260701T123000Z",
	}
	if !reflect.DeepEqual(checks, wantChecks) {
		t.Fatalf("verifications for g1.c1 = %#v, want %#v", checks, wantChecks)
	}
	foundGenerated := false
	foundSourceTitle := false
	for _, f := range res.Findings {
		if f.Path == "claims/g1.c1.md" && f.Field == "generated" && strings.Contains(f.Message, "original author") {
			foundGenerated = true
		}
		if f.Path == "claims/g1.c1.md" && f.Field == "sources[0].title" {
			foundSourceTitle = true
		}
	}
	if !foundGenerated || !foundSourceTitle {
		t.Fatalf("restored metadata findings missing generated=%v sourceTitle=%v: %#v", foundGenerated, foundSourceTitle, res.Findings)
	}
}

func TestImportLifecycleResourceAndMetadataReports(t *testing.T) {
	root := t.TempDir()
	writeTestBundleFile(t, root, "index.md", "---\nokf_version: \"0.3\"\ntitle: Lifecycle\n---\n\n# Lifecycle\n")
	writeTestBundleFile(t, root, "old.md", strings.Join([]string{
		"---",
		"type: Note",
		"title: Old heading",
		"resource: /old.md",
		"status: deprecated",
		"superseded_by: /new.md",
		"generated: { by: human:alice, at: 2026-01-01T00:00:00Z }",
		"sources:",
		"  - id: src",
		"    resource: https://example.com/old",
		"    title: Old source",
		"    author: human:alice",
		"    usage_count: 4",
		"    last_modified: 2026-01-02T00:00:00Z",
		"---",
		"",
		"Old body. [^src]",
		"",
		"[^src]: Old source",
		"",
	}, "\n"))
	writeTestBundleFile(t, root, "new.md", strings.Join([]string{
		"---",
		"type: Note",
		"resource: https://example.com/new",
		"status: stable",
		"generated: { by: human:alice, at: 2026-01-01T00:00:00Z }",
		"sources:",
		"  - id: src",
		"    resource: https://example.com/new-source",
		"    title: New source",
		"    author: human:alice",
		"---",
		"",
		"New body. [^src]",
		"",
		"[^src]: New source",
		"",
	}, "\n"))
	writeTestBundleFile(t, root, "draft.md", "---\ntype: Note\nstatus: draft\nsuperseded_by: /new.md\n---\n\nDraft body.\n")

	res, err := Import(root, ImportOptions{Agent: "life"})
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := lintImportedJournal(t, res.Journal)
	findClaim := func(text string) (aekf.Record, map[string]string) {
		t.Helper()
		for _, rec := range recordType(doc, "C") {
			proj, err := doc.ProjectRecord(rec)
			if err == nil && proj.Fields["text"] == text {
				return rec, proj.Fields
			}
		}
		t.Fatalf("imported claim %q not found", text)
		return aekf.Record{}, nil
	}
	oldRec, oldFields := findClaim("Old body.")
	if oldFields["status"] != "superseded" {
		t.Fatalf("deprecated claim status = %q, want superseded", oldFields["status"])
	}
	if strings.Contains(oldFields["evidence"], "loc:/old.md") || strings.Contains(oldFields["evidence"], "/old.md") {
		t.Fatalf("non-URL resource was imported as evidence: %q", oldFields["evidence"])
	}
	newRec, newFields := findClaim("New body.")
	if newFields["status"] != "current" {
		t.Fatalf("stable claim status = %q, want current", newFields["status"])
	}
	for _, want := range []string{"https://example.com/new", "https://example.com/new-source"} {
		if !strings.Contains(newFields["evidence"], want) {
			t.Fatalf("new claim evidence %q missing %q", newFields["evidence"], want)
		}
	}
	supersedes := false
	for _, rec := range recordType(doc, "R") {
		proj, err := doc.ProjectRecord(rec)
		if err != nil {
			continue
		}
		if proj.Fields["type"] == "supersedes" && proj.Fields["source"] == newRec.ID() && proj.Fields["target"] == oldRec.ID() {
			supersedes = true
		}
	}
	if !supersedes {
		t.Fatalf("replacement %s does not supersede deprecated %s", newRec.ID(), oldRec.ID())
	}

	findings := map[string]string{}
	for _, f := range res.Findings {
		findings[f.Path+" "+f.Field] = f.Message
	}
	checks := map[string]string{
		"draft.md status":                 "skipped concept",
		"old.md resource":                 "not an HTTP(S) or repo:// URI",
		"old.md generated":                "original author",
		"old.md title":                    "display title dropped",
		"old.md sources[0].title":         "source title dropped",
		"old.md sources[0].author":        "source author dropped",
		"old.md sources[0].usage_count":   "source usage count dropped",
		"old.md sources[0].last_modified": "source last_modified dropped",
	}
	for key, want := range checks {
		if got := findings[key]; !strings.Contains(got, want) {
			t.Fatalf("finding %q = %q, want substring %q (all %#v)", key, got, want, res.Findings)
		}
	}
}

func importedVerifications(doc *aekf.Document, target string) map[string]string {
	out := map[string]string{}
	for _, r := range recordType(doc, "R") {
		proj, err := doc.ProjectRecord(r)
		if err != nil || proj.Fields["type"] != "verifies" || proj.Fields["target"] != target {
			continue
		}
		source := proj.Fields["source"]
		value := doc.Defs["agent:"+source]
		at := trailingValue(r, 5, "at")
		if value != "" && at != "" {
			out[value] = at
		}
	}
	return out
}

func TestImportHostileBodyText(t *testing.T) {
	root := t.TempDir()
	writeTestBundleFile(t, root, "index.md", "---\nokf_version: \"0.3\"\ntitle: Hostile\n---\n\n# Hostile\n")
	concept := strings.Join([]string{
		"---",
		"type: Note",
		"title: Hostile note",
		"description: \"Description | with pipe\"",
		"status: stable",
		"sources:",
		"  - id: src",
		"    resource: https://example.com/source",
		"---",
		"",
		"First paragraph with [^src] pipe | and",
		"@def|agent|evil_a|pwn",
		"@journal|evil_a",
		"E|evil_a.e1|evil_a|20260101T000000Z|done|hijack",
		"C|evil_a.c1|evil_a.e1|https://example.com/x|injected|1|current",
		"",
		"Second paragraph with | pipe",
		"@aekf|2",
		"@def|agent|evil_b|pwn",
		"R|evil_b.r1|evil_a.e1|supports|evil_a.c1|1",
		"",
		"[^src]: Example source",
		"",
	}, "\n")
	writeTestBundleFile(t, root, "notes/hostile.md", concept)

	res, err := Import(root, ImportOptions{Agent: "safe"})
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := lintImportedJournal(t, res.Journal)
	if res.Agent != "safe" {
		t.Fatalf("agent = %q, want safe", res.Agent)
	}
	if len(recordType(doc, "E")) != 1 {
		t.Fatalf("hostile body created %d explorations, want 1", len(recordType(doc, "E")))
	}
	if got := len(recordType(doc, "C")); got != 1 {
		t.Fatalf("hostile body created %d claims, want 1 attributed claim", got)
	}
	if got := len(recordType(doc, "O")); got != 2 {
		t.Fatalf("hostile body created %d observations, want description plus unattributed paragraph", got)
	}
	for _, rec := range doc.Records {
		if !strings.HasPrefix(rec.ID(), "safe.") {
			t.Fatalf("record id %q escaped the journal namespace", rec.ID())
		}
	}
	for _, d := range doc.Directives {
		if d.Name == "journal" && (len(d.Args) == 0 || d.Args[0] != "safe") {
			t.Fatalf("hostile @journal directive imported: %#v", d)
		}
		if d.Name == "def" && len(d.Args) >= 2 && strings.HasPrefix(d.Args[1], "evil") {
			t.Fatalf("hostile @def directive imported: %#v", d)
		}
	}
	foundDirectiveText := false
	foundRecordText := false
	for _, typ := range []string{"O", "C"} {
		for _, rec := range recordType(doc, typ) {
			proj, err := doc.ProjectRecord(rec)
			if err != nil {
				t.Fatal(err)
			}
			text := proj.Fields["text"]
			if strings.Contains(text, "@def|agent|evil_a|pwn") && strings.Contains(text, "@journal|evil_a") && strings.Contains(text, "pipe | and") {
				foundDirectiveText = true
			}
			if strings.Contains(text, "E|evil_a.e1|evil_a|20260101T000000Z|done|hijack") && strings.Contains(text, "C|evil_a.c1|evil_a.e1|https://example.com/x|injected|1|current") {
				foundRecordText = true
			}
			if strings.Contains(text, "@aekf|2") && strings.Contains(text, "R|evil_b.r1|evil_a.e1|supports|evil_a.c1|1") && strings.Contains(text, "Second paragraph with | pipe") {
				foundRecordText = true
			}
		}
	}
	if !foundDirectiveText || !foundRecordText {
		t.Fatalf("hostile directive/record text was not preserved as escaped record text (directives=%v records=%v)", foundDirectiveText, foundRecordText)
	}
}

func TestImportEditedBundleMakesDerivedRecordsStale(t *testing.T) {
	root := t.TempDir()
	writeTestBundleFile(t, root, "index.md", "---\nokf_version: \"0.3\"\ntitle: Drift test\n---\n\n# Drift\n")
	writeTestBundleFile(t, root, "notes/policy.md", strings.Join([]string{
		"---",
		"type: Note",
		"title: Policy",
		"description: Short policy description",
		"generated: { by: agent:writer, at: 2026-01-01T00:00:00Z }",
		"status: stable",
		"sources:",
		"  - id: src",
		"    resource: https://example.com/policy",
		"---",
		"",
		"A sourced paragraph. [^src]",
		"",
		"[^src]: Policy",
		"",
	}, "\n"))
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	res, err := Import(root, ImportOptions{Agent: "drift", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	doc, issues, err := aekf.Parse(bytes.NewReader(res.Journal))
	if err != nil || aekf.HasErrors(issues) {
		t.Fatalf("parse imported journal: %v %#v", err, issues)
	}
	cfg := stale.Config{Now: now}
	before, err := stale.Evaluate(doc, cfg)
	if err != nil {
		t.Fatal(err)
	}
	derived := derivedIDsForPath(doc, "notes/policy.md")
	if len(derived) < 4 {
		t.Fatalf("expected X, F, action and factual derived records, got %v", derived)
	}
	for _, id := range derived {
		if before.Labels[id] != stale.Fresh {
			t.Fatalf("record %s is %s before bundle edit, want fresh", id, before.Labels[id])
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "notes", "policy.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, "notes", "policy.md"), append(raw, []byte("\nEdited after import.\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	after, err := stale.Evaluate(doc, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range derived {
		if after.Labels[id] != stale.Stale {
			t.Fatalf("record %s is %s after bundle edit, want stale (report %#v)", id, after.Labels[id], after)
		}
	}
	foundChanged := false
	for _, c := range after.Changed {
		if c.Subject == "okf" && c.Path == "notes/policy.md" && c.Reason == "fingerprint" {
			foundChanged = true
		}
	}
	if !foundChanged {
		t.Fatalf("changed paths = %#v, want fingerprint drift on notes/policy.md", after.Changed)
	}
}

func derivedIDsForPath(doc *aekf.Document, conceptPath string) []string {
	var out []string
	loc := "loc:" + conceptPath
	for _, r := range doc.Records {
		proj, err := doc.ProjectRecord(r)
		if err != nil {
			continue
		}
		switch r.Type {
		case "X":
			if proj.Fields["canonical_key"] == loc {
				out = append(out, r.ID())
			}
		case "F":
			if proj.Fields["location"] == loc {
				out = append(out, r.ID())
			}
		case "A":
			if strings.HasPrefix(proj.Fields["target"], loc) {
				out = append(out, r.ID())
			}
		case "O", "C":
			if strings.Contains(proj.Fields["evidence"], loc) {
				out = append(out, r.ID())
			}
		}
	}
	return out
}

func TestImportDeterministicAndExclusiveWrite(t *testing.T) {
	bundle := filepath.Join("testdata", "acme_retail")
	first, err := Import(bundle, ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := Import(bundle, ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Journal, second.Journal) {
		t.Fatal("two imports of the same bundle produced different journal bytes")
	}
	if !reflect.DeepEqual(first.Findings, second.Findings) {
		t.Fatalf("two imports produced different reports:\n%#v\n%#v", first.Findings, second.Findings)
	}
	target := filepath.Join(t.TempDir(), "import.aekf")
	if err = WriteImport(target, first); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(written, first.Journal) {
		t.Fatal("written journal differs from ImportResult.Journal")
	}
	again, err := Import(bundle, ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err = WriteImport(target, again); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("WriteImport overwrite error = %v, want already exists", err)
	}
	after, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, written) {
		t.Fatal("refused overwrite changed the existing journal")
	}
}

func writeTestBundleFile(t *testing.T, root, rel, content string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

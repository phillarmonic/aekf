package okf

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/phillarmonic/aekf/aekf"
)

var updateGolden = flag.Bool("update", false, "update golden export fixtures")

func parseExportInput(t *testing.T) *aekf.Document {
	t.Helper()
	raw, err := os.ReadFile("testdata/export-input.aekf")
	if err != nil {
		t.Fatal(err)
	}
	doc, issues, err := aekf.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(issues) {
		t.Fatalf("fixture has parse errors: %#v", issues)
	}
	return doc
}

func goldenExportOptions(t *testing.T) ExportOptions {
	t.Helper()
	return ExportOptions{
		Title:       "Acme cache knowledge",
		Description: "Live claims and observations about cache expiry.",
		License:     "Apache-2.0",
		Now:         time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC),
		WorkDir:     t.TempDir(),
	}
}

func readTree(t *testing.T, root string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = data
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func assertTreesEqual(t *testing.T, label string, got, want map[string][]byte) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: file count %d, want %d\ngot: %v\nwant: %v", label, len(got), len(want), keysOf(got), keysOf(want))
	}
	for name, wantData := range want {
		gotData, ok := got[name]
		if !ok {
			t.Errorf("%s: missing file %s", label, name)
			continue
		}
		if !bytes.Equal(gotData, wantData) {
			t.Errorf("%s: %s differs\ngot:\n%s\nwant:\n%s", label, name, gotData, wantData)
		}
	}
}

func keysOf(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestExportDeterministicGolden(t *testing.T) {
	doc := parseExportInput(t)
	opts := goldenExportOptions(t)
	first, err := Export(doc, opts)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	second, err := Export(doc, opts)
	if err != nil {
		t.Fatalf("Export second: %v", err)
	}
	if len(first.Files) != len(second.Files) {
		t.Fatalf("file counts differ: %d vs %d", len(first.Files), len(second.Files))
	}
	for i := range first.Files {
		if first.Files[i].Path != second.Files[i].Path || !bytes.Equal(first.Files[i].Data, second.Files[i].Data) {
			t.Fatalf("run %d differs at %s", i, first.Files[i].Path)
		}
	}

	rootA := filepath.Join(t.TempDir(), "bundle")
	rootB := filepath.Join(t.TempDir(), "bundle")
	if err = WriteExport(rootA, first); err != nil {
		t.Fatalf("WriteExport A: %v", err)
	}
	if err = WriteExport(rootB, second); err != nil {
		t.Fatalf("WriteExport B: %v", err)
	}
	assertTreesEqual(t, "repeat export", readTree(t, rootA), readTree(t, rootB))

	goldenDir := filepath.Join("testdata", "export-golden")
	if *updateGolden {
		if err = os.RemoveAll(goldenDir); err != nil {
			t.Fatal(err)
		}
		if err = WriteExport(goldenDir, first); err != nil {
			t.Fatalf("update golden: %v", err)
		}
	}
	assertTreesEqual(t, "golden", readTree(t, rootA), readTree(t, goldenDir))

	if first.Concepts != 5 {
		t.Fatalf("concepts = %d, want 5", first.Concepts)
	}
	if len(first.Skipped) != 3 {
		t.Fatalf("skipped = %#v, want 3", first.Skipped)
	}
	wantSkipped := []SkippedRecord{
		{ID: "g1.c3", Type: "C", Reason: "superseded", SupersededBy: "g1.c4"},
		{ID: "g1.c5", Type: "C", Reason: "disputed"},
		{ID: "g1.c6", Type: "C", Reason: "stale"},
	}
	for i, want := range wantSkipped {
		if first.Skipped[i] != want {
			t.Errorf("skipped[%d] = %#v, want %#v", i, first.Skipped[i], want)
		}
	}

	b, err := Open(rootA)
	if err != nil {
		t.Fatalf("Open exported bundle: %v", err)
	}
	if b.HasErrors() || len(b.Findings) != 0 {
		t.Fatalf("exported bundle findings: %#v", b.Findings)
	}
	if b.Metadata.OKFVersion != Version || b.Metadata.Title != "Acme cache knowledge" || b.Metadata.License != "Apache-2.0" {
		t.Fatalf("metadata = %#v", b.Metadata)
	}
	claim, ok := b.Concept("claims/g1.c1")
	if !ok {
		t.Fatal("claims/g1.c1 missing")
	}
	if claim.Type != "Claim" || claim.Status != "stable" || claim.Title != "Entries expire using wall-clock time" {
		t.Fatalf("claim = %#v", claim)
	}
	if claim.Generated == nil || claim.Generated.By != "agent:researcher" || claim.Generated.At.Raw != "2026-07-01T11:00:00Z" {
		t.Fatalf("generated = %#v", claim.Generated)
	}
	if len(claim.Verified) != 2 || claim.Verified[0].By != "human:maya" || claim.Verified[1].By != "process:nightly" {
		t.Fatalf("verified = %#v", claim.Verified)
	}
	if !claim.StaleAfter.Valid || claim.StaleAfter.Raw != "2099-12-31T00:00:00Z" {
		t.Fatalf("stale_after = %#v", claim.StaleAfter)
	}
	if len(claim.Tags) != 2 || claim.Tags[0] != "cache" || claim.Tags[1] != "expiry" {
		t.Fatalf("tags = %#v", claim.Tags)
	}
	if claim.Extra["x-aekf-id"] != "g1.c1" || claim.Extra["x-aekf-confidence"] != "0.92" {
		t.Fatalf("x-aekf keys = %#v", claim.Extra)
	}
	obs, ok := b.Concept("observations/g1.o1")
	if !ok {
		t.Fatal("observations/g1.o1 missing")
	}
	if len(obs.Sources) != 1 || obs.Sources[0].Resource != "https://github.com/acme/demo/blob/v1.2.3/pkg/cache.go#L10-L20" {
		t.Fatalf("observation sources = %#v", obs.Sources)
	}
	if len(obs.Links) == 0 {
		t.Fatalf("expected prose relation link in observation body: %q", obs.Body)
	}
	c2, ok := b.Concept("claims/g1.c2")
	if !ok {
		t.Fatal("claims/g1.c2 missing")
	}
	if len(c2.Sources) != 1 || c2.Sources[0].Resource != "../observations/g1.o2.md" {
		t.Fatalf("claim evidence source = %#v", c2.Sources)
	}
	for _, c := range b.Concepts {
		for _, source := range c.Sources {
			if strings.Contains(source.Resource, "aekf/okf/testdata") || strings.HasPrefix(source.Resource, "file:") {
				t.Fatalf("concept %s leaked local path in source %q", c.Path, source.Resource)
			}
		}
	}
}

func TestExportSkipsStaleClaimByName(t *testing.T) {
	doc := parseExportInput(t)
	res, err := Export(doc, goldenExportOptions(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Files {
		if f.Path == "claims/g1.c6.md" {
			t.Fatal("stale claim was exported by default")
		}
	}
	found := false
	for _, s := range res.Skipped {
		if s.ID == "g1.c6" && s.Reason == "stale" {
			found = true
		}
	}
	if !found {
		t.Fatalf("stale claim missing from skipped report: %#v", res.Skipped)
	}
}

func TestExportIncludeSkippedLifecycle(t *testing.T) {
	doc := parseExportInput(t)
	opts := goldenExportOptions(t)
	opts.IncludeSkipped = true
	res, err := Export(doc, opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Concepts != 8 || len(res.Skipped) != 0 {
		t.Fatalf("concepts=%d skipped=%#v", res.Concepts, res.Skipped)
	}
	root := filepath.Join(t.TempDir(), "bundle")
	if err = WriteExport(root, res); err != nil {
		t.Fatal(err)
	}
	b, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Findings) != 0 || b.HasErrors() {
		t.Fatalf("findings = %#v", b.Findings)
	}
	old, ok := b.Concept("claims/g1.c3")
	if !ok {
		t.Fatal("superseded claim not exported when included")
	}
	if old.Status != "deprecated" || old.SupersededBy != "g1.c4.md" || old.SupersededByRef.Broken {
		t.Fatalf("superseded concept = %#v", old)
	}
	disputed, ok := b.Concept("claims/g1.c5")
	if !ok || disputed.Status != "draft" {
		t.Fatalf("disputed concept = %#v", disputed)
	}
	stale, ok := b.Concept("claims/g1.c6")
	if !ok {
		t.Fatal("stale claim not exported when included")
	}
	if stale.Status != "stable" || !stale.StaleAfter.Valid || stale.StaleAfter.Raw != "2020-01-01T00:00:00Z" {
		t.Fatalf("stale included concept = %#v", stale)
	}
	if stale.Extra["x-aekf-freshness"] != "stale" {
		t.Fatalf("stale freshness = %#v", stale.Extra["x-aekf-freshness"])
	}
}

func TestExportVerificationEligibility(t *testing.T) {
	src := `@aekf|1
@def|agent|g1|researcher
@def|agent|g2|human:maya
@def|agent|g3|process:nightly
@def|agent|alias|human:maya
E|g1.e1|g1|20260701T090000Z|done|Goal
O|g1.o1|g1.e1|g1.a1|loc:x.go#L1|Fact
C|g1.c1|g1.e1|g1.o1|Claim|0.9|current|20260701T100000Z
R|g1.r1|g2|verifies|g1.c1||at=20260701T095959Z
R|g1.r2|g3|verifies|g1.c1||at=20260701T103000Z
R|g1.r3|g2|verifies|g1.c1||at=20260701T110000Z
R|g1.r4|alias|verifies|g1.c1||at=20260701T111500Z
R|g1.r5|g1|verifies|g1.c1||at=20260701T120000Z
R|g1.r6|g2|verifies|g1.c1||at=20270101T000000Z
`
	doc, issues, err := aekf.Parse(strings.NewReader(src))
	if err != nil || aekf.HasErrors(issues) {
		t.Fatalf("parse: %v %#v", err, issues)
	}
	res, err := Export(doc, ExportOptions{Now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC), WorkDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "bundle")
	if err = WriteExport(root, res); err != nil {
		t.Fatal(err)
	}
	b, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	c, ok := b.Concept("claims/g1.c1")
	if !ok {
		t.Fatal("claim missing")
	}
	if len(c.Verified) != 3 {
		t.Fatalf("verified = %#v, want process and both independent human checks", c.Verified)
	}
	if c.Verified[0].By != "process:nightly" || c.Verified[1].By != "human:maya" || c.Verified[2].By != "human:maya" {
		t.Fatalf("verified order = %#v", c.Verified)
	}
}

func TestExportNeverPublishesLocalFilesystemPaths(t *testing.T) {
	src := `@aekf|1
@def|agent|g1|researcher
@subject|local|v1|file:///srv/secret-repo
E|g1.e1|g1|20260701T090000Z|done|Goal
O|g1.o1|g1.e1|g1.a1|loc:secret/path.go#L2|Fact with [http://example.com/doc](http://example.com/doc)|topic=local
C|g1.c1|g1.e1|g1.o1|Claim backed by a local path|0.9|current
`
	doc, issues, err := aekf.Parse(strings.NewReader(src))
	if err != nil || aekf.HasErrors(issues) {
		t.Fatalf("parse: %v %#v", err, issues)
	}
	res, err := Export(doc, ExportOptions{Now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC), WorkDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Files {
		if bytes.Contains(f.Data, []byte("/srv/secret-repo")) || bytes.Contains(f.Data, []byte("secret/path.go")) {
			t.Fatalf("export leaked local path in %s:\n%s", f.Path, f.Data)
		}
	}
}

func TestWriteExportRefusesExistingPath(t *testing.T) {
	doc := parseExportInput(t)
	res, err := Export(doc, goldenExportOptions(t))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "bundle")
	if err = WriteExport(root, res); err != nil {
		t.Fatal(err)
	}
	before := readTree(t, root)
	if err = WriteExport(root, res); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("second WriteExport error = %v", err)
	}
	assertTreesEqual(t, "existing output untouched", readTree(t, root), before)

	filePath := filepath.Join(t.TempDir(), "existing.txt")
	if err = os.WriteFile(filePath, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = WriteExport(filePath, res); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("existing file error = %v", err)
	}
	data, err := os.ReadFile(filePath)
	if err != nil || string(data) != "keep" {
		t.Fatalf("existing file changed: %q %v", data, err)
	}
}

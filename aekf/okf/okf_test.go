package okf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFixture(t *testing.T, root, rel, content string) string {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return full
}

func TestOpenVendoredBundle(t *testing.T) {
	b, err := Open("testdata/acme_retail")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(b.Findings) != 0 {
		t.Fatalf("unexpected findings: %#v", b.Findings)
	}
	if b.HasErrors() {
		t.Fatal("vendored bundle reported errors")
	}
	if len(b.Concepts) != 9 {
		t.Fatalf("concept count = %d, want 9", len(b.Concepts))
	}
	if b.Metadata.OKFVersion != Version || b.Metadata.Title != "Acme Retail" {
		t.Fatalf("metadata = %#v", b.Metadata)
	}
	revenue, ok := b.Concept("metrics/revenue")
	if !ok {
		t.Fatal("metrics/revenue not found")
	}
	if revenue.Type != "Metric" || revenue.Status != "stable" || !revenue.Live() {
		t.Fatalf("revenue = %#v", revenue)
	}
	if len(revenue.Verified) != 1 || revenue.Verified[0].By != "human:jsmith@acme" {
		t.Fatalf("revenue verified = %#v", revenue.Verified)
	}
	if len(revenue.Sources) != 1 || revenue.Sources[0].ResourceRef.ConceptID != "policies/revenue-recognition" {
		t.Fatalf("revenue sources = %#v", revenue.Sources)
	}
	if len(revenue.Footnotes) != 1 || revenue.Footnotes[0].Label != "revenue-policy" {
		t.Fatalf("revenue footnotes = %#v", revenue.Footnotes)
	}
	if len(revenue.FootnoteRefs) != 1 || revenue.FootnoteRefs[0].Label != "revenue-policy" {
		t.Fatalf("revenue footnote refs = %#v", revenue.FootnoteRefs)
	}
	for _, link := range revenue.Links {
		if link.Broken || link.Escape {
			t.Fatalf("revenue link not resolved: %#v", link)
		}
	}
	margin, ok := b.Concept("metrics/gross-margin")
	if !ok {
		t.Fatal("metrics/gross-margin not found")
	}
	if _, ok := margin.Extra["x-acme-not"]; !ok {
		t.Fatalf("extension key dropped: %#v", margin.Extra)
	}
	if len(b.Assets) != 1 || b.Assets[0] != "attesters/sql_equality.py" {
		t.Fatalf("assets = %#v", b.Assets)
	}
	if len(b.Logs) == 0 || len(b.Indexes) == 0 {
		t.Fatalf("logs=%v indexes=%v", b.Logs, b.Indexes)
	}
}

func TestToleratesUnknownTypeKeysAndBrokenLink(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "index.md", "---\nokf_version: \"0.3\"\ntitle: Test\n---\n\n# Test\n")
	writeFixture(t, root, "example.md", `---
type: Brand New Type
title: Custom concept
verified: { by: "human:ana", at: 2026-07-01 }
stale_after: 2026-07-02
x-team:
  owner: platform
  nested: [1, 2]
---

See [the missing concept](./missing.md).
`)
	b, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if b.HasErrors() {
		t.Fatalf("unexpected errors: %#v", b.Findings)
	}
	if len(b.Concepts) != 1 {
		t.Fatalf("concept count = %d, want 1", len(b.Concepts))
	}
	c := b.Concepts[0]
	if c.Type != "Brand New Type" {
		t.Fatalf("type = %q", c.Type)
	}
	if c.Verified == nil || len(c.Verified) != 1 {
		t.Fatalf("bare verified mapping was not treated as one item: %#v", c.Verified)
	}
	wantDay := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	if !c.Verified[0].At.Valid || !c.Verified[0].At.Time.Equal(wantDay) {
		t.Fatalf("date-only verified at = %#v", c.Verified[0].At)
	}
	wantStale := time.Date(2026, 7, 2, 0, 0, 0, 0, time.UTC)
	if !c.StaleAfter.Valid || !c.StaleAfter.Time.Equal(wantStale) {
		t.Fatalf("date-only stale_after = %#v", c.StaleAfter)
	}
	extra, ok := c.Extra["x-team"].(map[string]any)
	if !ok || extra["owner"] != "platform" {
		t.Fatalf("unknown key not preserved: %#v", c.Extra)
	}
	if len(c.Links) != 1 || !c.Links[0].Broken || c.Links[0].Exists {
		t.Fatalf("broken link = %#v", c.Links)
	}
}

func TestPathEscapeReportedAndNeverOpened(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "bundle")
	secret := writeFixture(t, parent, "secret.md", "---\ntype: Secret\n---\n\nTOP SECRET\n")
	writeFixture(t, root, "links.md", `---
type: Note
resource: ../../secret.md
sources:
  - resource: ../secret.md
---

Read [the secret](../secret.md) and [the other](../../secret.md).
`)
	linkPath := filepath.Join(root, "escape.md")
	if err := os.Symlink(secret, linkPath); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	b, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(b.Concepts) != 1 || b.Concepts[0].ID != "links" {
		t.Fatalf("concepts = %#v", b.Concepts)
	}
	for _, c := range b.Concepts {
		if strings.Contains(c.Body, "TOP SECRET") {
			t.Fatal("escaped file content was opened")
		}
	}
	escapeFields := map[string]bool{}
	for _, f := range b.Findings {
		if f.Code == CodePathEscape {
			escapeFields[f.Path+"|"+f.Field] = true
		}
	}
	for _, want := range []string{
		"escape.md|",
		"links.md|resource",
		"links.md|sources[0].resource",
		"links.md|links[0]",
		"links.md|links[1]",
	} {
		if !escapeFields[want] {
			t.Errorf("missing path-escape finding for %s; findings=%#v", want, b.Findings)
		}
	}
}

func TestPercentEncodedPathAndReferenceLink(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "my concept.md", "---\ntype: Note\n---\n\nA concept with a space.\n")
	writeFixture(t, root, "ref.md", `---
type: Note
---

See [the spaced concept](./my%20concept.md) and [a reference][other].

[other]: ./my%20concept.md
`)
	b, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(b.Findings) != 0 {
		t.Fatalf("unexpected findings: %#v", b.Findings)
	}
	ref, ok := b.Concept("ref")
	if !ok {
		t.Fatal("ref concept not found")
	}
	if len(ref.Links) != 2 {
		t.Fatalf("links = %#v", ref.Links)
	}
	for _, link := range ref.Links {
		if link.Path != "my concept.md" || link.Broken || !link.Exists || link.ConceptID != "my concept" {
			t.Fatalf("link = %#v", link)
		}
	}
}

func TestDuplicateKeysRejected(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "dup.md", `---
type: Note
title: First
title: Second
---

Duplicate.
`)
	b, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(b.Concepts) != 0 {
		t.Fatalf("concepts = %#v", b.Concepts)
	}
	found := false
	for _, f := range b.Findings {
		if f.Code == CodeFrontmatterDuplicateKey && f.Severity == SeverityError {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing duplicate-key finding: %#v", b.Findings)
	}
}

func TestOversizedFileIsReported(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "big.md", "---\ntype: Note\n---\n\n"+strings.Repeat("x", 200))
	b, err := OpenWithOptions(root, Options{MaxFileBytes: 100})
	if err != nil {
		t.Fatalf("OpenWithOptions: %v", err)
	}
	if len(b.Concepts) != 0 {
		t.Fatalf("concepts = %#v", b.Concepts)
	}
	found := false
	for _, f := range b.Findings {
		if f.Code == CodeOversizedFile && f.Path == "big.md" && f.Severity == SeverityError {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing oversized finding: %#v", b.Findings)
	}
}

func TestMalformedDeadlineIsPresentButInvalid(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "bad.md", "---\ntype: Note\nstale_after: tomorrow\n---\n\nBody.\n")
	b, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	c, ok := b.Concept("bad")
	if !ok {
		t.Fatal("bad concept not found")
	}
	if !c.StaleAfter.Present || c.StaleAfter.Valid {
		t.Fatalf("stale_after = %#v", c.StaleAfter)
	}
	found := false
	for _, f := range b.Findings {
		if f.Code == CodeInvalidTimestamp && f.Field == "stale_after" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing invalid timestamp finding: %#v", b.Findings)
	}
}

func TestSkipsDotfilesReservedAndFilesWithoutType(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, ".hidden.md", "---\ntype: Hidden\n---\n")
	writeFixture(t, root, ".git/HEAD.md", "---\ntype: Hidden\n---\n")
	writeFixture(t, root, "index.md", "---\nokf_version: \"0.3\"\n---\n\n# Root\n")
	writeFixture(t, root, "sub/index.md", "---\ntype: NotAConcept\n---\n")
	writeFixture(t, root, "log.md", "---\ntype: NotAConcept\n---\n")
	writeFixture(t, root, "README.md", "Plain markdown.\n")
	writeFixture(t, root, "empty.md", "---\ntitle: No type\n---\n")
	writeFixture(t, root, "real.md", "---\ntype: Note\n---\n\nBody.\n")
	b, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(b.Concepts) != 1 || b.Concepts[0].ID != "real" {
		t.Fatalf("concepts = %#v", b.Concepts)
	}
	if b.HasErrors() {
		t.Fatalf("missing types should warn, not error: %#v", b.Findings)
	}
}

func TestParseConceptFuzzSeed(t *testing.T) {
	c, findings, ok := ParseConcept("seed.md", []byte("---\ntype: Note\ntitle: Seed\n---\n\nBody.\n"))
	if !ok || c.Type != "Note" || len(findings) != 0 {
		t.Fatalf("ParseConcept = %#v %#v %v", c, findings, ok)
	}
}

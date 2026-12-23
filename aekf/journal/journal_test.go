package journal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/phillarmonic/aekf/aekf"
)

const digest = "sha256:91ab4f0123456789aaaa0000bbbb1111cccc2222dddd3333eeee4444ffff5555"

func g1Journal() string {
	return strings.Join([]string{
		"@aekf|1",
		"@journal|g1",
		"@def|agent|g1|researcher",
		"@def|source|src1|repository",
		"@subject|auth|rev1|repo://example/auth",
		"@fingerprint|auth|auth/session.go|" + digest,
		"",
		"E|g1.e1|g1|20260715T102200Z|open|Find why session refresh fails",
		"Q|g1.q1|g1.e1|Why does refresh fail intermittently?|open",
		"A|g1.a1|g1.e1|inspect|src1|auth/session.go|done|20260715T102201Z",
		"F|g1.f1|sha256:91ab4f|text/plain|blob://91ab4f|session.go",
		"O|g1.o1|g1.e1|g1.a1|g1.f1#L88-L121|Token persistence occurs after rotation|20260715T102204Z",
		"H|g1.h1|g1.e1|g1.o1|A failure between rotation and persistence loses the token|0.74|supported",
		"C|g1.c1|g1.e1|g1.o1,g1.h1|Token refresh is not atomic|0.94|current",
		"R|g1.r1|g1.o1|supports|g1.c1|0.98",
		"D|g1.d1|g1.e1|g1.c1|Persist and rotate the token inside one transaction|accepted",
		"N|g1.n1|g1.e1|g1.c1|Add a concurrent refresh integration test|open",
		"S|g1.s1|g1.e1|final|Refresh failures are caused by non-atomic token rotation",
		"",
	}, "\n")
}

func g2Journal() string {
	return strings.Join([]string{
		"@aekf|1",
		"@journal|g2",
		"@def|agent|g2|reviewer",
		"@def|source|src1|repository",
		"@subject|auth|rev1|repo://example/auth",
		"",
		"E|g2.e1|g2|20260715T103000Z|open|Review the refresh finding",
		"C|g2.c1|g2.e1|g1.c1|Reviewer agrees rotation is the cause|0.91|current|20260715T103100Z",
		"R|g2.r1|g2.c1|supports|g1.c1|0.9|20260715T103100Z",
		"",
	}, "\n")
}

func parseDoc(t *testing.T, src string) *aekf.Document {
	t.Helper()
	doc, issues, err := aekf.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(issues) {
		t.Fatalf("parse errors: %#v", issues)
	}
	return doc
}

func TestOpenAppendNamespacedIDs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "g1.aekf")
	j, err := Open(path, "g1", "researcher")
	if err != nil {
		t.Fatal(err)
	}
	e, err := j.Append(aekf.Record{Type: "E", Fields: []string{"", "", "20260715T102200Z", "open", "Find a bug"}})
	if err != nil {
		t.Fatal(err)
	}
	if e.ID() != "g1.e1" {
		t.Fatalf("id = %q", e.ID())
	}
	o, err := j.Append(aekf.Record{Type: "O", Fields: []string{"", "g1.e1", "g1.a1", "loc:x.go#L1", "saw a thing"}})
	if err != nil {
		t.Fatal(err)
	}
	if o.ID() != "g1.o1" {
		t.Fatalf("o id = %q", o.ID())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	first := string(raw)
	if _, appendErr := j.Append(aekf.Record{Type: "Q", Fields: []string{"", "g1.e1", "still open?", "open"}}); appendErr != nil {
		t.Fatal(appendErr)
	}
	second, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(second), first) {
		t.Fatal("append rewrote earlier bytes")
	}
	doc, issues, err := aekf.Lint(strings.NewReader(string(second)))
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(issues) {
		t.Fatalf("journal lint errors: %#v", issues)
	}
	if journalAgent(doc) != "g1" {
		t.Fatalf("agent = %q", journalAgent(doc))
	}
}

func TestMergeSpecExampleDeterministic(t *testing.T) {
	d1 := parseDoc(t, g1Journal())
	d2 := parseDoc(t, g2Journal())
	opts := MergeOptions{CreatedAt: "20260715T110000Z"}
	a, err := Merge([]*aekf.Document{d1, d2}, opts)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Merge([]*aekf.Document{d2, d1}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if a.Text != b.Text {
		t.Fatalf("merge is order-dependent\n--- a ---\n%s\n--- b ---\n%s", a.Text, b.Text)
	}
	if aekf.HasErrors(a.Issues) {
		t.Fatalf("merge lint errors: %#v", a.Issues)
	}
	wantPrefix := "@aekf|1\n@merge|20260715T110000Z|g1,g2\n@def|agent|g1|researcher\n@def|agent|g2|reviewer\n@def|source|src1|repository\n"
	if !strings.HasPrefix(a.Text, wantPrefix) {
		t.Fatalf("header = %q", a.Text[:min(len(a.Text), 200)])
	}
	body := a.Text
	g1e := strings.Index(body, "E|g1.e1|")
	g2e := strings.Index(body, "E|g2.e1|")
	g2c := strings.Index(body, "C|g2.c1|")
	if g1e < 0 || g2e < 0 || g2c < 0 || g1e >= g2e || g2e >= g2c {
		t.Fatalf("record order wrong: e1=%d e2=%d c2=%d", g1e, g2e, g2c)
	}
	merged, issues, err := aekf.Lint(strings.NewReader(a.Text))
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(issues) {
		t.Fatalf("lint merge: %#v", issues)
	}
	if journalAgent(merged) != "" {
		t.Fatal("merge output must not include @journal")
	}
}

func TestMergeConflict(t *testing.T) {
	a := parseDoc(t, "@aekf|1\n@journal|g1\n@def|agent|g1|researcher\nE|g1.e1|g1|20260715T102200Z|open|g\n")
	b := parseDoc(t, "@aekf|1\n@journal|g1\n@def|agent|g1|other\nE|g1.e2|g1|20260715T102201Z|open|g\n")
	_, err := Merge([]*aekf.Document{a, b}, MergeOptions{CreatedAt: "20260715T110000Z"})
	if err == nil || !strings.Contains(err.Error(), "conflict") {
		t.Fatalf("expected conflict, got %v", err)
	}
}

func TestMergeEmptyTimestampWarning(t *testing.T) {
	src := "@aekf|1\n@journal|g1\n@def|agent|g1|researcher\nX|g1.x1|file|orphan|\nE|g1.e1|g1|20260715T102200Z|open|g\n"
	doc := parseDoc(t, src)
	res, err := Merge([]*aekf.Document{doc}, MergeOptions{CreatedAt: "20260715T110000Z"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, is := range res.Issues {
		if is.Code == "merge" && is.Sev == aekf.SevWarning {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected empty-clock warning: %#v", res.Issues)
	}
	if strings.Index(res.Text, "X|g1.x1|") > strings.Index(res.Text, "E|g1.e1|") {
		t.Fatal("empty timestamp should sort before dated records")
	}
}

func TestSnapshotDropsSupersededAndDiscarded(t *testing.T) {
	src := strings.Join([]string{
		"@aekf|1",
		"@journal|g1",
		"@def|agent|g1|researcher",
		"E|g1.e1|g1|20260715T102200Z|open|goal",
		"O|g1.o1|g1.e1|g1.a1|loc:x.go#L1|fact one",
		"O|g1.o2|g1.e1|g1.a1|loc:x.go#L2|unused fact",
		"C|g1.c1|g1.e1|g1.o1|old conclusion|0.5|superseded",
		"C|g1.c2|g1.e1|g1.o1|new conclusion|0.9|current",
		"R|g1.r1|g1.c2|supersedes|g1.c1|1",
		"Q|g1.q1|g1.e1|old question|discarded",
		"D|g1.d1|g1.e1|g1.c2|do the thing|accepted",
		"N|g1.n1|g1.e1|g1.c2|follow up|open",
		"",
	}, "\n")
	doc := parseDoc(t, src)
	res, err := Snapshot(doc, SnapshotOptions{SourceID: "g1-log", CreatedAt: "20260715T120000Z"})
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(res.Issues) {
		t.Fatalf("snapshot lint: %#v", res.Issues)
	}
	if strings.Contains(res.Text, "C|g1.c1|") {
		t.Fatal("superseded claim should be dropped")
	}
	if !strings.Contains(res.Text, "R|g1.r1|") {
		t.Fatalf("supersedes relation should be retained so its retired target resolves:\n%s", res.Text)
	}
	if !strings.Contains(res.Text, "@retired|g1.c1") {
		t.Fatalf("dropped superseded id must be listed in @retired:\n%s", res.Text)
	}
	if len(res.Retention.Retired) != 1 || res.Retention.Retired[0] != "g1.c1" {
		t.Fatalf("retention retired = %#v, want [g1.c1]", res.Retention.Retired)
	}
	if strings.Contains(res.Text, "Q|g1.q1|") {
		t.Fatal("discarded question should be dropped")
	}
	if strings.Contains(res.Text, "O|g1.o2|") {
		t.Fatal("unreferenced observation should be dropped")
	}
	if !strings.Contains(res.Text, "C|g1.c2|") || !strings.Contains(res.Text, "O|g1.o1|") {
		t.Fatal("current claim and its evidence must stay")
	}
	if !strings.Contains(res.Text, "@snapshot|g1-log|20260715T120000Z|") {
		t.Fatalf("missing snapshot directive: %s", res.Text)
	}
	if !strings.Contains(res.Text, "provenance=g1.c2") {
		t.Fatal("expected provenance on retained records")
	}
	if res.Retention.DroppedByReason["superseded"] < 1 {
		t.Fatalf("expected superseded drops: %+v", res.Retention)
	}
	if res.Retention.DroppedByReason["unreferenced"] < 1 {
		t.Fatalf("expected unreferenced drops: %+v", res.Retention)
	}
	if !strings.Contains(res.Text, "# dropped superseded:") {
		t.Fatalf("missing dropped comment block:\n%s", res.Text)
	}
}

func TestMergedSnapshotRetiresDroppedSuperseded(t *testing.T) {
	src := strings.Join([]string{
		"@aekf|1",
		"@journal|g1",
		"@def|agent|g1|researcher",
		"E|g1.e1|g1|20260715T102200Z|open|goal",
		"A|g1.a1|g1.e1|inspect|src1|x.go|done",
		"O|g1.o1|g1.e1|g1.a1|loc:x.go#L1|fact",
		"C|g1.c1|g1.e1|g1.o1|old conclusion|0.5|superseded",
		"C|g1.c2|g1.e1|g1.o1|new conclusion|0.9|current",
		"R|g1.r1|g1.c2|supersedes|g1.c1|1",
		"",
	}, "\n")
	doc := parseDoc(t, src)
	res, err := Merge([]*aekf.Document{doc}, MergeOptions{
		CreatedAt: "20260715T120000Z",
		Compact:   true,
		SourceID:  "g1-log",
	})
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(res.Issues) {
		t.Fatalf("merged snapshot lint: %#v", res.Issues)
	}
	if !strings.Contains(res.Text, "@retired|g1.c1") {
		t.Fatalf("merged snapshot must retire the dropped superseded id:\n%s", res.Text)
	}
	if !strings.Contains(res.Text, "R|g1.r1|g1.c2|supersedes|g1.c1|") {
		t.Fatalf("supersedes relation must survive with its retired target:\n%s", res.Text)
	}
	if len(res.Retention.Retired) != 1 || res.Retention.Retired[0] != "g1.c1" {
		t.Fatalf("retention retired = %#v, want [g1.c1]", res.Retention.Retired)
	}
	for _, is := range res.Issues {
		if is.Code == "ref" && is.Sev == aekf.SevWarning {
			t.Fatalf("cite to retired id should resolve, got %#v", is)
		}
	}
}

func TestSnapshotKeepTypesRetainsQuestionsAndLints(t *testing.T) {
	src := strings.Join([]string{
		"@aekf|1",
		"@journal|g1",
		"@def|agent|g1|researcher",
		"E|g1.e1|g1|20260715T102200Z|open|goal",
		"O|g1.o1|g1.e1|g1.a1|loc:x.go#L1|fact one",
		"C|g1.c2|g1.e1|g1.o1|new conclusion|0.9|current",
		"Q|g1.q1|g1.e1|old question|discarded",
		"Q|g1.q2|g1.e1|answered question|answered",
		"X|g1.x1|file|orphan|file:orphan",
		"H|g1.h1|g1.e1|g1.o1|rejected idea|0.2|rejected",
		"N|g1.n1|g1.e1|g1.c2|cancelled next|cancelled",
		"D|g1.d1|g1.e1|g1.c2|do the thing|accepted",
		"N|g1.n2|g1.e1|g1.c2|follow up|open",
		"",
	}, "\n")
	doc := parseDoc(t, src)
	res, err := Snapshot(doc, SnapshotOptions{
		SourceID:  "g1-log",
		CreatedAt: "20260715T120000Z",
		KeepTypes: []string{"Q", "X"},
		Explain:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(res.Issues) {
		t.Fatalf("snapshot lint: %#v", res.Issues)
	}
	if !strings.Contains(res.Text, "Q|g1.q1|") || !strings.Contains(res.Text, "Q|g1.q2|") {
		t.Fatalf("keep Q should retain discarded and answered questions:\n%s", res.Text)
	}
	if !strings.Contains(res.Text, "X|g1.x1|") {
		t.Fatalf("keep X should retain unreferenced entities:\n%s", res.Text)
	}
	if strings.Contains(res.Text, "H|g1.h1|") {
		t.Fatal("keep Q,X must not retain rejected hypotheses")
	}
	if strings.Contains(res.Text, "N|g1.n1|") {
		t.Fatal("keep Q,X must not retain cancelled next actions")
	}
	if res.Retention.DroppedByReason["rejected"] != 1 {
		t.Fatalf("rejected count = %d want 1: %+v", res.Retention.DroppedByReason["rejected"], res.Retention)
	}
	if res.Retention.DroppedByReason["cancelled"] != 1 {
		t.Fatalf("cancelled count = %d want 1: %+v", res.Retention.DroppedByReason["cancelled"], res.Retention)
	}
	foundKeep := false
	for _, k := range res.Retention.KeptRecords {
		if k.ID == "g1.q2" && k.Reason == "keep list" {
			foundKeep = true
		}
	}
	if !foundKeep {
		t.Fatalf("explain should mark answered Q as keep list: %+v", res.Retention.KeptRecords)
	}
}

func TestMergedSnapshotLints(t *testing.T) {
	d1 := parseDoc(t, g1Journal())
	d2 := parseDoc(t, g2Journal())
	res, err := Merge([]*aekf.Document{d1, d2}, MergeOptions{
		CreatedAt: "20260715T110000Z",
		Compact:   true,
		SourceID:  "merge-g1-g2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(res.Issues) {
		t.Fatalf("merged snapshot lint: %#v", res.Issues)
	}
	if !strings.Contains(res.Text, "@merge|20260715T110000Z|g1,g2") {
		t.Fatal("merged snapshot must keep @merge")
	}
	if !strings.Contains(res.Text, "@snapshot|merge-g1-g2|") {
		t.Fatal("merged snapshot must include @snapshot")
	}
	if strings.Contains(res.Text, "@journal") {
		t.Fatal("snapshot must not keep @journal")
	}
	if strings.Contains(res.Text, "provenance=") {
		t.Fatal("merged snapshot should omit implicit provenance=")
	}
	if !strings.Contains(res.Text, "@fingerprints|auth|") {
		t.Fatalf("merge should emit batch fingerprints:\n%s", res.Text)
	}
	if strings.Count(res.Text, "@fingerprint|") != 0 {
		t.Fatalf("default merge should not emit single @fingerprint lines:\n%s", res.Text)
	}

	singles, err := Merge([]*aekf.Document{d1, d2}, MergeOptions{
		CreatedAt: "20260715T110000Z",
		Compact:   true,
		SourceID:  "merge-g1-g2",
		NoBatch:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(singles.Text, "@fingerprint|auth|") {
		t.Fatalf("-no-batch should emit single fingerprint lines:\n%s", singles.Text)
	}
	if strings.Contains(singles.Text, "@fingerprints|") {
		t.Fatalf("-no-batch must not emit @fingerprints:\n%s", singles.Text)
	}
}

func TestSnapshotPrunesUncitedFingerprints(t *testing.T) {
	unused := "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	used := digest
	src := strings.Join([]string{
		"@aekf|1",
		"@journal|g1",
		"@def|agent|g1|researcher",
		"@subject|auth|rev1|repo://example/auth",
		"@fingerprint|auth|auth/session.go|" + used,
		"@fingerprint|auth|auth/orphan.go|" + unused,
		"E|g1.e1|g1|20260715T102200Z|open|goal",
		"A|g1.a1|g1.e1|inspect|s|auth/session.go|done",
		"O|g1.o1|g1.e1|g1.a1|loc:auth/session.go#L1|fact",
		"C|g1.c1|g1.e1|g1.o1|claim|0.9|current",
		"",
	}, "\n")
	doc := parseDoc(t, src)
	res, err := Snapshot(doc, SnapshotOptions{SourceID: "g1-log", CreatedAt: "20260715T120000Z"})
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(res.Issues) {
		t.Fatalf("snapshot lint: %#v", res.Issues)
	}
	if strings.Contains(res.Text, "auth/orphan.go") {
		t.Fatalf("uncited fingerprint should be pruned:\n%s", res.Text)
	}
	if !strings.Contains(res.Text, "auth/session.go") {
		t.Fatalf("cited fingerprint must stay:\n%s", res.Text)
	}

	kept, err := Snapshot(doc, SnapshotOptions{SourceID: "g1-log", CreatedAt: "20260715T120000Z", KeepFingerprints: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(kept.Text, "auth/orphan.go") {
		t.Fatalf("-keep-fingerprints should retain uncited paths:\n%s", kept.Text)
	}
}

func TestSnapshotStampsBareIdsOnMergedInput(t *testing.T) {
	src := strings.Join([]string{
		"@aekf|1",
		"@merge|20260715T110000Z|g1",
		"@def|agent|g1|researcher",
		"E|e1|g1|20260715T102200Z|open|goal",
		"O|o1|e1|a1|loc:x.go#L1|fact",
		"C|c1|e1|o1|claim|0.9|current",
		"",
	}, "\n")
	doc := parseDoc(t, src)
	res, err := Snapshot(doc, SnapshotOptions{SourceID: "src", CreatedAt: "20260715T120000Z"})
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(res.Issues) {
		t.Fatalf("snapshot lint: %#v", res.Issues)
	}
	if !strings.Contains(res.Text, "provenance=c1") {
		t.Fatalf("rewritten/bare ids still need provenance=\n%s", res.Text)
	}
}

func verificationJournals(t *testing.T) (*aekf.Document, *aekf.Document) {
	t.Helper()
	g1 := strings.Join([]string{
		"@aekf|1",
		"@journal|g1",
		"@def|agent|g1|writer",
		"E|g1.e1|g1|20261222T100000Z|open|Review rotation",
		"A|g1.a1|g1.e1|inspect|src1|x.go|done",
		"O|g1.o1|g1.e1|g1.a1|loc:x.go#L1|fact",
		"C|g1.c1|g1.e1|g1.o1|claim|0.9|current",
		"",
	}, "\n")
	g2 := strings.Join([]string{
		"@aekf|1",
		"@journal|g2",
		"@def|agent|g2|human:maya",
		"E|g2.e1|g2|20261222T102000Z|open|Review",
		"R|g2.r1|g2|verifies|g1.c1||20261222T110000Z",
		"",
	}, "\n")
	d1 := parseDoc(t, g1)
	d2 := parseDoc(t, g2)
	_, issues1, err := aekf.Lint(strings.NewReader(g1))
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(issues1) {
		t.Fatalf("g1 journal lint: %#v", issues1)
	}
	_, issues2, err := aekf.Lint(strings.NewReader(g2))
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(issues2) {
		t.Fatalf("g2 journal lint: %#v", issues2)
	}
	return d1, d2
}

func TestMergePreservesVerificationAndActorDefinition(t *testing.T) {
	d1, d2 := verificationJournals(t)
	res, err := Merge([]*aekf.Document{d1, d2}, MergeOptions{CreatedAt: "20261222T120000Z"})
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(res.Issues) {
		t.Fatalf("merge lint: %#v", res.Issues)
	}
	if !strings.Contains(res.Text, "@def|agent|g2|human:maya") {
		t.Fatalf("merge must keep the verifier actor definition:\n%s", res.Text)
	}
	if !strings.Contains(res.Text, "R|g2.r1|g2|verifies|g1.c1||20261222T110000Z") {
		t.Fatalf("merge must keep the verifies edge:\n%s", res.Text)
	}
	merged := parseDoc(t, res.Text)
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	if got := aekf.TrustTiers(merged, nil, now)["g1.c1"]; got != aekf.TrustHumanReviewed {
		t.Fatalf("merged trust tier = %s, want human-reviewed", got)
	}
}

func TestMergedSnapshotPreservesVerificationAndLints(t *testing.T) {
	d1, d2 := verificationJournals(t)
	res, err := Merge([]*aekf.Document{d1, d2}, MergeOptions{
		CreatedAt: "20261222T120000Z",
		Compact:   true,
		SourceID:  "merge-g1-g2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if aekf.HasErrors(res.Issues) {
		t.Fatalf("merged snapshot lint: %#v", res.Issues)
	}
	if !strings.Contains(res.Text, "@def|agent|g2|human:maya") {
		t.Fatalf("merged snapshot must keep the verifier actor definition:\n%s", res.Text)
	}
	if !strings.Contains(res.Text, "R|g2.r1|g2|verifies|g1.c1||20261222T110000Z") {
		t.Fatalf("merged snapshot must keep the verifies edge for its retained target:\n%s", res.Text)
	}
	if !strings.Contains(res.Text, "C|g1.c1|") {
		t.Fatalf("merged snapshot should retain the verified claim:\n%s", res.Text)
	}
	merged := parseDoc(t, res.Text)
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	if got := aekf.TrustTiers(merged, nil, now)["g1.c1"]; got != aekf.TrustHumanReviewed {
		t.Fatalf("merged snapshot trust tier = %s, want human-reviewed", got)
	}
}

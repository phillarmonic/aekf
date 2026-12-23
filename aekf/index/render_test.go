package index

import (
	"strings"
	"testing"
	"time"

	"github.com/phillarmonic/aekf/aekf"
)

func TestRenderCurrentClaimsFirstAndDropsSuperseded(t *testing.T) {
	src := strings.Join([]string{
		"@aekf|1",
		"E|e1|g1|20260715T102200Z|done|goal",
		"O|o1|e1|a1|loc:auth/session.go#L1|old observation",
		"C|c0|e1|o1|Old claim|0.5|superseded",
		"C|c1|e1|o1|Current claim|0.9|current",
		"R|r1|c1|supersedes|c0|1",
		"S|s1|e1|final|Done via summary",
		"A|a1|e1|inspect|src1|auth/session.go|done",
		"",
	}, "\n")
	doc, _, err := aekf.Parse(strings.NewReader(src))
	check(t, err)
	pack, err := Render(doc, RenderOptions{Counter: aekf.HeuristicCounter, Encoding: "heuristic"})
	check(t, err)
	if strings.Contains(pack.Text, "C|c0|") {
		t.Fatalf("superseded claim kept:\n%s", pack.Text)
	}
	if !strings.Contains(pack.Text, "C|c1|") {
		t.Fatalf("current claim missing:\n%s", pack.Text)
	}
	idxC := strings.Index(pack.Text, "C|c1|")
	idxS := strings.Index(pack.Text, "S|s1|")
	if idxC < 0 || idxS < 0 || idxC > idxS {
		t.Fatalf("current claim should precede summary:\n%s", pack.Text)
	}
	if strings.Contains(pack.Text, "A|a1|") {
		t.Fatalf("action should drop when summary exists for done E:\n%s", pack.Text)
	}
	_, issues, err := aekf.Lint(strings.NewReader(pack.Text))
	check(t, err)
	if aekf.HasErrors(issues) {
		t.Fatalf("pack lint errors: %+v", issues)
	}
}

func TestRenderFocusPaths(t *testing.T) {
	src := strings.Join([]string{
		"@aekf|1",
		"E|e1|g1|20260715T102200Z|open|goal",
		"O|o1|e1|a1|loc:internal/store/foo.go#L1|store fact",
		"O|o2|e1|a2|loc:web/app.ts#L1|web fact",
		"",
	}, "\n")
	doc, _, err := aekf.Parse(strings.NewReader(src))
	check(t, err)
	pack, err := Render(doc, RenderOptions{
		Counter:    aekf.HeuristicCounter,
		Encoding:   "heuristic",
		FocusPaths: []string{"internal/store/**"},
	})
	check(t, err)
	if !strings.Contains(pack.Text, "O|o1|") {
		t.Fatalf("focus path dropped the store observation:\n%s", pack.Text)
	}
	if strings.Contains(pack.Text, "O|o2|") {
		t.Fatalf("focus path leaked the web observation:\n%s", pack.Text)
	}
}

func TestRenderTokenBudgetDropsActions(t *testing.T) {
	src := strings.Join([]string{
		"@aekf|1",
		"E|e1|g1|20260715T102200Z|open|goal",
		"C|c1|e1|o1|Current claim|0.9|current",
		"O|o1|e1|a1|loc:x#L1|evidence",
		"A|a1|e1|inspect|src1|x|done",
		"",
	}, "\n")
	doc, _, err := aekf.Parse(strings.NewReader(src))
	check(t, err)
	full, err := Render(doc, RenderOptions{Counter: aekf.HeuristicCounter, Encoding: "heuristic"})
	check(t, err)
	pack, err := Render(doc, RenderOptions{
		Counter:  aekf.HeuristicCounter,
		Encoding: "heuristic",
		Budget:   full.Tokens / 2,
	})
	check(t, err)
	if pack.Tokens > full.Tokens {
		t.Fatalf("budget pack larger: %d > %d", pack.Tokens, full.Tokens)
	}
	if !strings.Contains(pack.Text, "C|c1|") {
		t.Fatalf("budget dropped current claim:\n%s", pack.Text)
	}
}

func TestRenderKeepsVerificationAndActor(t *testing.T) {
	src := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|writer",
		"@def|agent|g2|human:maya",
		"E|e1|g1|20261222T100000Z|open|goal",
		"A|a1|e1|inspect|src1|x.go|done",
		"O|o1|e1|a1|loc:x.go#L1|fact",
		"C|c1|e1|o1|claim|0.9|current|20261222T101000Z",
		"R|r1|g2|verifies|c1||20261222T103000Z",
		"",
	}, "\n")
	doc, _, err := aekf.Parse(strings.NewReader(src))
	check(t, err)
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	for _, opts := range []RenderOptions{
		{Counter: aekf.HeuristicCounter, Encoding: "heuristic"},
		{Counter: aekf.HeuristicCounter, Encoding: "heuristic", Focus: []string{"c1"}},
	} {
		pack, err := Render(doc, opts)
		check(t, err)
		if !strings.Contains(pack.Text, "@def|agent|g2|human:maya") {
			t.Fatalf("render dropped the verifier actor definition:\n%s", pack.Text)
		}
		if !strings.Contains(pack.Text, "R|r1|g2|verifies|c1||20261222T103000Z") {
			t.Fatalf("render dropped the verifies edge for a retained target:\n%s", pack.Text)
		}
		parsed, issues, err := aekf.Lint(strings.NewReader(pack.Text))
		check(t, err)
		if aekf.HasErrors(issues) {
			t.Fatalf("rendered pack lint errors: %#v", issues)
		}
		if got := aekf.TrustTiers(parsed, nil, now)["c1"]; got != aekf.TrustHumanReviewed {
			t.Fatalf("rendered pack trust tier = %s, want human-reviewed", got)
		}
	}
}

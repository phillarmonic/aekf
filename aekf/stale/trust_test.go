package stale

import (
	"strings"
	"testing"
	"time"

	"github.com/phillarmonic/aekf/aekf"
)

func TestVerifiedClaimBecomesUnverifiedWhenStale(t *testing.T) {
	src := strings.Join([]string{
		"@aekf|1",
		"@def|agent|g1|writer",
		"@def|agent|g2|human:maya",
		"E|e1|g1|20261222T100000Z|open|goal",
		"O|o1|e1|a1|f1|observed|20261222T100500Z",
		"C|c1|e1|o1|claim|0.9|current|at=20261222T101000Z|stale_after=20261223T000000Z",
		"R|r1|g2|verifies|c1||20261222T110000Z",
		"",
	}, "\n")
	doc, _, err := aekf.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Evaluate(doc, Config{Now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels["c1"] != Fresh {
		t.Fatalf("before deadline label = %s, want fresh", rep.Labels["c1"])
	}
	before := aekf.TrustTiers(doc, nil, time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC))
	if before["c1"] != aekf.TrustHumanReviewed {
		t.Fatalf("fresh verified tier = %s, want human-reviewed", before["c1"])
	}

	at := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	rep, err = Evaluate(doc, Config{Now: at})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels["c1"] != Stale {
		t.Fatalf("at deadline label = %s, want stale; verifies must not make it fresh", rep.Labels["c1"])
	}
	if rep.Labels["c1"] == Reverified {
		t.Fatal("verifies alone must not reverify a stale claim")
	}
	staleIDs := map[string]bool{}
	for id, label := range rep.Labels {
		if label == Stale {
			staleIDs[id] = true
		}
	}
	after := aekf.TrustTiers(doc, staleIDs, at)
	if after["c1"] != aekf.TrustUnverified {
		t.Fatalf("stale verified tier = %s, want unverified", after["c1"])
	}
}

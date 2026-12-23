package aekf

import (
	"os"
	"strings"
	"testing"
	"time"
)

func mustTrustDoc(t *testing.T, src string) *Document {
	t.Helper()
	doc, _, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func mustTS(t *testing.T, s string) time.Time {
	t.Helper()
	ts, ok := parseTS(s)
	if !ok {
		t.Fatalf("bad timestamp %q", s)
	}
	return ts
}

func TestTrustFixtureTiers(t *testing.T) {
	src, err := os.ReadFile("testdata/trust.aekf")
	if err != nil {
		t.Fatal(err)
	}
	doc, issues, err := Lint(strings.NewReader(string(src)))
	if err != nil {
		t.Fatal(err)
	}
	if HasErrors(issues) {
		for _, is := range issues {
			t.Logf("line %d: %s [%s] %s", is.Line, is.Sev, is.Code, is.Msg)
		}
		t.Fatal("trust fixture should lint without errors")
	}
	selfWarnings := 0
	for _, is := range issues {
		if is.Code == "verification" && is.Sev == SevWarning && strings.Contains(is.Msg, "self-check") {
			selfWarnings++
		}
		if is.Code == "relation-type" {
			t.Fatalf("verifies should be a known relation type: %#v", is)
		}
	}
	if selfWarnings != 2 {
		t.Fatalf("self-check warnings = %d, want 2 (r3 and r7): %#v", selfWarnings, issues)
	}

	tests := []struct {
		name   string
		now    string
		wantC1 TrustTier
		wantC2 TrustTier
		wantC3 TrustTier
	}{
		{"before any check", "20261222T102900Z", TrustUnverified, TrustUnverified, TrustUnverified},
		{"process check arrives", "20261222T103000Z", TrustMachineConfirmed, TrustMachineConfirmed, TrustUnverified},
		{"human check arrives", "20261222T110000Z", TrustHumanReviewed, TrustMachineConfirmed, TrustUnverified},
		{"self check changes nothing", "20261222T111000Z", TrustHumanReviewed, TrustMachineConfirmed, TrustUnverified},
		{"next day review is current", "20261223T010000Z", TrustHumanReviewed, TrustMachineConfirmed, TrustUnverified},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tiers := TrustTiers(doc, nil, mustTS(t, tt.now))
			if tiers["c1"] != tt.wantC1 || tiers["c2"] != tt.wantC2 || tiers["c3"] != tt.wantC3 {
				t.Fatalf("tiers c1=%s c2=%s c3=%s, want %s/%s/%s (all=%v)",
					tiers["c1"], tiers["c2"], tiers["c3"], tt.wantC1, tt.wantC2, tt.wantC3, tiers)
			}
		})
	}
}

const trustBase = `@aekf|1
@def|agent|g1|writer
@def|agent|g2|human:maya
@def|agent|g3|process:nightly
@def|agent|g4|team:release
E|e1|g1|20261222T100000Z|open|goal
O|o1|e1|a1|loc:auth/session.go#L1|observed|20261222T100500Z
C|c1|e1|o1|claim|0.9|current|20261222T101000Z
`

func TestTrustTierRules(t *testing.T) {
	now := mustTS(t, "20261222T120000Z")
	tests := []struct {
		name  string
		extra string
		base  string
		now   string
		stale map[string]bool
		want  TrustTier
	}{
		{
			name: "no checks is unverified",
			want: TrustUnverified,
		},
		{
			name:  "machine agent gives machine confirmed",
			extra: "@def|agent|g6|agent/reviewer\nR|r1|g6|verifies|c1||20261222T103000Z\n",
			want:  TrustMachineConfirmed,
		},
		{
			name:  "process actor gives machine confirmed",
			extra: "R|r1|g3|verifies|c1||20261222T103000Z\n",
			want:  TrustMachineConfirmed,
		},
		{
			name:  "team actor gives machine confirmed",
			extra: "R|r1|g4|verifies|c1||20261222T103000Z\n",
			want:  TrustMachineConfirmed,
		},
		{
			name: "team and process actors never reach human reviewed",
			extra: "@def|agent|g6|team:human:lead\n@def|agent|g7|process:human:bot\n" +
				"R|r1|g6|verifies|c1||20261222T103000Z\n" +
				"R|r2|g7|verifies|c1||20261222T104000Z\n",
			want: TrustMachineConfirmed,
		},
		{
			name:  "human actor gives human reviewed",
			extra: "R|r1|g2|verifies|c1||20261222T103000Z\n",
			want:  TrustHumanReviewed,
		},
		{
			name:  "human outranks machine",
			extra: "R|r1|g3|verifies|c1||20261222T103000Z\nR|r2|g2|verifies|c1||20261222T104000Z\n",
			want:  TrustHumanReviewed,
		},
		{
			name:  "self check by same id is ignored",
			extra: "R|r1|g1|verifies|c1||20261222T103000Z\n",
			want:  TrustUnverified,
		},
		{
			name:  "self check by alias identity value is ignored",
			extra: "@def|agent|g6|writer\nR|r1|g6|verifies|c1||20261222T103000Z\n",
			want:  TrustUnverified,
		},
		{
			name:  "self check by human alias is ignored",
			base:  strings.Replace(trustBase, "@def|agent|g1|writer", "@def|agent|g1|human:maya", 1),
			extra: "R|r1|g2|verifies|c1||20261222T103000Z\n",
			want:  TrustUnverified,
		},
		{
			name:  "future check does not contribute yet",
			extra: "R|r1|g2|verifies|c1||20261222T110000Z\n",
			now:   "20261222T103000Z",
			want:  TrustUnverified,
		},
		{
			name:  "check before target creation does not contribute",
			extra: "R|r1|g2|verifies|c1||20261222T100900Z\n",
			want:  TrustUnverified,
		},
		{
			name:  "check at target creation is current",
			extra: "R|r1|g3|verifies|c1||20261222T101000Z\n",
			want:  TrustMachineConfirmed,
		},
		{
			name: "replacement does not inherit checks of superseded target",
			extra: "C|c2|e1|o1|replacement|0.9|current|20261222T102000Z\n" +
				"R|r1|c2|supersedes|c1|1\n" +
				"R|r2|g2|verifies|c1||20261222T103000Z\n",
			want: TrustHumanReviewed,
		},
		{
			name:  "stale overrides human review",
			extra: "R|r1|g2|verifies|c1||20261222T103000Z\n",
			stale: map[string]bool{"c1": true},
			want:  TrustUnverified,
		},
		{
			name:  "unknown author gives no tier",
			base:  strings.Replace(trustBase, "E|e1|g1|", "E|e1|ghost|", 1),
			extra: "R|r1|g2|verifies|c1||20261222T103000Z\n",
			want:  TrustUnverified,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := trustBase
			if tt.base != "" {
				src = tt.base
			}
			doc := mustTrustDoc(t, src+tt.extra)
			at := now
			if tt.now != "" {
				at = mustTS(t, tt.now)
			}
			tiers := TrustTiers(doc, tt.stale, at)
			if got := tiers["c1"]; got != tt.want {
				t.Fatalf("tier c1 = %s, want %s", got, tt.want)
			}
			if tt.name == "replacement does not inherit checks of superseded target" {
				if got := tiers["c2"]; got != TrustUnverified {
					t.Fatalf("replacement tier c2 = %s, want unverified", got)
				}
			}
		})
	}
}

func TestTrustTierNonTargetRecordsAndStaleOverride(t *testing.T) {
	src := trustBase + "R|r1|g2|verifies|c1||20261222T103000Z\n"
	doc := mustTrustDoc(t, src)
	tiers := TrustTiers(doc, nil, mustTS(t, "20261222T120000Z"))
	if _, ok := tiers["e1"]; ok {
		t.Fatal("exploration should not carry a trust tier")
	}
	if _, ok := tiers["r1"]; ok {
		t.Fatal("relation should not carry a trust tier")
	}
	if tiers["o1"] != TrustUnverified {
		t.Fatalf("unverified observation tier = %s", tiers["o1"])
	}
	stale := TrustTiers(doc, map[string]bool{"c1": true}, mustTS(t, "20261222T120000Z"))
	if stale["c1"] != TrustUnverified {
		t.Fatalf("stale claim tier = %s, want unverified", stale["c1"])
	}
}

func TestTrustTierIgnoresVerificationOfNonFactualRecord(t *testing.T) {
	src := trustBase + "R|r1|g2|verifies|e1||20261222T103000Z\n"
	doc := mustTrustDoc(t, src)
	tiers := TrustTiers(doc, nil, mustTS(t, "20261222T120000Z"))
	if _, ok := tiers["e1"]; ok {
		t.Fatal("verification of an exploration must not give it a tier")
	}
	if tiers["c1"] != TrustUnverified {
		t.Fatalf("unrelated claim tier = %s, want unverified", tiers["c1"])
	}
}

func TestTrustTierHelpers(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want TrustTier
		ok   bool
	}{
		{"unverified", TrustUnverified, true},
		{"machine-confirmed", TrustMachineConfirmed, true},
		{"human-reviewed", TrustHumanReviewed, true},
		{"bogus", "", false},
		{"", "", false},
	} {
		got, ok := ParseTrustTier(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ParseTrustTier(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
	if !TrustTierAtLeast(TrustHumanReviewed, TrustMachineConfirmed) {
		t.Error("human-reviewed should be at least machine-confirmed")
	}
	if TrustTierAtLeast(TrustUnverified, TrustMachineConfirmed) {
		t.Error("unverified should be below machine-confirmed")
	}
	if TrustTierAtLeast("", TrustUnverified) {
		t.Error("an empty tier should be below every minimum")
	}
}

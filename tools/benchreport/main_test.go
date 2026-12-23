package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestParseBenchmarkOutput(t *testing.T) {
	output := strings.Join([]string{
		"goos: darwin",
		"goarch: arm64",
		"pkg: github.com/phillarmonic/aekf/aekf/index",
		"BenchmarkQueryStructural/n=1000-10         1000   2037306 ns/op   1048576 B/op   14702 allocs/op",
		"BenchmarkFreshnessCacheHit/n=1000-10       1000   6285056 ns/op   1363148 B/op   15901 allocs/op",
		"BenchmarkFreshnessCacheMiss/n=1000-10      1000  13681028 ns/op   3774873 B/op   40096 allocs/op",
		"BenchmarkSemanticRank/n=1000-10            1000   4200403 ns/op   2516582 B/op   35752 allocs/op",
		"PASS",
	}, "\n")
	groups, err := parseBenchmarkOutput(output)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 4 {
		t.Fatalf("groups = %d, want 4", len(groups))
	}
	if groups[0].Key != "query_structural" || len(groups[0].Rows) != 1 {
		t.Fatalf("first group = %#v", groups[0])
	}
	row := groups[0].Rows[0]
	if row.N != 1000 || row.NSPerOp != 2037306 || row.BytesPerOp != 1048576 || row.AllocsPerOp != 14702 {
		t.Fatalf("row = %#v", row)
	}
	if groups[3].Key != "semantic_rank" || groups[3].Rows[0].NSPerOp != 4200403 {
		t.Fatalf("semantic group = %#v", groups[3])
	}
}

func TestMeasureAccuracyCorpus(t *testing.T) {
	root := filepath.Join("..", "..")
	meta := commonMeta{SchemaVersion: 1, Repetitions: 3}
	got, err := measureAccuracy(root, meta)
	if err != nil {
		t.Fatal(err)
	}
	want := accuracySummary{
		EvaluatedClaims: 35,
		ExpectedStale:   6,
		ExpectedFresh:   29,
		Detected:        5,
		Missed:          1,
		WronglyFlagged:  5,
		FalsePositives:  5,
		CorrectlyFresh:  24,
	}
	if got.Summary != want {
		t.Fatalf("summary = %+v, want %+v", got.Summary, want)
	}
	if len(got.Cases) != 7 {
		t.Fatalf("cases = %d, want 7", len(got.Cases))
	}
	if got.Repetitions != 3 {
		t.Fatalf("repetitions = %d, want 3", got.Repetitions)
	}
}

func TestMeasureTokensReportsOutcome(t *testing.T) {
	root := filepath.Join("..", "..")
	meta := commonMeta{SchemaVersion: 1, Repetitions: 3}
	got, err := measureTokens(root, meta)
	if err != nil {
		t.Fatal(err)
	}
	if got.Tokenizer != tokenizerEncoding {
		t.Fatalf("tokenizer = %q", got.Tokenizer)
	}
	if len(got.Representations) != 3 || len(got.Outcomes) != 2 {
		t.Fatalf("representations=%d outcomes=%d", len(got.Representations), len(got.Outcomes))
	}
	for _, rep := range got.Representations {
		if rep.Tokens <= 0 || rep.Bytes <= 0 || rep.ItemCount <= 0 {
			t.Fatalf("bad representation %#v", rep)
		}
	}
	for _, outcome := range got.Outcomes {
		if !strings.Contains(outcome.Outcome, "AEKF") {
			t.Fatalf("outcome = %#v", outcome)
		}
	}
}

func TestFormatCommaInt(t *testing.T) {
	cases := map[int64]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567", -1000: "-1,000"}
	for value, want := range cases {
		if got := formatCommaInt(value); got != want {
			t.Fatalf("formatCommaInt(%d) = %q, want %q", value, got, want)
		}
	}
}

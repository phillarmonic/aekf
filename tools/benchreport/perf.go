package main

import (
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

type benchmarkRow struct {
	N           int     `json:"n"`
	NSPerOp     float64 `json:"ns_per_op"`
	MSPerOp     float64 `json:"ms_per_op"`
	BytesPerOp  float64 `json:"bytes_per_op"`
	AllocsPerOp float64 `json:"allocs_per_op"`
}

type benchmarkGroup struct {
	Key         string         `json:"key"`
	Label       string         `json:"label"`
	Parameter   string         `json:"parameter"`
	Description string         `json:"description"`
	Rows        []benchmarkRow `json:"rows"`
}

type benchmarkSetup struct {
	Command     string `json:"command"`
	Benchtime   string `json:"benchtime"`
	Description string `json:"description"`
}

type annThreshold struct {
	Vectors int `json:"vectors"`
	P95MS   int `json:"p95_ms"`
}

type performanceResult struct {
	Setup  benchmarkSetup   `json:"setup"`
	Groups []benchmarkGroup `json:"groups"`
	commonMeta
	ANNThreshold annThreshold `json:"ann_threshold"`
}

type benchmarkGroupDef struct {
	Key         string
	Benchmark   string
	Label       string
	Parameter   string
	Description string
}

var benchmarkGroupDefs = []benchmarkGroupDef{
	{
		Key:         "query_structural",
		Benchmark:   "BenchmarkQueryStructural",
		Label:       "Structural query (`SkipFresh`)",
		Parameter:   "`n` claims",
		Description: "Structural filter over claim records with freshness skipped.",
	},
	{
		Key:         "freshness_cache_hit",
		Benchmark:   "BenchmarkFreshnessCacheHit",
		Label:       "Freshness cache hit",
		Parameter:   "`n` claims",
		Description: "Same query with fingerprint staleness and a warm cache (no parse, no git diff).",
	},
	{
		Key:         "freshness_cache_miss",
		Benchmark:   "BenchmarkFreshnessCacheMiss",
		Label:       "Freshness cache miss",
		Parameter:   "`n` claims",
		Description: "Invalidates the row, then re-parses and re-evaluates the whole document.",
	},
	{
		Key:         "semantic_rank",
		Benchmark:   "BenchmarkSemanticRank",
		Label:       "Semantic rank (top 20)",
		Parameter:   "`n` vectors",
		Description: "Structural filter on type C, then brute-force rank of unit vectors.",
	},
}

var (
	benchmarkLinePattern = regexp.MustCompile(`^Benchmark\S+\s+\d+\s+[0-9.]+\s+ns/op(?:\s+[0-9.]+\s+B/op)?(?:\s+[0-9.]+\s+allocs/op)?`)
	gmpSuffixPattern     = regexp.MustCompile(`-\d+$`)
)

func measurePerformance(root string, meta commonMeta, skip bool) (performanceResult, error) {
	reps := max(meta.Repetitions, 1)
	benchtime := fmt.Sprintf("%dx", reps)
	command := fmt.Sprintf("go test -short -run NONE -bench . -benchmem -benchtime %s ./aekf/index/... ./aekf/embed/...", benchtime)
	result := performanceResult{
		commonMeta: baseMeta(meta, "go-benchmarks", "synthetic in-memory SQLite catalogs in aekf/index and aekf/embed benchmark tests"),
		Setup: benchmarkSetup{
			Command:   command,
			Benchtime: benchtime,
			Description: "Catalogs are synthetic in-memory SQLite indexes of n claim records (plus one observation); the committed result run uses the -short sizes of 1,000 and 10,000. " +
				"Semantic ranking uses 8-dimensional mock vectors stored unit-length and scored with a once-normalized query dot product.",
		},
		ANNThreshold: annThreshold{Vectors: 10_000, P95MS: 50},
	}
	if skip {
		return result, nil
	}
	// #nosec G204 -- fixed go test invocation with an integer repetition count
	cmd := exec.Command("go", "test", "-short", "-run", "NONE", "-bench", ".", "-benchmem", "-benchtime", benchtime, "./aekf/index/...", "./aekf/embed/...")
	cmd.Dir = root
	output, runErr := cmd.CombinedOutput()
	if runErr != nil {
		return performanceResult{}, fmt.Errorf("go benchmark failed: %w\n%s", runErr, output)
	}
	parsed, parseErr := parseBenchmarkOutput(string(output))
	if parseErr != nil {
		return performanceResult{}, parseErr
	}
	result.Groups = parsed
	return result, nil
}

func parseBenchmarkOutput(output string) ([]benchmarkGroup, error) {
	byBenchmark := map[string]map[int]benchmarkRow{}
	for line := range strings.SplitSeq(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "Benchmark") || !benchmarkLinePattern.MatchString(trimmed) {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) < 4 {
			continue
		}
		name := gmpSuffixPattern.ReplaceAllString(fields[0], "")
		base, nText, ok := strings.Cut(name, "/n=")
		if !ok {
			continue
		}
		groupDef, known := benchmarkDefByBenchmark(base)
		if !known {
			continue
		}
		n, convErr := strconv.Atoi(nText)
		if convErr != nil {
			return nil, fmt.Errorf("benchmark %s: invalid n: %w", name, convErr)
		}
		ns, _, ok := valueBeforeUnit(trimmed, "ns/op")
		if !ok {
			return nil, fmt.Errorf("benchmark %s: missing ns/op", name)
		}
		bytesOp, _, _ := valueBeforeUnit(trimmed, "B/op")
		allocs, _, _ := valueBeforeUnit(trimmed, "allocs/op")
		rows := byBenchmark[groupDef.Key]
		if rows == nil {
			rows = map[int]benchmarkRow{}
			byBenchmark[groupDef.Key] = rows
		}
		rows[n] = benchmarkRow{
			N:           n,
			NSPerOp:     ns,
			MSPerOp:     ns / 1e6,
			BytesPerOp:  bytesOp,
			AllocsPerOp: allocs,
		}
	}
	groups := make([]benchmarkGroup, 0, len(benchmarkGroupDefs))
	for _, def := range benchmarkGroupDefs {
		rowsByN := byBenchmark[def.Key]
		if len(rowsByN) == 0 {
			continue
		}
		rows := make([]benchmarkRow, 0, len(rowsByN))
		for _, n := range []int{1000, 10_000, 100_000} {
			if row, ok := rowsByN[n]; ok {
				rows = append(rows, row)
			}
		}
		if len(rows) == 0 {
			for _, row := range rowsByN {
				rows = append(rows, row)
			}
		}
		groups = append(groups, benchmarkGroup{
			Key:         def.Key,
			Label:       def.Label,
			Parameter:   def.Parameter,
			Description: def.Description,
			Rows:        rows,
		})
	}
	if len(groups) == 0 {
		return nil, fmt.Errorf("no benchmark rows were parsed from output:\n%s", output)
	}
	return groups, nil
}

func benchmarkDefByBenchmark(name string) (benchmarkGroupDef, bool) {
	for _, def := range benchmarkGroupDefs {
		if def.Benchmark == name {
			return def, true
		}
	}
	return benchmarkGroupDef{}, false
}

func valueBeforeUnit(line, unit string) (float64, string, bool) {
	fields := strings.Fields(line)
	for i := 0; i+1 < len(fields); i++ {
		if fields[i+1] != unit {
			continue
		}
		value, err := strconv.ParseFloat(fields[i], 64)
		if err != nil {
			return 0, "", false
		}
		return value, fields[i], true
	}
	return 0, "", false
}

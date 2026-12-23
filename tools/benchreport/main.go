// Command benchreport regenerates the committed benchmark, staleness accuracy,
// and token comparison results under bench/results and the performance docs
// page from those files.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	accuracyCorpusPath = "bench/corpus/staleness/stale-accuracy.aekf"
	accuracyCasesPath  = "bench/corpus/staleness/cases.json"
	tokenCorpusPath    = "examples/memory-loop.aekf"
	tokenizerEncoding  = "cl100k_base"
	defaultResultsDir  = "bench/results"
	defaultDocsPath    = "docs/performance.md"
)

type machineInfo struct {
	Hostname string `json:"hostname,omitempty"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	CPUModel string `json:"cpu_model,omitempty"`
	CPUs     int    `json:"cpus"`
}

type commonMeta struct {
	Kind          string      `json:"kind"`
	Corpus        string      `json:"corpus"`
	CorpusCommit  string      `json:"corpus_commit"`
	MeasuredAt    string      `json:"measured_at"`
	GoVersion     string      `json:"go_version"`
	Machine       machineInfo `json:"machine"`
	SchemaVersion int         `json:"schema_version"`
	Repetitions   int         `json:"repetitions"`
}

func main() {
	if runErr := run(os.Args[1:], os.Stdout); runErr != nil {
		fmt.Fprintln(os.Stderr, "benchreport:", runErr)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("benchreport", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	rootFlag := flags.String("root", ".", "repository root")
	outFlag := flags.String("out", defaultResultsDir, "result directory relative to root")
	docsFlag := flags.String("docs", defaultDocsPath, "performance page relative to root")
	repsFlag := flags.Int("reps", 3, "repetitions for each measurement")
	skipBenchFlag := flags.Bool("skip-go-bench", false, "skip the Go benchmark run (for focused local checks)")
	if parseErr := flags.Parse(args); parseErr != nil {
		return parseErr
	}
	if *repsFlag < 1 {
		return errors.New("reps must be at least 1")
	}
	absRoot, absErr := filepath.Abs(*rootFlag)
	if absErr != nil {
		return absErr
	}
	resultsDir := *outFlag
	if !filepath.IsAbs(resultsDir) {
		resultsDir = filepath.Join(absRoot, resultsDir)
	}
	docsPath := *docsFlag
	if !filepath.IsAbs(docsPath) {
		docsPath = filepath.Join(absRoot, docsPath)
	}

	meta := commonMeta{
		SchemaVersion: 1,
		CorpusCommit:  gitHead(absRoot),
		Machine:       detectMachine(),
		Repetitions:   *repsFlag,
		MeasuredAt:    time.Now().UTC().Format(time.RFC3339),
		GoVersion:     runtime.Version(),
	}

	perf, perfErr := measurePerformance(absRoot, meta, *skipBenchFlag)
	if perfErr != nil {
		return perfErr
	}
	accuracy, accuracyErr := measureAccuracy(absRoot, meta)
	if accuracyErr != nil {
		return accuracyErr
	}
	tokens, tokensErr := measureTokens(absRoot, meta)
	if tokensErr != nil {
		return tokensErr
	}

	if mkErr := os.MkdirAll(resultsDir, 0o750); mkErr != nil {
		return mkErr
	}
	if writeErr := writeJSONFile(filepath.Join(resultsDir, "performance.json"), perf); writeErr != nil {
		return writeErr
	}
	if writeErr := writeJSONFile(filepath.Join(resultsDir, "staleness.json"), accuracy); writeErr != nil {
		return writeErr
	}
	if writeErr := writeJSONFile(filepath.Join(resultsDir, "tokens.json"), tokens); writeErr != nil {
		return writeErr
	}
	doc, docErr := renderPerformanceDoc(resultsDir)
	if docErr != nil {
		return docErr
	}
	if writeErr := os.WriteFile(docsPath, doc, 0o600); writeErr != nil {
		return writeErr
	}
	_, _ = fmt.Fprintf(out, "wrote %s, %s, %s, and %s\n",
		filepath.Join(resultsDir, "performance.json"),
		filepath.Join(resultsDir, "staleness.json"),
		filepath.Join(resultsDir, "tokens.json"),
		docsPath)
	return nil
}

func baseMeta(meta commonMeta, kind, corpus string) commonMeta {
	meta.Kind = kind
	meta.Corpus = corpus
	return meta
}

func writeJSONFile(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o600)
}

func readJSONFile(path string, value any) error {
	// #nosec G304 -- path is inside the benchmark result directory
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}

func gitHead(root string) string {
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

func detectMachine() machineInfo {
	host, _ := os.Hostname()
	return machineInfo{
		Hostname: host,
		OS:       runtime.GOOS,
		Arch:     runtime.GOARCH,
		CPUs:     runtime.NumCPU(),
		CPUModel: detectCPUModel(),
	}
}

func detectCPUModel() string {
	switch runtime.GOOS {
	case "darwin":
		out, err := exec.Command("sysctl", "-n", "machdep.cpu.brand_string").Output()
		if err == nil {
			return strings.TrimSpace(string(out))
		}
	case "linux":
		data, err := os.ReadFile("/proc/cpuinfo")
		if err == nil {
			for line := range strings.SplitSeq(string(data), "\n") {
				key, value, ok := strings.Cut(line, ":")
				if ok && strings.TrimSpace(key) == "model name" {
					return strings.TrimSpace(value)
				}
			}
		}
	}
	return ""
}

package main

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/index"
	"github.com/phillarmonic/aekf/aekf/okf"
)

type tokenRepresentation struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Units       string `json:"units"`
	ItemCount   int    `json:"item_count"`
	Files       int    `json:"files"`
	Bytes       int    `json:"bytes"`
	Tokens      int    `json:"tokens"`
}

type tokenOutcome struct {
	Comparison  string  `json:"comparison"`
	Outcome     string  `json:"outcome"`
	DeltaTokens int     `json:"delta_tokens"`
	Percent     float64 `json:"percent"`
	AekfLarger  bool    `json:"aekf_larger"`
}

type tokenResult struct {
	Tokenizer       string                `json:"tokenizer"`
	Method          string                `json:"method"`
	Representations []tokenRepresentation `json:"representations"`
	Outcomes        []tokenOutcome        `json:"outcomes"`
	commonMeta
}

func measureTokens(root string, meta commonMeta) (tokenResult, error) {
	corpusPath := filepath.Join(root, filepath.FromSlash(tokenCorpusPath))
	// #nosec G304 -- corpusPath is the committed example under the repository root
	srcBytes, readErr := os.ReadFile(corpusPath)
	if readErr != nil {
		return tokenResult{}, readErr
	}
	src := string(srcBytes)
	doc, issues, parseErr := aekf.Parse(bytes.NewReader(srcBytes))
	if parseErr != nil {
		return tokenResult{}, parseErr
	}
	if aekf.HasErrors(issues) {
		return tokenResult{}, fmt.Errorf("token corpus has parse errors: %#v", issues)
	}
	counter, encName, counterErr := aekf.DefaultCounter(tokenizerEncoding)
	if counterErr != nil {
		return tokenResult{}, counterErr
	}
	reps := max(meta.Repetitions, 1)
	work, tempErr := os.MkdirTemp("", "aekf-bench-tokens-*")
	if tempErr != nil {
		return tokenResult{}, tempErr
	}
	defer func() { _ = os.RemoveAll(work) }()
	subjectDirs, compareRev, pinOnly, prepErr := prepareTokenWork(work, doc)
	if prepErr != nil {
		return tokenResult{}, prepErr
	}
	fixedNow := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

	var first []tokenRepresentation
	for rep := range reps {
		measured, measureErr := measureTokensOnce(doc, src, counter, encName, okf.ExportOptions{
			Title:       "AEKF benchmark knowledge",
			Description: "Same live knowledge as examples/memory-loop.aekf.",
			License:     "MIT",
			Now:         fixedNow,
			WorkDir:     work,
			SubjectDirs: subjectDirs,
			CompareRev:  compareRev,
			PinOnly:     pinOnly,
		})
		if measureErr != nil {
			return tokenResult{}, measureErr
		}
		if rep == 0 {
			first = measured
			continue
		}
		if !sameTokenRepresentations(first, measured) {
			return tokenResult{}, fmt.Errorf("token repetition %d produced different counts", rep+1)
		}
	}
	if len(first) != 3 {
		return tokenResult{}, errors.New("token measurement requires AEKF, rendered pack, and OKF representations")
	}
	raw := first[0].Tokens
	outcomes := []tokenOutcome{
		compareTokenOutcome("aekf_vs_rendered_context_pack", "the rendered context pack", raw, first[1].Tokens),
		compareTokenOutcome("aekf_vs_okf_export", "the OKF export", raw, first[2].Tokens),
	}
	return tokenResult{
		commonMeta:      baseMeta(meta, "token-comparison", tokenCorpusPath),
		Tokenizer:       encName,
		Method:          "UTF-8 token count with one tiktoken encoding; raw source and rendered pack are counted as their full text, OKF is counted over concatenated bundle files in path order",
		Representations: first,
		Outcomes:        outcomes,
	}, nil
}

func measureTokensOnce(doc *aekf.Document, src string, counter aekf.TokenCounter, encName string, exportOpts okf.ExportOptions) ([]tokenRepresentation, error) {
	rawTokens := counter(src)
	pack, renderErr := index.Render(doc, index.RenderOptions{Counter: counter, Encoding: encName})
	if renderErr != nil {
		return nil, renderErr
	}
	exported, exportErr := okf.Export(doc, exportOpts)
	if exportErr != nil {
		return nil, exportErr
	}
	var bundle bytes.Buffer
	for _, file := range exported.Files {
		bundle.Write(file.Data)
	}
	okfTokens := counter(bundle.String())
	return []tokenRepresentation{
		{
			Name:        "aekf",
			Description: "Raw AEKF source file",
			Units:       "records",
			ItemCount:   len(doc.Records),
			Files:       1,
			Bytes:       len(src),
			Tokens:      rawTokens,
		},
		{
			Name:        "rendered_context_pack",
			Description: "Context pack from index.Render with no budget trim",
			Units:       "records",
			ItemCount:   pack.Records,
			Files:       1,
			Bytes:       len(pack.Text),
			Tokens:      pack.Tokens,
		},
		{
			Name:        "okf_export",
			Description: "OKF bundle from okf.Export with all live observations and claims",
			Units:       "concepts",
			ItemCount:   exported.Concepts,
			Files:       len(exported.Files),
			Bytes:       bundle.Len(),
			Tokens:      okfTokens,
		},
	}, nil
}

func compareTokenOutcome(comparison, otherName string, raw, other int) tokenOutcome {
	delta := raw - other
	percent := 0.0
	if other != 0 {
		percent = math.Round(float64(delta)/float64(other)*1000) / 10
	}
	out := tokenOutcome{
		Comparison:  comparison,
		AekfLarger:  raw > other,
		DeltaTokens: delta,
		Percent:     percent,
	}
	switch {
	case raw > other:
		out.Outcome = fmt.Sprintf("AEKF is larger than %s by %d tokens (%.1f%% of %s).", otherName, delta, percent, otherName)
	case raw < other:
		out.Outcome = fmt.Sprintf("AEKF is smaller than %s by %d tokens (%.1f%% of %s).", otherName, -delta, -percent, otherName)
	default:
		out.Outcome = fmt.Sprintf("AEKF and %s have the same token count.", otherName)
	}
	return out
}

func prepareTokenWork(work string, doc *aekf.Document) (map[string]string, string, bool, error) {
	subjectID, version := "", ""
	for _, d := range doc.Directives {
		if d.Name != "subject" || len(d.Args) < 2 {
			continue
		}
		subjectID, version = d.Args[0], d.Args[1]
		break
	}
	if subjectID == "" || version == "" {
		return nil, "", false, nil
	}
	initCmd := exec.Command("git", "init", "-q")
	initCmd.Dir = work
	if out, err := initCmd.CombinedOutput(); err != nil {
		return nil, "", false, fmt.Errorf("init token work repo: %w\n%s", err, out)
	}
	commitCmd := exec.Command("git", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "baseline")
	commitCmd.Dir = work
	commitCmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=aekf", "GIT_AUTHOR_EMAIL=aekf@example.invalid",
		"GIT_COMMITTER_NAME=aekf", "GIT_COMMITTER_EMAIL=aekf@example.invalid")
	if out, err := commitCmd.CombinedOutput(); err != nil {
		return nil, "", false, fmt.Errorf("commit token work repo: %w\n%s", err, out)
	}
	tagCmd := exec.Command("git", "tag", version) // #nosec G204 -- tag is the corpus subject revision
	tagCmd.Dir = work
	if out, err := tagCmd.CombinedOutput(); err != nil {
		return nil, "", false, fmt.Errorf("tag token work repo: %w\n%s", err, out)
	}
	return map[string]string{subjectID: work}, version, true, nil
}

func sameTokenRepresentations(a, b []tokenRepresentation) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

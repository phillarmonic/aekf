package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/stale"
)

type accuracyEdit struct {
	File string `json:"file"`
	Old  string `json:"old"`
	New  string `json:"new"`
}

type accuracyCaseSpec struct {
	ID            string         `json:"id"`
	Description   string         `json:"description"`
	Edits         []accuracyEdit `json:"edits"`
	ExpectedStale []string       `json:"expected_stale"`
	ExpectedFresh []string       `json:"expected_fresh"`
}

type accuracySpec struct {
	Corpus string             `json:"corpus"`
	Unit   string             `json:"unit"`
	Claims []string           `json:"claims"`
	Cases  []accuracyCaseSpec `json:"cases"`
}

type accuracySummary struct {
	EvaluatedClaims int `json:"evaluated_claims"`
	ExpectedStale   int `json:"expected_stale"`
	ExpectedFresh   int `json:"expected_fresh"`
	Detected        int `json:"detected"`
	Missed          int `json:"missed"`
	WronglyFlagged  int `json:"wrongly_flagged"`
	FalsePositives  int `json:"false_positives"`
	CorrectlyFresh  int `json:"correctly_fresh"`
}

type accuracyCaseResult struct {
	ID             string         `json:"id"`
	Description    string         `json:"description"`
	Edits          []accuracyEdit `json:"edits"`
	ExpectedStale  []string       `json:"expected_stale"`
	ExpectedFresh  []string       `json:"expected_fresh"`
	ActualStale    []string       `json:"actual_stale"`
	ActualFresh    []string       `json:"actual_fresh"`
	Detected       []string       `json:"detected"`
	Missed         []string       `json:"missed"`
	WronglyFlagged []string       `json:"wrongly_flagged"`
	CorrectlyFresh []string       `json:"correctly_fresh"`
}

type accuracyResult struct {
	CasesFile string               `json:"cases_file"`
	Unit      string               `json:"unit"`
	Cases     []accuracyCaseResult `json:"cases"`
	commonMeta
	Summary accuracySummary `json:"summary"`
}

func measureAccuracy(root string, meta commonMeta) (accuracyResult, error) {
	corpusPath := filepath.Join(root, filepath.FromSlash(accuracyCorpusPath))
	casesPath := filepath.Join(root, filepath.FromSlash(accuracyCasesPath))
	// #nosec G304 -- corpusPath is the committed benchmark corpus under the repository root
	source, readErr := os.ReadFile(corpusPath)
	if readErr != nil {
		return accuracyResult{}, readErr
	}
	doc, issues, parseErr := aekf.Parse(bytes.NewReader(source))
	if parseErr != nil {
		return accuracyResult{}, parseErr
	}
	if aekf.HasErrors(issues) {
		return accuracyResult{}, fmt.Errorf("staleness corpus has parse errors: %#v", issues)
	}
	var spec accuracySpec
	if jsonErr := readJSONFile(casesPath, &spec); jsonErr != nil {
		return accuracyResult{}, jsonErr
	}
	if specErr := validateAccuracySpec(spec); specErr != nil {
		return accuracyResult{}, specErr
	}

	fixtureDir := filepath.Dir(corpusPath)
	result := accuracyResult{
		commonMeta: baseMeta(meta, "staleness-accuracy", accuracyCorpusPath),
		CasesFile:  accuracyCasesPath,
		Unit:       spec.Unit,
		Cases:      make([]accuracyCaseResult, 0, len(spec.Cases)),
	}
	for _, tc := range spec.Cases {
		caseResult, caseErr := runAccuracyCase(fixtureDir, doc, spec, tc, meta.Repetitions)
		if caseErr != nil {
			return accuracyResult{}, fmt.Errorf("case %s: %w", tc.ID, caseErr)
		}
		result.Cases = append(result.Cases, caseResult)
		result.Summary.EvaluatedClaims += len(spec.Claims)
		result.Summary.ExpectedStale += len(caseResult.ExpectedStale)
		result.Summary.ExpectedFresh += len(caseResult.ExpectedFresh)
		result.Summary.Detected += len(caseResult.Detected)
		result.Summary.Missed += len(caseResult.Missed)
		result.Summary.WronglyFlagged += len(caseResult.WronglyFlagged)
		result.Summary.CorrectlyFresh += len(caseResult.CorrectlyFresh)
	}
	result.Summary.FalsePositives = result.Summary.WronglyFlagged
	return result, nil
}

func validateAccuracySpec(spec accuracySpec) error {
	if len(spec.Claims) == 0 {
		return errors.New("accuracy cases declare no claims")
	}
	known := make(map[string]bool, len(spec.Claims))
	for _, id := range spec.Claims {
		if id == "" || known[id] {
			return fmt.Errorf("invalid or duplicate claim id %q in accuracy manifest", id)
		}
		known[id] = true
	}
	for _, tc := range spec.Cases {
		if tc.ID == "" {
			return errors.New("accuracy case is missing an id")
		}
		seen := map[string]bool{}
		labelled := append(append([]string{}, tc.ExpectedStale...), tc.ExpectedFresh...)
		for _, id := range labelled {
			if !known[id] {
				return fmt.Errorf("case %s expects unknown claim %q", tc.ID, id)
			}
			if seen[id] {
				return fmt.Errorf("case %s expects claim %q more than once", tc.ID, id)
			}
			seen[id] = true
		}
		if len(seen) != len(known) {
			return fmt.Errorf("case %s labels %d of %d claims", tc.ID, len(seen), len(known))
		}
	}
	return nil
}

func runAccuracyCase(fixtureDir string, doc *aekf.Document, spec accuracySpec, tc accuracyCaseSpec, reps int) (accuracyCaseResult, error) {
	reps = max(reps, 1)
	work, tempErr := os.MkdirTemp("", "aekf-bench-staleness-*")
	if tempErr != nil {
		return accuracyCaseResult{}, tempErr
	}
	defer func() { _ = os.RemoveAll(work) }()
	if copyErr := copyDirFiles(fixtureDir, work); copyErr != nil {
		return accuracyCaseResult{}, copyErr
	}
	for _, edit := range tc.Edits {
		if editErr := applyAccuracyEdit(work, edit); editErr != nil {
			return accuracyCaseResult{}, editErr
		}
	}
	cfg := stale.Config{WorkDir: work, SubjectDirs: map[string]string{"bench": work}}
	var first stale.Report
	for rep := range reps {
		report, evalErr := stale.Evaluate(doc, cfg)
		if evalErr != nil {
			return accuracyCaseResult{}, evalErr
		}
		if rep == 0 {
			first = report
			continue
		}
		if !sameLabels(first.Labels, report.Labels) {
			return accuracyCaseResult{}, fmt.Errorf("repetition %d produced different labels", rep+1)
		}
	}

	out := accuracyCaseResult{
		ID:             tc.ID,
		Description:    tc.Description,
		Edits:          nonNilEdits(tc.Edits),
		ExpectedStale:  nonNilStrings(tc.ExpectedStale),
		ExpectedFresh:  nonNilStrings(tc.ExpectedFresh),
		ActualStale:    []string{},
		ActualFresh:    []string{},
		Detected:       []string{},
		Missed:         []string{},
		WronglyFlagged: []string{},
		CorrectlyFresh: []string{},
	}
	expectedStale := map[string]bool{}
	expectedFresh := map[string]bool{}
	for _, id := range tc.ExpectedStale {
		expectedStale[id] = true
	}
	for _, id := range tc.ExpectedFresh {
		expectedFresh[id] = true
	}
	for _, id := range spec.Claims {
		actualStale := first.Labels[id] == stale.Stale
		if actualStale {
			out.ActualStale = append(out.ActualStale, id)
		} else {
			out.ActualFresh = append(out.ActualFresh, id)
		}
		switch {
		case expectedStale[id] && actualStale:
			out.Detected = append(out.Detected, id)
		case expectedStale[id] && !actualStale:
			out.Missed = append(out.Missed, id)
		case expectedFresh[id] && actualStale:
			out.WronglyFlagged = append(out.WronglyFlagged, id)
		default:
			out.CorrectlyFresh = append(out.CorrectlyFresh, id)
		}
	}
	return out, nil
}

func applyAccuracyEdit(work string, edit accuracyEdit) error {
	if edit.File == "" || edit.Old == "" {
		return errors.New("accuracy edit needs a file and old text")
	}
	clean := filepath.Clean(edit.File)
	if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return fmt.Errorf("unsafe edit path %q", edit.File)
	}
	path := filepath.Join(work, clean)
	// #nosec G304 -- path is validated as relative to the temporary fixture copy
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		return readErr
	}
	updated := strings.Replace(string(data), edit.Old, edit.New, 1)
	if updated == string(data) {
		return fmt.Errorf("%s does not contain %q", edit.File, edit.Old)
	}
	// #nosec G703 -- path is validated as relative to the temporary fixture copy
	return os.WriteFile(path, []byte(updated), 0o600)
}

func copyDirFiles(src, dst string) error {
	entries, readErr := os.ReadDir(src)
	if readErr != nil {
		return readErr
	}
	for _, entry := range entries {
		if entry.IsDir() || !entry.Type().IsRegular() {
			continue
		}
		// #nosec G304 -- fixture directory entries are copied into a temporary work directory
		data, readFileErr := os.ReadFile(filepath.Join(src, entry.Name()))
		if readFileErr != nil {
			return readFileErr
		}
		// #nosec G703 -- destination is the temporary work directory and a fixture entry name
		if writeErr := os.WriteFile(filepath.Join(dst, entry.Name()), data, 0o600); writeErr != nil {
			return writeErr
		}
	}
	return nil
}

func sameLabels(a, b map[string]stale.Label) bool {
	if len(a) != len(b) {
		return false
	}
	for id, label := range a {
		if b[id] != label {
			return false
		}
	}
	return true
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func nonNilEdits(values []accuracyEdit) []accuracyEdit {
	if values == nil {
		return []accuracyEdit{}
	}
	return values
}

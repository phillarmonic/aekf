package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
)

func cmdLint(args []string) error {
	return runLint(args, os.Stdout)
}

func runLint(args []string, out io.Writer) error {
	var jsonOut bool
	var files []string
	var withFiles []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-json", "--json":
			jsonOut = true
		case "-with", "--with":
			if i+1 >= len(args) {
				return errors.New("-with requires a path")
			}
			// #nosec G602 -- args[i+1] is guarded by the i+1 >= len(args) return above
			withFiles = append(withFiles, args[i+1])
			i++
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown flag %q", args[i])
			}
			files = append(files, args[i])
		}
	}
	if len(files) == 0 {
		files = []string{"-"}
	}

	var siblings []*aekf.Document
	for _, f := range withFiles {
		src, _, err := readSource(f)
		if err != nil {
			return err
		}
		doc, issues, err := aekf.Parse(strings.NewReader(src))
		if err != nil {
			return err
		}
		if aekf.HasErrors(issues) {
			return fmt.Errorf("%s: -with document has errors; run aekf lint", f)
		}
		siblings = append(siblings, doc)
	}
	var lintOpts []aekf.LintOption
	if len(siblings) > 0 {
		lintOpts = append(lintOpts, aekf.WithDocuments(siblings...))
	}

	anyErr := false
	type fileResult struct {
		File   string       `json:"file"`
		Issues []aekf.Issue `json:"issues"`
	}
	var results []fileResult

	for _, f := range files {
		src, name, err := readSource(f)
		if err != nil {
			return err
		}
		_, issues, err := aekf.Lint(strings.NewReader(src), lintOpts...)
		if err != nil {
			return err
		}
		if aekf.HasErrors(issues) {
			anyErr = true
		}
		if jsonOut {
			results = append(results, fileResult{File: name, Issues: issues})
			continue
		}
		if err := printIssuesTo(out, name, issues); err != nil {
			return err
		}
	}

	if jsonOut {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(results); err != nil {
			return err
		}
	}
	if anyErr {
		os.Exit(1)
	}
	return nil
}

func printIssues(name string, issues []aekf.Issue) {
	_ = printIssuesTo(os.Stdout, name, issues)
}

func printIssuesTo(out io.Writer, name string, issues []aekf.Issue) error {
	if len(issues) == 0 {
		_, err := fmt.Fprintf(out, "%s: ok\n", name)
		return err
	}
	var errs, warns, infos int
	for _, is := range issues {
		switch is.Sev {
		case aekf.SevError:
			errs++
		case aekf.SevInfo:
			infos++
		default:
			warns++
		}
		if _, err := fmt.Fprintf(out, "%s:%d: %s [%s] %s\n", name, is.Line, is.Sev, is.Code, is.Msg); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(out, "%s: %d error(s), %d warning(s), %d hint(s)\n", name, errs, warns, infos)
	return err
}

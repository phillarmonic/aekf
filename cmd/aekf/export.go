package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/okf"
)

func cmdExport(args []string) error {
	return runExport(args, os.Stdout)
}

func runExport(args []string, out io.Writer) error {
	if len(args) > 0 && args[0] == "okf" {
		args = args[1:]
	}
	output := ""
	dir := ""
	rev := ""
	title := ""
	description := ""
	license := ""
	includeSkipped := false
	pinOnly := false
	path := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-o", "--output", "-out":
			if i+1 >= len(args) {
				return errors.New("-o requires an output directory")
			}
			i++
			// #nosec G602 -- i+1 is guarded above
			output = args[i]
		case "-C", "--dir":
			if i+1 >= len(args) {
				return errors.New("-C requires a directory")
			}
			i++
			// #nosec G602 -- i+1 is guarded above
			dir = args[i]
		case "-rev", "--rev":
			if i+1 >= len(args) {
				return errors.New("-rev requires a revision")
			}
			i++
			// #nosec G602 -- i+1 is guarded above
			rev = args[i]
		case "-title":
			if i+1 >= len(args) {
				return errors.New("-title requires text")
			}
			i++
			// #nosec G602 -- i+1 is guarded above
			title = args[i]
		case "-description":
			if i+1 >= len(args) {
				return errors.New("-description requires text")
			}
			i++
			// #nosec G602 -- i+1 is guarded above
			description = args[i]
		case "-license":
			if i+1 >= len(args) {
				return errors.New("-license requires an SPDX expression or license file")
			}
			i++
			// #nosec G602 -- i+1 is guarded above
			license = args[i]
		case "-include", "-include-skipped", "--include-skipped":
			includeSkipped = true
		case "-pin-only", "--pin-only":
			pinOnly = true
		default:
			if strings.HasPrefix(args[i], "-") && args[i] != "-" {
				return fmt.Errorf("unknown flag %q", args[i])
			}
			if path != "" {
				return errors.New("export takes one AEKF file")
			}
			path = args[i]
		}
	}
	if path == "" {
		return errors.New("export takes one AEKF file")
	}
	if strings.TrimSpace(output) == "" {
		return errors.New("export okf requires -o OUT")
	}

	src, name, err := readSource(path)
	if err != nil {
		return err
	}
	doc, issues, err := aekf.Parse(strings.NewReader(src))
	if err != nil {
		return err
	}
	if aekf.HasErrors(issues) {
		return fmt.Errorf("%s: document has parse errors; run aekf lint", name)
	}

	if dir == "" {
		if path != "" && path != "-" {
			dir = filepath.Dir(path)
		} else {
			wd, getwdErr := os.Getwd()
			if getwdErr != nil {
				return getwdErr
			}
			dir = wd
		}
	}
	subjects := map[string]string{}
	for _, d := range doc.Directives {
		if d.Name == "subject" && len(d.Args) > 0 && d.Args[0] != "" {
			subjects[d.Args[0]] = dir
		}
	}
	result, err := okf.Export(doc, okf.ExportOptions{
		Title:          title,
		Description:    description,
		License:        license,
		WorkDir:        dir,
		SubjectDirs:    subjects,
		CompareRev:     rev,
		PinOnly:        pinOnly,
		IncludeSkipped: includeSkipped,
	})
	if err != nil {
		return err
	}
	if err := okf.WriteExport(output, result); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "exported %d concepts to %s\n", result.Concepts, output); err != nil {
		return err
	}
	if len(result.Skipped) == 0 {
		return nil
	}
	if _, err := fmt.Fprintf(out, "skipped %d records:\n", len(result.Skipped)); err != nil {
		return err
	}
	for _, s := range result.Skipped {
		var line string
		if s.SupersededBy != "" {
			line = fmt.Sprintf("  %s %s %s superseded_by=%s\n", s.ID, s.Type, s.Reason, s.SupersededBy)
		} else {
			line = fmt.Sprintf("  %s %s %s\n", s.ID, s.Type, s.Reason)
		}
		if _, err := io.WriteString(out, line); err != nil {
			return err
		}
	}
	return nil
}

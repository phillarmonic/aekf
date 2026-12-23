package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/journal"
)

func cmdJournal(args []string) error {
	return runJournal(args, os.Stdout)
}

func runJournal(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: aekf journal new PATH -agent ID [-label TEXT]")
	}
	switch args[0] {
	case "new":
		return runJournalNew(args[1:], out)
	default:
		return fmt.Errorf("unknown journal subcommand %q (want new)", args[0])
	}
}

func runJournalNew(args []string, out io.Writer) error {
	path := ""
	agent := ""
	label := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-agent", "--agent":
			if i+1 >= len(args) {
				return errors.New("-agent requires an id")
			}
			// #nosec G602 -- args[i+1] is guarded by the i+1 >= len(args) return above
			agent = args[i+1]
			i++
		case "-label", "--label":
			if i+1 >= len(args) {
				return errors.New("-label requires a value")
			}
			// #nosec G602 -- args[i+1] is guarded by the i+1 >= len(args) return above
			label = args[i+1]
			i++
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown flag %q", args[i])
			}
			if path != "" {
				return errors.New("journal new takes one path")
			}
			path = args[i]
		}
	}
	if path == "" || agent == "" {
		return errors.New("usage: aekf journal new PATH -agent ID [-label TEXT]")
	}
	// #nosec G703 -- stat of the user-supplied journal path
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists", path)
	}
	j, err := journal.Open(path, agent, label)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "created journal %s for agent %s\n", j.Path, j.Agent)
	return err
}

func cmdMerge(args []string) error {
	return runMerge(args, os.Stdout, os.Stderr)
}

func runMerge(args []string, out, errW io.Writer) error {
	outPath := ""
	createdAt := ""
	sourceID := ""
	keepTypes := ""
	compact := true
	explain := false
	jsonOut := false
	noBatch := false
	keepFingerprints := false
	var files []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-o", "--output":
			if i+1 >= len(args) {
				return errors.New("-o requires a path")
			}
			// #nosec G602 -- args[i+1] is guarded by the i+1 >= len(args) return above
			outPath = args[i+1]
			i++
		case "-at", "--at":
			if i+1 >= len(args) {
				return errors.New("-at requires a timestamp")
			}
			// #nosec G602 -- args[i+1] is guarded by the i+1 >= len(args) return above
			createdAt = args[i+1]
			i++
		case "-source", "--source":
			if i+1 >= len(args) {
				return errors.New("-source requires an id")
			}
			// #nosec G602 -- args[i+1] is guarded by the i+1 >= len(args) return above
			sourceID = args[i+1]
			i++
		case "-keep", "--keep":
			if i+1 >= len(args) {
				return errors.New("-keep requires a type list")
			}
			// #nosec G602 -- args[i+1] is guarded by the i+1 >= len(args) return above
			keepTypes = args[i+1]
			i++
		case "-full", "--full":
			compact = false
		case "-explain", "--explain":
			explain = true
		case "-json", "--json":
			jsonOut = true
		case "-no-batch", "--no-batch":
			noBatch = true
		case "-keep-fingerprints", "--keep-fingerprints":
			keepFingerprints = true
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown flag %q", args[i])
			}
			files = append(files, args[i])
		}
	}
	if outPath == "" {
		return errors.New("usage: aekf merge [-at STAMP] [-full] [-source ID] [-keep TYPES] [-explain] [-json] [-no-batch] [-keep-fingerprints] -o OUT journal.aekf [journal.aekf]")
	}
	if len(files) == 0 {
		return errors.New("merge requires at least one journal file")
	}
	if createdAt == "" {
		createdAt = time.Now().UTC().Format("20060102T150405Z")
	}

	docs := make([]*aekf.Document, 0, len(files))
	for _, f := range files {
		// #nosec G304,G703 -- reads the journal files the user listed on the CLI
		src, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		doc, issues, err := aekf.Parse(strings.NewReader(string(src)))
		if err != nil {
			return err
		}
		if aekf.HasErrors(issues) {
			return fmt.Errorf("%s: document has errors; run aekf lint", f)
		}
		docs = append(docs, doc)
	}

	res, err := journal.Merge(docs, journal.MergeOptions{
		CreatedAt:        createdAt,
		Compact:          compact,
		SourceID:         sourceID,
		KeepTypes:        splitKeepTypes(keepTypes),
		Explain:          explain,
		NoBatch:          noBatch,
		KeepFingerprints: keepFingerprints,
	})
	if err != nil {
		return err
	}
	if aekf.HasErrors(res.Issues) {
		printIssues(outPath, res.Issues)
		return errors.New("merge output is not a valid AEKF document")
	}
	for _, is := range res.Issues {
		if is.Sev == aekf.SevWarning || is.Sev == aekf.SevInfo {
			if _, werr := fmt.Fprintf(errW, "merge: %s [%s] %s\n", is.Sev, is.Code, is.Msg); werr != nil {
				return werr
			}
		}
	}
	// #nosec G703 -- writes merge output to the user-supplied -o path
	if writeErr := os.WriteFile(outPath, []byte(res.Text), 0o600); writeErr != nil {
		return writeErr
	}
	kind := "merge"
	if compact {
		kind = "merged snapshot"
	}
	if jsonOut {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(mergeJSON{
			Path:      outPath,
			Kind:      kind,
			Retention: res.Retention,
		})
	}
	if _, werr := fmt.Fprintln(errW, res.Retention.Summary()); werr != nil {
		return werr
	}
	if explain {
		if _, werr := fmt.Fprint(errW, res.Retention.Explain()); werr != nil {
			return werr
		}
	}
	_, err = fmt.Fprintf(out, "wrote %s %s\n", kind, outPath)
	return err
}

type mergeJSON struct {
	Retention *journal.RetentionReport `json:"retention"`
	Path      string                   `json:"path"`
	Kind      string                   `json:"kind"`
}

func splitKeepTypes(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return []string{s}
}

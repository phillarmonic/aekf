package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/phillarmonic/aekf/aekf/index"
)

func cmdIndex(args []string) error {
	return runIndex(args, os.Stdout)
}

func runIndex(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: aekf index build [-db PATH] [-json] FILE")
	}
	switch args[0] {
	case "build":
		return runIndexBuild(args[1:], out)
	default:
		return fmt.Errorf("unknown index subcommand %q (want build)", args[0])
	}
}

func runIndexBuild(args []string, out io.Writer) error {
	dbPath := index.DefaultPath
	jsonOut := false
	var files []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-db", "--db":
			if i+1 >= len(args) {
				return errors.New("-db requires a path")
			}
			// #nosec G602 -- args[i+1] is guarded by the i+1 >= len(args) return above
			dbPath = args[i+1]
			i++
		case "-json", "--json":
			jsonOut = true
		default:
			if len(args[i]) > 0 && args[i][0] == '-' {
				return fmt.Errorf("unknown flag %q", args[i])
			}
			files = append(files, args[i])
		}
	}
	if len(files) == 0 {
		return errors.New("usage: aekf index build [-db PATH] [-json] FILE")
	}
	for i, f := range files {
		abs, err := filepath.Abs(f)
		if err != nil {
			return err
		}
		files[i] = abs
	}
	if dbPath != ":memory:" {
		abs, err := filepath.Abs(dbPath)
		if err != nil {
			return err
		}
		dbPath = abs
	}

	db, err := index.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	ingest, err := db.Rebuild(files)
	if err != nil {
		return err
	}
	st, err := db.Stats()
	if err != nil {
		return err
	}
	if jsonOut {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(struct {
			DB     string            `json:"db"`
			Files  []string          `json:"files"`
			Ingest index.IngestStats `json:"ingest"`
			Stats  index.Stats       `json:"stats"`
		}{DB: dbPath, Files: files, Ingest: ingest, Stats: st})
	}
	_, err = fmt.Fprintf(out, "indexed %d file(s) -> %s\n  ingested=%d skipped=%d removed=%d\n  documents=%d explorations=%d records=%d relations=%d artifacts=%d entities=%d embeddings=%d\n",
		len(files), dbPath, ingest.Ingested, ingest.Skipped, ingest.Removed,
		st.Documents, st.Explorations, st.Records, st.Relations, st.Artifacts, st.Entities, st.Embeddings)
	return err
}

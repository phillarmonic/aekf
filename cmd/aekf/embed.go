package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/phillarmonic/aekf/aekf/embed"
	"github.com/phillarmonic/aekf/aekf/index"
)

func cmdEmbed(args []string) error {
	return runEmbed(args, os.Stdout)
}

func runEmbed(args []string, out io.Writer) error {
	dbPath := index.DefaultPath
	url := os.Getenv("AEKF_EMBED_URL")
	key := firstNonEmptyEnv("AEKF_EMBED_API_KEY", "OPENAI_API_KEY")
	model := embed.DefaultModel
	jsonOut := false
	force := false
	useMock := false
	batch := 0
	var files []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		need := func(flag string) (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s requires a value", flag)
			}
			i++
			// #nosec G602 -- i+1 is guarded above
			return args[i], nil
		}
		switch a {
		case "-json", "--json":
			jsonOut = true
		case "-force", "--force":
			force = true
		case "-mock", "--mock":
			useMock = true
		case "-db", "--db":
			v, err := need(a)
			if err != nil {
				return err
			}
			dbPath = v
		case "-url", "--url":
			v, err := need(a)
			if err != nil {
				return err
			}
			url = v
		case "-key", "--key":
			v, err := need(a)
			if err != nil {
				return err
			}
			key = v
		case "-model", "--model":
			v, err := need(a)
			if err != nil {
				return err
			}
			model = v
		case "-batch", "--batch":
			v, err := need(a)
			if err != nil {
				return err
			}
			n, convErr := strconv.Atoi(v)
			if convErr != nil || n <= 0 {
				return errors.New("-batch requires a positive integer")
			}
			batch = n
		default:
			if strings.HasPrefix(a, "-") {
				return fmt.Errorf("unknown flag %q", a)
			}
			files = append(files, a)
		}
	}

	if dbPath != ":memory:" {
		abs, err := filepath.Abs(dbPath)
		if err != nil {
			return err
		}
		dbPath = abs
	}
	for i, p := range files {
		abs, err := filepath.Abs(p)
		if err != nil {
			return err
		}
		files[i] = abs
	}

	db, err := index.Open(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if len(files) > 0 {
		for _, p := range files {
			if _, ingErr := db.Ingest(p); ingErr != nil {
				return ingErr
			}
		}
	}

	var provider embed.Provider
	if useMock {
		provider = &embed.Mock{Dim: 8, Model: model}
	} else {
		provider = embed.NewHTTP(embed.HTTPConfig{URL: url, APIKey: key})
	}

	res, err := embed.Populate(context.Background(), db, provider, embed.Options{
		Documents: files,
		Force:     force,
		Model:     model,
		BatchSize: batch,
	})
	if err != nil {
		return err
	}
	if jsonOut {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(struct {
			DB     string       `json:"db"`
			Result embed.Result `json:"result"`
		}{DB: dbPath, Result: res})
	}
	_, err = fmt.Fprintf(out, "embedded %d skipped %d total %d model %s -> %s\n",
		res.Embedded, res.Skipped, res.Total, res.Model, dbPath)
	return err
}

func firstNonEmptyEnv(keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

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

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/embed"
	"github.com/phillarmonic/aekf/aekf/index"
	"github.com/phillarmonic/aekf/aekf/stale"
)

func cmdQuery(args []string) error {
	return runQuery(args, os.Stdout)
}

func runQuery(args []string, out io.Writer) error {
	dbPath := index.DefaultPath
	jsonOut := false
	dir := ""
	rev := ""
	pinOnly := false
	noCache := false
	semantic := ""
	url := os.Getenv("AEKF_EMBED_URL")
	key := firstNonEmptyEnv("AEKF_EMBED_API_KEY", "OPENAI_API_KEY")
	model := embed.DefaultModel
	useMock := false
	limit := 0
	f := index.Filter{}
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
		case "-db", "--db":
			v, err := need(a)
			if err != nil {
				return err
			}
			dbPath = v
		case "-C", "--dir":
			v, err := need(a)
			if err != nil {
				return err
			}
			dir = v
		case "-rev", "--rev":
			v, err := need(a)
			if err != nil {
				return err
			}
			rev = v
		case "-pin-only", "--pin-only":
			pinOnly = true
		case "-no-cache", "--no-cache":
			noCache = true
		case "-type", "--type":
			v, err := need(a)
			if err != nil {
				return err
			}
			f.Types = splitCSV(v)
		case "-status", "--status":
			v, err := need(a)
			if err != nil {
				return err
			}
			f.Status = v
		case "-topic", "--topic":
			v, err := need(a)
			if err != nil {
				return err
			}
			f.Topic = v
		case "-subject", "--subject":
			v, err := need(a)
			if err != nil {
				return err
			}
			f.Subject = v
		case "-entity", "--entity":
			v, err := need(a)
			if err != nil {
				return err
			}
			f.Entity = v
		case "-path", "--path":
			v, err := need(a)
			if err != nil {
				return err
			}
			f.Path = v
		case "-symbol", "--symbol":
			v, err := need(a)
			if err != nil {
				return err
			}
			f.Symbol = v
		case "-overlaps", "--overlaps":
			v, err := need(a)
			if err != nil {
				return err
			}
			f.Pattern = v
		case "-freshness", "--freshness":
			v, err := need(a)
			if err != nil {
				return err
			}
			lab := stale.Label(v)
			switch lab {
			case stale.Fresh, stale.Stale, stale.Reverified:
				f.Freshness = lab
			default:
				return fmt.Errorf("unknown freshness %q (want fresh, stale, or reverified)", v)
			}
		case "-min-trust", "--min-trust":
			v, err := need(a)
			if err != nil {
				return err
			}
			tier, ok := aekf.ParseTrustTier(v)
			if !ok {
				return fmt.Errorf("unknown minimum trust tier %q (want unverified, machine-confirmed, or human-reviewed)", v)
			}
			f.MinTrust = tier
		case "-semantic", "--semantic":
			v, err := need(a)
			if err != nil {
				return err
			}
			semantic = v
		case "-limit", "--limit":
			v, err := need(a)
			if err != nil {
				return err
			}
			n, convErr := strconv.Atoi(v)
			if convErr != nil || n < 0 {
				return errors.New("-limit requires a non-negative integer")
			}
			limit = n
		case "-mock", "--mock":
			useMock = true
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
		f.Documents = files
	}

	if dir == "" && len(files) > 0 {
		dir = filepath.Dir(files[0])
	}
	f.Stale = stale.Config{WorkDir: dir, CompareRev: rev, PinOnly: pinOnly}
	f.NoCache = noCache
	if dir != "" {
		f.Stale.SubjectDirs = map[string]string{}
	}

	var ans index.Answer
	if semantic != "" {
		var provider embed.Provider
		if useMock {
			provider = &embed.Mock{Dim: 8, Model: model}
		} else {
			provider = embed.NewHTTP(embed.HTTPConfig{URL: url, APIKey: key})
		}
		ans, err = embed.Search(context.Background(), db, provider, semantic, f, embed.SearchOptions{
			Model: model,
			Limit: limit,
		})
	} else {
		ans, err = db.Query(f)
	}
	if err != nil {
		return err
	}
	if jsonOut {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(ans)
	}
	return writeQueryText(out, ans)
}

func writeQueryText(out io.Writer, ans index.Answer) error {
	explored := "no"
	if ans.Explored {
		explored = "yes"
	}
	fresh := string(ans.Freshness)
	if fresh == "" {
		fresh = "-"
	}
	if _, err := fmt.Fprintf(out, "explored: %s\nfreshness: %s\nhits: %d\n", explored, fresh, len(ans.Hits)); err != nil {
		return err
	}
	for _, h := range ans.Hits {
		lab := string(h.Freshness)
		if lab == "" {
			lab = "-"
		}
		if h.Trust != "" {
			lab += ", " + string(h.Trust)
		}
		if h.Score != 0 {
			if _, err := fmt.Fprintf(out, "  %s %s [%s] %.4f %s\n", h.Type, h.ID, lab, h.Score, h.Text); err != nil {
				return err
			}
			continue
		}
		if _, err := fmt.Fprintf(out, "  %s %s [%s] %s\n", h.Type, h.ID, lab, h.Text); err != nil {
			return err
		}
	}
	return nil
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

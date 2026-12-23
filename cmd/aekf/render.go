package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/index"
)

func cmdRender(args []string) error {
	return runRender(args, os.Stdout)
}

func runRender(args []string, out io.Writer) error {
	jsonOut := false
	budget := 0
	encoding := ""
	path := ""
	var focusPaths []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-json", "--json":
			jsonOut = true
		case "-budget", "--budget":
			if i+1 >= len(args) {
				return errors.New("-budget requires an integer")
			}
			// #nosec G602 -- i+1 is guarded above
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n < 0 {
				return errors.New("-budget requires a non-negative integer")
			}
			budget = n
			i++
		case "-enc", "--enc":
			if i+1 >= len(args) {
				return errors.New("-enc requires a value")
			}
			// #nosec G602 -- i+1 is guarded above
			encoding = args[i+1]
			i++
		case "-focus-path", "--focus-path":
			if i+1 >= len(args) {
				return errors.New("-focus-path requires a value")
			}
			// #nosec G602 -- i+1 is guarded above
			focusPaths = append(focusPaths, args[i+1])
			i++
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown flag %q", args[i])
			}
			path = args[i]
		}
	}
	src, _, err := readSource(path)
	if err != nil {
		return err
	}
	doc, issues, err := aekf.Parse(strings.NewReader(src))
	if err != nil {
		return err
	}
	if aekf.HasErrors(issues) {
		return errors.New("document has parse errors; run aekf lint")
	}
	count, encName, err := aekf.DefaultCounter(encoding)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: tokenizer unavailable (%v); using heuristic bytes/4\n", err)
		count = aekf.HeuristicCounter
		encName = "heuristic"
	}
	pack, err := index.Render(doc, index.RenderOptions{
		Budget:     budget,
		Counter:    count,
		Encoding:   encName,
		FocusPaths: focusPaths,
	})
	if err != nil {
		return err
	}
	if jsonOut {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(pack)
	}
	_, err = io.WriteString(out, pack.Text)
	return err
}

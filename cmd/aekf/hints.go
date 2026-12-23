package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
)

func cmdHints(args []string) error {
	var jsonOut bool
	minCount := aekf.DefaultLocHintThreshold
	path := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-json", "--json":
			jsonOut = true
		case "-min", "--min":
			if i+1 >= len(args) {
				return errors.New("-min requires a value")
			}
			v, err := strconv.Atoi(args[i+1])
			if err != nil {
				return fmt.Errorf("-min requires an integer: %w", err)
			}
			minCount = v
			i++
		default:
			path = args[i]
		}
	}
	src, name, err := readSource(path)
	if err != nil {
		return err
	}
	doc, _, err := aekf.Parse(strings.NewReader(src))
	if err != nil {
		return err
	}
	hints := doc.LocHints(minCount)
	symHints := doc.SymHints(minCount)
	rootHints := doc.RootHints(minCount)
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(struct {
			Loc  []aekf.LocHint  `json:"loc"`
			Sym  []aekf.SymHint  `json:"sym"`
			Root []aekf.RootHint `json:"root"`
		}{Loc: hints, Sym: symHints, Root: rootHints})
	}
	printLocHints(name, hints)
	printSymHints(symHints)
	printRootHints(rootHints)
	return nil
}

func printLocHints(name string, hints []aekf.LocHint) {
	fmt.Printf("== loc: promotion hints: %s ==\n", name)
	if len(hints) == 0 {
		fmt.Println("(no paths cited often enough to promote)")
		return
	}
	for _, h := range hints {
		fmt.Printf("  %s%s cited %d times (lines %s)\n", locLabel(h.Subject), h.Path, h.Count, joinInts(h.Lines))
		fmt.Printf("    suggest: add an X entity for %s and reference it by fragment\n", h.Path)
	}
}

func printSymHints(hints []aekf.SymHint) {
	fmt.Println("== sym: promotion hints ==")
	if len(hints) == 0 {
		fmt.Println("(no symbols cited often enough to promote)")
		return
	}
	for _, h := range hints {
		fmt.Printf("  %s%s cited %d times (lines %s)\n", locLabel(h.Subject), h.Symbol, h.Count, joinInts(h.Lines))
		fmt.Printf("    suggest: add an X entity whose canonical_key is %s\n", h.Symbol)
	}
}

// locLabel renders a leading "[subject] " tag for a promotion hint, or nothing
// when the hint is not scoped to a subject.
func locLabel(subject string) string {
	if subject == "" {
		return ""
	}
	return "[" + subject + "] "
}

func printRootHints(hints []aekf.RootHint) {
	fmt.Println("== root: abbreviation hints ==")
	if len(hints) == 0 {
		fmt.Println("(no loc: prefixes shared often enough to abbreviate)")
		return
	}
	for _, h := range hints {
		fmt.Printf("  %s shared by %d citations (saves ~%d chars)\n", h.Prefix, h.Count, h.Savings)
		fmt.Printf("    suggest: add @def|root|<id>|%s and cite it as loc:<id>/...\n", h.Prefix)
	}
}

func joinInts(ns []int) string {
	parts := make([]string, len(ns))
	for i, n := range ns {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ", ")
}

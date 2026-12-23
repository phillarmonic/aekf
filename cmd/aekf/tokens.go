package main

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"

	"github.com/phillarmonic/aekf/aekf"
)

func cmdTokens(args []string) error {
	encoding := ""
	top := 0
	var files []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-enc", "--enc":
			if i+1 >= len(args) {
				return errors.New("-enc requires a value")
			}
			encoding = args[i+1]
			i++
		case "-top", "--top":
			if i+1 >= len(args) {
				return errors.New("-top requires a value")
			}
			n, err := strconv.Atoi(args[i+1])
			if err != nil {
				return fmt.Errorf("-top requires an integer: %w", err)
			}
			top = n
			i++
		default:
			files = append(files, args[i])
		}
	}
	if len(files) == 0 {
		files = []string{"-"}
	}

	counter, encName, err := aekf.DefaultCounter(encoding)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: tokenizer unavailable (%v); using heuristic bytes/4\n", err)
		counter = aekf.HeuristicCounter
		encName = "heuristic"
	}

	for _, f := range files {
		src, name, err := readSource(f)
		if err != nil {
			return err
		}
		st := aekf.Analyze(src, counter, encName)
		printStats(name, st, top)
	}
	return nil
}

func printStats(name string, st aekf.TokenStats, top int) {
	fmt.Printf("== %s ==\n", name)
	fmt.Printf("encoding:            %s\n", st.Encoding)
	fmt.Printf("bytes:               %d\n", st.Bytes)
	fmt.Printf("total tokens:        %d\n", st.TotalTokens)
	fmt.Printf("records:             %d\n", st.Records)
	fmt.Printf("directives:          %d\n", st.Directives)
	fmt.Printf("tokens/record (avg): %.2f\n", st.AvgTokensPerRecord())
	fmt.Printf("tokens/byte:         %.3f\n", st.TokensPerByte())

	keys := make([]string, 0, len(st.ByType))
	for k := range st.ByType {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return st.ByType[keys[i]].Tokens > st.ByType[keys[j]].Tokens
	})
	fmt.Printf("%-8s %6s %8s %8s %10s %7s %9s\n", "type", "count", "tokens", "bytes", "tok/rec", "tok%", "tok/byte")
	for _, k := range keys {
		s := st.ByType[k]
		var per, share, density float64
		if s.Count > 0 {
			per = float64(s.Tokens) / float64(s.Count)
		}
		if st.TotalTokens > 0 {
			share = 100 * float64(s.Tokens) / float64(st.TotalTokens)
		}
		if s.Bytes > 0 {
			density = float64(s.Tokens) / float64(s.Bytes)
		}
		fmt.Printf("%-8s %6d %8d %8d %10.2f %6.1f%% %9.3f\n", k, s.Count, s.Tokens, s.Bytes, per, share, density)
	}

	if top != 0 {
		fmt.Printf("\nheaviest records (top %d):\n", top)
		fmt.Printf("%-8s %-10s %6s %8s %8s\n", "type", "id", "line", "tokens", "tok/byte")
		for _, r := range st.Hotspots(top) {
			var density float64
			if r.Bytes > 0 {
				density = float64(r.Tokens) / float64(r.Bytes)
			}
			fmt.Printf("%-8s %-10s %6d %8d %8.3f\n", r.Type, r.ID, r.Line, r.Tokens, density)
		}
	}
	fmt.Println()
}

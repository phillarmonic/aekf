package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
)

func cmdSubjects(args []string) error {
	var jsonOut bool
	path := ""
	for _, a := range args {
		switch a {
		case "-json", "--json":
			jsonOut = true
		default:
			path = a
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
	bd := doc.SubjectBreakdown()
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(bd)
	}
	printSubjectBreakdown(name, bd)
	return nil
}

func printSubjectBreakdown(name string, bd aekf.SubjectBreakdown) {
	fmt.Printf("== subjects: %s ==\n", name)
	if bd.Empty() {
		fmt.Println("(no subjects declared)")
		return
	}
	fmt.Printf("\nDeclared subjects (%d):\n", len(bd.Subjects))
	for _, s := range bd.Subjects {
		ver := s.Version
		if ver == "" {
			ver = "-"
		}
		uri := s.URI
		if uri == "" {
			uri = "-"
		}
		fmt.Printf("  %s (%s) %s: %d records\n", s.ID, ver, uri, s.Records)
	}
	fmt.Printf("\nUnattributed records: %d\n", bd.Unattributed)
	if len(bd.Undeclared) > 0 {
		keys := make([]string, 0, len(bd.Undeclared))
		for k := range bd.Undeclared {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fmt.Println("\nUndeclared subject tags:")
		for _, k := range keys {
			fmt.Printf("  %s: %d records\n", k, bd.Undeclared[k])
		}
	}
}

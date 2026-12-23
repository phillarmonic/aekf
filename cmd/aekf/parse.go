package main

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
)

func cmdParse(args []string) error {
	path := ""
	if len(args) > 0 {
		path = args[0]
	}
	src, _, err := readSource(path)
	if err != nil {
		return err
	}
	doc, _, err := aekf.Parse(strings.NewReader(src))
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(doc)
}

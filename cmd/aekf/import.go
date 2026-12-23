package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/phillarmonic/aekf/aekf/okf"
)

func cmdImport(args []string) error {
	return runImport(args, os.Stdout)
}

func runImport(args []string, out io.Writer) error {
	if len(args) > 0 && args[0] == "okf" {
		args = args[1:]
	}
	output := ""
	agent := ""
	bundle := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-o", "--output", "-out":
			if i+1 >= len(args) {
				return errors.New("-o requires an output journal path")
			}
			i++
			// #nosec G602 -- i+1 is guarded above
			output = args[i]
		case "-agent", "--agent":
			if i+1 >= len(args) {
				return errors.New("-agent requires an agent id")
			}
			i++
			// #nosec G602 -- i+1 is guarded above
			agent = args[i]
		default:
			if strings.HasPrefix(args[i], "-") && args[i] != "-" {
				return fmt.Errorf("unknown flag %q", args[i])
			}
			if bundle != "" {
				return errors.New("import takes one OKF bundle directory")
			}
			bundle = args[i]
		}
	}
	if bundle == "" {
		return errors.New("import okf takes one OKF bundle directory")
	}
	if strings.TrimSpace(output) == "" {
		return errors.New("import okf requires -o OUT")
	}
	result, err := okf.Import(bundle, okf.ImportOptions{Agent: agent})
	if err != nil {
		return err
	}
	if err := okf.WriteImport(output, result); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "imported %d records as agent %s to %s\n", result.Records, result.Agent, output); err != nil {
		return err
	}
	for _, typ := range []string{"E", "X", "F", "A", "O", "C", "R"} {
		if n := result.Counts[typ]; n > 0 {
			if _, err := fmt.Fprintf(out, "  %s=%d\n", typ, n); err != nil {
				return err
			}
		}
	}
	if len(result.Findings) == 0 {
		return nil
	}
	if _, err := fmt.Fprintf(out, "report %d items:\n", len(result.Findings)); err != nil {
		return err
	}
	for _, f := range result.Findings {
		var line string
		if f.Field != "" {
			line = fmt.Sprintf("  %s %s: %s\n", f.Path, f.Field, f.Message)
		} else {
			line = fmt.Sprintf("  %s: %s\n", f.Path, f.Message)
		}
		if _, err := io.WriteString(out, line); err != nil {
			return err
		}
	}
	return nil
}

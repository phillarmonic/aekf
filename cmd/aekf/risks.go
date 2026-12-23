package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
)

func cmdRisks(args []string) error {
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
	reg := doc.RiskRegister()
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(reg)
	}
	printRiskRegister(name, reg)
	return nil
}

func printRiskRegister(name string, reg aekf.RiskRegister) {
	fmt.Printf("== risk register: %s ==\n", name)
	if reg.Empty() {
		fmt.Println("(no risks, next actions, or open questions)")
		return
	}
	if len(reg.Risks) > 0 {
		fmt.Printf("\nRisks (%d):\n", len(reg.Risks))
		for _, r := range reg.Risks {
			sev := r.Severity
			if sev == "" {
				sev = "-"
			}
			conf := r.Confidence
			if conf == "" {
				conf = "-"
			}
			fmt.Printf("  [%s] %s (%s, conf %s, %s) %s\n", sev, r.ID, r.Status, conf, topicOrDash(r.Topic), r.Text)
		}
	}
	if len(reg.Actions) > 0 {
		fmt.Printf("\nNext actions (%d):\n", len(reg.Actions))
		for _, a := range reg.Actions {
			prio := "-"
			if a.Priority > 0 {
				prio = fmt.Sprintf("p%d", a.Priority)
			}
			fmt.Printf("  [%s] %s (%s, %s) %s\n", prio, a.ID, a.Status, topicOrDash(a.Topic), a.Text)
		}
	}
	if len(reg.Questions) > 0 {
		fmt.Printf("\nOpen questions (%d):\n", len(reg.Questions))
		for _, q := range reg.Questions {
			fmt.Printf("  %s (%s) %s\n", q.ID, topicOrDash(q.Topic), q.Text)
		}
	}
}

func topicOrDash(t string) string {
	if t == "" {
		return "no topic"
	}
	return t
}

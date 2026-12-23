package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/journal"
)

func cmdVerify(args []string) error {
	return runVerify(args, os.Stdout)
}

func runVerify(args []string, out io.Writer) error {
	path := ""
	recordID := ""
	actorValue := ""
	at := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "-as", "--as":
			if i+1 >= len(args) {
				return errors.New("-as requires an actor value (for example human:maya)")
			}
			i++
			// #nosec G602 -- i+1 is guarded above
			actorValue = args[i]
		case "-at", "--at":
			if i+1 >= len(args) {
				return errors.New("-at requires a UTC timestamp")
			}
			i++
			// #nosec G602 -- i+1 is guarded above
			at = args[i]
		default:
			if strings.HasPrefix(a, "-") {
				return fmt.Errorf("unknown flag %q", a)
			}
			switch {
			case path == "":
				path = a
			case recordID == "":
				recordID = a
			default:
				return errors.New("verify takes a journal path and one record id")
			}
		}
	}
	const usage = "usage: aekf verify JOURNAL RECORD -as human:NAME [-at STAMP]"
	if path == "" || recordID == "" || actorValue == "" {
		return errors.New(usage)
	}
	if _, ok := aekf.ActorKindOf(actorValue); !ok {
		return fmt.Errorf("invalid actor value %q: a reserved prefix needs a nonempty identity", actorValue)
	}
	if at == "" {
		at = time.Now().UTC().Format("20060102T150405Z")
	} else if !validVerifyTimestamp(at) {
		return fmt.Errorf("invalid -at timestamp %q (want YYYYMMDDTHHMMSSZ or RFC3339 UTC)", at)
	}

	// #nosec G304,G703 -- verify reads the journal path supplied by the user
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	doc, issues, err := aekf.Parse(strings.NewReader(string(src)))
	if err != nil {
		return err
	}
	if aekf.HasErrors(issues) {
		return fmt.Errorf("%s: document has errors; run aekf lint", path)
	}
	agent := journalAgentFromDoc(doc)
	if agent == "" {
		return fmt.Errorf("%s is not a @journal document", path)
	}
	targetID, err := verifyTargetID(doc, agent, recordID)
	if err != nil {
		return err
	}

	actorID, hasActor := existingActorID(doc, actorValue)
	if !hasActor {
		actorID = newActorID(doc, actorValue)
	}

	j, err := journal.Open(path, agent, "")
	if err != nil {
		return err
	}
	if !hasActor {
		if appendErr := j.AppendDirective(aekf.Directive{Name: "def", Args: []string{"agent", actorID, actorValue}}); appendErr != nil {
			return appendErr
		}
	}
	written, err := j.Append(aekf.Record{
		Type:   "R",
		Fields: []string{"", actorID, "verifies", targetID, "", "at=" + at},
	})
	if err != nil {
		return err
	}
	if !hasActor {
		if _, writeErr := fmt.Fprintf(out, "added actor %s (%s)\n", actorID, actorValue); writeErr != nil {
			return writeErr
		}
	}
	_, err = fmt.Fprintf(out, "wrote verification %s for %s as %s\n", written.ID(), targetID, actorValue)
	return err
}

func validVerifyTimestamp(s string) bool {
	if s == "" || !strings.HasSuffix(s, "Z") {
		return false
	}
	if _, err := time.Parse("20060102T150405Z", s); err == nil {
		return true
	}
	_, err := time.Parse(time.RFC3339, s)
	return err == nil
}

func journalAgentFromDoc(doc *aekf.Document) string {
	for _, d := range doc.Directives {
		if d.Name == "journal" && len(d.Args) > 0 {
			return d.Args[0]
		}
	}
	return ""
}

func verifyTargetID(doc *aekf.Document, agent, recordID string) (string, error) {
	byID := map[string]aekf.Record{}
	for _, r := range doc.Records {
		if id := r.ID(); id != "" {
			byID[id] = r
		}
	}
	targetID := recordID
	target, ok := byID[targetID]
	if !ok {
		if parsed, parsedOK := aekf.ParseRecordID(recordID); parsedOK && !parsed.Namespaced() {
			candidate := agent + "." + parsed.Local
			if r, exists := byID[candidate]; exists {
				targetID = candidate
				target = r
				ok = true
			}
		}
	}
	if !ok {
		return "", fmt.Errorf("record %q not found in journal", recordID)
	}
	switch target.Type {
	case "O", "H", "C", "D":
		return targetID, nil
	default:
		return "", fmt.Errorf("record %q is type %s; verify targets an O, H, C, or D record", targetID, target.Type)
	}
}

func existingActorID(doc *aekf.Document, value string) (string, bool) {
	for _, d := range doc.Directives {
		if d.Name != "def" || len(d.Args) < 3 || d.Args[0] != "agent" || d.Args[2] != value {
			continue
		}
		if parsed, ok := aekf.ParseRecordID(d.Args[1]); ok && !parsed.Namespaced() {
			return d.Args[1], true
		}
	}
	return "", false
}

func newActorID(doc *aekf.Document, value string) string {
	kind, _ := aekf.ActorKindOf(value)
	prefix := ""
	rest := value
	switch kind {
	case aekf.ActorHuman:
		prefix = "human"
		rest = strings.TrimPrefix(value, "human:")
	case aekf.ActorTeam:
		prefix = "team"
		rest = strings.TrimPrefix(value, "team:")
	case aekf.ActorProcess:
		prefix = "process"
		rest = strings.TrimPrefix(value, "process:")
	}
	var b strings.Builder
	for _, r := range rest {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	base := prefix + b.String()
	if base == "" || base[0] < 'A' || base[0] > 'z' || base[0] > 'Z' && base[0] < 'a' {
		base = "actor" + base
	}
	used := map[string]bool{}
	for _, d := range doc.Directives {
		if d.Name == "def" && len(d.Args) >= 2 {
			used[d.Args[1]] = true
		}
	}
	for _, r := range doc.Records {
		if id := r.ID(); id != "" {
			used[id] = true
			if parsed, ok := aekf.ParseRecordID(id); ok {
				used[parsed.Local] = true
			}
		}
	}
	candidate := base
	for n := 2; used[candidate]; n++ {
		candidate = fmt.Sprintf("%s%d", base, n)
	}
	return candidate
}

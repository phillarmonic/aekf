package journal

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/phillarmonic/aekf/aekf"
)

// Allocator mints unused namespaced ids (agent.local) for one agent.
type Allocator struct {
	used  map[string]bool
	agent string
}

// NewAllocator tracks ids already present in recs for agent.
func NewAllocator(agent string, recs []aekf.Record) *Allocator {
	a := &Allocator{agent: agent, used: map[string]bool{}}
	for _, r := range recs {
		id, ok := aekf.ParseRecordID(r.ID())
		if !ok {
			continue
		}
		if id.Namespaced() && id.Agent != agent {
			continue
		}
		a.used[id.Local] = true
	}
	return a
}

// Next returns agent.<prefix><n> where n is the next unused decimal suffix
// for that prefix (e1, e2, …). prefix is usually the lowercase record type.
func (a *Allocator) Next(prefix string) string {
	if prefix == "" {
		prefix = "r"
	}
	n := 1
	for {
		local := prefix + strconv.Itoa(n)
		if !a.used[local] {
			a.used[local] = true
			return a.agent + "." + local
		}
		n++
	}
}

// Reserve marks a local id as taken. The id may be bare or namespaced.
func (a *Allocator) Reserve(id string) error {
	parsed, ok := aekf.ParseRecordID(id)
	if !ok {
		return fmt.Errorf("invalid record id %q", id)
	}
	if parsed.Namespaced() && parsed.Agent != a.agent {
		return fmt.Errorf("id %q does not belong to journal agent %s", id, a.agent)
	}
	a.used[parsed.Local] = true
	return nil
}

func namespacedID(agent, id string) (string, error) {
	if strings.TrimSpace(id) == "" {
		return "", errors.New("empty record id")
	}
	parsed, ok := aekf.ParseRecordID(id)
	if !ok {
		return "", fmt.Errorf("invalid record id %q", id)
	}
	if parsed.Namespaced() {
		if parsed.Agent != agent {
			return "", fmt.Errorf("id %q does not belong to journal agent %s", id, agent)
		}
		return parsed.Raw, nil
	}
	return agent + "." + parsed.Local, nil
}

package okf

import "testing"

func FuzzParseConcept(f *testing.F) {
	seeds := []string{
		"",
		"---\ntype: Note\n---\n",
		"---\ntype: Metric\nverified: { by: human:ana, at: 2026-07-01 }\nstale_after: 2026-07-02\n---\n\nSee [a](./a.md).[^n]\n\n[^n]: note\n",
		"---\ntype: [broken\n---\n",
		"---\ntype: Note\ntags: one\nunknown: { nested: [1, true, null] }\n---\n",
		"---\n---\n",
		"no frontmatter at all",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data string) {
		c, findings, ok := ParseConcept("fuzz.md", []byte(data))
		if ok && c.Type == "" {
			t.Fatal("accepted concept without a type")
		}
		for _, finding := range findings {
			if finding.Code == "" || finding.Severity == "" {
				t.Fatalf("finding missing code or severity: %#v", finding)
			}
		}
	})
}

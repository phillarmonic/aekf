package main

import (
	"strings"

	"github.com/phillarmonic/aekf/aekf"
	"github.com/phillarmonic/aekf/aekf/index"
	"github.com/phillarmonic/aekf/aekf/stale"
)

func guardQuery(ans index.Answer, includeUnsafe bool) index.Answer {
	if includeUnsafe || len(ans.Hits) == 0 {
		return ans
	}
	kept := make([]index.Hit, 0, len(ans.Hits))
	for _, h := range ans.Hits {
		if claimHitUnsafe(h) {
			continue
		}
		kept = append(kept, h)
	}
	return index.Summarize(kept)
}

func claimHitUnsafe(h index.Hit) bool {
	if h.Type != "C" {
		return false
	}
	switch h.Status {
	case "disputed", "rejected", "superseded":
		return true
	}
	if h.Freshness == stale.Stale {
		return true
	}
	return claimEvidenceEmpty(h.Raw)
}

func claimRecordUnsafe(r aekf.Record, labels map[string]stale.Label) bool {
	if r.Type != "C" {
		return false
	}
	projStatus := ""
	if len(r.Fields) > 5 {
		projStatus = r.Fields[5]
	}
	switch projStatus {
	case "disputed", "rejected", "superseded":
		return true
	}
	if labels != nil && labels[r.ID()] == stale.Stale {
		return true
	}
	return claimEvidenceEmpty(r.Raw)
}

func claimEvidenceEmpty(raw string) bool {
	rec, ok := parseDataLine(raw)
	if !ok || rec.Type != "C" {
		return false
	}
	if len(rec.Fields) < 3 {
		return true
	}
	return strings.TrimSpace(rec.Fields[2]) == ""
}

func parseDataLine(line string) (aekf.Record, bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "@") {
		return aekf.Record{}, false
	}
	doc, _, err := aekf.Parse(strings.NewReader("@aekf|" + aekf.Version + "\n" + line + "\n"))
	if err != nil || len(doc.Records) != 1 {
		return aekf.Record{}, false
	}
	return doc.Records[0], true
}

func stripUnsafeClaimLines(text string, labels map[string]stale.Label, includeUnsafe bool) string {
	if includeUnsafe || text == "" {
		return text
	}
	doc, _, err := aekf.Parse(strings.NewReader(text))
	if err != nil {
		return text
	}
	skip := map[string]bool{}
	rawSkip := map[string]bool{}
	for _, r := range doc.Records {
		if claimRecordUnsafe(r, labels) {
			skip[r.ID()] = true
			if r.Raw != "" {
				rawSkip[r.Raw] = true
			}
		}
	}
	if len(skip) == 0 {
		return text
	}
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if rawSkip[line] {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func countDataRecords(text string) int {
	doc, _, err := aekf.Parse(strings.NewReader(text))
	if err != nil {
		return 0
	}
	return len(doc.Records)
}

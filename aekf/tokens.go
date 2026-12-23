package aekf

import (
	"sort"
	"strings"

	"github.com/pkoukk/tiktoken-go"
	tiktoken_loader "github.com/pkoukk/tiktoken-go-loader"
)

// TokenCounter returns the number of tokens in a piece of text. Embedders may
// supply their own (for a specific model) instead of the default.
type TokenCounter func(text string) int

// TypeStat aggregates size metrics for one record type or directive class.
type TypeStat struct {
	Count  int `json:"count"`
	Tokens int `json:"tokens"`
	Bytes  int `json:"bytes"`
}

// RecordStat is the token footprint of a single record, used to locate the
// heaviest bodies (the ones worth tightening for token efficiency).
type RecordStat struct {
	Type   string `json:"type"`
	ID     string `json:"id"`
	Line   int    `json:"line"`
	Tokens int    `json:"tokens"`
	Bytes  int    `json:"bytes"`
}

// TokenStats summarizes the token footprint of an AEKF document. It is intended
// for reasoning about how compact a given log is and where tokens are spent.
type TokenStats struct {
	ByType      map[string]TypeStat `json:"by_type"`
	Encoding    string              `json:"encoding"`
	PerRecord   []RecordStat        `json:"per_record,omitempty"`
	Bytes       int                 `json:"bytes"`
	Records     int                 `json:"records"`
	Directives  int                 `json:"directives"`
	TotalTokens int                 `json:"total_tokens"`
}

// AvgTokensPerRecord returns mean tokens across records, or 0 when empty.
func (t TokenStats) AvgTokensPerRecord() float64 {
	if t.Records == 0 {
		return 0
	}
	var sum int
	for k, v := range t.ByType {
		if !strings.HasPrefix(k, "@") {
			sum += v.Tokens
		}
	}
	return float64(sum) / float64(t.Records)
}

// TokensPerByte returns the token-to-byte ratio for the whole source, a rough
// density measure (lower is more token-efficient per character).
func (t TokenStats) TokensPerByte() float64 {
	if t.Bytes == 0 {
		return 0
	}
	return float64(t.TotalTokens) / float64(t.Bytes)
}

// Analyze parses src and computes token statistics using the supplied counter.
func Analyze(src string, count TokenCounter, encoding string) TokenStats {
	doc, _, _ := Parse(strings.NewReader(src))
	st := TokenStats{Encoding: encoding, Bytes: len(src), ByType: map[string]TypeStat{}}
	st.TotalTokens = count(src)

	for _, d := range doc.Directives {
		st.Directives++
		key := "@" + d.Name
		s := st.ByType[key]
		s.Count++
		s.Bytes += len(d.Raw)
		s.Tokens += count(d.Raw)
		st.ByType[key] = s
	}
	for _, r := range doc.Records {
		st.Records++
		s := st.ByType[r.Type]
		s.Count++
		s.Bytes += len(r.Raw)
		tok := count(r.Raw)
		s.Tokens += tok
		st.ByType[r.Type] = s
		st.PerRecord = append(st.PerRecord, RecordStat{
			Type:   r.Type,
			ID:     r.ID(),
			Line:   r.Line,
			Tokens: tok,
			Bytes:  len(r.Raw),
		})
	}
	return st
}

// Hotspots returns the n heaviest records by token count, descending. A n <= 0
// returns every record. Ties break by source line for stable output.
func (t TokenStats) Hotspots(n int) []RecordStat {
	out := make([]RecordStat, len(t.PerRecord))
	copy(out, t.PerRecord)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tokens != out[j].Tokens {
			return out[i].Tokens > out[j].Tokens
		}
		return out[i].Line < out[j].Line
	})
	if n > 0 && n < len(out) {
		out = out[:n]
	}
	return out
}

// DefaultCounter builds a tiktoken counter for the given encoding (for example
// "cl100k_base" or "o200k_base"). It uses an embedded offline vocabulary, so it
// performs no network access at runtime. Pass "" to use cl100k_base.
func DefaultCounter(encoding string) (TokenCounter, string, error) {
	if encoding == "" {
		encoding = "cl100k_base"
	}
	tiktoken.SetBpeLoader(tiktoken_loader.NewOfflineLoader())
	enc, err := tiktoken.GetEncoding(encoding)
	if err != nil {
		return nil, encoding, err
	}
	return func(text string) int {
		return len(enc.Encode(text, nil, nil))
	}, encoding, nil
}

// HeuristicCounter is a dependency-free approximation (bytes/4). It is useful
// for tests or environments where a real tokenizer is unavailable.
func HeuristicCounter(text string) int {
	return (len(text) + 3) / 4
}

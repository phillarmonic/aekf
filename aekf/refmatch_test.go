package aekf

import "testing"

func TestRefOverlapsPath(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		ref     string
		pattern string
		want    bool
	}{
		{"loc subtree", "loc:internal/store/foo.go", "internal/store/**", true},
		{"loc deep subtree", "loc:internal/store/db/foo.go", "internal/store/**", true},
		{"loc fragment stripped", "loc:internal/store/foo.go#L1-L9", "internal/store/**", true},
		{"sibling prefix rejected", "loc:internal/store/foo.go", "internal/storex", false},
		{"sibling dir rejected", "loc:internal/storex/foo.go", "internal/store/**", false},
		{"exact path", "loc:internal/store/foo.go", "internal/store/foo.go", true},
		{"sym package", "sym:internal/store.Reader", "internal/store/**", true},
		{"sym package mismatch", "sym:internal/other.Reader", "internal/store/**", false},
		{"sym nested package", "sym:pkg/task.Task", "pkg/task/**", true},
		{"wildcard segment", "loc:internal/store/foo.go", "internal/*/foo.go", true},
		{"wildcard does not span segment", "loc:internal/store/db/foo.go", "internal/*/foo.go", false},
		{"bare path", "internal/store/foo.go", "internal/store/**", true},
		{"scheme-qualified loc pattern", "loc:internal/store/foo.go", "loc:internal/store/**", true},
		{"external scheme never overlaps", "https://example.com/x", "**", false},
		{"empty pattern", "loc:internal/store/foo.go", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := RefOverlapsPath(tt.ref, tt.pattern); got != tt.want {
				t.Fatalf("RefOverlapsPath(%q, %q) = %v, want %v", tt.ref, tt.pattern, got, tt.want)
			}
		})
	}
}

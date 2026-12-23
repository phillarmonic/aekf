package main

import (
	"bytes"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderSVGProducesValidThemedCards(t *testing.T) {
	lines := []string{
		"$ xdrun demo",
		"== stale: stale-demo.aekf ==",
		"Changed paths (1):",
		"  [demo] session.go (hash mismatch)",
		"Stale records (4):",
		"  g1.c1 C propagated via g1.o1: session.go hash mismatch",
		"    (a < b & c) -> session.go",
		"Fresh claims: g1.c3",
	}
	light := renderSVG(lines, themes["light"])
	dark := renderSVG(lines, themes["dark"])
	if bytes.Equal(light, dark) {
		t.Fatal("light and dark cards should differ")
	}
	for name, svg := range map[string][]byte{"light": light, "dark": dark} {
		var document struct{}
		if err := xml.Unmarshal(svg, &document); err != nil {
			t.Fatalf("%s card is not valid XML: %v", name, err)
		}
		text := string(svg)
		for _, want := range []string{
			"$ xdrun demo",
			"session.go (hash mismatch)",
			"(a &lt; b &amp; c) -&gt; session.go",
			"Fresh claims: g1.c3",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s card missing %q", name, want)
			}
		}
	}
}

func TestCheckCardsDetectsDriftAndMissingFiles(t *testing.T) {
	root := t.TempDir()
	cards := []card{
		{path: lightCardPath, data: []byte("<svg>light</svg>\n")},
		{path: darkCardPath, data: []byte("<svg>dark</svg>\n")},
	}
	var output bytes.Buffer
	if err := writeCards(root, cards, &output); err != nil {
		t.Fatalf("writeCards: %v", err)
	}
	if err := checkCards(root, cards); err != nil {
		t.Fatalf("checkCards after write: %v", err)
	}
	changed := []card{
		{path: lightCardPath, data: []byte("<svg>changed</svg>\n")},
		{path: darkCardPath, data: []byte("<svg>dark</svg>\n")},
	}
	err := checkCards(root, changed)
	if err == nil || !strings.Contains(err.Error(), lightCardPath) {
		t.Fatalf("checkCards drift error = %v, want %s", err, lightCardPath)
	}
	if removeErr := os.Remove(filepath.Join(root, darkCardPath)); removeErr != nil {
		t.Fatalf("remove dark card: %v", removeErr)
	}
	if err := checkCards(root, cards); err == nil {
		t.Fatal("checkCards should fail for a missing card")
	}
}

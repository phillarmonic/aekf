package main

import (
	"bytes"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	lightCardPath = "docs/assets/hero-light.svg"
	darkCardPath  = "docs/assets/hero-dark.svg"
	cardWidth     = 720
	headerHeight  = 50
	fontSize      = 13
	lineHeight    = 21
	leftPadding   = 28
	topPadding    = 24
	bottomPadding = 22
)

type theme struct {
	name       string
	background string
	chrome     string
	border     string
	foreground string
	muted      string
	accent     string
	green      string
	amber      string
	red        string
}

var themes = map[string]theme{
	"light": {
		name:       "light",
		background: "#ffffff",
		chrome:     "#f6f8fa",
		border:     "#d0d7de",
		foreground: "#1f2328",
		muted:      "#656d76",
		accent:     "#0969da",
		green:      "#1a7f37",
		amber:      "#9a6700",
		red:        "#cf222e",
	},
	"dark": {
		name:       "dark",
		background: "#0d1117",
		chrome:     "#161b22",
		border:     "#30363d",
		foreground: "#e6edf3",
		muted:      "#8b949e",
		accent:     "#58a6ff",
		green:      "#3fb950",
		amber:      "#d29922",
		red:        "#f85149",
	},
}

type card struct {
	path string
	data []byte
}

func main() {
	root := flag.String("root", ".", "repository root")
	check := flag.Bool("check", false, "fail when committed cards are out of date")
	flag.Parse()
	if err := run(*root, *check, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "herocard:", err)
		os.Exit(1)
	}
}

func run(root string, check bool, stdout io.Writer) error {
	output, err := demoOutput(root)
	if err != nil {
		return err
	}
	lines := append([]string{"$ xdrun demo"}, splitOutput(output)...)
	cards := []card{
		{path: lightCardPath, data: renderSVG(lines, themes["light"])},
		{path: darkCardPath, data: renderSVG(lines, themes["dark"])},
	}
	if check {
		return checkCards(root, cards)
	}
	return writeCards(root, cards, stdout)
}

func demoOutput(root string) (string, error) {
	cmd := exec.Command("sh", "tools/stale-demo.sh")
	cmd.Dir = root
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return "", fmt.Errorf("run staleness demo: %s", message)
	}
	return stdout.String(), nil
}

func splitOutput(output string) []string {
	output = strings.TrimRight(output, "\n")
	if output == "" {
		return nil
	}
	return strings.Split(output, "\n")
}

func writeCards(root string, cards []card, stdout io.Writer) error {
	for _, item := range cards {
		path := filepath.Join(root, item.path)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(path, item.data, 0o600); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(stdout, "wrote %s\n", item.path); err != nil {
			return err
		}
	}
	return nil
}

func checkCards(root string, cards []card) error {
	var stale []string
	for _, item := range cards {
		// #nosec G304 -- item.path is one of the fixed card paths under the repository root
		existing, err := os.ReadFile(filepath.Join(root, item.path))
		if err != nil {
			return fmt.Errorf("read %s: %w", item.path, err)
		}
		if !bytes.Equal(existing, item.data) {
			stale = append(stale, item.path)
		}
	}
	if len(stale) > 0 {
		return fmt.Errorf("%s out of date; run go run ./tools/herocard", strings.Join(stale, ", "))
	}
	return nil
}

type lineStyle struct {
	color string
	bold  bool
}

func styleFor(line string, palette theme) lineStyle {
	switch {
	case strings.HasPrefix(line, "$ "):
		return lineStyle{color: palette.accent, bold: true}
	case strings.HasPrefix(line, "== "):
		return lineStyle{color: palette.foreground, bold: true}
	case strings.HasPrefix(line, "mode:"):
		return lineStyle{color: palette.muted}
	case line == "(no stale records)":
		return lineStyle{color: palette.green}
	case strings.HasPrefix(line, "Fresh claims:"):
		return lineStyle{color: palette.green, bold: true}
	case strings.HasPrefix(line, "Affected claims:"):
		return lineStyle{color: palette.amber, bold: true}
	case strings.HasPrefix(line, "Changed paths"):
		return lineStyle{color: palette.amber, bold: true}
	case strings.HasPrefix(line, "  ["):
		return lineStyle{color: palette.amber}
	case strings.HasPrefix(line, "Stale records"):
		return lineStyle{color: palette.red, bold: true}
	case strings.HasPrefix(line, "  g1."):
		return lineStyle{color: palette.red}
	case strings.HasPrefix(line, "    "):
		return lineStyle{color: palette.muted}
	case strings.HasPrefix(line, "Edit "):
		return lineStyle{color: palette.accent, bold: true}
	default:
		return lineStyle{color: palette.foreground}
	}
}

func renderSVG(lines []string, palette theme) []byte {
	height := headerHeight + topPadding + len(lines)*lineHeight + bottomPadding
	var out bytes.Buffer
	out.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	fmt.Fprintf(&out, "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"%d\" height=\"%d\" viewBox=\"0 0 %d %d\" role=\"img\" aria-labelledby=\"title desc\">\n", cardWidth, height, cardWidth, height)
	out.WriteString("  <title id=\"title\">AEKF staleness demo</title>\n")
	out.WriteString("  <desc id=\"desc\">Terminal output from xdrun demo: after a session timeout edit, the session claims go stale and the unrelated health claim stays fresh.</desc>\n")
	fmt.Fprintf(&out, "  <rect x=\"1\" y=\"1\" width=\"%d\" height=\"%d\" rx=\"14\" fill=\"%s\" stroke=\"%s\"/>\n", cardWidth-2, height-2, palette.background, palette.border)
	fmt.Fprintf(&out, "  <path d=\"M 15 1 H %d Q %d 1 %d 15 V %d H 1 V 15 Q 1 1 15 1 Z\" fill=\"%s\"/>\n", cardWidth-15, cardWidth-1, cardWidth-1, headerHeight, palette.chrome)
	fmt.Fprintf(&out, "  <line x1=\"1\" y1=\"%d\" x2=\"%d\" y2=\"%d\" stroke=\"%s\"/>\n", headerHeight, cardWidth-1, headerHeight, palette.border)
	out.WriteString("  <circle cx=\"26\" cy=\"26\" r=\"6\" fill=\"#ff5f57\"/>\n")
	out.WriteString("  <circle cx=\"48\" cy=\"26\" r=\"6\" fill=\"#febc2e\"/>\n")
	out.WriteString("  <circle cx=\"70\" cy=\"26\" r=\"6\" fill=\"#28c840\"/>\n")
	fmt.Fprintf(&out, "  <text x=\"%d\" y=\"30\" text-anchor=\"middle\" font-family=\"ui-monospace, SFMono-Regular, Menlo, Consolas, 'Liberation Mono', monospace\" font-size=\"12\" fill=\"%s\">aekf: staleness demo</text>\n", cardWidth/2, palette.muted)
	fmt.Fprintf(&out, "  <g font-family=\"ui-monospace, SFMono-Regular, Menlo, Consolas, 'Liberation Mono', monospace\" font-size=\"%d\" xml:space=\"preserve\">\n", fontSize)
	for index, line := range lines {
		style := styleFor(line, palette)
		y := headerHeight + topPadding + index*lineHeight + fontSize
		weight := ""
		if style.bold {
			weight = " font-weight=\"600\""
		}
		fmt.Fprintf(&out, "    <text x=\"%d\" y=\"%d\" fill=\"%s\"%s>%s</text>\n", leftPadding, y, style.color, weight, escapeXML(line))
	}
	out.WriteString("  </g>\n")
	out.WriteString("</svg>\n")
	return out.Bytes()
}

func escapeXML(value string) string {
	var out bytes.Buffer
	_ = xml.EscapeText(&out, []byte(value))
	return out.String()
}

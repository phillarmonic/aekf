package okf

import "strings"

func parseMarkdownBody(body string) ([]Footnote, []FootnoteRef, []Link) {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	lines := strings.Split(body, "\n")
	ignored := make([]bool, len(lines))
	refDefs := map[string]string{}
	var footnotes []Footnote
	footnoteIdx := -1
	var fenceChar byte
	var fenceLen int

	for i, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		trimmed := strings.TrimLeft(line, " \t")
		if fenceChar != 0 {
			ignored[i] = true
			if c, n, ok := fenceMarker(trimmed); ok && c == fenceChar && n >= fenceLen {
				fenceChar = 0
				fenceLen = 0
			}
			continue
		}
		if c, n, ok := fenceMarker(trimmed); ok {
			fenceChar, fenceLen = c, n
			ignored[i] = true
			footnoteIdx = -1
			continue
		}
		if footnoteIdx >= 0 {
			if strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
				text := strings.TrimSpace(line)
				if text != "" {
					if footnotes[footnoteIdx].Text != "" {
						footnotes[footnoteIdx].Text += "\n"
					}
					footnotes[footnoteIdx].Text += text
				}
				ignored[i] = true
				continue
			}
			footnoteIdx = -1
		}
		label, target, isFootnote, ok := parseDefinition(line)
		if !ok {
			continue
		}
		ignored[i] = true
		if isFootnote {
			footnotes = append(footnotes, Footnote{Label: label, Text: target, Line: i + 1})
			footnoteIdx = len(footnotes) - 1
		} else if label != "" && target != "" {
			refDefs[strings.ToLower(label)] = target
		}
	}

	var refs []FootnoteRef
	var links []Link
	for i, raw := range lines {
		if ignored[i] {
			continue
		}
		line := strings.TrimSuffix(raw, "\r")
		lineLinks, lineRefs := scanMarkdownLine(line, i+1, refDefs)
		links = append(links, lineLinks...)
		refs = append(refs, lineRefs...)
	}
	return footnotes, refs, links
}

func fenceMarker(trimmed string) (byte, int, bool) {
	if len(trimmed) < 3 {
		return 0, 0, false
	}
	c := trimmed[0]
	if c != '`' && c != '~' {
		return 0, 0, false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == c {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	return c, n, true
}

func parseDefinition(line string) (label, target string, isFootnote, ok bool) {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	if i >= len(line) || line[i] != '[' {
		return "", "", false, false
	}
	closeIdx := strings.IndexByte(line[i+1:], ']')
	if closeIdx < 0 {
		return "", "", false, false
	}
	label = line[i+1 : i+1+closeIdx]
	j := i + 1 + closeIdx + 1
	if j >= len(line) || line[j] != ':' {
		return "", "", false, false
	}
	if strings.HasPrefix(label, "^") {
		isFootnote = true
		label = strings.TrimPrefix(label, "^")
		if label == "" {
			return "", "", false, false
		}
	}
	j++
	for j < len(line) && (line[j] == ' ' || line[j] == '\t') {
		j++
	}
	if j >= len(line) {
		return label, "", isFootnote, isFootnote
	}
	if isFootnote {
		return label, strings.TrimSpace(line[j:]), true, true
	}
	rest := line[j:]
	if strings.HasPrefix(rest, "<") {
		end := strings.IndexByte(rest[1:], '>')
		if end < 0 {
			return "", "", false, false
		}
		target = rest[1 : 1+end]
		return label, target, false, true
	}
	k := 0
	for k < len(rest) && rest[k] != ' ' && rest[k] != '\t' {
		k++
	}
	if k == 0 {
		return "", "", false, false
	}
	return label, rest[:k], false, true
}

func scanMarkdownLine(line string, lineNo int, refDefs map[string]string) ([]Link, []FootnoteRef) {
	var links []Link
	var refs []FootnoteRef
	for i := 0; i < len(line); {
		c := line[i]
		if c == '\\' {
			i += 2
			continue
		}
		if c == '`' {
			n := 1
			for i+n < len(line) && line[i+n] == '`' {
				n++
			}
			j := i + n
			for j < len(line) {
				if line[j] == '`' {
					m := 1
					for j+m < len(line) && line[j+m] == '`' {
						m++
					}
					if m == n {
						j += m
						break
					}
					j += m
				} else {
					j++
				}
			}
			i = min(j, len(line))
			continue
		}
		if c == '!' && i+1 < len(line) && line[i+1] == '[' {
			if _, next, ok := parseLinkAt(line, i+1, lineNo, refDefs); ok {
				i = next
				continue
			}
			i += 2
			continue
		}
		if c == '[' {
			if i+1 < len(line) && line[i+1] == '^' {
				if end := strings.IndexByte(line[i+2:], ']'); end >= 0 {
					label := line[i+2 : i+2+end]
					if label != "" {
						refs = append(refs, FootnoteRef{Label: label, Line: lineNo})
					}
					i = i + 2 + end + 1
					continue
				}
			}
			if link, next, ok := parseLinkAt(line, i, lineNo, refDefs); ok {
				links = append(links, link)
				i = next
				continue
			}
		}
		i++
	}
	return links, refs
}

func parseLinkAt(line string, start, lineNo int, refDefs map[string]string) (Link, int, bool) {
	depth := 1
	i := start + 1
	for i < len(line) && depth > 0 {
		if line[i] == '\\' {
			i += 2
			continue
		}
		if line[i] == '[' {
			depth++
		} else if line[i] == ']' {
			depth--
			if depth == 0 {
				break
			}
		}
		i++
	}
	if depth != 0 {
		return Link{}, start + 1, false
	}
	text := line[start+1 : i]
	after := i + 1
	if after < len(line) && line[after] == '(' {
		target, next, ok := parseInlineDestination(line, after+1)
		if !ok {
			return Link{}, start + 1, false
		}
		return Link{Text: text, Raw: target, Line: lineNo}, next, true
	}
	if after < len(line) && line[after] == '[' {
		end := strings.IndexByte(line[after+1:], ']')
		if end >= 0 {
			label := line[after+1 : after+1+end]
			if label == "" {
				label = text
			}
			if target, ok := refDefs[strings.ToLower(label)]; ok {
				return Link{Text: text, Raw: target, Line: lineNo}, after + 1 + end + 1, true
			}
		}
		return Link{}, start + 1, false
	}
	if target, ok := refDefs[strings.ToLower(text)]; ok {
		return Link{Text: text, Raw: target, Line: lineNo}, after, true
	}
	return Link{}, start + 1, false
}

func parseInlineDestination(line string, start int) (string, int, bool) {
	j := start
	for j < len(line) && (line[j] == ' ' || line[j] == '\t') {
		j++
	}
	if j >= len(line) {
		return "", 0, false
	}
	if line[j] == '<' {
		k := j + 1
		for k < len(line) && line[k] != '>' {
			if line[k] == '\\' {
				k++
			}
			k++
		}
		if k >= len(line) {
			return "", 0, false
		}
		target := line[j+1 : k]
		k++
		for k < len(line) && line[k] != ')' {
			if line[k] == '\\' {
				k++
			}
			k++
		}
		if k >= len(line) {
			return "", 0, false
		}
		return target, k + 1, true
	}
	startTarget := j
	depth := 0
	var quote byte
	for j < len(line) {
		c := line[j]
		if c == '\\' && j+1 < len(line) {
			j += 2
			continue
		}
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			j++
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			j++
			continue
		}
		if c == '(' {
			depth++
			j++
			continue
		}
		if c == ')' {
			if depth == 0 {
				return strings.TrimSpace(line[startTarget:j]), j + 1, true
			}
			depth--
			j++
			continue
		}
		if (c == ' ' || c == '\t') && depth == 0 {
			target := strings.TrimSpace(line[startTarget:j])
			k := j
			quote = 0
			afterSpace := false
			for k < len(line) {
				ch := line[k]
				if ch == '\\' && k+1 < len(line) {
					k += 2
					continue
				}
				if afterSpace && quote == 0 && (ch == '"' || ch == '\'') {
					quote = ch
					k++
					continue
				}
				if quote != 0 {
					if ch == quote {
						quote = 0
					}
					k++
					continue
				}
				if ch == ')' {
					return target, k + 1, true
				}
				afterSpace = true
				k++
			}
			return "", 0, false
		}
		j++
	}
	return "", 0, false
}

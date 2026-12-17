package main

import "strings"

// tidyMarkdown cleans insignificant line whitespace without a lossy round trip
// through the renderer. Frontmatter, HTML and fenced code retain their bytes;
// two trailing spaces remain a Markdown hard break.
func tidyMarkdown(raw string) string {
	prefix, body := splitFrontmatter(raw)
	newline := "\n"
	if strings.Contains(body, "\r\n") {
		newline = "\r\n"
	}
	lines := strings.Split(body, newline)
	fence := ""
	fenceLength := 0
	html := false
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " ")
		if strings.HasPrefix(trimmed, "<") {
			html = true
		}
		marker := byte(0)
		if len(trimmed) > 0 && (trimmed[0] == '`' || trimmed[0] == '~') {
			marker = trimmed[0]
		}
		count := 0
		for count < len(trimmed) && trimmed[count] == marker && marker != 0 {
			count++
		}
		if fence != "" {
			if marker == fence[0] && count >= fenceLength && strings.TrimSpace(trimmed[count:]) == "" {
				fence = ""
			}
			continue
		}
		if count >= 3 {
			fence = string(marker)
			fenceLength = count
			continue
		}
		if html {
			if strings.TrimSpace(line) == "" {
				html = false
			}
			continue
		}
		// Indented code is also verbatim.
		if strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
			continue
		}
		clean := strings.TrimRight(line, " \t")
		if len(clean) < len(line) {
			if strings.HasSuffix(line, "  ") && clean != "" {
				clean += "  "
			}
			lines[i] = clean
		}
	}
	result := prefix + strings.Join(lines, newline)
	if result != "" && !strings.HasSuffix(result, "\n") {
		result += newline
	}
	return result
}

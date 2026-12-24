package opencodev2

// The two frontmatter fields of an agent file the stand-in protection needs.
// The file is edited line by line so that everything else stays byte for byte.

import "strings"

const frontmatterFence = "---"

// splitFrontmatter gives the file's lines, without a byte order mark, and the
// index of the closing fence, or -1 when the file has no frontmatter.
func splitFrontmatter(text string) (lines []string, end int) {
	lines = strings.Split(strings.TrimPrefix(text, "\ufeff"), "\n")
	if strings.TrimRight(lines[0], " \t\r") != frontmatterFence {
		return lines, -1
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], " \t\r") == frontmatterFence {
			return lines, i
		}
	}
	return lines, -1
}

// frontmatterMode gives the declared mode, or "" when none is declared.
func frontmatterMode(text string) string {
	lines, end := splitFrontmatter(text)
	for i := 1; i < end; i++ {
		if value, ok := strings.CutPrefix(lines[i], "mode:"); ok {
			value, _, _ = strings.Cut(value, " #")
			return strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	return ""
}

// withUnreachableModel gives the file with its model set to the unreachable
// one.
func withUnreachableModel(text string) string {
	newline := "\n"
	if strings.Contains(text, "\r\n") {
		newline = "\r\n"
	}
	model := "model: " + unreachableModel
	lines, end := splitFrontmatter(text)
	if end < 0 {
		return strings.Join([]string{frontmatterFence, model, frontmatterFence, ""}, newline) + strings.Join(lines, "\n")
	}

	eol := strings.TrimSuffix(newline, "\n")
	out := []string{lines[0]}
	replacing := false
	for _, line := range lines[1:end] {
		// Indented lines belong to the value of the replaced key.
		if replacing && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) {
			continue
		}
		replacing = strings.HasPrefix(line, "model:")
		if !replacing {
			out = append(out, line)
		}
	}
	out = append(out, model+eol)
	return strings.Join(append(out, lines[end:]...), "\n")
}

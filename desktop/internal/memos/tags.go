package memos

import (
	"regexp"
	"strings"
)

// tagRegex matches Memos-style #tag tokens (Unicode letters, digits, _, -, /).
var tagRegex = regexp.MustCompile(`(^|[\s(])#([\p{L}\p{N}_\-\/]+)`)

// ExtractTags parses unique tags from Markdown content in appearance order,
// skipping fenced code blocks and inline code spans.
func ExtractTags(content string) []string {
	cleaned := stripCode(content)
	matches := tagRegex.FindAllStringSubmatch(cleaned, -1)
	seen := make(map[string]struct{}, len(matches))
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		tag := strings.TrimRight(m[2], "/")
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	return out
}

// SanitizeTag trims leading # and whitespace from a user-typed tag name.
func SanitizeTag(raw string) string {
	t := strings.TrimSpace(raw)
	t = strings.TrimLeft(t, "#")
	t = strings.TrimSpace(t)
	// Replace internal whitespace with hyphens so Memos recognizes a single tag.
	t = strings.Join(strings.Fields(t), "-")
	return t
}

// AppendTag adds #tag to content if it is not already present.
func AppendTag(content, rawTag string) string {
	tag := SanitizeTag(rawTag)
	if tag == "" {
		return content
	}
	for _, existing := range ExtractTags(content) {
		if existing == tag {
			return content
		}
	}
	trimmed := strings.TrimRight(content, " \t\r\n")
	if trimmed == "" {
		return "#" + tag + " "
	}
	// If the last line already consists only of tags, append on the same line.
	lines := strings.Split(trimmed, "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if isTagOnlyLine(last) {
		return trimmed + " #" + tag
	}
	return trimmed + "\n\n#" + tag
}

// RemoveTag strips all occurrences of #tag from content while keeping surrounding lines tidy.
func RemoveTag(content, rawTag string) string {
	tag := SanitizeTag(rawTag)
	if tag == "" {
		return content
	}
	re := regexp.MustCompile(`(^|[\s(])#` + regexp.QuoteMeta(tag) + `($|[\s),.!?;:])`)
	out := content
	for {
		next := re.ReplaceAllString(out, `$1$2`)
		if next == out {
			break
		}
		out = next
	}
	// Clean up trailing empty spaces on lines where a tag was removed.
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// ToggleTaskLine toggles the Markdown checkbox at 1-based line number `line`.
func ToggleTaskLine(content string, line int, checked bool) string {
	if line < 1 {
		return content
	}
	lines := strings.Split(content, "\n")
	idx := line - 1
	if idx >= len(lines) {
		return content
	}
	l := lines[idx]
	if checked {
		if i := strings.Index(l, "[ ]"); i >= 0 {
			lines[idx] = l[:i] + "[x]" + l[i+3:]
		}
	} else {
		if i := strings.Index(l, "[x]"); i >= 0 {
			lines[idx] = l[:i] + "[ ]" + l[i+3:]
		} else if i := strings.Index(l, "[X]"); i >= 0 {
			lines[idx] = l[:i] + "[ ]" + l[i+3:]
		}
	}
	return strings.Join(lines, "\n")
}

func isTagOnlyLine(line string) bool {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return false
	}
	for _, f := range fields {
		if !strings.HasPrefix(f, "#") || len(f) < 2 {
			return false
		}
	}
	return true
}

func stripCode(s string) string {
	lines := strings.Split(s, "\n")
	var b strings.Builder
	inFence := false
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		// Strip inline backtick spans.
		inInline := false
		for _, r := range line {
			if r == '`' {
				inInline = !inInline
				continue
			}
			if !inInline {
				b.WriteRune(r)
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

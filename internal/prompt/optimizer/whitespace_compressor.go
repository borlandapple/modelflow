// Package optimizer 实现 Phase 04 的规则压缩优化器。
//
// 所有规则都只作用于「保护片段占位符之外」的文本，
// 保护片段在优化期间被替换为占位符，因此规则无法改写其内容。
package optimizer

import "strings"

// CompressWhitespace 压缩空白：行尾裁剪、连续空格合并、连续空行合并。
func CompressWhitespace(text string) (string, bool) {
	if text == "" {
		return text, false
	}

	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")

	lines := strings.Split(normalized, "\n")
	out := make([]string, 0, len(lines))
	blankRun := 0

	for _, raw := range lines {
		line := strings.TrimRight(raw, " \t")
		if strings.TrimSpace(line) == "" {
			blankRun++
			if blankRun > 1 {
				continue
			}
			out = append(out, "")
			continue
		}
		blankRun = 0

		trimmedLeft := strings.TrimLeft(line, " \t")
		indent := line[:len(line)-len(trimmedLeft)]
		content := collapseSpaces(trimmedLeft)
		if !isStructuralLine(trimmedLeft) {
			indent = ""
		}
		out = append(out, indent+content)
	}

	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}

	result := strings.TrimLeft(strings.Join(out, "\n"), "\n")
	return result, result != text
}

func collapseSpaces(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inSpace := false
	for _, r := range s {
		if r == ' ' || r == '\t' {
			if inSpace {
				continue
			}
			inSpace = true
			b.WriteByte(' ')
			continue
		}
		inSpace = false
		b.WriteRune(r)
	}
	return b.String()
}

// isStructuralLine 判断是否为 Markdown 结构行（保留其缩进）。
func isStructuralLine(s string) bool {
	if s == "" {
		return false
	}
	switch s[0] {
	case '-', '*', '+', '>', '#', '|':
		return true
	}
	for i := 0; i < len(s) && i < 3; i++ {
		if s[i] < '0' || s[i] > '9' {
			break
		}
		if i+1 < len(s) && (s[i+1] == '.' || s[i+1] == ')') {
			return true
		}
	}
	return false
}

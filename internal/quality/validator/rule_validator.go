package validator

import (
	"regexp"
	"strings"
)

// headingRe 匹配 Markdown 标题行。
var headingRe = regexp.MustCompile(`(?m)^#{1,6}\s+(.+?)\s*$`)

// ValidateRules 做规则级语义检查（TASK-P08-003）：
// 必需关键词出现 + 必需章节（Markdown 标题）出现。无 hint 时返回空（视为不评估）。
func ValidateRules(output string, requiredKeywords, requiredSections []string) []Check {
	if len(requiredKeywords) == 0 && len(requiredSections) == 0 {
		return nil
	}
	lowerOutput := strings.ToLower(output)
	var checks []Check

	for _, kw := range requiredKeywords {
		if strings.TrimSpace(kw) == "" {
			continue
		}
		passed := strings.Contains(lowerOutput, strings.ToLower(kw))
		c := Check{Name: "keyword:" + kw, Passed: passed}
		if !passed {
			c.Detail = "required keyword missing from output"
		}
		checks = append(checks, c)
	}

	if len(requiredSections) > 0 {
		var headings []string
		for _, m := range headingRe.FindAllStringSubmatch(output, -1) {
			headings = append(headings, strings.ToLower(m[1]))
		}
		for _, sec := range requiredSections {
			want := strings.ToLower(strings.TrimSpace(sec))
			passed := false
			for _, h := range headings {
				if strings.Contains(h, want) {
					passed = true
					break
				}
			}
			// 章节词允许出现在正文兜底（模型常用加粗代替标题）
			if !passed && strings.Contains(lowerOutput, want) {
				passed = true
			}
			c := Check{Name: "section:" + sec, Passed: passed}
			if !passed {
				c.Detail = "required section missing from output"
			}
			checks = append(checks, c)
		}
	}
	return checks
}

// ContainsCode 报告输出是否含围栏代码块（触发代码编译检查的条件）。
func ContainsCode(output string) bool {
	return len(ExtractCodeBlocks(output)) > 0
}

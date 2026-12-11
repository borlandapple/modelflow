// Package analyzer 实现 Prompt 结构分析与保护片段识别。
package analyzer

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/modelflow/modelflow/internal/prompt/types"
)

// maxFragments 防止超长文本产生过多片段（保护上限，超出部分仍不会被优化器触碰）。
const maxFragments = 5000

// pattern 描述一条正则保护规则。
type pattern struct {
	name     string
	re       *regexp.Regexp
	fragType types.FragmentType
	priority int
	reason   string
}

// candidate 是待裁决的保护候选区间（字节偏移）。
type candidate struct {
	start    int
	end      int
	fragType types.FragmentType
	priority int
	reason   string
}

// Detector 识别消息中的保护片段。
type Detector struct {
	patterns []pattern
	keywords []string
}

// NewDetector 创建保护片段识别器。keywords 为额外需要保护的字面量关键词。
func NewDetector(keywords []string) *Detector {
	clean := make([]string, 0, len(keywords))
	for _, kw := range keywords {
		if kw = strings.TrimSpace(kw); kw != "" {
			clean = append(clean, kw)
		}
	}

	return &Detector{
		keywords: clean,
		patterns: buildPatterns(),
	}
}

func buildPatterns() []pattern {
	return []pattern{
		{name: "url", re: regexp.MustCompile(`https?://[^\s<>"'()\[\]，。；、]+`),
			fragType: types.FragmentURL, priority: types.PriorityURL, reason: "URL"},
		{name: "http_method_path", re: regexp.MustCompile(`(?i)\b(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)[ \t]+/[^\s"'\n，。；）\)\]]*`),
			fragType: types.FragmentAPIPath, priority: types.PriorityAPIPath, reason: "HTTP 接口路径"},
		{name: "api_path", re: regexp.MustCompile(`/[A-Za-z_][A-Za-z0-9._~{}-]*(/[A-Za-z0-9._~{}-]+)+`),
			fragType: types.FragmentAPIPath, priority: types.PriorityAPIPath, reason: "API 路径"},
		{name: "windows_path", re: regexp.MustCompile(`[A-Za-z]:\\[^\s"'<>|，。；、]+`),
			fragType: types.FragmentFilePath, priority: types.PriorityFilePath, reason: "文件路径"},
		{name: "relative_path", re: regexp.MustCompile(`\.{1,2}/[A-Za-z0-9_.\-/]+`),
			fragType: types.FragmentFilePath, priority: types.PriorityFilePath, reason: "相对路径"},
		{name: "file_name", re: regexp.MustCompile(`(?i)[A-Za-z0-9_-][A-Za-z0-9_.-]*\.(go|py|ts|tsx|js|jsx|java|kt|rs|cpp|cs|rb|php|swift|yaml|yml|json|toml|ini|conf|env|md|sql|sh|ps1|bat|xml|html|css|scss|vue|lock|mod|sum|log|txt|csv)\b`),
			fragType: types.FragmentFileName, priority: types.PriorityFileName, reason: "文件名"},
		{name: "money_prefix", re: regexp.MustCompile(`[¥￥$€£][ ]?-?[0-9][0-9,]*(\.[0-9]+)?`),
			fragType: types.FragmentMoney, priority: types.PriorityMoney, reason: "金额"},
		{name: "money_suffix", re: regexp.MustCompile(`[0-9][0-9,]*(\.[0-9]+)?[ ]?(元|美元|人民币|港元|CNY|USD|RMB|EUR)`),
			fragType: types.FragmentMoney, priority: types.PriorityMoney, reason: "金额"},
		{name: "iso_date", re: regexp.MustCompile(`\d{4}[-/.]\d{1,2}[-/.]\d{1,2}`),
			fragType: types.FragmentDate, priority: types.PriorityDate, reason: "日期"},
		{name: "cn_date", re: regexp.MustCompile(`\d{4}年\d{1,2}月(\d{1,2}日)?`),
			fragType: types.FragmentDate, priority: types.PriorityDate, reason: "日期"},
		{name: "time", re: regexp.MustCompile(`\d{1,2}:\d{2}(:\d{2})?`),
			fragType: types.FragmentDate, priority: types.PriorityDate, reason: "时间"},
		{name: "version_v", re: regexp.MustCompile(`\bv\d+\.\d+(\.\d+)*\b`),
			fragType: types.FragmentVersion, priority: types.PriorityVersion, reason: "版本号"},
		{name: "version", re: regexp.MustCompile(`\b\d+\.\d+\.\d+\b`),
			fragType: types.FragmentVersion, priority: types.PriorityVersion, reason: "版本号"},
		{name: "uuid", re: regexp.MustCompile(`\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b`),
			fragType: types.FragmentID, priority: types.PriorityID, reason: "UUID"},
		{name: "business_id", re: regexp.MustCompile(`(?i)\b(req|call|opt|run|ord|trx|inv|sku|usr|key)[_-][a-z0-9_-]{4,}\b`),
			fragType: types.FragmentID, priority: types.PriorityID, reason: "业务 ID"},
		{name: "identifier_snake", re: regexp.MustCompile(`\b[a-z][a-z0-9]*(_[a-z0-9]+)+\b`),
			fragType: types.FragmentIdentifier, priority: types.PriorityIdentifier, reason: "下划线变量名"},
		{name: "identifier_camel", re: regexp.MustCompile(`\b[a-z][a-z0-9]*([A-Z][a-z0-9]+)+\b`),
			fragType: types.FragmentIdentifier, priority: types.PriorityIdentifier, reason: "驼峰变量名"},
		{name: "identifier_pascal", re: regexp.MustCompile(`\b[A-Z][a-z0-9]+([A-Z][a-z0-9]+)+\b`),
			fragType: types.FragmentIdentifier, priority: types.PriorityIdentifier, reason: "帕斯卡命名"},
		{name: "constant", re: regexp.MustCompile(`\b[A-Z][A-Z0-9]*(_[A-Z0-9]+)+\b`),
			fragType: types.FragmentConstant, priority: types.PriorityIdentifier, reason: "常量名"},
		{name: "inline_code", re: regexp.MustCompile("`[^`\n]+`"),
			fragType: types.FragmentInlineCode, priority: types.PriorityInlineCode, reason: "内联代码"},
	}
}

// protectedMarker 匹配用户显式保护标记。
var (
	protectedStartRe = regexp.MustCompile(`(?i)<!--\s*PROTECTED\s*-->`)
	protectedEndRe   = regexp.MustCompile(`(?i)<!--\s*(/|END\s+)PROTECTED\s*-->`)
	numberRe         = regexp.MustCompile(`[0-9]+(\.[0-9]+)?`)
)

// Detect 识别单个消息中的全部保护片段。
func (d *Detector) Detect(content string) []types.ProtectedFragment {
	frags, _ := d.DetectWithWarnings(content)
	return frags
}

// DetectWithWarnings 识别保护片段并返回告警（如未闭合代码块）。
func (d *Detector) DetectWithWarnings(content string) ([]types.ProtectedFragment, []string) {
	if content == "" {
		return nil, nil
	}

	c := &collector{content: content}
	if c.jsonSchema() {
		// 整条消息本身就是 JSON Schema，整体保护即可，无需继续细分。
		return c.resolve(), c.warnings
	}
	c.protectedMarkers()
	c.codeBlocks()
	for _, p := range d.patterns {
		c.regexCandidates(p)
	}
	c.numbers()
	c.keywords(d.keywords)

	return c.resolve(), c.warnings
}

// collector 收集候选区间并裁决重叠。
type collector struct {
	content  string
	cands    []candidate
	warnings []string
}

func (c *collector) add(start, end int, ft types.FragmentType, priority int, reason string) {
	if start < 0 || end <= start || end > len(c.content) {
		return
	}
	if strings.TrimSpace(c.content[start:end]) == "" {
		return
	}
	c.cands = append(c.cands, candidate{start: start, end: end, fragType: ft, priority: priority, reason: reason})
}

// jsonSchema 判断整条消息是否为 JSON Schema。
func (c *collector) jsonSchema() bool {
	trimmed := strings.TrimSpace(c.content)
	if !strings.HasPrefix(trimmed, "{") && !strings.HasPrefix(trimmed, "[") {
		return false
	}
	if !strings.Contains(trimmed, `"type"`) {
		return false
	}
	if !strings.Contains(trimmed, `"properties"`) && !strings.Contains(trimmed, `"required"`) &&
		!strings.Contains(trimmed, `"$schema"`) {
		return false
	}
	start := strings.Index(c.content, strings.TrimSpace(c.content))
	c.add(start, start+len(trimmed), types.FragmentJSONSchema, types.PriorityJSONSchema, "JSON Schema")
	return true
}

// protectedMarkers 识别 <!-- PROTECTED --> ... <!-- /PROTECTED --> 区间。
func (c *collector) protectedMarkers() {
	offset := 0
	for offset < len(c.content) {
		loc := protectedStartRe.FindStringIndex(c.content[offset:])
		if loc == nil {
			return
		}
		start := offset + loc[0]
		bodyStart := offset + loc[1]

		end := len(c.content)
		if endLoc := protectedEndRe.FindStringIndex(c.content[bodyStart:]); endLoc != nil {
			end = bodyStart + endLoc[1]
			offset = end
		} else {
			c.warnings = append(c.warnings, "存在未闭合的 <!-- PROTECTED --> 标记，已保护到消息末尾")
			offset = len(c.content)
		}
		c.add(start, end, types.FragmentProtectedMark, types.PriorityProtectedMarker, "显式保护标记")
	}
}

type line struct {
	start int
	end   int
	text  string
}

// splitLines 按行切分并保留每行的字节偏移。
func splitLines(content string) []line {
	var lines []line
	start := 0
	for i := 0; i < len(content); i++ {
		if content[i] == '\n' {
			text := strings.TrimSuffix(content[start:i], "\r")
			lines = append(lines, line{start: start, end: start + len(text), text: text})
			start = i + 1
		}
	}
	if start <= len(content) {
		text := strings.TrimSuffix(content[start:], "\r")
		lines = append(lines, line{start: start, end: start + len(text), text: text})
	}
	return lines
}

// codeBlocks 识别 ``` / ~~~ 围栏代码块（未闭合时保护到末尾）。
func (c *collector) codeBlocks() {
	lines := splitLines(c.content)
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimLeft(lines[i].text, " \t")
		var fence string
		switch {
		case strings.HasPrefix(trimmed, "```"):
			fence = "```"
		case strings.HasPrefix(trimmed, "~~~"):
			fence = "~~~"
		default:
			continue
		}

		start := lines[i].start + (len(lines[i].text) - len(trimmed))
		end := len(c.content)
		closed := false
		for j := i + 1; j < len(lines); j++ {
			if strings.HasPrefix(strings.TrimSpace(lines[j].text), fence) {
				end = lines[j].end
				i = j
				closed = true
				break
			}
		}
		if !closed {
			c.warnings = append(c.warnings, "存在未闭合的 Markdown 代码块，已保护到消息末尾")
			i = len(lines)
		}
		c.add(start, end, types.FragmentCodeBlock, types.PriorityCodeBlock, "Markdown 代码块")
	}
}

func (c *collector) regexCandidates(p pattern) {
	for _, loc := range p.re.FindAllStringIndex(c.content, -1) {
		c.add(loc[0], loc[1], p.fragType, p.priority, p.reason)
	}
}

// numbers 识别数字（排除标识符/版本号内部片段）。
func (c *collector) numbers() {
	for _, loc := range numberRe.FindAllStringIndex(c.content, -1) {
		start, end := loc[0], loc[1]
		if start > 0 && isWordByte(c.content[start-1]) {
			continue
		}
		if end < len(c.content) && isWordByte(c.content[end]) {
			continue
		}
		c.add(start, end, types.FragmentNumber, types.PriorityNumber, "数字")
	}
}

func (c *collector) keywords(keywords []string) {
	if len(keywords) == 0 {
		return
	}
	lower := strings.ToLower(c.content)
	for _, kw := range keywords {
		needle := strings.ToLower(kw)
		from := 0
		for {
			idx := strings.Index(lower[from:], needle)
			if idx < 0 {
				break
			}
			start := from + idx
			c.add(start, start+len(needle), types.FragmentCustomKeyword, types.PriorityCustomKeyword, "自定义保护关键词")
			from = start + len(needle)
		}
	}
}

func isWordByte(b byte) bool {
	return b == '_' || b == '.' || b == '-' ||
		(b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// resolve 按优先级裁决重叠，输出按位置排序的片段。
func (c *collector) resolve() []types.ProtectedFragment {
	if len(c.cands) == 0 {
		return nil
	}

	sort.SliceStable(c.cands, func(i, j int) bool {
		if c.cands[i].priority != c.cands[j].priority {
			return c.cands[i].priority < c.cands[j].priority
		}
		if c.cands[i].start != c.cands[j].start {
			return c.cands[i].start < c.cands[j].start
		}
		return c.cands[i].end > c.cands[j].end
	})

	accepted := make([]candidate, 0, len(c.cands))
	for _, cand := range c.cands {
		if len(accepted) >= maxFragments {
			break
		}
		overlapped := false
		for _, a := range accepted {
			if cand.start < a.end && a.start < cand.end {
				overlapped = true
				break
			}
		}
		if !overlapped {
			accepted = append(accepted, cand)
		}
	}

	sort.SliceStable(accepted, func(i, j int) bool { return accepted[i].start < accepted[j].start })

	frags := make([]types.ProtectedFragment, 0, len(accepted))
	for i, cand := range accepted {
		frags = append(frags, types.ProtectedFragment{
			ID:       fmt.Sprintf("frag-%d", i+1),
			Type:     cand.fragType,
			Start:    cand.start,
			End:      cand.end,
			Original: c.content[cand.start:cand.end],
			Reasons:  []string{cand.reason},
			Priority: cand.priority,
		})
	}
	return frags
}

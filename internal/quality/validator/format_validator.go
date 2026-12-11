// Package validator 实现质量引擎的结构/格式/规则验证（TASK-P08-002/003）。
package validator

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Check 是单项检查结果。
type Check struct {
	Name    string `json:"name"`
	Passed  bool   `json:"passed"`
	Skipped bool   `json:"skipped,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// maxJSONBytes 是严格 JSON 检查的输入上限（超出跳过重复键走查，控制成本）。
const maxJSONBytes = 1 << 20

// CodeBlock 是从 Markdown 围栏提取的代码块。
type CodeBlock struct {
	Language string
	Content  string
}

var fenceBlockRe = regexp.MustCompile("(?s)```([^\n`]*)\n(.*?)```")

// ValidateFormat 做结构级格式验证：空输出、JSON 可解析（含重复键走查）、围栏闭合。
// 返回 checks 与解析后的 JSON 值（parsed 仅在 JSON 有效时非 nil，供 Schema 验证）。
func ValidateFormat(output, outputFormat string) (checks []Check, parsed any) {
	if strings.TrimSpace(output) == "" {
		return []Check{{Name: "empty_output", Passed: false, Detail: "model output is empty"}}, nil
	}

	// 围栏闭合检查（奇数个 ``` 视为未闭合）
	if n := strings.Count(output, "```"); n%2 == 1 {
		checks = append(checks, Check{Name: "fence_closure", Passed: false,
			Detail: fmt.Sprintf("unclosed code fence (%d backtick-fences)", n)})
	} else {
		checks = append(checks, Check{Name: "fence_closure", Passed: true})
	}

	// 仅在明确声明 JSON 时验证（response_format / metadata hint），不对纯文本误伤。
	if !strings.EqualFold(outputFormat, "json") {
		return checks, nil
	}

	trimmed := strings.TrimSpace(output)
	value, err := ParseJSONStrict(trimmed)
	if err != nil {
		// 允许整体被 ```json 围栏包裹的输出（围栏本身已由闭合检查覆盖）
		if blocks := ExtractCodeBlocks(output); len(blocks) == 1 && isJSONLang(blocks[0].Language) {
			value, err = ParseJSONStrict(strings.TrimSpace(blocks[0].Content))
		}
	}
	if err != nil {
		checks = append(checks, Check{Name: "json_parse", Passed: false, Detail: err.Error()})
		return checks, nil
	}
	checks = append(checks, Check{Name: "json_parse", Passed: true})
	return checks, value
}

// ParseJSONStrict 严格解析单个顶层 JSON 值：
// 大整数用 json.Number 保精度；重复对象键判失败；多个顶层值判失败；深度限制。
func ParseJSONStrict(s string) (any, error) {
	if len(s) > maxJSONBytes {
		// 超限降级为普通解析（跳过重复键走查）
		var v any
		dec := json.NewDecoder(strings.NewReader(s))
		dec.UseNumber()
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		if dec.More() {
			return nil, fmt.Errorf("multiple top-level JSON values")
		}
		return v, nil
	}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	v, err := decodeValue(dec, 0)
	if err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, fmt.Errorf("multiple top-level JSON values")
	}
	return v, nil
}

const maxJSONDepth = 64

func decodeValue(dec *json.Decoder, depth int) (any, error) {
	if depth > maxJSONDepth {
		return nil, fmt.Errorf("json nesting deeper than %d", maxJSONDepth)
	}
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		// 标量（string/number/bool/nil 已由 Token 解码，number 为 json.Number）
		return tok, nil
	}
	switch delim {
	case '{':
		obj := map[string]any{}
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			key, ok := keyTok.(string)
			if !ok {
				return nil, fmt.Errorf("invalid object key: %v", keyTok)
			}
			if _, dup := obj[key]; dup {
				return nil, fmt.Errorf("duplicate object key: %q", key)
			}
			val, err := decodeValue(dec, depth+1)
			if err != nil {
				return nil, err
			}
			obj[key] = val
		}
		if _, err := dec.Token(); err != nil { // consume '}'
			return nil, err
		}
		return obj, nil
	case '[':
		arr := []any{}
		for dec.More() {
			val, err := decodeValue(dec, depth+1)
			if err != nil {
				return nil, err
			}
			arr = append(arr, val)
		}
		if _, err := dec.Token(); err != nil { // consume ']'
			return nil, err
		}
		return arr, nil
	default:
		return nil, fmt.Errorf("unexpected delimiter %v", delim)
	}
}

// ExtractCodeBlocks 提取 Markdown 围栏代码块。
func ExtractCodeBlocks(output string) []CodeBlock {
	var blocks []CodeBlock
	for _, m := range fenceBlockRe.FindAllStringSubmatch(output, -1) {
		lang := strings.TrimSpace(m[1])
		// 处理 "json { ... }" 或 "python3" 等变体：取首词
		if sp := strings.Fields(lang); len(sp) > 0 {
			lang = strings.ToLower(sp[0])
		}
		blocks = append(blocks, CodeBlock{Language: lang, Content: m[2]})
	}
	return blocks
}

func isJSONLang(lang string) bool {
	return lang == "json" || strings.HasPrefix(lang, "json")
}

func looksLikeJSON(s string) bool {
	s = strings.TrimSpace(s)
	return strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[")
}

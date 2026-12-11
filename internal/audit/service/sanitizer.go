package service

import (
	"encoding/json"
	"strings"
)

// maxSnapshotBytes 限制单个快照大小，避免审计本身成为数据泄漏面。
const maxSnapshotBytes = 8192

// sensitiveKeys 命中即整字段替换为掩码（大小写不敏感、子串匹配）。
var sensitiveKeys = []string{
	"password", "secret", "token", "api_key", "apikey", "authorization",
	"master_key", "private_key", "credential", "cookie", "refresh",
	// F2-9：Prompt 类写请求的正文可能含用户隐私/越权提示词，审计快照不落原文。
	"prompt", "messages", "content", "code", "output", "system_prompt",
	"developer_prompt", "current_user_input", "reasoning_content",
}

// Sanitize 把任意值转为可安全写入 JSONB 的快照：脱敏敏感字段、截断长文本、限制总长。
func Sanitize(v any) json.RawMessage {
	if v == nil {
		return nil
	}
	clean := sanitizeValue(v, 0)
	b, err := json.Marshal(clean)
	if err != nil {
		return json.RawMessage(`{"redacted":"unserializable"}`)
	}
	if len(b) > maxSnapshotBytes {
		// 直接截断会破坏 JSON 合法性，回退到定长提示。
		return json.RawMessage(`{"redacted":"snapshot too large"}`)
	}
	return b
}

func sanitizeValue(v any, depth int) any {
	if depth > 8 {
		return "[truncated]"
	}
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if isSensitive(k) {
				out[k] = "***REDACTED***"
				continue
			}
			out[k] = sanitizeValue(val, depth+1)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = sanitizeValue(val, depth+1)
		}
		return out
	case string:
		if len(x) > 1024 {
			return x[:1024] + "...(truncated)"
		}
		return x
	case json.RawMessage:
		var parsed any
		if json.Unmarshal(x, &parsed) == nil {
			return sanitizeValue(parsed, depth+1)
		}
		return "***REDACTED***"
	default:
		// struct / slice / map[非string] 统一走 JSON round-trip 后递归脱敏。
		b, err := json.Marshal(x)
		if err != nil {
			return "***REDACTED***"
		}
		var parsed any
		if json.Unmarshal(b, &parsed) != nil {
			return string(b)
		}
		return sanitizeValue(parsed, depth+1)
	}
}

func isSensitive(key string) bool {
	k := strings.ToLower(key)
	for _, word := range sensitiveKeys {
		if strings.Contains(k, word) {
			return true
		}
	}
	return false
}

package logging

import (
	"context"
	"log/slog"
	"regexp"
	"strings"
)

// RedactHandler wraps a slog.Handler and masks values of sensitive attributes.
// Redaction is applied on top of the configured formatter, so both JSON and
// console logs share the same policy. This complements P0-2's audit snapshot
// redaction by covering operational logs (request/execution/provider errors).
type RedactHandler struct {
	next slog.Handler
}

// NewRedactHandler wraps next with value redaction.
func NewRedactHandler(next slog.Handler) *RedactHandler {
	return &RedactHandler{next: next}
}

// sensitiveKeys are matched case-insensitively against attribute keys. A key
// containing any of these substrings has its string value masked.
var sensitiveKeys = []string{
	"password", "passwd", "secret", "api_key", "apikey", "access_token",
	"refresh_token", "token", "authorization", "credential", "private_key",
	"master_key", "jwt", "cookie", "pepper",
}

// RedactedValue is the replacement shown for sensitive string values.
const RedactedValue = "[REDACTED]"

// 自由文本字段（error/message/detail/body 等）不属于敏感键，但上游错误体可能
// 夹带凭据。这里对这类字符串值做内容级正则脱敏，补齐「按 key 脱敏」的盲区（F1-7）。
var secretInText = []*regexp.Regexp{
	regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9._\-]+`),
	regexp.MustCompile(`(?i)sk-[A-Za-z0-9._\-]{4,}`),
	regexp.MustCompile(`(?i)(api[_-]?key|access[_-]?token|password|secret)\s*[:=]\s*[A-Za-z0-9._\-]+`),
}

// redactFreeText 对非敏感键的字符串值做内容级凭据脱敏。
func redactFreeText(s string) string {
	for _, re := range secretInText {
		s = re.ReplaceAllString(s, RedactedValue)
	}
	return s
}

func (h *RedactHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *RedactHandler) Handle(ctx context.Context, record slog.Record) error {
	redacted := slog.NewRecord(record.Time, record.Level, record.Message, record.PC)
	record.Attrs(func(attr slog.Attr) bool {
		redacted.AddAttrs(redactAttr(attr))
		return true
	})
	return h.next.Handle(ctx, redacted)
}

func (h *RedactHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clean := make([]slog.Attr, 0, len(attrs))
	for _, attr := range attrs {
		clean = append(clean, redactAttr(attr))
	}
	return &RedactHandler{next: h.next.WithAttrs(clean)}
}

func (h *RedactHandler) WithGroup(name string) slog.Handler {
	return &RedactHandler{next: h.next.WithGroup(name)}
}

func redactAttr(attr slog.Attr) slog.Attr {
	// 敏感键一律整体替换（不论字符串、结构化还是 error 值）。
	if attr.Key != "" && isSensitiveKey(attr.Key) {
		return slog.String(attr.Key, RedactedValue)
	}
	return redactValue(attr.Key, attr.Value)
}

// redactValue 对属性值做内容级脱敏，覆盖三类载体：
//   - KindString：普通自由文本；
//   - KindAny：slog.Error(..., "error", err) 里的 error 值（Go 以 KindAny 承载）；
//   - KindLogValuer：惰性解析值，Resolve 后再判定。
//
// 这是 M-4 的核心：此前仅 KindString 走内容级正则，error 类型的 KindAny 会
// 绕过脱敏，把上游错误体里的 Bearer/sk-/api_key= 明文写进日志。
func redactValue(key string, v slog.Value) slog.Attr {
	if v.Kind() == slog.KindLogValuer {
		v = v.Resolve()
	}
	// 递归进入 group，确保嵌套的敏感键也被遮盖。
	if v.Kind() == slog.KindGroup {
		group := v.Group()
		clean := make([]slog.Attr, 0, len(group))
		for _, child := range group {
			clean = append(clean, redactAttr(child))
		}
		return slog.Attr{Key: key, Value: slog.GroupValue(clean...)}
	}
	switch v.Kind() {
	case slog.KindString, slog.KindAny:
		s := v.String()
		if cleaned := redactFreeText(s); cleaned != s {
			return slog.String(key, cleaned)
		}
	}
	return slog.Attr{Key: key, Value: v}
}

func isSensitiveKey(key string) bool {
	k := strings.ToLower(key)
	for _, needle := range sensitiveKeys {
		if strings.Contains(k, needle) {
			return true
		}
	}
	return false
}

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
	if attr.Key != "" && isSensitiveKey(attr.Key) {
		if attr.Value.Kind() == slog.KindString && attr.Value.String() != "" {
			return slog.String(attr.Key, RedactedValue)
		}
		// For structured/group values, replace entirely rather than recurse.
		return slog.String(attr.Key, RedactedValue)
	}
	// Recurse into group values so nested sensitive keys are also masked.
	if attr.Value.Kind() == slog.KindGroup {
		group := attr.Value.Group()
		clean := make([]slog.Attr, 0, len(group))
		for _, child := range group {
			clean = append(clean, redactAttr(child))
		}
		return slog.Attr{Key: attr.Key, Value: slog.GroupValue(clean...)}
	}
	// 非敏感键的自由文本也做内容级凭据脱敏（error/message/detail 等）。
	if attr.Value.Kind() == slog.KindString {
		cleaned := redactFreeText(attr.Value.String())
		if cleaned != attr.Value.String() {
			return slog.String(attr.Key, cleaned)
		}
	}
	return attr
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

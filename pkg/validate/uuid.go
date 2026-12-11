// Package validate 提供 HTTP 入参的通用校验辅助。
package validate

import "regexp"

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// IsUUID 校验规范 UUID 文本。空串按“未提供”处理，返回 true。
func IsUUID(s string) bool {
	return s == "" || uuidRe.MatchString(s)
}

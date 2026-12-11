// Package version 提供构建期注入的应用版本号。
//
// 默认值与仓库根目录 VERSION 保持一致；发布构建通过 ldflags 覆盖：
//
//	go build -ldflags "-X github.com/modelflow/modelflow/pkg/version.Version=1.0.0" ./cmd/api
//
// 这样 /health、/ready、/api/v1/config/public 返回的是真实版本，
// 而不是散落在 handler 里的硬编码字符串。
package version

// Version 是当前构建的版本号。
var Version = "1.0.0"

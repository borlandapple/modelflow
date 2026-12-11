// Command gen-password-hash 输出 Argon2id PHC 字符串，用于 seed/迁移中的口令更新。
// 用法: go run ./scripts/gen-password-hash <password>
//
// 参数取 Argon2id 默认配置；需要自定义时设置环境变量
// MOMELFLOW_AUTH_PASSWORD_ARGON2_MEMORY_KIB / _ITERATIONS / _PARALLELISM。
// 历史工具 scripts/gen-bcrypt-hash 保留，仅用于生成兼容旧数据的 bcrypt 哈希。
package main

import (
	"fmt"
	"os"

	"github.com/modelflow/modelflow/internal/auth/service"
	"github.com/modelflow/modelflow/internal/config"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: gen-password-hash <password>")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "load config:", err)
		os.Exit(1)
	}
	if err := service.ConfigureArgon2Params(service.Argon2Params{
		Memory:      uint32(cfg.Auth.PasswordArgon2MemoryKiB),
		Iterations:  uint32(cfg.Auth.PasswordArgon2Iterations),
		Parallelism: uint8(cfg.Auth.PasswordArgon2Parallelism),
		SaltLength:  16,
		KeyLength:   32,
	}); err != nil {
		fmt.Fprintln(os.Stderr, "configure hashing:", err)
		os.Exit(1)
	}
	hash, err := service.HashPassword(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "hash password:", err)
		os.Exit(1)
	}
	fmt.Println(hash)
}

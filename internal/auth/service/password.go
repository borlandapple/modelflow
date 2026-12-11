package service

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"

	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// Argon2Params 是 Argon2id 口令哈希参数（docs/10-security/02 3.3 节 AUTH-001）。
// Memory 单位为 KiB；默认值与规范初始配置一致。
type Argon2Params struct {
	Memory      uint32 `json:"memory_kib"`
	Iterations  uint32 `json:"iterations"`
	Parallelism uint8  `json:"parallelism"`
	SaltLength  uint32 `json:"salt_length"`
	KeyLength   uint32 `json:"key_length"`
}

const (
	phcPrefix     = "$argon2id$"
	phcVersion    = 19
	argon2Version = "v=19"

	minPasswordBytes = 8
	maxPasswordBytes = 128
)

// DefaultArgon2Params 返回规范建议的初始参数。
func DefaultArgon2Params() Argon2Params {
	return Argon2Params{Memory: 64 * 1024, Iterations: 3, Parallelism: 2, SaltLength: 16, KeyLength: 32}
}

// Validate 校验参数边界，避免异常配置造成启动时资源耗尽或无法校验历史哈希。
func (p Argon2Params) Validate() error {
	if p.Memory < 8*1024 || p.Memory > 1024*1024 {
		return fmt.Errorf("argon2 memory_kib must be in [8192, 1048576], got %d", p.Memory)
	}
	if p.Iterations == 0 || p.Iterations > 20 {
		return fmt.Errorf("argon2 iterations must be in [1, 20], got %d", p.Iterations)
	}
	if p.Parallelism == 0 || p.Parallelism > 8 {
		return fmt.Errorf("argon2 parallelism must be in [1, 8], got %d", p.Parallelism)
	}
	if p.SaltLength < 8 || p.SaltLength > 64 {
		return fmt.Errorf("argon2 salt_length must be in [8, 64], got %d", p.SaltLength)
	}
	if p.KeyLength < 16 || p.KeyLength > 128 {
		return fmt.Errorf("argon2 key_length must be in [16, 128], got %d", p.KeyLength)
	}
	return nil
}

var activeArgon2Params atomic.Value // 存放 Argon2Params；init 中保证非空

func init() { activeArgon2Params.Store(DefaultArgon2Params()) }

// ConfigureArgon2Params 更新进程内新哈希使用的参数，不影响既有哈希的校验。
// 参数变更属于运维决策，调用方应在启动装配阶段调用。
func ConfigureArgon2Params(p Argon2Params) error {
	if err := p.Validate(); err != nil {
		return err
	}
	activeArgon2Params.Store(p)
	return nil
}

// CurrentArgon2Params 返回当前生效参数。
func CurrentArgon2Params() Argon2Params { return activeArgon2Params.Load().(Argon2Params) }

// HashPassword 生成 Argon2id PHC 字符串口令哈希。
func HashPassword(plaintext string) (string, error) {
	if len(plaintext) < minPasswordBytes || len(plaintext) > maxPasswordBytes {
		return "", apperrors.New(apperrors.ErrInvalidParam,
			fmt.Sprintf("password length must be in [%d, %d] bytes", minPasswordBytes, maxPasswordBytes), nil)
	}
	p := CurrentArgon2Params()
	salt := make([]byte, p.SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}
	key := argon2.IDKey([]byte(plaintext), salt, p.Iterations, p.Memory, p.Parallelism, p.KeyLength)
	enc := base64.RawStdEncoding
	return fmt.Sprintf("%s%s$m=%d,t=%d,p=%d$%s$%s",
		phcPrefix, argon2Version, p.Memory, p.Iterations, p.Parallelism,
		enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

// CheckPassword 校验口令；Argon2id 与历史 bcrypt 哈希都支持，损坏哈希视为不匹配。
// CheckPassword 不写库；登录路径应使用 VerifyPassword 在需要时静默升级哈希。
func CheckPassword(hash, plaintext string) bool {
	ok, _ := VerifyPassword(hash, plaintext)
	return ok
}

// VerifyPassword 校验口令并返回是否需要升级到当前 Argon2id 参数。
// 历史 bcrypt 哈希（$2a$/$2b$/$2y$）校验成功后自动升级；Argon2id 参数落后时也升级。
// 升级哈希仅在此处生成，写库由调用方负责，写库失败不影响本次登录。
func VerifyPassword(hash, plaintext string) (ok bool, upgradeTo string) {
	if hash == "" || plaintext == "" || len(plaintext) > maxPasswordBytes {
		return false, ""
	}
	if strings.HasPrefix(hash, phcPrefix) {
		ok, stale := verifyArgon2(hash, plaintext)
		if !ok {
			return false, ""
		}
		if stale || NeedsUpgrade(hash) {
			upgradeTo, _ = HashPassword(plaintext)
		}
		return true, upgradeTo
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(plaintext)) != nil {
		return false, ""
	}
	upgradeTo, _ = HashPassword(plaintext)
	return true, upgradeTo
}

// NeedsUpgrade 报告哈希是否为历史 bcrypt 或参数已落后于当前配置。
func NeedsUpgrade(hash string) bool {
	if !strings.HasPrefix(hash, phcPrefix) {
		return hash != "" // bcrypt 与未知格式都交由 VerifyPassword 判定；仅非空时尝试升级
	}
	p, err := parseArgon2Params(hash)
	return err != nil || !p.sameCost(CurrentArgon2Params())
}

// sameCost 只比较 PHC 头携带的 m/t/p；salt/key 长度由哈希数据段决定。
func (p Argon2Params) sameCost(other Argon2Params) bool {
	return p.Memory == other.Memory && p.Iterations == other.Iterations && p.Parallelism == other.Parallelism
}

// verifyArgon2 按哈希自带参数校验 PHC 字符串；返回 (匹配, 参数是否落后)。
func verifyArgon2(hash, plaintext string) (bool, bool) {
	parts := strings.Split(hash, "$")
	// $argon2id$v=19$m=...,t=...,p=...$salt$key → 首尾为空，共 6 段
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != argon2Version {
		return false, false
	}
	p, err := parseArgon2Params(hash)
	if err != nil {
		return false, false
	}
	enc := base64.RawStdEncoding
	salt, err := enc.DecodeString(parts[4])
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return false, false
	}
	want, err := enc.DecodeString(parts[5])
	if err != nil || len(want) < 16 || len(want) > 128 {
		return false, false
	}
	got := argon2.IDKey([]byte(plaintext), salt, p.Iterations, p.Memory, p.Parallelism, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, !p.sameCost(CurrentArgon2Params())
}

func parseArgon2Params(hash string) (Argon2Params, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != argon2Version {
		return Argon2Params{}, fmt.Errorf("invalid argon2id PHC header")
	}
	var p Argon2Params
	// 沿用规范的默认值补齐缺失段；PHC 中三段必须齐全。
	seen := map[string]bool{}
	for _, kv := range strings.Split(parts[3], ",") {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || seen[k] {
			return Argon2Params{}, fmt.Errorf("invalid argon2id params")
		}
		seen[k] = true
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			return Argon2Params{}, fmt.Errorf("invalid argon2id param %s", k)
		}
		switch k {
		case "m":
			p.Memory = uint32(n)
		case "t":
			p.Iterations = uint32(n)
		case "p":
			if n == 0 || n > 255 {
				return Argon2Params{}, fmt.Errorf("invalid argon2id parallelism")
			}
			p.Parallelism = uint8(n)
		default:
			return Argon2Params{}, fmt.Errorf("unknown argon2id param %s", k)
		}
	}
	if !seen["m"] || !seen["t"] || !seen["p"] {
		return Argon2Params{}, fmt.Errorf("incomplete argon2id params")
	}
	// PHC 头只携带 m/t/p；salt/key 长度由底层数据段自行校验，不能在这里按默认值校验。
	if p.Memory < 8*1024 || p.Memory > 1024*1024 || p.Iterations == 0 || p.Iterations > 20 {
		return Argon2Params{}, fmt.Errorf("argon2id params out of range")
	}
	return p, nil
}

package service

import (
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func useFastArgon2ForTest(t *testing.T) Argon2Params {
	t.Helper()
	old := CurrentArgon2Params()
	params := Argon2Params{Memory: 8192, Iterations: 2, Parallelism: 1, SaltLength: 16, KeyLength: 32}
	if err := ConfigureArgon2Params(params); err != nil {
		t.Fatalf("configure params: %v", err)
	}
	t.Cleanup(func() { _ = ConfigureArgon2Params(old) })
	return params
}

func TestHashPasswordUsesArgon2idPHC(t *testing.T) {
	p := useFastArgon2ForTest(t)
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=8192,t=2,p=1$") {
		t.Fatalf("unexpected PHC header: %q", hash)
	}
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[4] == "" || parts[5] == "" {
		t.Fatalf("PHC must carry independent salt and key: %q", hash)
	}
	parsed, err := parseArgon2Params(hash)
	if err != nil || parsed.Memory != p.Memory || parsed.Iterations != p.Iterations || parsed.Parallelism != p.Parallelism {
		t.Fatalf("parse params: %+v, %v", parsed, err)
	}
	h2, _ := HashPassword("correct horse battery")
	if h2 == hash {
		t.Fatal("two hashes of the same password must use different salts")
	}
}

func TestVerifyPasswordAndCheckPassword(t *testing.T) {
	useFastArgon2ForTest(t)
	hash, err := HashPassword("s3cret-password")
	if err != nil {
		t.Fatal(err)
	}
	ok, upgraded := VerifyPassword(hash, "s3cret-password")
	if !ok || upgraded != "" {
		t.Fatalf("current argon2 hash should verify without upgrade: ok=%v upgraded=%q", ok, upgraded)
	}
	if !CheckPassword(hash, "s3cret-password") {
		t.Fatal("CheckPassword should accept the correct password")
	}
	if ok, _ := VerifyPassword(hash, "wrong-password"); ok {
		t.Fatal("wrong password must be rejected")
	}
	if CheckPassword("not-a-hash", "s3cret-password") {
		t.Fatal("malformed hash must be rejected")
	}
}

func TestVerifyPasswordUpgradesLegacyBcrypt(t *testing.T) {
	useFastArgon2ForTest(t)
	legacy, err := bcrypt.GenerateFromPassword([]byte("legacy-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if !NeedsUpgrade(string(legacy)) {
		t.Fatal("bcrypt hash must be marked for upgrade")
	}
	ok, upgraded := VerifyPassword(string(legacy), "legacy-password")
	if !ok || upgraded == "" || !strings.HasPrefix(upgraded, "$argon2id$") {
		t.Fatalf("legacy hash should verify and be upgraded: ok=%v upgraded=%q", ok, upgraded)
	}
	if !CheckPassword(upgraded, "legacy-password") {
		t.Fatal("upgraded hash must still verify")
	}
	if ok, upgraded := VerifyPassword(string(legacy), "bad"); ok || upgraded != "" {
		t.Fatal("failed legacy verification must not produce an upgrade")
	}
}

func TestVerifyPasswordUpgradesStaleArgon2Params(t *testing.T) {
	useFastArgon2ForTest(t)
	stale := Argon2Params{Memory: 8192, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}
	oldHash, err := HashPasswordWithParams("stale-password", stale)
	if err != nil {
		t.Fatal(err)
	}
	if !NeedsUpgrade(oldHash) {
		t.Fatal("stale argon2 params must be marked for upgrade")
	}
	ok, upgraded := VerifyPassword(oldHash, "stale-password")
	if !ok || upgraded == "" || strings.Contains(upgraded, "t=1,") {
		t.Fatalf("stale hash should verify and be rehashed: ok=%v upgraded=%q", ok, upgraded)
	}
}

// HashPasswordWithParams 用显式参数生成哈希，仅用于测试参数升级路径。
func HashPasswordWithParams(plaintext string, p Argon2Params) (string, error) {
	old := CurrentArgon2Params()
	if err := ConfigureArgon2Params(p); err != nil {
		return "", err
	}
	defer func() { _ = ConfigureArgon2Params(old) }()
	return HashPassword(plaintext)
}

func TestHashPasswordRejectsInvalidInput(t *testing.T) {
	useFastArgon2ForTest(t)
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("password shorter than 8 bytes must be rejected")
	}
	if _, err := HashPassword(strings.Repeat("x", maxPasswordBytes+1)); err == nil {
		t.Fatal("overlong password must be rejected")
	}
	if err := ConfigureArgon2Params(Argon2Params{Memory: 1024, Iterations: 3, Parallelism: 1, SaltLength: 16, KeyLength: 32}); err == nil {
		t.Fatal("invalid argon2 memory must be rejected")
	}
	if err := ConfigureArgon2Params(CurrentArgon2Params()); err != nil {
		t.Fatalf("valid params should be accepted: %v", err)
	}
}

func TestParseArgon2ParamsRejectsTampering(t *testing.T) {
	useFastArgon2ForTest(t)
	good, err := HashPassword("tamper-test-password")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		strings.Replace(good, "v=19", "v=16", 1),
		strings.Replace(good, "t=2", "t=999", 1),
		strings.Replace(good, "$argon2id$", "$argon2i$", 1),
		good + "=", // RawStdEncoding 不接受 padding
	} {
		if ok, _ := VerifyPassword(bad, "tamper-test-password"); ok {
			t.Fatalf("tampered hash must not verify: %q", bad)
		}
	}
}

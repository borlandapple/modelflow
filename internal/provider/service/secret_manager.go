// Package service implements the Provider business logic layer.
package service

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"

	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/repository"
	pkgcrypto "github.com/modelflow/modelflow/pkg/crypto"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// SecretManager handles encryption/decryption of provider secrets.
// The master key is only ever used to decrypt at call time — decrypted
// values never hit logs or are persisted anywhere.
type SecretManager struct {
	repo      *repository.ProviderRepo
	masterKey []byte // 32 bytes for AES-256
}

// NewSecretManager creates a secret manager.
// masterKeyB64 is the base64-encoded 32-byte key from config.Crypto.MasterKey.
func NewSecretManager(db *database.DB, masterKeyB64 string) (*SecretManager, error) {
	key, err := decodeMasterKey(masterKeyB64)
	if err != nil {
		return nil, fmt.Errorf("secret manager: %w", err)
	}
	return &SecretManager{
		repo:      repository.NewProviderRepo(db),
		masterKey: key,
	}, nil
}

// SetSecret encrypts and stores a credential for a provider.
func (s *SecretManager) SetSecret(ctx context.Context, providerID, credentialType, plaintext string) error {
	if plaintext == "" {
		return nil
	}

	encrypted, err := encrypt(plaintext, s.masterKey)
	if err != nil {
		return fmt.Errorf("encrypt secret: %w", err)
	}

	if err := s.repo.SetEncryptedSecret(ctx, providerID, credentialType, encrypted); err != nil {
		return err
	}

	slog.Info("provider secret stored (encrypted)", "provider_id", providerID, "credential_type", credentialType)
	return nil
}

// GetCredentials decrypts all credentials for a provider and returns them.
// The returned Credentials struct is stack-only — callers must NOT persist it.
func (s *SecretManager) GetCredentials(ctx context.Context, providerID string) (iface.Credentials, error) {
	creds := iface.Credentials{Extra: map[string]string{}}

	all, err := s.repo.GetAllCredentials(ctx, providerID)
	if err != nil {
		return creds, err
	}

	for ctype, encrypted := range all {
		plain, err := decrypt(encrypted, s.masterKey)
		if err != nil {
			// 绝不静默跳过：曾经跳过导致用空凭据发请求，报错伪装成上游 401
			// （如火山 "API key missing or invalid"），掩盖真实根因。
			// 最常见根因是服务当前 MOMELFLOW_CRYPTO_MASTER_KEY 与存库密文时的不一致
			// （换了 .env / 换机器 / 首启重新生成密钥）。此处快速失败并给出可执行的修复指引。
			slog.Error("failed to decrypt provider credential", "provider_id", providerID, "kind", ctype)
			return creds, apperrors.New(apperrors.ErrInternal,
				fmt.Sprintf("凭据 %q 解密失败：当前 MOMELFLOW_CRYPTO_MASTER_KEY 与保存该凭据时使用的主密钥不一致（provider=%s）。"+
					"请恢复原 .env 中的主密钥并重启服务，或在管理后台重新保存该 Provider 的 API Key。",
					ctype, providerID), err)
		}
		switch ctype {
		case "api_key":
			creds.APIKey = plain
		case "base_url":
			creds.BaseURL = plain
		default:
			creds.Extra[ctype] = plain
		}
	}
	return creds, nil
}

// GetAPIKey decrypts just the api_key credential.
func (s *SecretManager) GetAPIKey(ctx context.Context, providerID string) (string, error) {
	encrypted, err := s.repo.GetEncryptedSecret(ctx, providerID, "api_key")
	if err != nil || encrypted == "" {
		return "", err
	}
	return decrypt(encrypted, s.masterKey)
}

// --- crypto helpers (delegates to pkg/crypto) ---

func encrypt(plaintext string, key []byte) (string, error) {
	return pkgcrypto.Encrypt([]byte(plaintext), key)
}

func decrypt(ciphertextB64 string, key []byte) (string, error) {
	out, err := pkgcrypto.Decrypt(ciphertextB64, key)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func decodeMasterKey(b64 string) ([]byte, error) {
	if b64 == "" {
		// Dev fallback — deterministic test key (only for local dev)
		return []byte("0123456789abcdef0123456789abcdef"), nil
	}
	return base64.StdEncoding.DecodeString(b64)
}

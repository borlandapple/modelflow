package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/modelflow/modelflow/internal/database"
	iface "github.com/modelflow/modelflow/internal/provider/interface"
	"github.com/modelflow/modelflow/internal/provider/repository"
	"github.com/modelflow/modelflow/internal/provider/types"
	pkgcrypto "github.com/modelflow/modelflow/pkg/crypto"
)

// decryptFailStub 记录是否真的向上游发出探测请求。
// 凭据解密失败时必须就地返回，绝不能带着空凭据探测（会把根因伪装成上游 401）。
type decryptFailStub struct {
	called bool
}

func (s *decryptFailStub) Name() string { return "stub" }
func (s *decryptFailStub) Execute(context.Context, types.ProviderRequest, iface.Credentials) (*types.ProviderResult, error) {
	return nil, nil
}
func (s *decryptFailStub) ExecuteStream(context.Context, types.ProviderRequest, iface.Credentials, chan<- *types.StreamChunk) error {
	return nil
}
func (s *decryptFailStub) HealthCheck(_ context.Context, _ iface.Credentials) (*types.HealthCheckResult, error) {
	s.called = true
	return &types.HealthCheckResult{Status: types.HealthHealthy}, nil
}
func (s *decryptFailStub) ListModels(context.Context, iface.Credentials) ([]types.Model, error) {
	return nil, nil
}

func randomB64Key(t *testing.T) string {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b)
}

func TestGetHealthDoesNotProbeWithUndecryptableCredentials(t *testing.T) {
	db, err := database.New(database.Config{
		Host: "localhost", Port: 5432, Name: "modelflow",
		User: "modelflow", Password: "modelflow", SSLMode: "disable",
		MaxOpen: 2, MaxIdle: 1,
	})
	if err != nil {
		t.Skipf("PostgreSQL unavailable, skipping: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()
	repo := repository.NewProviderRepo(db)
	const id = "bbbbbbbb-0000-0000-0000-000000000099"
	cfg := &types.ProviderConfig{
		ID: id, TenantID: "00000000-0000-0000-0000-000000000001",
		Name: "decrypt-fail-probe", ProviderType: types.ProviderTypeOpenAICompatible,
		BaseURL: "http://127.0.0.1:1", Enabled: true, HealthStatus: types.HealthUnknown,
	}
	if err := repo.Create(ctx, cfg); err != nil {
		t.Fatalf("create provider: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM provider_credentials WHERE provider_id=$1`, id)
		_ = repo.Delete(context.Background(), id)
	})

	// 用 A 密钥加密，用 B 密钥解密 —— 模拟更换 / 丢失 MOMELFLOW_CRYPTO_MASTER_KEY
	keyA, keyB := randomB64Key(t), randomB64Key(t)
	rawA, _ := base64.StdEncoding.DecodeString(keyA)
	ciphertext, err := pkgcrypto.Encrypt([]byte("ark-fake-key"), rawA)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.SetEncryptedSecret(ctx, id, "api_key", ciphertext); err != nil {
		t.Fatal(err)
	}

	secret, err := NewSecretManager(db, keyB)
	if err != nil {
		t.Fatal(err)
	}
	stub := &decryptFailStub{}
	m := &ProviderManager{
		entries: map[string]*providerEntry{
			id: {cfg: cfg, adapter: stub, circuit: NewCircuitBreaker(id)},
		},
		repo:   repo,
		secret: secret,
	}

	result, err := m.GetHealth(ctx, id)
	if err != nil {
		t.Fatalf("GetHealth returned error: %v", err)
	}
	if result == nil {
		t.Fatal("nil health result")
	}
	if stub.called {
		t.Fatal("adapter must not be probed when credentials cannot be decrypted")
	}
	if result.Status != types.HealthDegraded {
		t.Errorf("status = %s, want degraded", result.Status)
	}
	if !strings.Contains(result.Error, "credential unavailable") || !strings.Contains(result.Error, "MOMELFLOW_CRYPTO_MASTER_KEY") {
		t.Errorf("error must point at the real root cause, got %q", result.Error)
	}
}

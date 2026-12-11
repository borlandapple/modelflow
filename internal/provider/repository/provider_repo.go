// Package repository provides database access for Provider module.
package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/provider/types"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// ProviderRepo handles CRUD on the provider_configs table.
type ProviderRepo struct {
	db *database.DB
}

// NewProviderRepo creates a new repository.
func NewProviderRepo(db *database.DB) *ProviderRepo {
	return &ProviderRepo{db: db}
}

// Create inserts a new provider configuration.
func (r *ProviderRepo) Create(ctx context.Context, cfg *types.ProviderConfig) error {
	id := cfg.ID
	if id == "" {
		id = idgen.New()
	}
	configJSON, _ := json.Marshal(cfg.Config)
	if cfg.Config == nil {
		configJSON = []byte("{}")
	}

	query := `
		INSERT INTO provider_configs
			(id, tenant_id, name, provider_type, base_url, description, config, enabled, health_status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, created_at, updated_at`

	err := r.db.QueryRowContext(ctx, query,
		id, cfg.TenantID, cfg.Name, string(cfg.ProviderType), cfg.BaseURL,
		cfg.Description, string(configJSON), cfg.Enabled, string(cfg.HealthStatus),
	).Scan(&cfg.ID, &cfg.CreatedAt, &cfg.UpdatedAt)
	if err != nil {
		return fmt.Errorf("insert provider_configs: %w", err)
	}
	return nil
}

// GetByID fetches a provider config by ID.
func (r *ProviderRepo) GetByID(ctx context.Context, id string) (*types.ProviderConfig, error) {
	query := `
		SELECT id, tenant_id, name, provider_type, base_url, description,
		       config, enabled, health_status, last_health_check_at, created_at, updated_at
		FROM provider_configs
		WHERE id = $1`

	cfg := &types.ProviderConfig{}
	var providerType, healthStatus, description sql.NullString
	var configJSON []byte
	var lastHealth sql.NullTime

	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&cfg.ID, &cfg.TenantID, &cfg.Name, &providerType, &cfg.BaseURL,
		&description, &configJSON, &cfg.Enabled, &healthStatus,
		&lastHealth, &cfg.CreatedAt, &cfg.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get provider_configs: %w", err)
	}
	cfg.Description = description.String

	cfg.ProviderType = types.ProviderType(providerType.String)
	cfg.HealthStatus = types.HealthStatus(healthStatus.String)
	if lastHealth.Valid {
		cfg.LastHealthAt = lastHealth.Time
	}
	if len(configJSON) > 0 {
		_ = json.Unmarshal(configJSON, &cfg.Config)
	}
	if cfg.Config == nil {
		cfg.Config = map[string]any{}
	}
	return cfg, nil
}

// List returns all provider configs (optionally filtered by tenant_id).
func (r *ProviderRepo) List(ctx context.Context, tenantID string, enabledOnly bool) ([]*types.ProviderConfig, error) {
	var query string
	var args []any
	if tenantID != "" {
		query = `
			SELECT id, tenant_id, name, provider_type, base_url, description,
			       config, enabled, health_status, last_health_check_at, created_at, updated_at
			FROM provider_configs WHERE tenant_id = $1`
		args = append(args, tenantID)
		if enabledOnly {
			query += " AND enabled = true"
		}
	} else {
		query = `
			SELECT id, tenant_id, name, provider_type, base_url, description,
			       config, enabled, health_status, last_health_check_at, created_at, updated_at
			FROM provider_configs`
		if enabledOnly {
			query += " WHERE enabled = true"
		}
	}

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list provider_configs: %w", err)
	}
	defer rows.Close()

	var configs []*types.ProviderConfig
	for rows.Next() {
		cfg := &types.ProviderConfig{}
		var providerType, healthStatus, description sql.NullString
		var configJSON []byte
		var lastHealth sql.NullTime
		err := rows.Scan(
			&cfg.ID, &cfg.TenantID, &cfg.Name, &providerType, &cfg.BaseURL,
			&description, &configJSON, &cfg.Enabled, &healthStatus,
			&lastHealth, &cfg.CreatedAt, &cfg.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scan provider_configs: %w", err)
		}
		cfg.Description = description.String
		cfg.ProviderType = types.ProviderType(providerType.String)
		cfg.HealthStatus = types.HealthStatus(healthStatus.String)
		if lastHealth.Valid {
			cfg.LastHealthAt = lastHealth.Time
		}
		if len(configJSON) > 0 {
			_ = json.Unmarshal(configJSON, &cfg.Config)
		}
		if cfg.Config == nil {
			cfg.Config = map[string]any{}
		}
		configs = append(configs, cfg)
	}
	return configs, rows.Err()
}

// Update updates an existing provider config by ID.
func (r *ProviderRepo) Update(ctx context.Context, cfg *types.ProviderConfig) error {
	configJSON, _ := json.Marshal(cfg.Config)
	if cfg.Config == nil {
		configJSON = []byte("{}")
	}

	query := `
		UPDATE provider_configs
		SET name = $2, provider_type = $3, base_url = $4, description = $5,
		    config = $6, enabled = $7, updated_at = NOW()
		WHERE id = $1
		RETURNING updated_at`

	err := r.db.QueryRowContext(ctx, query,
		cfg.ID, cfg.Name, string(cfg.ProviderType), cfg.BaseURL,
		cfg.Description, string(configJSON), cfg.Enabled,
	).Scan(&cfg.UpdatedAt)
	if err == sql.ErrNoRows {
		return fmt.Errorf("provider_configs not found: %s", cfg.ID)
	}
	if err != nil {
		return fmt.Errorf("update provider_configs: %w", err)
	}
	return nil
}

// ToggleEnabled flips the enabled flag.
func (r *ProviderRepo) ToggleEnabled(ctx context.Context, id string, enabled bool) error {
	query := `UPDATE provider_configs SET enabled = $2, updated_at = NOW() WHERE id = $1`
	res, err := r.db.ExecContext(ctx, query, id, enabled)
	if err != nil {
		return fmt.Errorf("toggle enabled: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("provider_configs not found: %s", id)
	}
	return nil
}

// Delete removes a provider config by ID.
func (r *ProviderRepo) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM provider_configs WHERE id = $1`
	res, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("delete provider_configs: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("provider_configs not found: %s", id)
	}
	return nil
}

// UpdateHealth writes the latest health status.
func (r *ProviderRepo) UpdateHealth(ctx context.Context, id string, status types.HealthStatus) error {
	query := `UPDATE provider_configs SET health_status = $2, last_health_check_at = NOW() WHERE id = $1`
	_, err := r.db.ExecContext(ctx, query, id, string(status))
	if err != nil {
		return fmt.Errorf("update health: %w", err)
	}
	return nil
}

// SetEncryptedSecret stores the encrypted credential value.
func (r *ProviderRepo) SetEncryptedSecret(ctx context.Context, providerID, credentialType, encryptedValue string) error {
	query := `
		INSERT INTO provider_credentials (provider_id, credential_type, encrypted_value, key_version)
		VALUES ($1, $2, $3, 1)
		ON CONFLICT (provider_id, credential_type) DO UPDATE SET
			encrypted_value = EXCLUDED.encrypted_value,
			key_version = EXCLUDED.key_version`
	_, err := r.db.ExecContext(ctx, query, providerID, credentialType, encryptedValue)
	if err != nil {
		return fmt.Errorf("set credential: %w", err)
	}
	return nil
}

// GetEncryptedSecret retrieves the encrypted credential value.
func (r *ProviderRepo) GetEncryptedSecret(ctx context.Context, providerID, credentialType string) (string, error) {
	query := `SELECT encrypted_value FROM provider_credentials WHERE provider_id = $1 AND credential_type = $2`
	var encrypted string
	err := r.db.QueryRowContext(ctx, query, providerID, credentialType).Scan(&encrypted)
	if err == sql.ErrNoRows {
		return "", nil // No credential set
	}
	if err != nil {
		return "", fmt.Errorf("get credential: %w", err)
	}
	return encrypted, nil
}

// GetAllCredentials returns all credential rows for a provider.
func (r *ProviderRepo) GetAllCredentials(ctx context.Context, providerID string) (map[string]string, error) {
	query := `SELECT credential_type, encrypted_value FROM provider_credentials WHERE provider_id = $1`
	rows, err := r.db.QueryContext(ctx, query, providerID)
	if err != nil {
		return nil, fmt.Errorf("list credentials: %w", err)
	}
	defer rows.Close()

	result := map[string]string{}
	for rows.Next() {
		var ctype, enc string
		if err := rows.Scan(&ctype, &enc); err != nil {
			return nil, fmt.Errorf("scan credential: %w", err)
		}
		result[ctype] = enc
	}
	return result, rows.Err()
}

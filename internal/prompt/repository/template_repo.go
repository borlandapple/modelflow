package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/prompt/types"
	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// TemplateRepo 负责 prompt_templates 与版本快照的读写。
type TemplateRepo struct {
	db *database.DB
}

// NewTemplateRepo 创建模板仓库。
func NewTemplateRepo(db *database.DB) *TemplateRepo {
	return &TemplateRepo{db: db}
}

// List 返回租户下启用中的自定义模板。
func (r *TemplateRepo) List(ctx context.Context, tenantID string) ([]types.Template, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("prompt template repository unavailable")
	}

	const query = `
		SELECT id::text, tenant_id::text, name, type, description, content,
		       variables, version, status, builtin, created_at, updated_at
		FROM prompt_templates
		WHERE tenant_id = $1 AND status = 'active'
		ORDER BY name`

	rows, err := r.db.QueryContext(ctx, query, tenantID)
	if err != nil {
		return nil, fmt.Errorf("query prompt templates: %w", err)
	}
	defer rows.Close()

	var out []types.Template
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate prompt templates: %w", err)
	}
	return out, nil
}

// Get 查询模板当前版本与全部历史版本。
func (r *TemplateRepo) Get(ctx context.Context, tenantID, id string) (*types.TemplateDetail, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("prompt template repository unavailable")
	}

	const query = `
		SELECT id::text, tenant_id::text, name, type, description, content,
		       variables, version, status, builtin, created_at, updated_at
		FROM prompt_templates
		WHERE id = $1 AND tenant_id = $2`

	t, err := scanTemplate(r.db.QueryRowContext(ctx, query, id, tenantID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperrors.New(apperrors.ErrNotFound, "prompt template not found", nil)
	}
	if err != nil {
		return nil, fmt.Errorf("query prompt template: %w", err)
	}

	const versionQuery = `
		SELECT id::text, template_id::text, version, content, variables, created_at
		FROM prompt_template_versions
		WHERE template_id = $1
		ORDER BY version`

	rows, err := r.db.QueryContext(ctx, versionQuery, id)
	if err != nil {
		return nil, fmt.Errorf("query prompt template versions: %w", err)
	}
	defer rows.Close()

	detail := &types.TemplateDetail{Template: t}
	for rows.Next() {
		var (
			v   types.TemplateVersion
			raw []byte
		)
		if err := rows.Scan(&v.ID, &v.TemplateID, &v.Version, &v.Content, &raw, &v.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan prompt template version: %w", err)
		}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &v.Variables)
		}
		detail.Versions = append(detail.Versions, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate prompt template versions: %w", err)
	}
	return detail, nil
}

// Create 创建模板并写入版本 1。
func (r *TemplateRepo) Create(ctx context.Context, tenantID string, in types.TemplateInput) (*types.Template, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("prompt template repository unavailable")
	}

	variablesJSON, err := marshalVariables(in.Variables)
	if err != nil {
		return nil, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin prompt template tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	const insertTemplate = `
		INSERT INTO prompt_templates (
			tenant_id, name, type, description, content, variables, version, status, builtin
		) VALUES ($1, $2, $3, $4, $5, $6::jsonb, 1, 'active', FALSE)
		RETURNING id::text, created_at, updated_at`

	t := &types.Template{
		TenantID:    tenantID,
		Name:        in.Name,
		Type:        in.Type,
		Description: in.Description,
		Content:     in.Content,
		Variables:   in.Variables,
		Version:     1,
		Status:      types.TemplateStatusActive,
	}
	err = tx.QueryRowContext(ctx, insertTemplate,
		tenantID, in.Name, in.Type, in.Description, in.Content, string(variablesJSON),
	).Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert prompt template: %w", err)
	}

	if err := insertTemplateVersion(ctx, tx, t.ID, t.Version, t.Content, variablesJSON); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit prompt template: %w", err)
	}
	return t, nil
}

// Update 更新模板并生成新版本。
func (r *TemplateRepo) Update(ctx context.Context, tenantID, id string, in types.TemplateInput) (*types.Template, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("prompt template repository unavailable")
	}

	variablesJSON, err := marshalVariables(in.Variables)
	if err != nil {
		return nil, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin prompt template tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var (
		currentVersion int
		builtin        bool
	)
	const lockQuery = `
		SELECT version, builtin FROM prompt_templates
		WHERE id = $1 AND tenant_id = $2
		FOR UPDATE`
	err = tx.QueryRowContext(ctx, lockQuery, id, tenantID).Scan(&currentVersion, &builtin)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperrors.New(apperrors.ErrNotFound, "prompt template not found", nil)
	}
	if err != nil {
		return nil, fmt.Errorf("lock prompt template: %w", err)
	}
	if builtin {
		return nil, apperrors.New(apperrors.ErrInvalidParam, "builtin template is read-only", nil)
	}

	newVersion := currentVersion + 1
	const updateTemplate = `
		UPDATE prompt_templates
		SET name = $3, type = $4, description = $5, content = $6,
		    variables = $7::jsonb, version = $8, updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2
		RETURNING id::text, tenant_id::text, name, type, description, content,
		          variables, version, status, builtin, created_at, updated_at`

	t, err := scanTemplate(tx.QueryRowContext(ctx, updateTemplate,
		id, tenantID, in.Name, in.Type, in.Description, in.Content, string(variablesJSON), newVersion,
	))
	if err != nil {
		return nil, fmt.Errorf("update prompt template: %w", err)
	}

	if err := insertTemplateVersion(ctx, tx, t.ID, t.Version, t.Content, variablesJSON); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit prompt template update: %w", err)
	}
	return t, nil
}

const insertVersionSQL = `
	INSERT INTO prompt_template_versions (template_id, version, content, variables)
	VALUES ($1, $2, $3, $4::jsonb)`

func insertTemplateVersion(ctx context.Context, tx *sql.Tx, templateID string, version int, content string, variablesJSON []byte) error {
	if _, err := tx.ExecContext(ctx, insertVersionSQL, templateID, version, content, string(variablesJSON)); err != nil {
		return fmt.Errorf("insert prompt template version: %w", err)
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTemplate(row rowScanner) (*types.Template, error) {
	var (
		t   types.Template
		raw []byte
	)
	if err := row.Scan(&t.ID, &t.TenantID, &t.Name, &t.Type, &t.Description, &t.Content,
		&raw, &t.Version, &t.Status, &t.Builtin, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, err
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &t.Variables)
	}
	if t.Variables == nil {
		t.Variables = []string{}
	}
	return &t, nil
}

func marshalVariables(variables []string) ([]byte, error) {
	if variables == nil {
		variables = []string{}
	}
	raw, err := json.Marshal(variables)
	if err != nil {
		return nil, fmt.Errorf("marshal template variables: %w", err)
	}
	return raw, nil
}

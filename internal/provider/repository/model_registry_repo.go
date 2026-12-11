package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/internal/prompt/adapter"
	ptypes "github.com/modelflow/modelflow/internal/provider/types"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// ModelRegistryRepo 负责 model_registry 的管理读写（P09 模型管理页）。
type ModelRegistryRepo struct {
	db *database.DB
}

func NewModelRegistryRepo(db *database.DB) *ModelRegistryRepo {
	return &ModelRegistryRepo{db: db}
}

const modelCols = `
	SELECT m.id::text, m.tenant_id::text, m.provider_id::text, p.name, p.provider_type,
	       m.external_model_id, m.display_name, m.enabled, m.context_window, m.capabilities,
	       m.model_type, m.status, m.created_at, m.updated_at, m.deleted_at,
	       pv.input_price_per_1k, pv.output_price_per_1k, pv.cached_price_per_1k
	FROM model_registry m
	JOIN provider_configs p ON p.id = m.provider_id
	LEFT JOIN LATERAL (
		SELECT input_price_per_1k, output_price_per_1k, cached_price_per_1k
		FROM model_price_versions v
		WHERE v.model_id = m.id AND v.effective_from <= NOW()
		  AND (v.effective_to IS NULL OR v.effective_to > NOW())
		ORDER BY v.version DESC LIMIT 1
	) pv ON true`

// ModelFilter 是模型列表过滤条件。Keyword 对展示名/外部 ID 做不区分大小写模糊匹配。
// Enabled 非 nil 时按启用状态过滤；Available 使用数据面口径（启用+active+chat+Provider 启用），
// 便于与 /v1/models 逐项核对。
type ModelFilter struct {
	TenantID       string
	ProviderID     string
	Keyword        string
	Enabled        *bool
	Available      bool
	IncludeDeleted bool // 管理端查看归档模型
	DeletedOnly    bool // 只看归档模型
}

// buildModelWhere 生成 List/Count 共用的 WHERE 与参数。
func buildModelWhere(f ModelFilter) (string, []any) {
	var conds []string
	var args []any
	i := 1
	// 归档模型默认从管理列表隐藏；显式 include_deleted / deleted_only 才可见
	if f.DeletedOnly {
		conds = append(conds, `m.deleted_at IS NOT NULL`)
	} else if !f.IncludeDeleted {
		conds = append(conds, `m.deleted_at IS NULL`)
	}
	if f.TenantID != "" {
		conds = append(conds, fmt.Sprintf(`m.tenant_id::text = $%d`, i))
		args = append(args, f.TenantID)
		i++
	}
	if f.ProviderID != "" {
		conds = append(conds, fmt.Sprintf(`m.provider_id::text = $%d`, i))
		args = append(args, f.ProviderID)
		i++
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		conds = append(conds, fmt.Sprintf(`(m.display_name ILIKE $%d OR m.external_model_id ILIKE $%d)`, i, i))
		args = append(args, "%"+kw+"%")
		i++
	}
	if f.Enabled != nil {
		conds = append(conds, fmt.Sprintf(`m.enabled = $%d`, i))
		args = append(args, *f.Enabled)
		i++
	}
	if f.Available {
		conds = append(conds, apiModelWhere)
	}
	if len(conds) == 0 {
		return " WHERE true", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

// Count 返回满足过滤条件的模型总数（与 List 同口径）。
func (r *ModelRegistryRepo) Count(ctx context.Context, f ModelFilter) (int64, error) {
	where, args := buildModelWhere(f)
	var n int64
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM model_registry m JOIN provider_configs p ON p.id = m.provider_id`+where,
		args...).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count model_registry: %w", err)
	}
	return n, nil
}

func scanModel(scan func(dest ...any) error) (*ptypes.AdminModel, error) {
	var (
		m         ptypes.AdminModel
		capsRaw   []byte
		inP, outP, cachedP sql.NullFloat64
		deletedAt sql.NullTime
	)
	err := scan(&m.ID, &m.TenantID, &m.ProviderID, &m.ProviderName, &m.ProviderType,
		&m.ExternalModelID, &m.DisplayName, &m.Enabled, &m.ContextWindow, &capsRaw,
		&m.ModelType, &m.Status, &m.CreatedAt, &m.UpdatedAt, &deletedAt, &inP, &outP, &cachedP)
	if err != nil {
		return nil, err
	}
	if deletedAt.Valid {
		t := deletedAt.Time
		m.DeletedAt = &t
	}
	m.Capabilities = parseCaps(capsRaw)
	if inP.Valid {
		v := inP.Float64
		m.InputPricePer1K = &v
	}
	if outP.Valid {
		v := outP.Float64
		m.OutputPricePer1K = &v
	}
	if cachedP.Valid {
		v := cachedP.Float64
		m.CachedPricePer1K = &v
	}
	return &m, nil
}

func parseCaps(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	var arr []any
	if json.Unmarshal(raw, &arr) != nil {
		return nil
	}
	var caps []string
	for _, v := range arr {
		if s, ok := v.(string); ok {
			caps = append(caps, s)
		}
	}
	return caps
}

// List 返回模型列表。limit<=0 表示不分页（保持旧行为）。
func (r *ModelRegistryRepo) List(ctx context.Context, f ModelFilter, limit, offset int) ([]*ptypes.AdminModel, error) {
	where, args := buildModelWhere(f)
	query := modelCols + where
	query += ` ORDER BY p.name, m.display_name`
	if limit > 0 {
		if limit > 500 {
			limit = 500
		}
		if offset < 0 {
			offset = 0
		}
		query += fmt.Sprintf(` LIMIT %d OFFSET %d`, limit, offset)
	}

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list model_registry: %w", err)
	}
	defer rows.Close()

	var out []*ptypes.AdminModel
	for rows.Next() {
		m, err := scanModel(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("scan model: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Get 返回单模型；不存在时 (nil, nil)。
func (r *ModelRegistryRepo) Get(ctx context.Context, id string) (*ptypes.AdminModel, error) {
	row := r.db.QueryRowContext(ctx, modelCols+` WHERE m.id::text = $1`, id)
	m, err := scanModel(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get model: %w", err)
	}
	return m, nil
}

// apiModelWhere 是数据面（/v1/models）对「真实可用模型」的口径：
// 模型启用、状态 active、chat 类型、所属 Provider 启用。
const apiModelWhere = `m.enabled = true AND m.status = 'active' AND m.model_type = 'chat' AND p.enabled = true AND m.deleted_at IS NULL`

// ListEnabled 返回当前租户在数据面可用的模型（P0-5）。
// tenantID 为空时不过滤租户，仅供内部调用；HTTP 层必须传入认证主体的租户。
func (r *ModelRegistryRepo) ListEnabled(ctx context.Context, tenantID string) ([]*ptypes.AdminModel, error) {
	query := modelCols + ` WHERE ` + apiModelWhere
	var args []any
	if tenantID != "" {
		query += ` AND m.tenant_id::text = $1`
		args = append(args, tenantID)
	}
	query += ` ORDER BY m.external_model_id`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list enabled models: %w", err)
	}
	defer rows.Close()

	var out []*ptypes.AdminModel
	for rows.Next() {
		m, err := scanModel(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("scan enabled model: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetEnabled 按注册表 UUID 或外部模型 ID 查找数据面可用模型（P0-5）。
// tenantID 非空时限定租户，避免跨租户暴露模型详情；不存在时返回 (nil, nil)。
func (r *ModelRegistryRepo) GetEnabled(ctx context.Context, tenantID, modelID string) (*ptypes.AdminModel, error) {
	query := modelCols + ` WHERE ` + apiModelWhere + ` AND (m.id::text = $1 OR m.external_model_id = $1)`
	args := []any{modelID}
	if tenantID != "" {
		query += ` AND m.tenant_id::text = $2`
		args = append(args, tenantID)
	}
	query += ` ORDER BY (m.external_model_id = $1) DESC LIMIT 1`

	m, err := scanModel(r.db.QueryRowContext(ctx, query, args...).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get enabled model: %w", err)
	}
	return m, nil
}

// LookupCapabilities 实现 adapter.CapabilityLookup：从注册表读取能力标签与上下文窗口。
// 仅返回数据面可用模型（启用+active+chat+Provider 启用），并按 tenantID 隔离。
// providerType 非空时要求与注册表记录一致，避免同名外部模型跨 Provider 误匹配。
func (r *ModelRegistryRepo) LookupCapabilities(ctx context.Context, tenantID, providerType, modelID string) (*adapter.CapabilityInfo, error) {
	m, err := r.GetEnabled(ctx, tenantID, modelID)
	if err != nil || m == nil {
		return nil, err
	}
	if providerType != "" && !strings.EqualFold(providerType, m.ProviderType) {
		return nil, nil
	}
	return &adapter.CapabilityInfo{
		TenantID:      m.TenantID,
		ProviderType:  m.ProviderType,
		ModelID:       m.ExternalModelID,
		Tags:          m.Capabilities,
		ContextWindow: int64(m.ContextWindow),
		Metadata: adapter.CapabilityMetadata{
			Source:     "model_registry:" + m.ID,
			Confidence: "high",
			Version:    "registry-v2",
		},
	}, nil
}

// CreateInput 是创建模型的入参。
type CreateInput struct {
	TenantID        string
	ProviderID      string
	ExternalModelID string
	DisplayName     string
	ContextWindow   int
	Capabilities    []string
	ModelType       string // chat|embedding|image，默认 chat
	Enabled         bool
}

// Create 插入模型；(provider_id, external_model_id) 已存在时返回 (nil, false, nil)。
// 本地 ollama 的 chat 模型创建时在同一事务内写入 version=1 的 0 价——本地推理免费，
// 显式 0 价才能让路由成本维度区分"本地免费 / 云端收费"（无价会记中性满分）。
// 该逻辑同时覆盖手动新建与 /models/sync 同步两条创建路径（两者都走本方法）。
func (r *ModelRegistryRepo) Create(ctx context.Context, in *CreateInput) (*ptypes.AdminModel, bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, fmt.Errorf("begin create model: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var exists bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM model_registry WHERE provider_id = $1::uuid AND external_model_id = $2 AND deleted_at IS NULL)`,
		in.ProviderID, in.ExternalModelID).Scan(&exists); err != nil {
		return nil, false, fmt.Errorf("check model existence: %w", err)
	}
	if exists {
		return nil, false, nil
	}

	modelType := in.ModelType
	if modelType == "" {
		modelType = "chat"
	}
	caps, _ := json.Marshal(in.Capabilities)
	if len(in.Capabilities) == 0 {
		caps = []byte("[]")
	}
	ctxWin := in.ContextWindow
	if ctxWin <= 0 {
		ctxWin = 4096
	}
	id := idgen.New()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO model_registry
			(id, tenant_id, provider_id, external_model_id, display_name, context_window, capabilities, model_type, enabled)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7::jsonb, $8, $9)`,
		id, in.TenantID, in.ProviderID, in.ExternalModelID, in.DisplayName,
		ctxWin, string(caps), modelType, in.Enabled); err != nil {
		return nil, false, fmt.Errorf("insert model_registry: %w", err)
	}

	// 本地模型成本初始化为 0：仅 ollama + chat，且当前无价格记录时写入。
	if modelType == "chat" {
		var isLocal bool
		if err := tx.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM provider_configs WHERE id = $1::uuid AND provider_type = 'ollama')`,
			in.ProviderID).Scan(&isLocal); err != nil {
			return nil, false, fmt.Errorf("check provider type: %w", err)
		}
		if isLocal {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO model_price_versions (model_id, version, input_price_per_1k, output_price_per_1k)
				SELECT $1::uuid, 1, 0, 0
				WHERE NOT EXISTS (SELECT 1 FROM model_price_versions WHERE model_id = $1::uuid)`, id); err != nil {
				return nil, false, fmt.Errorf("init local model zero price: %w", err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, false, fmt.Errorf("commit create model: %w", err)
	}
	m, err := r.Get(ctx, id)
	return m, true, err
}

// UpdateInput 是更新入参；nil 字段保持原值。
type UpdateInput struct {
	DisplayName   *string
	ContextWindow *int
	Capabilities  *[]string
	Status        *string
	Enabled       *bool
}

// Update 更新模型字段；不存在时返回 (nil, false, nil)。
// 归档模型（deleted_at 非空）禁止重新启用：历史引用保留的模型必须走 Restore 显式恢复（F0-4）。
func (r *ModelRegistryRepo) Update(ctx context.Context, id string, in *UpdateInput) (*ptypes.AdminModel, bool, error) {
	if (in.Enabled != nil && *in.Enabled) || (in.Status != nil && *in.Status == "active") {
		var archived bool
		if err := r.db.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM model_registry WHERE id = $1::uuid AND deleted_at IS NOT NULL)`, id,
		).Scan(&archived); err != nil {
			return nil, false, fmt.Errorf("check archived model: %w", err)
		}
		if archived {
			return nil, false, fmt.Errorf("model is archived; use restore to reactivate")
		}
	}

	var sets []string
	var args []any
	i := 1
	add := func(col string, v any) {
		sets = append(sets, fmt.Sprintf("%s = $%d", col, i))
		args = append(args, v)
		i++
	}
	if in.DisplayName != nil {
		add("display_name", *in.DisplayName)
	}
	if in.ContextWindow != nil {
		add("context_window", *in.ContextWindow)
	}
	if in.Capabilities != nil {
		caps, _ := json.Marshal(*in.Capabilities)
		add("capabilities", string(caps))
	}
	if in.Status != nil {
		add("status", *in.Status)
	}
	if in.Enabled != nil {
		add("enabled", *in.Enabled)
	}
	if len(sets) == 0 {
		m, err := r.Get(ctx, id)
		return m, m != nil, err
	}
	sets = append(sets, "updated_at = NOW()")

	query := `UPDATE model_registry SET ` + joinComma(sets) + ` WHERE id = $` + fmt.Sprint(i) + `::uuid`
	args = append(args, id)
	res, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, false, fmt.Errorf("update model_registry: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, false, nil
	}
	m, err := r.Get(ctx, id)
	return m, true, err
}

// DeleteOutcome 描述删除结果：无历史引用时硬删除，有引用时归档（软删除）。
type DeleteOutcome struct {
	Found    bool
	Archived bool // true = 已归档（历史引用保留，数据面不可见）
}

// Delete 删除模型。
// model_registry 被 router_decisions / call_records / usage_ledger / quality_results
// 等历史表以 RESTRICT 外键引用；直接硬删会破坏成本与审计链路。这里在事务中判定：
// 无引用 → 硬删除；有引用 → 归档（enabled=false、status=disabled、deleted_at=NOW()）。
func (r *ModelRegistryRepo) Delete(ctx context.Context, id string) (DeleteOutcome, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return DeleteOutcome{}, fmt.Errorf("begin delete model: %w", err)
	}
	defer tx.Rollback()

	var archived bool
	err = tx.QueryRowContext(ctx,
		`SELECT deleted_at IS NOT NULL FROM model_registry WHERE id = $1::uuid FOR UPDATE`, id).Scan(&archived)
	if errors.Is(err, sql.ErrNoRows) {
		return DeleteOutcome{}, nil
	}
	if err != nil {
		return DeleteOutcome{}, fmt.Errorf("lookup model for delete: %w", err)
	}
	if archived {
		if err := tx.Commit(); err != nil {
			return DeleteOutcome{}, fmt.Errorf("commit delete model: %w", err)
		}
		return DeleteOutcome{Found: true, Archived: true}, nil
	}

	var referenced bool
	err = tx.QueryRowContext(ctx, `SELECT
	       EXISTS(SELECT 1 FROM router_decisions WHERE selected_model_id = $1::uuid)
	    OR EXISTS(SELECT 1 FROM call_records WHERE model_id = $1::uuid)
	    OR EXISTS(SELECT 1 FROM usage_ledger WHERE model_id = $1::uuid)
	    OR EXISTS(SELECT 1 FROM quality_results WHERE model_id = $1::uuid)`, id).Scan(&referenced)
	if err != nil {
		return DeleteOutcome{}, fmt.Errorf("check model references: %w", err)
	}

	if referenced {
		_, err = tx.ExecContext(ctx, `UPDATE model_registry
			SET enabled = false, status = 'disabled', deleted_at = NOW(), updated_at = NOW()
			WHERE id = $1::uuid`, id)
	} else {
		_, err = tx.ExecContext(ctx, `DELETE FROM model_registry WHERE id = $1::uuid`, id)
	}
	if err != nil {
		return DeleteOutcome{}, fmt.Errorf("delete model_registry: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return DeleteOutcome{}, fmt.Errorf("commit delete model: %w", err)
	}
	return DeleteOutcome{Found: true, Archived: referenced}, nil
}

// Restore 恢复归档模型（清空 deleted_at 并重新启用），历史引用原样保留。
func (r *ModelRegistryRepo) Restore(ctx context.Context, id string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `UPDATE model_registry
		SET deleted_at = NULL, enabled = true, status = 'active', updated_at = NOW()
		WHERE id = $1::uuid AND deleted_at IS NOT NULL`, id)
	if err != nil {
		return false, fmt.Errorf("restore model_registry: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// BatchDeleteResult 汇报批量删除结果：Deleted 为硬删除数，Archived 为因历史引用而归档数。
type BatchDeleteResult struct {
	Deleted  int                  `json:"deleted"`
	Archived int                  `json:"archived"`
	Failed   []BatchDeleteFailure `json:"failed"`
}

type BatchDeleteFailure struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// DeleteBatch 批量删除模型：无引用的硬删，有引用的归档，逐条独立处理。
func (r *ModelRegistryRepo) DeleteBatch(ctx context.Context, ids []string) (*BatchDeleteResult, error) {
	res := &BatchDeleteResult{Failed: []BatchDeleteFailure{}}
	for _, id := range ids {
		outcome, err := r.Delete(ctx, id)
		if err != nil {
			res.Failed = append(res.Failed, BatchDeleteFailure{ID: id, Reason: err.Error()})
			continue
		}
		if !outcome.Found {
			res.Failed = append(res.Failed, BatchDeleteFailure{ID: id, Reason: "not found"})
			continue
		}
		if outcome.Archived {
			res.Archived++
		} else {
			res.Deleted++
		}
	}
	return res, nil
}

// ExistsForProvider 报告 (provider, external_model) 是否已注册（sync 用）。
func (r *ModelRegistryRepo) ExistsForProvider(ctx context.Context, providerID, externalModelID string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM model_registry WHERE provider_id = $1::uuid AND external_model_id = $2 AND deleted_at IS NULL)`,
		providerID, externalModelID).Scan(&exists)
	return exists, err
}

func joinComma(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ", "
		}
		out += p
	}
	return out
}

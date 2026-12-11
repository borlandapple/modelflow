// Package repository 提供审计日志的 PostgreSQL 只追加访问。
package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"time"

	"github.com/modelflow/modelflow/internal/audit/types"
	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// Repo 是 audit_logs 的访问层。只提供 Insert / 查询 / 校验，无 Update/Delete。
type Repo struct {
	db *database.DB
}

func NewRepo(db *database.DB) *Repo { return &Repo{db: db} }

// Insert 写入一条审计记录并计算自校验哈希。
// 失败由调用方决定如何处理（审计写入在请求链路中为 best-effort）。
func (r *Repo) Insert(ctx context.Context, e *types.Event) error {
	if e.ID == "" {
		e.ID = idgen.New()
	}
	now := time.Now().UTC()
	e.OccurredAt = now.Format(time.RFC3339Nano)
	// 在仓库层同样归一化 IP：直接调用 repo 的测试/后台任务也必须满足 INET 列约束。
	e.SourceIP = NormalizeIP(e.SourceIP)
	e.EventHash = sha256Sum(e.HashPayload())

	_, err := r.db.ExecContext(ctx, `
		INSERT INTO audit_logs (
			id, tenant_id, actor_user_id, actor_api_key_id, actor_type, actor_email,
			event_code, category, severity, action, resource_type, resource_id,
			request_id, trace_id, source_ip, user_agent, result, status_code,
			reason_code, description, before_data, after_data, metadata,
			event_hash, previous_hash, occurred_at
		) VALUES (
			$1,  NULLIF($2,  '')::uuid, NULLIF($3,  '')::uuid, NULLIF($4,  '')::uuid, $5,  NULLIF($6,  ''),
			$7,  $8,  $9,  $10, $11, NULLIF($12, ''),
			NULLIF($13, ''), NULLIF($14, ''), NULLIF($15, '')::inet, NULLIF($16, ''), $17, $18,
			NULLIF($19, ''), NULLIF($20, ''), $21::jsonb, $22::jsonb, $23::jsonb,
			$24, $25, $26
		)`,
		e.ID, nullOr(e.TenantID), nullOr(e.ActorUserID), nullOr(e.ActorAPIKeyID), e.ActorType, nullOr(e.ActorEmail),
		e.EventCode, e.Category, e.Severity, e.Action, e.ResourceType, nullOr(e.ResourceID),
		nullOr(e.RequestID), nullOr(e.TraceID), nullOr(e.SourceIP), nullOr(e.UserAgent), e.Result, e.StatusCode,
		nullOr(e.ReasonCode), nullOr(e.Description),
		jsonbOrNil(e.BeforeData), jsonbOrNil(e.AfterData), jsonbOrNil(e.Metadata),
		e.EventHash, e.PreviousHash, now,
	)
	if err != nil {
		return fmt.Errorf("insert audit log: %w", err)
	}
	e.CreatedAt = e.OccurredAt
	return nil
}

// Query 是审计日志的筛选条件。TenantID 为空表示不按租户过滤（仅平台级调用）。
type Query struct {
	TenantID   string
	EventCode  string
	Category   string
	Severity   string
	Result     string
	ActorID    string
	RequestID  string
	TraceID    string
	ResourceID string
	Search     string
	From       *time.Time
	To         *time.Time
	Limit      int
	Offset     int
	// Export 标记 CSV 导出场景：允许放宽到导出上限（2000），
	// 普通查询 API 仍受 200 上限保护，避免单请求拖垮数据库。
	Export bool
}

const (
	maxListLimit = 200
	// MaxExportLimit 是 CSV 导出的最大行数（导出场景专用上限）。
	MaxExportLimit = 2000
	defaultLimit   = 50
)

// normalizeLimit 把查询上限钳制到场景允许范围：普通查询 <=200，导出 <=2000。
// 异常值（<=0 或越界）回退到默认 50，避免单请求拖垮数据库。
func normalizeLimit(requested int, export bool) int {
	maxLimit := maxListLimit
	if export {
		maxLimit = MaxExportLimit
	}
	if requested <= 0 || requested > maxLimit {
		return defaultLimit
	}
	return requested
}

func (q Query) args() []any {
	return []any{
		nullOr(q.TenantID), nullOr(q.EventCode), nullOr(q.Category),
		nullOr(q.Severity), nullOr(q.Result), nullOr(q.ActorID),
		nullOr(q.RequestID), nullOr(q.TraceID), nullOr(q.ResourceID),
		nullOr(q.Search), q.From, q.To,
	}
}

const listSelect = `
	SELECT id::text, COALESCE(tenant_id::text, ''), COALESCE(actor_user_id::text, ''),
	       COALESCE(actor_api_key_id::text, ''), actor_type, COALESCE(actor_email, ''),
	       event_code, category, severity, action, resource_type, COALESCE(resource_id, ''),
	       COALESCE(request_id, ''), COALESCE(trace_id, ''), COALESCE(host(source_ip), ''),
	       COALESCE(user_agent, ''), result, status_code, COALESCE(reason_code, ''),
	       COALESCE(description, ''), before_data, after_data, metadata,
	       event_hash, previous_hash,
	       to_char(occurred_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
	       to_char(created_at  AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
	FROM audit_logs
	-- tenant_id IS NULL 为系统级事件（认证失败/权限拒绝），对租户管理员可见。
	WHERE ($1::uuid  IS NULL OR tenant_id = $1 OR tenant_id IS NULL)
	  AND ($2::text  IS NULL OR event_code      = $2)
	  AND ($3::text  IS NULL OR category        = $3)
	  AND ($4::text  IS NULL OR severity        = $4)
	  AND ($5::text  IS NULL OR result          = $5)
	  AND ($6::uuid  IS NULL OR actor_user_id   = $6)
	  AND ($7::text  IS NULL OR request_id      = $7)
	  AND ($8::text  IS NULL OR trace_id        = $8)
	  AND ($9::text  IS NULL OR resource_id     = $9)
	  AND ($10::text IS NULL OR event_code ILIKE '%' || $10 || '%'
	                          OR description ILIKE '%' || $10 || '%')
	  AND ($11::timestamptz IS NULL OR occurred_at >= $11)
	  AND ($12::timestamptz IS NULL OR occurred_at <= $12)`

// List 按发生时间倒序分页返回审计记录。
func (r *Repo) List(ctx context.Context, q Query) ([]*types.Event, error) {
	limit := normalizeLimit(q.Limit, q.Export)
	args := append(q.args(), limit, q.Offset)
	rows, err := r.db.QueryContext(ctx, listSelect+`
		ORDER BY occurred_at DESC, created_at DESC
		LIMIT $13 OFFSET $14`, args...)
	if err != nil {
		return nil, fmt.Errorf("list audit logs: %w", err)
	}
	defer rows.Close()

	out := make([]*types.Event, 0, limit)
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Count 返回满足条件的记录数。
func (r *Repo) Count(ctx context.Context, q Query) (int64, error) {
	var n int64
	err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit_logs
		WHERE ($1::uuid  IS NULL OR tenant_id = $1 OR tenant_id IS NULL)
		  AND ($2::text  IS NULL OR event_code      = $2)
		  AND ($3::text  IS NULL OR category        = $3)
		  AND ($4::text  IS NULL OR severity        = $4)
		  AND ($5::text  IS NULL OR result          = $5)
		  AND ($6::uuid  IS NULL OR actor_user_id   = $6)
		  AND ($7::text  IS NULL OR request_id      = $7)
		  AND ($8::text  IS NULL OR trace_id        = $8)
		  AND ($9::text  IS NULL OR resource_id     = $9)
		  AND ($10::text IS NULL OR event_code ILIKE '%' || $10 || '%'
		                          OR description ILIKE '%' || $10 || '%')
		  AND ($11::timestamptz IS NULL OR occurred_at >= $11)
		  AND ($12::timestamptz IS NULL OR occurred_at <= $12)`, q.args()...).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count audit logs: %w", err)
	}
	return n, nil
}

// GetByID 按 ID 查询单条记录。
func (r *Repo) GetByID(ctx context.Context, id string) (*types.Event, error) {
	q := `
		SELECT id::text, COALESCE(tenant_id::text, ''), COALESCE(actor_user_id::text, ''),
		       COALESCE(actor_api_key_id::text, ''), actor_type, COALESCE(actor_email, ''),
		       event_code, category, severity, action, resource_type, COALESCE(resource_id, ''),
		       COALESCE(request_id, ''), COALESCE(trace_id, ''), COALESCE(host(source_ip), ''),
		       COALESCE(user_agent, ''), result, status_code, COALESCE(reason_code, ''),
		       COALESCE(description, ''), before_data, after_data, metadata,
		       event_hash, previous_hash,
		       to_char(occurred_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
		       to_char(created_at  AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM audit_logs WHERE id::text = $1`
	e, err := scanEvent(r.db.QueryRowContext(ctx, q, id))
	if err != nil {
		return nil, fmt.Errorf("get audit log %s: %w", id, err)
	}
	return e, nil
}

// Verify 校验单条记录的 event_hash 是否与载荷匹配（检测单条篡改）。
func (r *Repo) Verify(ctx context.Context, id string) (bool, error) {
	e, err := r.GetByID(ctx, id)
	if err != nil {
		return false, err
	}
	return len(e.EventHash) > 0 && hex.EncodeToString(e.EventHash) == hex.EncodeToString(sha256Sum(e.HashPayload())), nil
}

// Stats 返回按事件码聚合的统计（近 24 小时）。
func (r *Repo) Stats(ctx context.Context, tenantID string) (map[string]int64, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT event_code, COUNT(*) FROM audit_logs
		WHERE occurred_at >= NOW() - INTERVAL '24 hours'
		  AND ($1::uuid IS NULL OR tenant_id = $1)
		GROUP BY event_code ORDER BY COUNT(*) DESC`, nullOr(tenantID))
	if err != nil {
		return nil, fmt.Errorf("audit stats: %w", err)
	}
	defer rows.Close()
	out := make(map[string]int64)
	for rows.Next() {
		var code string
		var n int64
		if err := rows.Scan(&code, &n); err != nil {
			return nil, err
		}
		out[code] = n
	}
	return out, rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanEvent(row scanner) (*types.Event, error) {
	e := &types.Event{}
	var before, after, meta, hash, prev []byte
	var status int
	var occurred, created string
	err := row.Scan(
		&e.ID, &e.TenantID, &e.ActorUserID, &e.ActorAPIKeyID, &e.ActorType, &e.ActorEmail,
		&e.EventCode, &e.Category, &e.Severity, &e.Action, &e.ResourceType, &e.ResourceID,
		&e.RequestID, &e.TraceID, &e.SourceIP, &e.UserAgent, &e.Result, &status,
		&e.ReasonCode, &e.Description, &before, &after, &meta, &hash, &prev,
		&occurred, &created,
	)
	if err != nil {
		return nil, fmt.Errorf("scan audit log: %w", err)
	}
	e.StatusCode = status
	e.BeforeData, e.AfterData, e.Metadata = before, after, meta
	e.EventHash, e.PreviousHash = hash, prev
	e.OccurredAt, e.CreatedAt = occurred, created
	return e, nil
}

func sha256Sum(b []byte) []byte {
	s := sha256.Sum256(b)
	return s[:]
}

// nullOr 把空串转为 nil（让 SQL 的 NULLIF/CCOALESCE 分支生效）。
func nullOr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func jsonbOrNil(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}

// NormalizeIP 去掉 RemoteAddr 中的端口，供 INET 列使用。
func NormalizeIP(remote string) string {
	if host, _, err := net.SplitHostPort(remote); err == nil {
		return host
	}
	return remote
}

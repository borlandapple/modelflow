package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/modelflow/modelflow/internal/database"
	rtypes "github.com/modelflow/modelflow/internal/router/types"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// FeedbackRepo 读写路由决策的人工纠正信号（M1）。
type FeedbackRepo struct {
	db *database.DB
}

func NewFeedbackRepo(db *database.DB) *FeedbackRepo {
	return &FeedbackRepo{db: db}
}

// validCorrectionTypes 与 0047 的 CHECK 约束保持一致。
var validCorrectionTypes = map[string]bool{
	"model_switch": true, "request_retry": true,
	"prompt_change": true, "manual_review": true,
}

// IsValidCorrectionType 供 handler 做入参校验（返回 400 而非 DB 500）。
func IsValidCorrectionType(v string) bool { return validCorrectionTypes[v] }

// Insert 写入一条纠正信号；tenant_id 为空时从父决策推导。
func (r *FeedbackRepo) Insert(ctx context.Context, f *rtypes.DecisionFeedback) (string, error) {
	if f.DecisionID == "" || !validCorrectionTypes[f.CorrectionType] {
		return "", fmt.Errorf("invalid decision_id or correction_type")
	}
	if f.ID == "" {
		f.ID = idgen.New()
	}
	if f.Source == "" {
		f.Source = "user"
	}
	const query = `
		INSERT INTO route_decision_feedback (
			id, decision_id, tenant_id, correction_type, original_model_id,
			corrected_model_id, complexity, source, note, created_at
		) VALUES (
			$1::uuid, $2::uuid,
			COALESCE(NULLIF($3, '')::uuid, (SELECT tenant_id FROM router_decisions WHERE id = $2::uuid)),
			$4, NULLIF($5, '')::uuid, NULLIF($6, '')::uuid,
			NULLIF($7, ''), $8, NULLIF($9, ''), COALESCE($10, now())
		)`
	_, err := r.db.ExecContext(ctx, query,
		f.ID, f.DecisionID, f.TenantID, f.CorrectionType, f.OriginalModelID,
		f.CorrectedModelID, f.Complexity, f.Source, f.Note, f.CreatedAt,
	)
	if err != nil {
		return "", fmt.Errorf("insert route decision feedback: %w", err)
	}
	return f.ID, nil
}

// CorrectionRates 按复杂度分桶统计纠正率。
// 只有 model_switch / request_retry 计入误判；prompt_change / manual_review 仅作标注。
// tenantID 非空时强制按租户过滤；from/to 用于限定决策时间窗。
func (r *FeedbackRepo) CorrectionRates(ctx context.Context, tenantID string, from, to *time.Time) ([]rtypes.CorrectionRateRow, error) {
	var conds []string
	var args []any
	i := 1
	if tenantID != "" {
		conds = append(conds, fmt.Sprintf("d.tenant_id = $%d::uuid", i))
		args = append(args, tenantID)
		i++
	}
	if from != nil {
		conds = append(conds, fmt.Sprintf("d.decided_at >= $%d", i))
		args = append(args, *from)
		i++
	}
	if to != nil {
		conds = append(conds, fmt.Sprintf("d.decided_at <= $%d", i))
		args = append(args, *to)
		i++
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	query := `
		SELECT d.complexity_level,
		       COUNT(DISTINCT d.id) AS decisions,
		       COUNT(DISTINCT f.id) AS corrections
		FROM router_decisions d
		LEFT JOIN route_decision_feedback f
		       ON f.decision_id = d.id
		      AND f.correction_type IN ('model_switch', 'request_retry')
		` + where + `
		GROUP BY d.complexity_level
		ORDER BY decisions DESC`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query correction rates: %w", err)
	}
	defer rows.Close()

	var out []rtypes.CorrectionRateRow
	for rows.Next() {
		var row rtypes.CorrectionRateRow
		if err := rows.Scan(&row.Complexity, &row.Decisions, &row.Corrections); err != nil {
			return nil, fmt.Errorf("scan correction rate: %w", err)
		}
		if row.Decisions > 0 {
			row.Rate = float64(row.Corrections) / float64(row.Decisions)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

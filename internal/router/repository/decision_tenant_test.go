package repository

import (
	"strings"
	"testing"
	"time"
)

// TestDecisionWhereTenantIsolation 回归：决策日志含 prompt_summary，
// 此前 List/Count 无租户过滤，管理端可跨租户读取。验证 TenantID 被注入 WHERE。
func TestDecisionWhereTenantIsolation(t *testing.T) {
	const tenant = "00000000-0000-0000-0000-000000000001"

	where, args := decisionWhere(DecisionFilter{TenantID: tenant})
	if !strings.Contains(where, "tenant_id = $") {
		t.Errorf("tenant filter missing in WHERE: %s", where)
	}
	if len(args) != 1 || args[0] != tenant {
		t.Errorf("tenant arg missing: %v", args)
	}

	// 组合其他条件时租户仍在，且参数顺序对齐。
	from := time.Now().Add(-time.Hour)
	where, args = decisionWhere(DecisionFilter{
		TenantID: tenant, ModelID: "00000000-0000-0000-0000-000000000002", From: &from,
	})
	if !strings.Contains(where, "tenant_id = $1") || !strings.Contains(where, "selected_model_id = $2") {
		t.Errorf("unexpected WHERE: %s", where)
	}
	if len(args) != 3 || args[0] != tenant {
		t.Errorf("unexpected args: %v", args)
	}

	// 空租户不注入（平台级调用）。
	where, args = decisionWhere(DecisionFilter{})
	if strings.Contains(where, "tenant_id") || len(args) != 0 {
		t.Errorf("empty tenant should not filter: %s args=%v", where, args)
	}
}

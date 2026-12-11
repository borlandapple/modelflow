package repository

import (
	"strings"
	"testing"
	"time"
)

// M1：request_id 必须双形态匹配（request_record_id::text 或业务 request_id 子查询），
// 否则前端按业务请求 ID 追溯决策时永远查不到。
func TestDecisionWhereRequestIDAndComplexity(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	where, args := decisionWhere(DecisionFilter{
		TenantID:   "tenant-1",
		RequestID:  "req-business-1",
		Complexity: "medium",
		From:       &from,
	})
	for _, frag := range []string{
		"tenant_id = $1::uuid",
		"request_record_id::text = $2",
		"SELECT id FROM request_records WHERE request_id = $3",
		"complexity_level = $4",
		"decided_at >= $5",
	} {
		if !strings.Contains(where, frag) {
			t.Errorf("WHERE missing %q: %s", frag, where)
		}
	}
	if len(args) != 5 {
		t.Fatalf("args = %d, want 5: %v", len(args), args)
	}
	if args[1] != "req-business-1" || args[2] != "req-business-1" {
		t.Fatalf("request_id bound twice expected, got %v / %v", args[1], args[2])
	}
}

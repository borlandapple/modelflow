package repository_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/modelflow/modelflow/internal/audit/repository"
	"github.com/modelflow/modelflow/internal/audit/types"
	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/pkg/idgen"
)

func openTestDB(t *testing.T) *database.DB {
	t.Helper()
	db, err := database.New(database.Config{
		Host: "localhost", Port: 5432, Name: "modelflow",
		User: "modelflow", Password: "modelflow", SSLMode: "disable",
		MaxOpen: 5, MaxIdle: 1,
	})
	if err != nil {
		t.Skipf("postgres unavailable, skipping integration test: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func cleanupEvents(t *testing.T, db *database.DB, code string) {
	t.Helper()
	ctx := context.Background()
	// 审计表有 append-only 触发器，测试清理需临时禁用（仅限测试环境）。
	_, _ = db.ExecContext(ctx, `ALTER TABLE audit_logs DISABLE TRIGGER trg_audit_logs_append_only`)
	_, _ = db.ExecContext(ctx, `DELETE FROM audit_logs WHERE event_code = $1`, code)
	_, _ = db.ExecContext(ctx, `ALTER TABLE audit_logs ENABLE TRIGGER trg_audit_logs_append_only`)
}

func TestAuditInsertListVerifyAndAppendOnly(t *testing.T) {
	db := openTestDB(t)
	repo := repository.NewRepo(db)
	ctx := context.Background()
	code := "TEST_AUDIT_" + idgen.NewShort()
	t.Cleanup(func() { cleanupEvents(t, db, code) })

	before := json.RawMessage(`{"password":"do-not-leak"}`)
	e := &types.Event{
		TenantID: "00000000-0000-0000-0000-000000000001",
		ActorUserID: "00000000-0000-0000-0000-000000000002",
		ActorType: types.ActorUser, EventCode: code, Category: types.CategoryAuth,
		Severity: types.SeverityHigh, Action: "CREATE", ResourceType: "user",
		ResourceID: "00000000-0000-0000-0000-000000000003",
		RequestID: "req-test-123", SourceIP: "192.168.1.1:4567",
		Result: types.ResultSuccess, StatusCode: 200,
		Description: "integration test event", BeforeData: before,
	}
	if err := repo.Insert(ctx, e); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if e.ID == "" || len(e.EventHash) != 32 {
		t.Fatalf("id/hash missing: %+v", e)
	}

	got, err := repo.GetByID(ctx, e.ID)
	if err != nil {
		t.Fatalf("get by id: %v", err)
	}
	if got.EventCode != code || got.SourceIP != "192.168.1.1" {
		t.Errorf("unexpected row: %+v", got)
	}
	// JSONB 会规范化空白与键序，按语义比较。
	var wantJSON, gotJSON map[string]any
	_ = json.Unmarshal(before, &wantJSON)
	_ = json.Unmarshal(got.BeforeData, &gotJSON)
	if !reflect.DeepEqual(wantJSON, gotJSON) {
		t.Errorf("before_data mismatch: %s vs %s", got.BeforeData, before)
	}

	valid, err := repo.Verify(ctx, e.ID)
	if err != nil || !valid {
		t.Errorf("integrity verify failed: valid=%v err=%v", valid, err)
	}

	list, err := repo.List(ctx, repository.Query{EventCode: code, Limit: 10})
	if err != nil || len(list) != 1 {
		t.Fatalf("list: n=%d err=%v", len(list), err)
	}
	count, err := repo.Count(ctx, repository.Query{EventCode: code})
	if err != nil || count != 1 {
		t.Fatalf("count: n=%d err=%v", count, err)
	}

	// append-only：UPDATE / DELETE 必须被数据库拒绝。
	if _, err := db.ExecContext(ctx, `UPDATE audit_logs SET description='tampered' WHERE id=$1`, e.ID); err == nil {
		t.Error("UPDATE should be rejected by append-only trigger")
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM audit_logs WHERE id=$1`, e.ID); err == nil {
		t.Error("DELETE should be rejected by append-only trigger")
	}

	// 模拟绕过触发器的篡改：修改参与哈希的字段后，完整性校验必须失败。
	_, _ = db.ExecContext(ctx, `ALTER TABLE audit_logs DISABLE TRIGGER trg_audit_logs_append_only`)
	_, _ = db.ExecContext(ctx, `UPDATE audit_logs SET description='tampered' WHERE id=$1`, e.ID)
	_, _ = db.ExecContext(ctx, `ALTER TABLE audit_logs ENABLE TRIGGER trg_audit_logs_append_only`)
	tamperedValid, err := repo.Verify(ctx, e.ID)
	if err != nil || tamperedValid {
		t.Errorf("tampered record should fail verification: valid=%v err=%v", tamperedValid, err)
	}
}

func TestAuditQueryFilters(t *testing.T) {
	db := openTestDB(t)
	repo := repository.NewRepo(db)
	ctx := context.Background()
	code := "TEST_FILTER_" + idgen.NewShort()
	t.Cleanup(func() { cleanupEvents(t, db, code) })

	base := &types.Event{
		ActorType: types.ActorSystem, EventCode: code, Category: types.CategorySystem,
		Severity: types.SeverityInfo, Action: "READ", ResourceType: "endpoint",
		Result: types.ResultSuccess,
	}
	for _, res := range []string{types.ResultSuccess, types.ResultDenied} {
		e := *base
		e.Result = res
		if err := repo.Insert(ctx, &e); err != nil {
			t.Fatalf("insert: %v", err)
		}
		time.Sleep(time.Millisecond)
	}
	denied, err := repo.List(ctx, repository.Query{EventCode: code, Result: types.ResultDenied})
	if err != nil || len(denied) != 1 || denied[0].Result != types.ResultDenied {
		t.Fatalf("result filter: n=%d err=%v", len(denied), err)
	}
	search, err := repo.List(ctx, repository.Query{EventCode: code, Search: "no-such-text"})
	if err != nil || len(search) != 0 {
		t.Fatalf("search filter: n=%d err=%v", len(search), err)
	}
}

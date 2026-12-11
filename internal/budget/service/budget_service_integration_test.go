package service

import (
	"context"
	"math"
	"testing"

	"github.com/modelflow/modelflow/internal/budget/repository"
	"github.com/modelflow/modelflow/internal/database"
	"github.com/modelflow/modelflow/pkg/idgen"
)

// openTestDB 连接本地开发数据库；不可用时跳过（集成测试）。
func openTestDB(t *testing.T) *database.DB {
	t.Helper()

	db, err := database.New(database.Config{
		Host: "localhost", Port: 5432, Name: "modelflow",
		User: "modelflow", Password: "modelflow", SSLMode: "disable",
		MaxOpen: 20, MaxIdle: 5,
	})
	if err != nil {
		t.Skipf("postgres unavailable, skipping integration test: %v", err)
	}
	// 注册在清理之前，保证 cleanup 阶段数据库仍然可用（LIFO）。
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// seedTenantAndRequest 创建一个临时租户和一条 request_records 记录。
func seedTenantAndRequest(t *testing.T, db *database.DB) (tenantID, requestRecordID string) {
	t.Helper()
	ctx := context.Background()

	tenantID = idgen.New()
	if _, err := db.ExecContext(ctx,
		`INSERT INTO iam_tenants (id, name, slug) VALUES ($1, 'budget-test', $2)`,
		tenantID, "budget-"+tenantID[:8]); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM iam_tenants WHERE id = $1`, tenantID)
	})

	requestRecordID = idgen.New()
	if _, err := db.ExecContext(ctx,
		`INSERT INTO request_records (id, tenant_id, request_id, status)
		 VALUES ($1, $2, $3, 'processing')`,
		requestRecordID, tenantID, "req-"+requestRecordID); err != nil {
		t.Fatalf("seed request record: %v", err)
	}
	return tenantID, requestRecordID
}

// TestConcurrentReserveNeverExceedsBudget 覆盖验收标准 #3：
// 并发预留不超支、不遗漏。
func TestConcurrentReserveNeverExceedsBudget(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	tenantID, requestRecordID := seedTenantAndRequest(t, db)

	const limit = 1.0
	if _, err := db.ExecContext(ctx,
		`INSERT INTO budget_accounts (tenant_id, monthly_limit, current_balance, reserved_amount, status)
		 VALUES ($1, $2, $2, 0, 'active')`, tenantID, limit); err != nil {
		t.Fatalf("seed budget account: %v", err)
	}

	svc := NewBudgetService(repository.NewBudgetRepo(db), repository.NewReservationRepo(db))

	const workers = 100
	const amount = 0.03
	type outcome struct {
		id  string
		err error
	}
	results := make(chan outcome, workers)

	for i := 0; i < workers; i++ {
		go func() {
			res, err := svc.Reserve(ctx, tenantID, requestRecordID, amount)
			if err != nil || res == nil {
				results <- outcome{err: err}
				return
			}
			results <- outcome{id: res.ID}
		}()
	}

	var reservationIDs []string
	for i := 0; i < workers; i++ {
		r := <-results
		if r.id != "" {
			reservationIDs = append(reservationIDs, r.id)
		}
	}

	// 1.0 / 0.03 = 33.33 → 只允许 33 次成功
	if len(reservationIDs) != 33 {
		t.Fatalf("successful reservations = %d, want 33", len(reservationIDs))
	}

	acc, err := svc.Get(ctx, tenantID)
	if err != nil || acc == nil {
		t.Fatalf("get account: %v", err)
	}
	if acc.ReservedAmount > limit+1e-9 {
		t.Errorf("reserved amount %v exceeds limit %v", acc.ReservedAmount, limit)
	}
	if math.Abs(acc.ReservedAmount-33*amount) > 1e-8 {
		t.Errorf("reserved amount = %v, want %v", acc.ReservedAmount, 33*amount)
	}

	// 结算全部预留：实际费用 0.01/次
	for _, id := range reservationIDs {
		if err := svc.Settle(ctx, id, 0.01); err != nil {
			t.Fatalf("settle %s: %v", id, err)
		}
	}
	// 幂等：重复结算不二次扣费
	if err := svc.Settle(ctx, reservationIDs[0], 0.01); err != nil {
		t.Fatalf("idempotent settle: %v", err)
	}

	acc, err = svc.Get(ctx, tenantID)
	if err != nil || acc == nil {
		t.Fatalf("get account after settle: %v", err)
	}
	if math.Abs(acc.CurrentBalance-0.67) > 1e-8 {
		t.Errorf("current_balance = %v, want 0.67", acc.CurrentBalance)
	}
	if math.Abs(acc.ReservedAmount) > 1e-8 {
		t.Errorf("reserved_amount = %v, want 0", acc.ReservedAmount)
	}
}

// TestReleaseRestoresReservedAmount 覆盖失败释放路径。
func TestReleaseRestoresReservedAmount(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	tenantID, requestRecordID := seedTenantAndRequest(t, db)
	if _, err := db.ExecContext(ctx,
		`INSERT INTO budget_accounts (tenant_id, monthly_limit, current_balance, reserved_amount, status)
		 VALUES ($1, 10, 10, 0, 'active')`, tenantID); err != nil {
		t.Fatalf("seed budget account: %v", err)
	}

	svc := NewBudgetService(repository.NewBudgetRepo(db), repository.NewReservationRepo(db))

	res, err := svc.Reserve(ctx, tenantID, requestRecordID, 0.5)
	if err != nil || res == nil {
		t.Fatalf("reserve: %v", err)
	}
	if err := svc.Release(ctx, res.ID); err != nil {
		t.Fatalf("release: %v", err)
	}
	// 幂等
	if err := svc.Release(ctx, res.ID); err != nil {
		t.Fatalf("idempotent release: %v", err)
	}

	acc, err := svc.Get(ctx, tenantID)
	if err != nil || acc == nil {
		t.Fatalf("get account: %v", err)
	}
	if math.Abs(acc.ReservedAmount) > 1e-8 {
		t.Errorf("reserved_amount = %v, want 0", acc.ReservedAmount)
	}
	if math.Abs(acc.CurrentBalance-10) > 1e-8 {
		t.Errorf("current_balance = %v, want 10", acc.CurrentBalance)
	}
}

// TestBudgetExceeded 覆盖验收标准 #6：余额为 0 时预留被拒绝。
func TestBudgetExceeded(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	tenantID, requestRecordID := seedTenantAndRequest(t, db)
	if _, err := db.ExecContext(ctx,
		`INSERT INTO budget_accounts (tenant_id, monthly_limit, current_balance, reserved_amount, status)
		 VALUES ($1, 0, 0, 0, 'active')`, tenantID); err != nil {
		t.Fatalf("seed budget account: %v", err)
	}

	svc := NewBudgetService(repository.NewBudgetRepo(db), repository.NewReservationRepo(db))

	if err := svc.Check(ctx, tenantID, 0.01); err == nil {
		t.Error("Check should fail when balance is 0")
	}
	if _, err := svc.Reserve(ctx, tenantID, requestRecordID, 0.01); err == nil {
		t.Error("Reserve should fail when balance is 0")
	}
}

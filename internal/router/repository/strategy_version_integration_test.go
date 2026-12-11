package repository_test

import (
	"context"
	"testing"

	"github.com/modelflow/modelflow/internal/router/repository"
	rtypes "github.com/modelflow/modelflow/internal/router/types"
)

// TestStrategyVersionLifecycle 验证 P1-5：draft → publish → 历史版本回滚。
func TestStrategyVersionLifecycle(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	repo := repository.NewStrategyRepo(db)
	versions := repository.NewStrategyVersionRepo(db, repo)

	active, err := repo.GetActive(ctx)
	if err != nil || active == nil {
		t.Fatalf("get active strategy: %v (active=%v)", err, active)
	}
	sid := active.ID

	// 记录基线，测试结束还原。
	baseline, err := versions.GetPublished(ctx, sid)
	if err != nil {
		t.Fatalf("get published version: %v", err)
	}
	baselineVersion := 1
	if baseline != nil {
		baselineVersion = baseline.Version
	}
	t.Cleanup(func() {
		// 还原生效版本，并删除本测试创建的 draft/archived 版本，避免污染后续运行。
		_, _ = versions.Publish(ctx, sid, baselineVersion, "test-cleanup")
		_, _ = db.ExecContext(ctx,
			`DELETE FROM routing_strategy_versions WHERE strategy_id = $1::uuid AND version > $2`,
			sid, baselineVersion)
	})

	// 1) 生成 draft vN+1，修改权重与 max_candidates（未 publish 前不生效）。
	snap := *active
	snap.Weights = rtypes.StrategyWeights{Quality: 0.5, Cost: 0.25, Latency: 0.15, Reliability: 0.1}
	snap.MaxCandidates = 7
	draft, err := versions.CreateDraft(ctx, sid, &snap, "integration: raise quality weight", "tester")
	if err != nil {
		t.Fatalf("create draft: %v", err)
	}
	if draft.Status != "draft" || draft.Version < 2 {
		t.Fatalf("draft metadata = %+v", draft)
	}

	before, err := repo.GetByID(ctx, sid)
	if err != nil {
		t.Fatalf("get strategy: %v", err)
	}
	if before.MaxCandidates == 7 {
		t.Fatal("draft must not take effect before publish")
	}

	// 2) publish draft → 生效。
	published, err := versions.Publish(ctx, sid, draft.Version, "tester")
	if err != nil {
		t.Fatalf("publish draft: %v", err)
	}
	if published == nil || published.MaxCandidates != 7 {
		t.Fatalf("published strategy not applied: %+v", published)
	}
	after, _ := repo.GetByID(ctx, sid)
	if after.MaxCandidates != 7 || after.Weights.Quality != 0.5 {
		t.Fatalf("active strategy after publish: %+v", after)
	}

	// 3) 回滚到 baseline 版本 → 恢复旧值。
	rolled, err := versions.Publish(ctx, sid, baselineVersion, "tester")
	if err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if rolled == nil || rolled.MaxCandidates == 7 {
		t.Fatalf("rollback did not restore baseline: %+v", rolled)
	}

	// 4) 版本列表包含多个版本，且恰有一个 published。
	list, err := versions.List(ctx, sid)
	if err != nil {
		t.Fatalf("list versions: %v", err)
	}
	if len(list) < 2 {
		t.Fatalf("want >=2 versions, got %d", len(list))
	}
	pubCount := 0
	for _, v := range list {
		if v.Status == "published" {
			pubCount++
		}
	}
	if pubCount != 1 {
		t.Errorf("want exactly 1 published version, got %d", pubCount)
	}
}

func TestStrategyVersionRejectsBadWeights(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	repo := repository.NewStrategyRepo(db)
	versions := repository.NewStrategyVersionRepo(db, repo)
	active, _ := repo.GetActive(ctx)
	if active == nil {
		t.Fatal("no active strategy")
	}
	bad := *active
	bad.Weights = rtypes.StrategyWeights{Quality: 1, Cost: 1, Latency: 0, Reliability: 0}
	if _, err := versions.CreateDraft(ctx, active.ID, &bad, "", ""); err == nil {
		t.Fatal("invalid weights should be rejected on draft creation")
	}
}

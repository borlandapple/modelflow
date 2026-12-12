package service

import (
	"testing"
	"time"
)

func TestLoginGuardLockAndReset(t *testing.T) {
	g := newLoginGuard()
	now := time.Now()
	g.now = func() time.Time { return now }

	// 阈值前不锁定。
	for i := 1; i < defaultMaxFailures; i++ {
		if locked, _ := g.recordFailure("user@example.com"); locked {
			t.Fatalf("locked prematurely at failure %d", i)
		}
	}

	// 达到阈值触发锁定，时长为 baseLock 的 1 倍。
	locked, lockFor := g.recordFailure("user@example.com")
	if !locked {
		t.Fatal("expected lock at threshold")
	}
	if lockFor != defaultBaseLock {
		t.Fatalf("lockFor = %v, want %v", lockFor, defaultBaseLock)
	}
	// 锁定期间 check 报告剩余时间。
	if ok, remaining := g.check("user@example.com"); !ok || remaining <= 0 {
		t.Fatalf("expected active lock, got locked=%v remaining=%v", ok, remaining)
	}

	// 成功登录清零。
	g.recordSuccess("user@example.com")
	if ok, _ := g.check("user@example.com"); ok {
		t.Fatal("success should clear failure state")
	}
}

func TestLoginGuardExponentialBackoffAndExpiry(t *testing.T) {
	g := newEmailGuardAt(time.Now())
	email := "attacker@example.com"

	// 连续失败到阈值触发首轮锁定。
	for i := 0; i < defaultMaxFailures-1; i++ {
		g.recordFailure(email)
	}
	_, first := g.recordFailure(email) // 阈值那次：baseLock
	if first != defaultBaseLock {
		t.Fatalf("first lock = %v, want %v", first, defaultBaseLock)
	}

	// 推进时钟越过锁定，再失败一次 → 失败计数继续累加，锁定翻倍。
	g.advance(first + time.Second)
	if ok, _ := g.check(email); ok {
		t.Fatal("lock should expire after advancing clock")
	}
	_, second := g.recordFailure(email)
	if second != 2*first {
		t.Fatalf("second lock = %v, want %v", second, 2*first)
	}

	// 再次越过锁定，check 应放行。
	g.advance(second + time.Second)
	if ok, _ := g.check(email); ok {
		t.Fatal("lock should expire")
	}
}

func TestLoginGuardPerAccountIsolation(t *testing.T) {
	g := newEmailGuardAt(time.Now())
	for i := 0; i < defaultMaxFailures; i++ {
		g.recordFailure("victim@example.com")
	}
	// 另一个账号不受影响。
	if locked, _ := g.check("other@example.com"); locked {
		t.Fatal("failure counter must be per-account")
	}
}

// --- test helpers with a controllable clock ---

type clockGuard struct {
	*loginGuard
	nowRef *time.Time
}

func newEmailGuardAt(now time.Time) *clockGuard {
	g := newLoginGuard()
	ref := now
	g.now = func() time.Time { return ref }
	return &clockGuard{loginGuard: g, nowRef: &ref}
}

func (c *clockGuard) advance(d time.Duration) {
	*c.nowRef = c.nowRef.Add(d)
}

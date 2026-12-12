package service

import (
	"sync"
	"time"
)

// loginGuard 是按账号（email）的登录失败计数与指数退避锁定器（L-5）。
// 它弥补全局 IP 令牌桶无法阻止"单一账号爆破"的缺口：同一 email 连续失败
// 达到阈值后临时锁定，锁定时长随失败次数指数增长；成功登录后清零。
//
// 设计约束：
//   - 仅内存态，多实例部署下每个实例独立计数（V1 单机/一键包为主，够用）；
//   - 带容量上限与惰性清理，避免攻击者用海量随机 email 撑爆内存；
//   - 不暴露"账号是否存在"：所有失败对外文案统一，锁定只额外返回 429。
type loginGuard struct {
	mu       sync.Mutex
	attempts map[string]*loginAttempt

	maxFailures int
	baseLock    time.Duration
	maxLock     time.Duration
	maxEntries  int
	now         func() time.Time
}

type loginAttempt struct {
	failures    int
	lockedUntil time.Time
	lastSeen    time.Time
}

const (
	defaultMaxFailures = 5
	defaultBaseLock    = 30 * time.Second
	defaultMaxLock     = 30 * time.Minute
	defaultGuardCap    = 10000
	guardEntryTTL      = 24 * time.Hour // 长期未再尝试的条目可回收
)

func newLoginGuard() *loginGuard {
	return &loginGuard{
		attempts:    make(map[string]*loginAttempt),
		maxFailures: defaultMaxFailures,
		baseLock:    defaultBaseLock,
		maxLock:     defaultMaxLock,
		maxEntries:  defaultGuardCap,
		now:         time.Now,
	}
}

// check 返回该 email 当前是否处于锁定，以及剩余锁定时长。
func (g *loginGuard) check(email string) (locked bool, remaining time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	a := g.attempts[email]
	if a == nil {
		return false, 0
	}
	now := g.now()
	if now.Before(a.lockedUntil) {
		return true, a.lockedUntil.Sub(now)
	}
	// 锁定已过期：允许再次尝试，但保留累计失败数，使后续失败继续指数退避；
	// 只有登录成功（recordSuccess）才清零。
	a.lastSeen = now
	return false, 0
}

// recordFailure 记一次失败；返回失败后是否触发锁定及锁定时长。
func (g *loginGuard) recordFailure(email string) (locked bool, lockFor time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	a := g.attempts[email]
	if a == nil {
		if len(g.attempts) >= g.maxEntries {
			g.evictStale(now)
		}
		if len(g.attempts) >= g.maxEntries {
			// 容量仍满：本次不计数，避免内存无界增长（fail-open 于计数，
			// 但全局 IP 令牌桶仍在，不至于完全裸奔）。
			return false, 0
		}
		a = &loginAttempt{}
		g.attempts[email] = a
	}
	if now.Before(a.lockedUntil) {
		return true, a.lockedUntil.Sub(now)
	}
	a.failures++
	a.lastSeen = now
	if a.failures >= g.maxFailures {
		// 第 N 次失败起：baseLock, 2*baseLock, 4*baseLock ... 上限 maxLock。
		steps := a.failures - g.maxFailures
		lockFor = g.baseLock
		for i := 0; i < steps && lockFor < g.maxLock; i++ {
			lockFor *= 2
		}
		if lockFor > g.maxLock {
			lockFor = g.maxLock
		}
		a.lockedUntil = now.Add(lockFor)
		return true, lockFor
	}
	return false, 0
}

// recordSuccess 登录成功后清零该账号的失败状态。
func (g *loginGuard) recordSuccess(email string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.attempts, email)
}

// evictStale 清理长时间未活动且未锁定的条目；FIFO 兜底删除最旧条目。
func (g *loginGuard) evictStale(now time.Time) {
	for email, a := range g.attempts {
		expired := now.Sub(a.lastSeen) > guardEntryTTL
		inactive := a.lockedUntil.IsZero() || now.After(a.lockedUntil)
		if expired && inactive {
			delete(g.attempts, email)
		}
	}
	// 极端情况（所有条目都新鲜且锁定中）：删除最旧的一条保证容量有界。
	if len(g.attempts) >= g.maxEntries {
		var oldestEmail string
		var oldest time.Time
		for email, a := range g.attempts {
			if oldestEmail == "" || a.lastSeen.Before(oldest) {
				oldestEmail, oldest = email, a.lastSeen
			}
		}
		if oldestEmail != "" {
			delete(g.attempts, oldestEmail)
		}
	}
}

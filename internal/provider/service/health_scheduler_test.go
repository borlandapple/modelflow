package service

import (
	"testing"
	"time"
)

// TestHealthSchedulerTimeoutCoversSlowPlanProbes 回归：火山方舟订阅套餐的
// chat 探测约 4s，冷启动/网络抖动更久。若调度超时回到 10s，会把健康端点
// 误判成 unhealthy 并写回列表，出现"手动测试健康但列表红标"的假象。
func TestHealthSchedulerTimeoutCoversSlowPlanProbes(t *testing.T) {
	h := NewHealthScheduler(nil, nil)
	if h.timeout < 30*time.Second {
		t.Fatalf("scheduler timeout %s too short for slow plan probes; want >= 30s", h.timeout)
	}
	if h.interval < h.timeout {
		t.Fatalf("scheduler interval %s must be >= timeout %s", h.interval, h.timeout)
	}
}

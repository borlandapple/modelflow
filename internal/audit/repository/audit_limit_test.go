package repository

import "testing"

// TestNormalizeLimitExport 回归：CSV 导出需支持 2000 行上限，
// 旧实现把所有 >200 的请求重置为 50，导致导出宣称 2000 行实际只有 50 行。
func TestNormalizeLimitExport(t *testing.T) {
	cases := []struct {
		name      string
		requested int
		export    bool
		want      int
	}{
		{"普通查询上限内", 100, false, 100},
		{"普通查询越界回退", 2000, false, defaultLimit},
		{"导出上限内", 2000, true, 2000},
		{"导出 1000 行", 1000, true, 1000},
		{"导出越界回退", 3000, true, defaultLimit},
		{"零值回退", 0, true, defaultLimit},
		{"负值回退", -1, false, defaultLimit},
	}
	for _, c := range cases {
		if got := normalizeLimit(c.requested, c.export); got != c.want {
			t.Errorf("%s: normalizeLimit(%d, %v) = %d, want %d",
				c.name, c.requested, c.export, got, c.want)
		}
	}
}

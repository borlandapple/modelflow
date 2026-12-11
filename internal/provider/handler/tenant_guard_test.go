package handler

import (
	"testing"

	gwid "github.com/modelflow/modelflow/internal/gateway/interface"
)

// TestCheckProviderTenant 回归：provider_configs 按 id 查询不自带租户隔离，
// 六个按 id 的管理端点此前均无归属校验，持 provider:write 的租户用户
// 可凭他人 UUID 读取/篡改配置。本测试锁定归属判断的四种情形。
func TestCheckProviderTenant(t *testing.T) {
	const tenantA = "00000000-0000-0000-0000-000000000001"
	const tenantB = "00000000-0000-0000-0000-000000000002"

	cases := []struct {
		name       string
		cfgTenant  string
		target     string
		auth       *gwid.AuthContext
		platform   bool
		wantForbid bool
	}{
		{"本租户放行", tenantA, tenantA, &gwid.AuthContext{TenantID: tenantA}, false, false},
		{"跨租户拒绝", tenantB, tenantA, &gwid.AuthContext{TenantID: tenantA}, false, true},
		{"平台管理员跨租户放行", tenantB, tenantB, &gwid.AuthContext{TenantID: tenantA}, true, false},
		{"未认证dev放行", tenantB, "", nil, false, false},
		{"无目标租户时按主体租户", tenantA, "", &gwid.AuthContext{TenantID: tenantA}, false, false},
	}
	for _, c := range cases {
		err := checkProviderTenant(c.cfgTenant, c.target, c.auth, c.platform)
		forbidden := err != nil
		if forbidden != c.wantForbid {
			t.Errorf("%s: forbidden=%v want=%v (err=%v)", c.name, forbidden, c.wantForbid, err)
		}
	}
}

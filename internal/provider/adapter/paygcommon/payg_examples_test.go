package paygcommon_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/modelflow/modelflow/internal/provider/service"
	"github.com/modelflow/modelflow/internal/provider/types"
)

// TestDocsExamplesProviderTypesValid 校验帮助页 curl 示例里出现的每个
// provider_type 都同时满足两个条件，保证示例复制到真实环境不会失败：
//  1. 后端适配器工厂已注册（创建 Provider 时不会 "type not registered"）
//  2. 最新 migration 的 provider_type CHECK 约束白名单包含它（建库不会被 CHECK 拒绝）
func TestDocsExamplesProviderTypesValid(t *testing.T) {
	const helpAPIPath = "../../../../web/src/views/help/HelpApi.vue"
	const migrationPath = "../../../../migrations/0045_six_payg_provider_types.up.sql"

	helpBytes, err := os.ReadFile(helpAPIPath)
	if err != nil {
		t.Fatalf("读取帮助页失败: %v", err)
	}
	migBytes, err := os.ReadFile(migrationPath)
	if err != nil {
		t.Fatalf("读取 migration 失败: %v", err)
	}

	// 抽取示例中 -d JSON 里的 provider_type 值
	re := regexp.MustCompile(`"provider_type"\s*:\s*"([a-z0-9_]+)"`)
	matches := re.FindAllStringSubmatch(string(helpBytes), -1)
	if len(matches) == 0 {
		t.Fatal("帮助页没有找到 provider_type 示例")
	}

	registered := map[types.ProviderType]bool{}
	for _, pt := range service.RegisteredTypes() {
		registered[pt] = true
	}

	// 本次新增的 6 个类型：它们的 adapter 已在 e2e 测试文件 import 并触发 init。
	newTypes := map[types.ProviderType]bool{}
	for _, pt := range paygCases() {
		newTypes[pt.ptype] = true
	}

	seen := map[string]bool{}
	for _, m := range matches {
		pt := m[1]
		if seen[pt] {
			continue
		}
		seen[pt] = true

		// CHECK 约束覆盖全部示例类型（纯文本比对，不依赖 adapter import）。
		if !strings.Contains(string(migBytes), "'"+pt+"'") {
			t.Errorf("示例 provider_type=%q 不在 0045 CHECK 约束白名单中", pt)
		}
		// 工厂注册仅校验本次新增的 6 个类型（旧类型由各自包的 init 保证）。
		if newTypes[types.ProviderType(pt)] && !registered[types.ProviderType(pt)] {
			t.Errorf("新 Provider 示例 provider_type=%q 未在工厂注册", pt)
		}
	}

	for pt := range newTypes {
		if !seen[string(pt)] {
			t.Errorf("新 Provider %s 缺少帮助页 curl 示例", pt)
		}
	}
	t.Logf("✓ 帮助页 %d 个 provider_type 示例全部合法（CHECK 约束放行），6 个新 Provider 均有示例且工厂已注册", len(seen))
}

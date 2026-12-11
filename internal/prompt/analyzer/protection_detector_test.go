package analyzer

import (
	"strings"
	"testing"

	"github.com/modelflow/modelflow/internal/prompt/types"
)

func TestDetectProtectedFragments(t *testing.T) {
	detector := NewDetector([]string{"sk-test-secret"})

	cases := []struct {
		name     string
		content  string
		wantType types.FragmentType
		wantText string
	}{
		{
			name:     "markdown 代码块",
			content:  "请运行：\n```go\nfmt.Println(\"hi\")\n```\n完成",
			wantType: types.FragmentCodeBlock,
			wantText: "fmt.Println(\"hi\")",
		},
		{
			name:     "代码块（波浪线围栏）",
			content:  "~~~sql\nSELECT * FROM users;\n~~~",
			wantType: types.FragmentCodeBlock,
			wantText: "SELECT * FROM users;",
		},
		{
			name:     "未闭合代码块",
			content:  "```python\nprint(1)",
			wantType: types.FragmentCodeBlock,
			wantText: "print(1)",
		},
		{
			name:     "内联代码",
			content:  "使用 `go test ./...` 运行测试",
			wantType: types.FragmentInlineCode,
			wantText: "`go test ./...`",
		},
		{
			name:     "内联代码2",
			content:  "调用 `NewPromptEngine()` 创建引擎",
			wantType: types.FragmentInlineCode,
			wantText: "`NewPromptEngine()`",
		},
		{
			name:     "内联代码3",
			content:  "字段 `max_tokens` 需要保留",
			wantType: types.FragmentInlineCode,
			wantText: "`max_tokens`",
		},
		{
			name:     "URL",
			content:  "访问 https://example.com/api?x=1 查看",
			wantType: types.FragmentURL,
			wantText: "https://example.com/api?x=1",
		},
		{
			name:     "URL2",
			content:  "文档在 http://docs.modelflow.local/guide 里",
			wantType: types.FragmentURL,
			wantText: "http://docs.modelflow.local/guide",
		},
		{
			name:     "API 路径",
			content:  "调用 GET /api/v1/models 查询",
			wantType: types.FragmentAPIPath,
			wantText: "/api/v1/models",
		},
		{
			name:     "API 路径2",
			content:  "请求 /api/v1/prompts/optimize 接口",
			wantType: types.FragmentAPIPath,
			wantText: "/api/v1/prompts/optimize",
		},
		{
			name:     "文件路径",
			content:  "打开 d:\\modelflow\\internal\\app\\chat_service.go 文件",
			wantType: types.FragmentFilePath,
			wantText: "d:\\modelflow\\internal\\app\\chat_service.go",
		},
		{
			name:     "文件名",
			content:  "修改 config.yaml 之后重启",
			wantType: types.FragmentFileName,
			wantText: "config.yaml",
		},
		{
			name:     "文件名2",
			content:  "查看 main.go 的入口",
			wantType: types.FragmentFileName,
			wantText: "main.go",
		},
		{
			name:     "数字",
			content:  "共有 128 个请求",
			wantType: types.FragmentNumber,
			wantText: "128",
		},
		{
			name:     "小数",
			content:  "延迟为 12.5 毫秒",
			wantType: types.FragmentNumber,
			wantText: "12.5",
		},
		{
			name:     "金额",
			content:  "费用是 ￥128.50",
			wantType: types.FragmentMoney,
			wantText: "￥128.50",
		},
		{
			name:     "金额2",
			content:  "预算 1000 元",
			wantType: types.FragmentMoney,
			wantText: "1000 元",
		},
		{
			name:     "日期",
			content:  "日期 2026-11-18 生效",
			wantType: types.FragmentDate,
			wantText: "2026-11-18",
		},
		{
			name:     "日期2",
			content:  "截止 2026年11月18日 完成",
			wantType: types.FragmentDate,
			wantText: "2026年11月18日",
		},
		{
			name:     "版本号",
			content:  "升级到 v1.2.3 版本",
			wantType: types.FragmentVersion,
			wantText: "v1.2.3",
		},
		{
			name:     "版本号2",
			content:  "服务版本 2.0.1 已发布",
			wantType: types.FragmentVersion,
			wantText: "2.0.1",
		},
		{
			name:     "UUID",
			content:  "调用 5d6ad547-911c-4d40-95fa-ed43bc03603e 完成",
			wantType: types.FragmentID,
			wantText: "5d6ad547-911c-4d40-95fa-ed43bc03603e",
		},
		{
			name:     "业务 ID",
			content:  "订单 ORD-20261118 已完成",
			wantType: types.FragmentID,
			wantText: "ORD-20261118",
		},
		{
			name:     "驼峰变量名",
			content:  "调用 chatService.Run 方法",
			wantType: types.FragmentIdentifier,
			wantText: "chatService",
		},
		{
			name:     "下划线变量名",
			content:  "设置 max_output_tokens 参数",
			wantType: types.FragmentIdentifier,
			wantText: "max_output_tokens",
		},
		{
			name:     "常量名",
			content:  "设置 MAX_RETRY_COUNT 为 3",
			wantType: types.FragmentConstant,
			wantText: "MAX_RETRY_COUNT",
		},
		{
			name:     "显式保护标记",
			content:  "保持 <!-- PROTECTED -->不要动这一段<!-- /PROTECTED --> 结束",
			wantType: types.FragmentProtectedMark,
			wantText: "不要动这一段",
		},
		{
			name:     "自定义关键词",
			content:  "密钥 sk-test-secret 不能改",
			wantType: types.FragmentCustomKeyword,
			wantText: "sk-test-secret",
		},
		{
			name:     "JSON Schema",
			content:  `{"type":"object","properties":{"name":{"type":"string"}}}`,
			wantType: types.FragmentJSONSchema,
			wantText: `"properties"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			frags := detector.Detect(tc.content)
			if len(frags) == 0 {
				t.Fatalf("未识别到任何保护片段：%q", tc.content)
			}
			matched := false
			for _, f := range frags {
				if f.Type == tc.wantType && strings.Contains(f.Original, tc.wantText) {
					matched = true
				}
				if f.Start < 0 || f.End > len(tc.content) || f.Start >= f.End {
					t.Fatalf("片段边界非法：%+v", f)
				}
			}
			if !matched {
				t.Fatalf("未找到类型 %s 包含 %q 的片段，实际片段：%+v", tc.wantType, tc.wantText, frags)
			}
			assertNoOverlap(t, frags)
		})
	}
}

func TestDetect_EmptyContent(t *testing.T) {
	detector := NewDetector(nil)
	if frags := detector.Detect(""); len(frags) != 0 {
		t.Fatalf("空内容不应产生片段，实际 %d 个", len(frags))
	}
}

func TestDetect_NoOverlapAndSorted(t *testing.T) {
	content := "请用 `chat_service.go` 调用 /api/v1/models，传入 128 个 Token，日期 2026-11-18，版本 v1.2.3。"
	frags := NewDetector(nil).Detect(content)
	if len(frags) < 5 {
		t.Fatalf("保护片段数量不足：%d", len(frags))
	}
	assertNoOverlap(t, frags)
}

func assertNoOverlap(t *testing.T, frags []types.ProtectedFragment) {
	t.Helper()
	for i := 1; i < len(frags); i++ {
		if frags[i].Start < frags[i-1].End {
			t.Fatalf("片段重叠：%+v 与 %+v", frags[i-1], frags[i])
		}
	}
}

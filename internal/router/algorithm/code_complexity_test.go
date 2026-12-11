package algorithm

import (
	"strings"
	"testing"
)

func TestClassifyCodeTask(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		tokens      int
		tools       int
		wantClass   CodeTaskClass
		wantReasonK string // 理由中应含的关键子串
	}{
		{
			name: "斐波那契单函数-简单", content: "用 Python 写一个函数计算斐波那契数列第 n 项",
			tokens: 100, wantClass: CodeTaskSimple, wantReasonK: "simple_signal",
		},
		{
			name: "工具函数-简单", content: "write a function to parse CSV and return a list",
			tokens: 120, wantClass: CodeTaskSimple, wantReasonK: "simple_signal",
		},
		{
			name: "代码+JSON解析-简单", content: "写个 Go 函数解析 URL 参数，结果以 JSON 返回",
			tokens: 150, wantClass: CodeTaskSimple, wantReasonK: "",
		},
		{
			name: "秒杀架构-复杂", content: "设计一个高并发秒杀系统，说明限流与消息队列削峰策略",
			tokens: 200, wantClass: CodeTaskComplex, wantReasonK: "system_signal",
		},
		{
			name: "并发安全审查-复杂", content: "审查以下代码的竞态与并发安全问题并逐条修复",
			tokens: 300, wantClass: CodeTaskComplex, wantReasonK: "system_signal",
		},
		{
			name: "多模块重构-复杂", content: "重构整个项目的缓存层，涉及多个文件的系统集成",
			tokens: 400, wantClass: CodeTaskComplex, wantReasonK: "project_signal",
		},
		{
			name: "长代码审查-复杂", content: "解释这段代码", tokens: 1500,
			wantClass: CodeTaskComplex, wantReasonK: "long_prompt",
		},
		{
			// 步骤多 ≠ 代码难：读取-清洗-输出是数据管道，本地可写，不单独升云
			name: "多步骤数据管道-简单", content: "编写函数：\n1. 读取数据\n2. 清洗\n3. 输出结果",
			tokens: 200, wantClass: CodeTaskSimple, wantReasonK: "multi_step_code",
		},
		{
			name: "非代码任务-无关", content: "今天天气怎么样？", tokens: 50,
			wantClass: CodeTaskNone, wantReasonK: "no_code_signal",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msgs := []Message{{Role: "user", Content: tt.content}}
			profile := AnalyzeComplexity(tt.tokens, msgs, tt.tools)
			got := ClassifyCodeTask(profile, msgs)
			if got.Class != tt.wantClass {
				t.Fatalf("Class = %s, want %s (profile=%+v verdict=%+v)", got.Class, tt.wantClass, profile, got)
			}
			if tt.wantReasonK != "" {
				found := false
				for _, r := range got.Reasons {
					if strings.Contains(r, tt.wantReasonK) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("reasons %v missing %q", got.Reasons, tt.wantReasonK)
				}
			}
			if got.Score < 0 || got.Score > 100 {
				t.Errorf("score out of range: %v", got.Score)
			}
		})
	}
}

// TestSimpleCodeSuppressesEscalation 验证简单代码判定用于抑制升云的核心契约：
// 简单代码任务不应命中复杂分类，复杂代码任务必须命中。
func TestSimpleCodeSuppressesEscalation(t *testing.T) {
	cases := []struct {
		content string
		simple  bool
	}{
		{"用 Python 写一个函数计算斐波那契数列第 n 项", true},
		{"实现一个 LRU 缓存函数", true},
		{"设计一个高并发秒杀系统的架构", false},
		{"帮我审查这段代码的并发安全问题", false},
	}
	for _, c := range cases {
		msgs := []Message{{Role: "user", Content: c.content}}
		p := AnalyzeComplexity(200, msgs, 0)
		v := ClassifyCodeTask(p, msgs)
		if (v.Class == CodeTaskSimple) != c.simple {
			t.Errorf("%q: class=%s simple=%v, want simple=%v", c.content, v.Class, v.Class == CodeTaskSimple, c.simple)
		}
	}
}
